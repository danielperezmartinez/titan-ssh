//go:build linux

package wayland

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// ErrNoClipboard reports a compositor that does not let a client without
// windows use the clipboard.
var ErrNoClipboard = errors.New("wayland: the compositor has no data control protocol")

// ClipKind is a kind of content of the clipboard.
type ClipKind uint8

const (
	ClipText  ClipKind = iota // UTF-8
	ClipImage                 // a PNG
)

// ClipUser is who shares the clipboard.
type ClipUser struct {
	// MaxText and MaxImage bound what Got receives, in bytes.
	MaxText, MaxImage int
	// Want tells whether what was just copied is for Got. It runs on the
	// reading goroutine.
	Want func(ClipKind) bool
	// Got receives a copy, on a goroutine of its own; whole is false, and
	// data empty, when it is longer than the bound.
	Got func(kind ClipKind, data []byte, whole bool)
}

// Clipboard shares the seat's clipboard (text and images) through
// ext_data_control_v1, or wlr_data_control_unstable_v1, which has the same
// messages. Neither needs a window or the focus.
type Clipboard struct {
	c    *Conn
	mgr  uint32
	dev  uint32
	mark string // a MIME type of its own, to know its offers when they come back

	user ClipUser

	mu     sync.Mutex
	live   bool // past the selection that was there before
	offers map[uint32][]string
}

// secretHint is the MIME type password managers add; with this content, the
// host's clipboard history (Klipper) leaves the text out.
const (
	secretHint  = "x-kde-passwordManagerHint"
	secretValue = "secret"
)

// textTypes are the MIME types of plain text, the best first.
var textTypes = []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain"}

// imageType is the only image format shared: every toolkit offers it.
const imageType = "image/png"

// clipTimeout and clipImageTimeout bound how long the other side of a paste
// may take; an app may have to compress the image first.
const (
	clipTimeout      = 5 * time.Second
	clipImageTimeout = 20 * time.Second
)

// NewClipboard watches the clipboard: what is copied from now on goes to
// user, if it wants it at that moment and nothing marks it as a secret. Of a
// copy that is text and image, only the text.
func NewClipboard(c *Conn, user ClipUser) (*Clipboard, error) {
	g, ok := c.Find("ext_data_control_manager_v1")
	if !ok {
		if g, ok = c.Find("zwlr_data_control_manager_v1"); !ok {
			return nil, ErrNoClipboard
		}
	}
	sg, ok := c.Find("wl_seat")
	if !ok {
		return nil, ErrNoClipboard
	}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	b := &Clipboard{c: c, mark: "application/x-titan-ssh-" + hex.EncodeToString(id[:]),
		user: user, offers: map[uint32][]string{}}
	seat, _, err := c.Bind(sg, 1, nil)
	if err != nil {
		return nil, err
	}
	if b.mgr, _, err = c.Bind(g, 1, nil); err != nil {
		return nil, err
	}
	if b.dev, err = c.Create(b.deviceEvent, b.mgr, 1, New{}, Object(seat)); err != nil { // get_data_device
		return nil, err
	}
	// What was copied before is not a copy made now.
	if err := c.Roundtrip(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.live = true
	b.mu.Unlock()
	return b, nil
}

func (b *Clipboard) deviceEvent(op uint16, m *Message) {
	switch op {
	case 0: // data_offer
		id := m.Uint()
		b.mu.Lock()
		b.offers[id] = nil
		b.mu.Unlock()
		b.c.Serve(id, func(op uint16, m *Message) {
			if op == 0 { // offer
				mime := m.String()
				b.mu.Lock()
				b.offers[id] = append(b.offers[id], mime)
				b.mu.Unlock()
			}
		})
	case 1: // selection
		b.selection(m.Uint())
	case 3: // primary_selection: not shared
		b.drop(m.Uint())
	}
}

// drop destroys an offer that is no longer used.
func (b *Clipboard) drop(id uint32) {
	if id == 0 {
		return
	}
	b.mu.Lock()
	delete(b.offers, id)
	b.mu.Unlock()
	_ = b.c.Request(id, 1) // destroy
	b.c.Drop(id)
}

func (b *Clipboard) selection(id uint32) {
	if id == 0 {
		return
	}
	// Destroying it does not stop a transfer that started.
	defer b.drop(id)
	b.mu.Lock()
	mimes, live := b.offers[id], b.live
	b.mu.Unlock()
	if !live || slices.Contains(mimes, b.mark) || slices.Contains(mimes, secretHint) {
		return
	}
	kind, mime, limit, timeout := ClipText, "", b.user.MaxText, clipTimeout
	if i := slices.IndexFunc(textTypes, func(t string) bool { return slices.Contains(mimes, t) }); i >= 0 {
		mime = textTypes[i]
	} else if slices.Contains(mimes, imageType) {
		kind, mime, limit, timeout = ClipImage, imageType, b.user.MaxImage, clipImageTimeout
	}
	if mime == "" || !b.user.Want(kind) {
		return
	}
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		return
	}
	// The app that writes expects a pipe that blocks.
	_ = unix.SetNonblock(p[1], false)
	err := b.c.Request(id, 0, mime, Fd(p[1])) // receive
	unix.Close(p[1])
	r := os.NewFile(uintptr(p[0]), "clipboard")
	if err != nil {
		r.Close()
		return
	}
	go func() {
		defer r.Close()
		_ = r.SetReadDeadline(time.Now().Add(timeout))
		data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
		switch {
		case err != nil || len(data) == 0:
		case len(data) > limit:
			b.user.Got(kind, nil, false)
		default:
			b.user.Got(kind, data, true)
		}
	}()
}

// Offer makes the clipboard hold something of these kinds that read gives
// each time an app pastes it, so it never has to be here before. It is marked
// as a secret: the host's history does not keep it, nor asks for it.
func (b *Clipboard) Offer(kinds []ClipKind, read func(ClipKind) []byte) error {
	mimes := []string{b.mark, secretHint}
	if slices.Contains(kinds, ClipImage) {
		mimes = append(mimes, imageType)
	}
	if slices.Contains(kinds, ClipText) {
		mimes = append(mimes, textTypes...)
	}
	var src uint32 // under mu
	id, err := b.c.Create(func(op uint16, m *Message) {
		switch op {
		case 0: // send
			mime, fd := m.String(), m.Fd()
			if fd < 0 {
				return
			}
			_ = unix.SetNonblock(fd, true)
			w := os.NewFile(uintptr(fd), "clipboard")
			go func() {
				defer w.Close()
				var data []byte
				switch {
				case mime == secretHint:
					data = []byte(secretValue)
				case mime == imageType:
					data = read(ClipImage)
				case slices.Contains(textTypes, mime):
					data = read(ClipText)
				}
				_ = w.SetWriteDeadline(time.Now().Add(clipTimeout))
				_, _ = w.Write(data)
			}()
		case 1: // cancelled: something else was copied
			b.mu.Lock()
			id := src
			b.mu.Unlock()
			_ = b.c.Request(id, 1) // destroy
			b.c.Forget(id)
		}
	}, b.mgr, 0, New{}) // create_data_source
	if err != nil {
		return err
	}
	b.mu.Lock()
	src = id
	b.mu.Unlock()
	for _, t := range mimes {
		if err := b.c.Request(id, 0, t); err != nil { // offer
			return err
		}
	}
	return b.c.Request(b.dev, 0, Object(id)) // set_selection
}
