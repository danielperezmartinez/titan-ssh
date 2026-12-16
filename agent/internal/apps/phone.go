package apps

import "github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"

// A phone shows a window at several pixels per logical pixel. Enlarging the
// image of a window drawn for the host's monitor blurs it, so the window goes
// to a screen of the phone's size and scale that nobody sees (ADR-0036), where
// the app draws itself sharp. It is not on the host's monitors meanwhile, and
// goes back to its place and size when the client leaves it or the session
// ends.

// Screener is a Backend that can do that.
type Screener interface {
	// Place puts the window on a screen of scale pixels per logical pixel,
	// with a client area of w×h logical pixels.
	Place(id string, w, h int, scale float64) error
	// Unplace puts it back; nothing to do for a window not placed.
	Unplace(id string) error
}

// screenOrder is a window to place, or to put back if w is 0.
type screenOrder struct {
	id    string
	w, h  int
	scale float64
	// hide sends it to a screen of at least w×h pixels, as it is; evict
	// brings it out of there, if it is there (hide.go).
	hide, evict bool
}

const maxScreenScale = 5

// order queues o: placing waits for the compositor, and the client's input
// and acknowledgements must not.
func (s *server) order(o screenOrder) {
	select {
	case s.screens <- o:
	case <-s.done:
	}
}

// placeWindows follows the orders until the client leaves.
func (s *server) placeWindows() {
	b, ok := s.b.(Screener)
	for {
		var o screenOrder
		select {
		case o = <-s.screens:
		case <-s.done:
			return
		}
		switch {
		case o.hide || o.evict:
			h, can := s.b.(Hider)
			if !can {
				continue
			}
			if o.evict {
				if err := h.Evict(o.id); err != nil {
					debugf("apps: window off the hidden screen: %v", err)
				}
			} else if err := h.Hide(o.id, o.w, o.h); err != nil {
				debugf("apps: hide window: %v", err)
				_ = s.out.emit(protocol.Frame{Type: protocol.TypeAppsNotice, Reason: NoticeHideFailed + " " + err.Error()})
			}
			continue
		case o.w <= 0 || o.h <= 0:
			if ok {
				if err := b.Unplace(o.id); err != nil {
					debugf("apps: window back from its screen: %v", err)
				}
			}
			continue
		case ok && o.scale >= 1 && o.scale <= maxScreenScale:
			err := b.Place(o.id, o.w, o.h, o.scale)
			if err == nil {
				continue
			}
			debugf("apps: window to a screen of its own: %v", err)
		}
		// Where it is, then: at least it has the size.
		_ = s.b.Resize(o.id, o.w, o.h)
	}
}
