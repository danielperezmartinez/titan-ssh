package apps

import (
	"github.com/danielperezmartinez/titan-ssh/agent/internal/clip"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// The two clipboards as one (ADR-0036), text and images (ADR-0038), through
// the clip package. What is copied on the host goes to the client only while
// a window it is served has the focus: what is copied in the host's other
// apps stays there.

// ClipUser is who a Backend shares its clipboard with.
type ClipUser = clip.User

// Clipboarder is a Backend with a clipboard.
type Clipboarder = clip.Backend

// NoticeClipTooLong: what was copied on the host is longer than MaxClipText
// or MaxClipImage.
const NoticeClipTooLong = clip.NoticeTooLong

// newClip makes the clipboard link of s.
func (s *server) newClip() *clip.Link {
	b, _ := s.b.(Clipboarder)
	return clip.New(b, clip.Options{
		Emit: func(f protocol.Frame) error { return s.out.emit(f) },
		Fail: s.fail,
		Done: s.done,
		Want: s.wantsClip,
		Logf: func(format string, args ...any) { debugf("apps: "+format, args...) },
	})
}

// wantsClip tells whether what was just copied is for the client: a window
// it is served has the focus.
func (s *server) wantsClip(uint8) bool {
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
