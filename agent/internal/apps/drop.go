package apps

import (
	"github.com/danielperezmartinez/titan-ssh/agent/internal/drop"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// Dropper is a Backend that can let a drop go on the host (ADR-0039).
type Dropper interface {
	// Drop drags c onto x, y of the desktop and lets it go there: Done or
	// Refused, or drop.ErrUnsupported.
	Drop(x, y int, c drop.Content) (uint8, error)
}

// Catcher is a Backend that can take a drag going on on the host, to give it
// to the client (ADR-0039).
type Catcher interface {
	// Catch takes the drag under the pointer at x, y of the desktop, and
	// leaves it to be cancelled by the button's release; an error when there
	// is none, drop.ErrUnsupported when the host cannot.
	Catch(x, y int) (*drop.Offer, error)
}

// shareDrop starts taking the client's drops, when it asked for it and has
// somewhere to put them, and reports whether it does.
func (s *server) shareDrop(on bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !on || s.opt.DropDir == "" {
		return s.drop != nil
	}
	if s.drop == nil {
		emit := func(f protocol.Frame) error { return s.out.emit(f) }
		s.drop = drop.NewReceiver(s.opt.DropDir, emit, s.placeDrop)
		s.offers = drop.NewOffers(emit)
	}
	return true
}

// handleDrop takes a drop frame; false for any other.
func (s *server) handleDrop(f protocol.Frame) bool {
	s.mu.Lock()
	r, o := s.drop, s.offers
	s.mu.Unlock()
	if r == nil {
		return false
	}
	if f.Type == protocol.TypeAppsDragOut {
		go s.dragOut(f.Seq)
		return true
	}
	return o.Handle(f) || r.Handle(f)
}

// dragOut takes the drag the client's pointer carried out of a window, where
// the host's pointer still is, and offers it to the client. The host's
// button goes up at the end: the drag ends there, cancelled.
func (s *server) dragOut(id uint32) {
	s.mu.Lock()
	offers := s.offers
	s.mu.Unlock()
	var o *drop.Offer
	if c, ok := s.b.(Catcher); ok && id&protocol.DragOutID != 0 {
		s.inputMu.Lock()
		num, x, y, valid := s.ptrWin, s.ptrX, s.ptrY, s.ptrValid
		s.inputMu.Unlock()
		// The client's pointer is already out; the host's stayed at the edge.
		if sv := s.window(num); sv != nil {
			sv.mu.Lock()
			c := sv.client
			sv.mu.Unlock()
			if c.W > 0 && c.H > 0 {
				x, y = min(max(x, c.X), c.X+c.W-1), min(max(y, c.Y), c.Y+c.H-1)
			}
		}
		hx, hy, in := s.hostPoint(num, x, y, false)
		debugf("apps: drag out of window %d at %d,%d (known %v, inside %v)", num, x, y, valid, in)
		if valid && in {
			s.inputMu.Lock()
			var err error
			if o, err = c.Catch(hx, hy); err != nil {
				debugf("apps: taking a drag out: %v", err)
				o = nil
			}
			_ = s.b.Input().Button(protocol.ButtonLeft, false)
			s.inputMu.Unlock()
		}
	}
	if o != nil {
		debugf("apps: drag out: %d items", len(o.Items()))
	}
	_ = offers.Add(id, o)
}

// placeDrop lets a drop go at x, y of window num's frame. The client's input
// waits meanwhile: the drag moves the host's pointer and holds its button.
func (s *server) placeDrop(num uint32, x, y int, c drop.Content) (uint8, error) {
	d, ok := s.b.(Dropper)
	if !ok {
		return 0, drop.ErrUnsupported
	}
	hx, hy, ok := s.hostPoint(num, x, y, true)
	if !ok {
		return protocol.DropRefused, nil
	}
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	return d.Drop(hx, hy, c)
}
