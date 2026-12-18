//go:build unix

package portal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/dbus"
	"golang.org/x/sys/unix"
)

// The clipboard of a remote desktop session (ADR-0038): the Clipboard portal
// on a portal session, which has to be asked for before Start, or the same
// methods of Mutter's own session. GNOME has no data control protocol, so
// this is how the agent reaches its clipboard. Content never goes to the log.

const ifaceClipboard = "org.freedesktop.portal.Clipboard"

// ErrNoClipboard reports a session whose desktop did not give it the
// clipboard (an older portal, or a backend without it).
var ErrNoClipboard = errors.New("portal: the session has no clipboard")

// Debugf, if set, gets what the clipboard does, never its content.
var Debugf func(format string, args ...any)

func debugf(format string, args ...any) {
	if Debugf != nil {
		Debugf(format, args...)
	}
}

// ClipUser is who shares the clipboard.
type ClipUser struct {
	// MaxText and MaxImage bound what Got receives, in bytes.
	MaxText, MaxImage int
	// Want tells whether what was just copied is for Got.
	Want func(image bool) bool
	// Got receives a copy, on a goroutine of its own; whole is false, and
	// data empty, when it is longer than the bound.
	Got func(image bool, data []byte, whole bool)
}

// Clipboard is a session's clipboard.
type Clipboard struct {
	conn *dbus.Conn
	// Where its methods go: the portal object with the session handle as
	// the first argument, or Mutter's session object.
	dest   string
	path   dbus.ObjectPath
	iface  string
	handle dbus.ObjectPath // "" on Mutter
	// The option names: Mutter spells them with '-', the portal with '_'.
	mimeKey, ownerKey string

	mu      sync.Mutex
	read    func(image bool) []byte // what the session offers, nil if nothing
	stop    []func()
	closing chan struct{}
}

// textTypes are the MIME types of plain text, the best first; imageType is
// the only image format shared.
var textTypes = []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain"}

const (
	imageType = "image/png"
	// secretHint is what password managers add; such a copy stays.
	secretHint = "x-kde-passwordManagerHint"
	// clipTimeout bounds the other side of a transfer; an app may have to
	// compress an image first.
	clipTimeout = 20 * time.Second
)

// requestClipboard asks for the clipboard on a portal session that has not
// started; false where the portal has none.
func (s *Session) requestClipboard(ctx context.Context) bool {
	if _, err := propertyU32(ctx, s.conn, ifaceClipboard, "version"); err != nil {
		return false
	}
	_, err := s.conn.Call(ctx, busName, objectPath, ifaceClipboard, "RequestClipboard", "oa{sv}", s.handle, map[string]dbus.Variant{})
	return err == nil
}

// Clipboard is the session's clipboard; ErrNoClipboard unless Open asked for
// it (Options.Clipboard) and Start gave it.
func (s *Session) Clipboard() (*Clipboard, error) {
	if !s.ClipboardEnabled {
		return nil, ErrNoClipboard
	}
	return &Clipboard{conn: s.conn, dest: busName, path: objectPath, iface: ifaceClipboard, handle: s.handle,
		mimeKey: "mime_types", ownerKey: "session_is_owner", closing: make(chan struct{})}, nil
}

// Clipboard turns the clipboard of Mutter's session on.
func (m *MutterSession) Clipboard(ctx context.Context) (*Clipboard, error) {
	if _, err := m.conn.Call(ctx, mutterRDName, m.rd, mutterRDSession, "EnableClipboard", "a{sv}", map[string]dbus.Variant{}); err != nil {
		debugf("clipboard: EnableClipboard: %v", err)
		return nil, fmt.Errorf("%w: %v", ErrNoClipboard, err)
	}
	return &Clipboard{conn: m.conn, dest: mutterRDName, path: m.rd, iface: mutterRDSession,
		mimeKey: "mime-types", ownerKey: "session-is-owner", closing: make(chan struct{})}, nil
}

func (c *Clipboard) args(args ...any) []any {
	if c.handle == "" {
		return args
	}
	return append([]any{c.handle}, args...)
}

func (c *Clipboard) sig(s string) string {
	if c.handle == "" {
		return s
	}
	return "o" + s
}

func (c *Clipboard) call(ctx context.Context, method, sig string, args ...any) (*dbus.Message, error) {
	return c.conn.Call(ctx, c.dest, c.path, c.iface, method, c.sig(sig), c.args(args...)...)
}

// body drops the session handle that the portal's signals start with, and
// tells whether the signal is of this session.
func (c *Clipboard) body(m *dbus.Message) ([]any, bool) {
	if c.handle == "" {
		return m.Body, true
	}
	if len(m.Body) == 0 {
		return nil, false
	}
	h, _ := m.Body[0].(dbus.ObjectPath)
	return m.Body[1:], h == c.handle
}

// Share gives u what is copied from now on, and serves what Offer offers.
func (c *Clipboard) Share(u ClipUser) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	owner, stopOwner, err := c.conn.Watch(ctx, c.dest, c.path, c.iface, "SelectionOwnerChanged")
	if err != nil {
		return err
	}
	transfer, stopTransfer, err := c.conn.Watch(ctx, c.dest, c.path, c.iface, "SelectionTransfer")
	if err != nil {
		stopOwner()
		return err
	}
	c.mu.Lock()
	c.stop = append(c.stop, stopOwner, stopTransfer)
	c.mu.Unlock()
	go func() {
		for m := range owner {
			if body, ok := c.body(m); ok && len(body) == 1 {
				opts, _ := body[0].(map[string]any)
				c.ownerChanged(u, opts)
			}
		}
	}()
	go func() {
		for m := range transfer {
			if body, ok := c.body(m); ok && len(body) == 2 {
				mime, _ := body[0].(string)
				serial, _ := body[1].(uint32)
				go c.transfer(mime, serial)
			}
		}
	}()
	return nil
}

// Close stops watching the clipboard.
func (c *Clipboard) Close() {
	c.mu.Lock()
	stops := c.stop
	c.stop = nil
	c.mu.Unlock()
	for _, s := range stops {
		s()
	}
}

func variant[T any](opts map[string]any, key string) (T, bool) {
	var zero T
	v, ok := opts[key].(dbus.Variant)
	if !ok {
		return zero, false
	}
	t, ok := v.Value.(T)
	return t, ok
}

func (c *Clipboard) ownerChanged(u ClipUser, opts map[string]any) {
	own, _ := variant[bool](opts, c.ownerKey)
	debugf("clipboard: owner changed, ours %v, %d options", own, len(opts))
	if own {
		return
	}
	// The portal gives an "as"; Mutter wraps it in a struct, "(as)".
	v, _ := opts[c.mimeKey].(dbus.Variant)
	mimes := flatStrings(v.Value)
	debugf("clipboard: types %q", mimes)
	if len(mimes) == 0 || slices.Contains(mimes, secretHint) {
		return
	}
	image, mime, limit := false, "", u.MaxText
	if i := slices.IndexFunc(textTypes, func(t string) bool { return slices.Contains(mimes, t) }); i >= 0 {
		mime = textTypes[i]
	} else if slices.Contains(mimes, imageType) {
		image, mime, limit = true, imageType, u.MaxImage
	}
	if mime == "" || !u.Want(image) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), clipTimeout)
		defer cancel()
		r, err := c.call(ctx, "SelectionRead", "s", mime)
		if err != nil {
			debugf("clipboard: SelectionRead: %v", err)
			return
		}
		f := replyFile(r, "clipboard")
		if f == nil {
			return
		}
		defer f.Close()
		_ = f.SetReadDeadline(time.Now().Add(clipTimeout))
		data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
		debugf("clipboard: read %d bytes, %v", len(data), err)
		switch {
		case err != nil && len(data) == 0, len(data) == 0:
		case len(data) > limit:
			u.Got(image, nil, false)
		default:
			u.Got(image, data, true)
		}
	}()
}

// flatStrings flattens the strings in v, of any nesting of arrays and structs.
func flatStrings(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []string:
		return t
	case []any:
		var out []string
		for _, e := range t {
			out = append(out, flatStrings(e)...)
		}
		return out
	}
	return nil
}

// replyFile is the one descriptor of r, as a file that does not block.
func replyFile(r *dbus.Message, name string) *os.File {
	if len(r.Files) == 0 {
		return nil
	}
	idx := 0
	if len(r.Body) == 1 {
		if i, ok := r.Body[0].(dbus.FDIndex); ok {
			idx = int(i)
		}
	}
	var f *os.File
	for i, fd := range r.Files {
		if i == idx {
			_ = unix.SetNonblock(fd, true)
			f = os.NewFile(uintptr(fd), name)
		} else {
			closeFD(fd)
		}
	}
	return f
}

// Offer makes the clipboard hold text, an image or both, which read gives
// each time an app pastes it.
func (c *Clipboard) Offer(text, image bool, read func(image bool) []byte) error {
	var mimes []string
	if image {
		mimes = append(mimes, imageType)
	}
	if text {
		mimes = append(mimes, textTypes...)
	}
	if len(mimes) == 0 {
		return nil
	}
	c.mu.Lock()
	c.read = read
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	types := dbus.MakeVariant(mimes)
	_, err := c.call(ctx, "SetSelection", "a{sv}", map[string]dbus.Variant{c.mimeKey: types})
	return err
}

// transfer writes what was offered to an app that pastes it.
func (c *Clipboard) transfer(mime string, serial uint32) {
	c.mu.Lock()
	read := c.read
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), clipTimeout)
	defer cancel()
	var data []byte
	if read != nil {
		switch {
		case mime == imageType:
			data = read(true)
		case slices.Contains(textTypes, mime):
			data = read(false)
		}
	}
	ok := false
	debugf("clipboard: transfer %d of %d bytes", serial, len(data))
	if len(data) > 0 {
		if r, err := c.call(ctx, "SelectionWrite", "u", serial); err == nil {
			if f := replyFile(r, "clipboard"); f != nil {
				_ = f.SetWriteDeadline(time.Now().Add(clipTimeout))
				_, err := f.Write(data)
				ok = err == nil
				debugf("clipboard: wrote: %v", err)
				f.Close()
			}
		}
	}
	_, _ = c.call(ctx, "SelectionWriteDone", "ub", serial, ok)
}
