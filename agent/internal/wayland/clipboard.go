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

// Clipboard shares the seat's clipboard (text only) through
// ext_data_control_v1, or wlr_data_control_unstable_v1, which has the same
// messages. Neither needs a window or the focus.
type Clipboard struct {
	c    *Conn
	mgr  uint32
	dev  uint32
	mark string // a MIME type of its own, to know its offers when they come back

	want  func() bool
	limit int
	got   func(text string, whole bool)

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

// clipTimeout bounds how long the other side of a paste may take.
const clipTimeout = 5 * time.Second

// NewClipboard watches the clipboard: text copied from now on goes to got,
// if want says so at that moment and nothing marks it as a secret; whole is
// false, and text empty, when it is longer than limit. want runs on the
// reading goroutine, got on its own.
func NewClipboard(c *Conn, limit int, want func() bool, got func(text string, whole bool)) (*Clipboard, error) {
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
		want: want, limit: limit, got: got, offers: map[uint32][]string{}}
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
	i := slices.IndexFunc(textTypes, func(t string) bool { return slices.Contains(mimes, t) })
	if i < 0 || !b.want() {
		return
	}
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		return
	}
	// The app that writes expects a pipe that blocks.
	_ = unix.SetNonblock(p[1], false)
	err := b.c.Request(id, 0, textTypes[i], Fd(p[1])) // receive
	unix.Close(p[1])
	r := os.NewFile(uintptr(p[0]), "clipboard")
	if err != nil {
		r.Close()
		return
	}
	go func() {
		defer r.Close()
		_ = r.SetReadDeadline(time.Now().Add(clipTimeout))
		data, err := io.ReadAll(io.LimitReader(r, int64(b.limit)+1))
		switch {
		case err != nil || len(data) == 0:
		case len(data) > b.limit:
			b.got("", false)
		default:
			b.got(string(data), true)
		}
	}()
}

// Offer makes the clipboard hold a text that read gives each time an app
// pastes it, so it never has to be here before. It is marked as a secret:
// the host's history does not keep it, nor asks for it.
func (b *Clipboard) Offer(read func() string) error {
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
				text := ""
				switch {
				case mime == secretHint:
					text = secretValue
				case slices.Contains(textTypes, mime):
					text = read()
				}
				_ = w.SetWriteDeadline(time.Now().Add(clipTimeout))
				_, _ = io.WriteString(w, text)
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
	for _, t := range append([]string{b.mark, secretHint}, textTypes...) {
		if err := b.c.Request(id, 0, t); err != nil { // offer
			return err
		}
	}
	return b.c.Request(b.dev, 0, Object(id)) // set_selection
}
