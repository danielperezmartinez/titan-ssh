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

// shareDrop starts taking the client's drops, when it asked for it and has
// somewhere to put them, and reports whether it does.
func (s *server) shareDrop(on bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !on || s.opt.DropDir == "" {
		return s.drop != nil
	}
	if s.drop == nil {
		s.drop = drop.NewReceiver(s.opt.DropDir, func(f protocol.Frame) error { return s.out.emit(f) }, s.placeDrop)
	}
	return true
}

// handleDrop takes a drop frame; false for any other.
func (s *server) handleDrop(f protocol.Frame) bool {
	s.mu.Lock()
	r := s.drop
	s.mu.Unlock()
	return r != nil && r.Handle(f)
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
