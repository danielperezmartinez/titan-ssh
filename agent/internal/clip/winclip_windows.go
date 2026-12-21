package clip

import (
	"sync"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/winclip"
)

// Windows is the clipboard of the desktop helper's window station; close
// stops watching it.
func Windows() (b Backend, close func()) {
	w := &windowsBackend{}
	return w, w.close
}

type windowsBackend struct {
	mu sync.Mutex
	cb *winclip.Clipboard
}

func (w *windowsBackend) ShareClipboard(u User) error {
	cb, err := winclip.New(winclip.ClipUser{
		MaxText: protocol.MaxClipText, MaxImage: protocol.MaxClipImage,
		Want: func(image bool) bool { return u.Want(kindOf(image)) },
		Got:  func(image bool, data []byte, whole bool) { u.Got(kindOf(image), data, whole) },
	})
	if err != nil {
		return err
	}
	w.mu.Lock()
	w.cb = cb
	w.mu.Unlock()
	return nil
}

func (w *windowsBackend) OfferClipboard(kinds uint8, read func(kind uint8) []byte) error {
	w.mu.Lock()
	cb := w.cb
	w.mu.Unlock()
	if cb == nil {
		return errNotShared
	}
	return cb.Offer(kinds&protocol.ClipText != 0, kinds&protocol.ClipImage != 0,
		func(image bool) []byte { return read(kindOf(image)) })
}

func (w *windowsBackend) close() {
	w.mu.Lock()
	cb := w.cb
	w.cb = nil
	w.mu.Unlock()
	if cb != nil {
		cb.Close()
	}
}
