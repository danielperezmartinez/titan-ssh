package clip

import (
	"sync"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/x11"
)

// X11 is the CLIPBOARD selection of an X server, on x, a connection of its
// own that the clipboard switches to the asynchronous mode.
func X11(x *x11.Conn) Backend { return &x11Backend{x: x} }

type x11Backend struct {
	x  *x11.Conn
	mu sync.Mutex
	cb *x11.Clipboard
}

func (b *x11Backend) ShareClipboard(u User) error {
	cb, err := x11.NewClipboard(b.x, x11.ClipUser{
		MaxText: protocol.MaxClipText, MaxImage: protocol.MaxClipImage,
		Want: func(image bool) bool { return u.Want(kindOf(image)) },
		Got:  func(image bool, data []byte, whole bool) { u.Got(kindOf(image), data, whole) },
	})
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.cb = cb
	b.mu.Unlock()
	return nil
}

func (b *x11Backend) OfferClipboard(kinds uint8, read func(kind uint8) []byte) error {
	b.mu.Lock()
	cb := b.cb
	b.mu.Unlock()
	if cb == nil {
		return errNotShared
	}
	return cb.Offer(kinds&protocol.ClipText != 0, kinds&protocol.ClipImage != 0,
		func(image bool) []byte { return read(kindOf(image)) })
}
