package apps

import "github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"

// The host has one pointer and one keyboard focus, shared with whoever sits
// at it (ADR-0034 §3). So input from the client never lands outside the
// windows it is served:
//
//   - APPS_POINTER only records where the client's pointer is. The host's
//     pointer moves there when a button goes down (after the window is
//     activated, so it is on top at that point), while a button is held (a
//     drag) and to scroll, never on a plain hover.
//   - A point counts only inside the window's client area or one of its
//     popups.
//   - Keys go to the window of the last APPS_FOCUS, activated first; if it
//     cannot take the focus they are dropped. Releases always go through,
//     so nothing stays pressed.

func (s *server) handleInput(f protocol.Frame) {
	switch f.Type {
	case protocol.TypeAppsPointer:
		s.inputMu.Lock()
		s.ptrWin, s.ptrX, s.ptrY = f.Window, f.X, f.Y
		s.ptrValid = true
		dragging := s.buttons > 0
		s.inputMu.Unlock()
		if dragging {
			s.movePointer(false)
		}
	case protocol.TypePointerButton:
		if f.Pressed {
			if !s.movePointer(true) {
				return
			}
			s.inputMu.Lock()
			s.buttons++
			s.inputMu.Unlock()
		} else {
			s.movePointer(false)
			s.inputMu.Lock()
			s.buttons = max(0, s.buttons-1)
			s.inputMu.Unlock()
		}
		_ = s.input.Handle(f)
	case protocol.TypeScroll:
		if s.movePointer(true) {
			_ = s.input.Handle(f)
		}
	case protocol.TypeAppsFocus:
		s.inputMu.Lock()
		s.focus = f.Window
		s.inputMu.Unlock()
		if sv := s.window(f.Window); sv != nil {
			_ = s.b.Activate(sv.win.ID)
		}
	case protocol.TypeText, protocol.TypeKey:
		release := f.Type == protocol.TypeKey && f.Action == protocol.ActionUp
		if !release && !s.focused() {
			return
		}
		_ = s.input.Handle(f)
	}
}

// focused activates the window keys go to and reports whether it has the
// focus.
func (s *server) focused() bool {
	s.inputMu.Lock()
	num := s.focus
	s.inputMu.Unlock()
	sv := s.window(num)
	if sv == nil {
		return false
	}
	return s.b.Activate(sv.win.ID) == nil
}

// movePointer puts the host's pointer where the client's is, if that is in
// the window's client area or a popup of it; activate first raises and
// focuses the window. It reports whether the pointer is there.
func (s *server) movePointer(activate bool) bool {
	s.inputMu.Lock()
	num, x, y, ok := s.ptrWin, s.ptrX, s.ptrY, s.ptrValid
	s.inputMu.Unlock()
	if !ok {
		return false
	}
	sv := s.window(num)
	if sv == nil {
		return false
	}
	sv.mu.Lock()
	win, client, shape := sv.win, sv.client, sv.shape
	sv.mu.Unlock()
	if !inside(x, y, client) && !insideAny(x, y, shape) {
		return false
	}
	if activate {
		if err := s.b.Activate(win.ID); err != nil {
			return false
		}
		// Activating may have moved it (a window raised from another
		// desktop): place the point with the window as it is now.
		if now, ok := s.current(win.ID); ok {
			win = now
		}
	}
	return s.b.Input().MoveTo(win.Frame.X+x, win.Frame.Y+y) == nil
}

// current is the backend's latest report of window id.
func (s *server) current(id string) (Window, bool) {
	for _, w := range s.b.Windows() {
		if w.ID == id {
			return w, true
		}
	}
	return Window{}, false
}

func inside(x, y int, r Rect) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }

func insideAny(x, y int, rs []Rect) bool {
	for _, r := range rs {
		if inside(x, y, r) {
			return true
		}
	}
	return false
}
