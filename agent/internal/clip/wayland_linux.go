//go:build linux

package clip

import (
	"sync"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

// Wayland is the clipboard of a Wayland compositor with a data control
// protocol (KWin, the wlroots family), on c. See wayland.NewClipboard.
func Wayland(c *wayland.Conn) Backend { return &waylandBackend{c: c} }

// DialWayland connects to the compositor at path for its clipboard alone;
// wayland.ErrNoClipboard when it has no data control protocol (GNOME).
func DialWayland(path string) (Backend, func(), error) {
	c, err := wayland.Dial(path)
	if err != nil {
		return nil, nil, err
	}
	_, ext := c.Find("ext_data_control_manager_v1")
	_, wlr := c.Find("zwlr_data_control_manager_v1")
	if !ext && !wlr {
		c.Close()
		return nil, nil, wayland.ErrNoClipboard
	}
	return Wayland(c), func() { c.Close() }, nil
}

type waylandBackend struct {
	c  *wayland.Conn
	mu sync.Mutex
	cb *wayland.Clipboard
}

func (w *waylandBackend) ShareClipboard(u User) error {
	cb, err := wayland.NewClipboard(w.c, wayland.ClipUser{
		MaxText: protocol.MaxClipText, MaxImage: protocol.MaxClipImage,
		Want: func(kind wayland.ClipKind) bool { return u.Want(waylandBit(kind)) },
		Got:  func(kind wayland.ClipKind, data []byte, whole bool) { u.Got(waylandBit(kind), data, whole) },
	})
	if err != nil {
		return err
	}
	w.mu.Lock()
	w.cb = cb
	w.mu.Unlock()
	return nil
}

func (w *waylandBackend) OfferClipboard(kinds uint8, read func(kind uint8) []byte) error {
	w.mu.Lock()
	cb := w.cb
	w.mu.Unlock()
	if cb == nil {
		return wayland.ErrNoClipboard
	}
	var ks []wayland.ClipKind
	for _, kind := range []wayland.ClipKind{wayland.ClipText, wayland.ClipImage} {
		if kinds&waylandBit(kind) != 0 {
			ks = append(ks, kind)
		}
	}
	return cb.Offer(ks, func(kind wayland.ClipKind) []byte { return read(waylandBit(kind)) })
}

// waylandBit is kind as the protocol says it.
func waylandBit(kind wayland.ClipKind) uint8 {
	if kind == wayland.ClipImage {
		return protocol.ClipImage
	}
	return protocol.ClipText
}
