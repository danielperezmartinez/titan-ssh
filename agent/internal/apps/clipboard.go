package apps

import (
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// The two clipboards as one, text only (ADR-0036):
//
//   - From the client: APPS_CLIP_OFFER makes the host's clipboard the
//     client's without saying what is in it. The text is asked for
//     (APPS_CLIP_GET) each time an app of the host pastes it, and kept
//     nowhere; the host's clipboard history is told to leave it out.
//   - To the client: text copied while a window it is served has the focus.
//     What is copied in the host's other apps, and what a password manager
//     marks as secret, stays there.
//
// The text never goes to the log.

// Clipboarder is a Backend with a clipboard.
type Clipboarder interface {
	// ShareClipboard calls got with the text copied from now on when want
	// says so at that moment; whole is false, and text empty, when it is
	// longer than limit.
	ShareClipboard(limit int, want func() bool, got func(text string, whole bool)) error
	// OfferClipboard makes the clipboard hold what read gives when pasted.
	OfferClipboard(read func() string) error
}

// NoticeClipTooLong: what was copied on the host is longer than MaxClipText.
const NoticeClipTooLong = "E_APP_CLIP_SIZE"

// clipAnswer bounds the wait for the client's text: the app that pastes is
// waiting too.
const clipAnswer = 3 * time.Second

type clipboard struct {
	mu      sync.Mutex
	started bool // the backend's clipboard is being watched
	on      bool // the client shares its own
	waiting []chan string
}

func (c *clipboard) shared() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.on
}

// answer gives the client's text to those who pasted.
func (c *clipboard) answer(text string) {
	c.mu.Lock()
	ws := c.waiting
	c.waiting = nil
	c.mu.Unlock()
	for _, w := range ws {
		w <- text
	}
}

// shareClip starts or stops sharing the clipboards, and reports whether they
// are.
func (s *server) shareClip(on bool) bool {
	b, ok := s.b.(Clipboarder)
	if !ok {
		return false
	}
	s.clip.mu.Lock()
	defer s.clip.mu.Unlock()
	s.clip.on = on && s.clip.started
	if !on || s.clip.started {
		return s.clip.on
	}
	err := b.ShareClipboard(protocol.MaxClipText, s.wantsClip, func(text string, whole bool) {
		f := protocol.Frame{Type: protocol.TypeAppsClipText, Bytes: []byte(text)}
		if !whole {
			f = protocol.Frame{Type: protocol.TypeAppsNotice, Reason: NoticeClipTooLong + " the copied text is too long to share"}
		}
		if err := s.out.emit(f); err != nil {
			s.fail(err)
		}
	})
	if err != nil {
		debugf("apps: clipboard: %v", err)
		return false
	}
	s.clip.started, s.clip.on = true, true
	return true
}

// wantsClip tells whether what was just copied is for the client: a window
// it is served has the focus.
func (s *server) wantsClip() bool {
	if !s.clip.shared() {
		return false
	}
	ws := s.b.Windows()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range ws {
		if w.Active {
			return s.matches(w)
		}
	}
	return false
}

// offerClip makes the host's clipboard the client's.
func (s *server) offerClip() {
	b, ok := s.b.(Clipboarder)
	if !ok || !s.clip.shared() {
		return
	}
	if err := b.OfferClipboard(s.pasteClip); err != nil {
		debugf("apps: clipboard: %v", err)
	}
}

// pasteClip asks the client for its text; empty when it gives none in time.
func (s *server) pasteClip() string {
	if !s.clip.shared() {
		return ""
	}
	w := make(chan string, 1)
	s.clip.mu.Lock()
	s.clip.waiting = append(s.clip.waiting, w)
	ask := len(s.clip.waiting) == 1
	s.clip.mu.Unlock()
	if ask {
		if err := s.out.emit(protocol.Frame{Type: protocol.TypeAppsClipGet}); err != nil {
			s.fail(err)
			return ""
		}
	}
	select {
	case text := <-w:
		return text
	case <-s.done:
	case <-time.After(clipAnswer):
		// The next paste asks again.
		s.clip.answer("")
	}
	return ""
}
