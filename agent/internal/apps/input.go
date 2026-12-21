package apps

import (
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// The host has one pointer and one keyboard focus, shared with whoever sits
// at it (ADR-0034 §3). So input from the client never lands outside the
// windows it is served:
//
//   - APPS_POINTER only records where the client's pointer is. The host's
//     pointer moves there when a button goes down (after the window is
//     activated, so it is on top at that point), while a button is held (a
//     drag) and to scroll; on a plain hover only if the session asked for it
//     (APPS_HELLO flags), and then only over the window with the focus.
//   - A point outside every screen (the window sticks out of them) brings
//     the window inside first: the host's pointer cannot go there.
//   - A point counts only inside the window's client area or one of its
//     popups.
//   - A press that makes the host move the window (a drag of the app's own
//     title bar) ends there, and the client moves its window instead
//     (winops.go).
//   - Keys go to the window of the last APPS_FOCUS, activated first; if it
//     cannot take the focus they are dropped. Releases always go through,
//     so nothing stays pressed.

func (s *server) handleInput(f protocol.Frame) {
	switch f.Type {
	case protocol.TypeAppsPointer:
		s.inputMu.Lock()
		s.ptrWin, s.ptrX, s.ptrY = f.Window, f.X, f.Y
		s.ptrValid = true
		dragging, moving := s.buttons > 0, s.press.moving
		s.inputMu.Unlock()
		if moving {
			// The client is moving its own window: this is not for the app.
		} else if dragging {
			s.movePointer(false)
		} else {
			s.hoverPointer()
		}
	case protocol.TypePointerButton:
		if f.Pressed {
			if !s.movePointer(true) {
				return
			}
			s.inputMu.Lock()
			s.buttons++
			s.inputMu.Unlock()
			s.pressed()
		} else {
			if s.released() {
				return
			}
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
			_ = s.b.Activate(sv.id)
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
	return s.b.Activate(sv.id) == nil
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
	hx, hy, ok := s.hostPoint(num, x, y, activate)
	return ok && s.b.Input().MoveTo(hx, hy) == nil
}

// hostPoint is the desktop's point under x, y of window num's frame, if that
// is in the window's client area or a popup of it; activate first raises and
// focuses the window, and brings the point onto a screen.
func (s *server) hostPoint(num uint32, x, y int, activate bool) (int, int, bool) {
	sv := s.window(num)
	if sv == nil {
		return 0, 0, false
	}
	sv.mu.Lock()
	win, client, shape, scale := sv.win, sv.client, sv.shape, sv.scale
	sv.mu.Unlock()
	if !inside(x, y, client) && !insideAny(x, y, shape) {
		return 0, 0, false
	}
	// From the frame's pixels to the desktop's.
	x, y = logical(x, scale), logical(y, scale)
	if activate {
		if err := s.b.Activate(win.ID); err != nil {
			return 0, 0, false
		}
		// Activating may have moved it (a window raised from another
		// desktop): place the point with the window as it is now.
		if now, ok := s.current(win.ID); ok {
			win = now
		}
	}
	if m, ok := s.b.(Mover); ok && activate {
		if nx, ny, move := bringInside(win.Frame, x, y, m.Screens()); move {
			debugf("apps: moving window %d from %d,%d to %d,%d so %d,%d is on a screen", num, win.Frame.X, win.Frame.Y, nx, ny, x, y)
			if err := m.Move(win.ID, nx, ny); err == nil {
				win = s.waitMoved(win.ID, nx, ny, win)
			}
		}
	}
	return win.Frame.X + x, win.Frame.Y + y, true
}

// hoverPointer follows the client's pointer on a plain hover, when the
// session asked for it (APPS_HELLO flags) and only over the window with the
// focus, active on the host: hover effects and the pointer's shape then
// answer as the pointer moves, and a window that is not on top never gets
// the host's pointer by passing over it.
func (s *server) hoverPointer() {
	s.mu.Lock()
	hover := s.hover
	s.mu.Unlock()
	s.inputMu.Lock()
	num, x, y, focus := s.ptrWin, s.ptrX, s.ptrY, s.focus
	s.inputMu.Unlock()
	if !hover || num != focus {
		return
	}
	sv := s.window(num)
	if sv == nil {
		return
	}
	sv.mu.Lock()
	win, client, shape, scale := sv.win, sv.client, sv.shape, sv.scale
	sv.mu.Unlock()
	if !win.Active || (!inside(x, y, client) && !insideAny(x, y, shape)) {
		return
	}
	_ = s.b.Input().MoveTo(win.Frame.X+logical(x, scale), win.Frame.Y+logical(y, scale))
}

// Mover is a Backend that knows the monitors and can move windows: the
// host's pointer cannot leave the screens, so a point of a window outside
// them is brought inside before the pointer goes there.
type Mover interface {
	Screens() []Rect
	Move(id string, x, y int) error
}

// moveTimeout bounds the wait for a moved window to be reported in place.
const moveTimeout = 300 * time.Millisecond

// waitMoved waits until window id is reported at x, y; it returns the window
// as last reported (old if it is gone).
func (s *server) waitMoved(id string, x, y int, old Window) Window {
	deadline := time.Now().Add(moveTimeout)
	for {
		now, ok := s.current(id)
		if !ok {
			return old
		}
		if now.Frame.X == x && now.Frame.Y == y || !time.Now().Before(deadline) {
			return now
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// bringInside is where the window with frame f goes so that its point x, y
// (of the frame) is on a screen: the whole window inside the screen it
// overlaps most if it fits, else just far enough to show the point. move is
// false when the point is on a screen already, or there are no screens.
func bringInside(f Rect, x, y int, screens []Rect) (nx, ny int, move bool) {
	if len(screens) == 0 || insideAny(f.X+x, f.Y+y, screens) {
		return f.X, f.Y, false
	}
	best, area := screens[0], -1
	for _, s := range screens {
		w := min(f.X+f.W, s.X+s.W) - max(f.X, s.X)
		h := min(f.Y+f.H, s.Y+s.H) - max(f.Y, s.Y)
		if a := max(w, 0) * max(h, 0); a > area {
			best, area = s, a
		}
	}
	nx = clamp(f.X, best.X, max(best.X, best.X+best.W-f.W))
	ny = clamp(f.Y, best.Y, max(best.Y, best.Y+best.H-f.H))
	// Bigger than the screen: show at least the point, off the very edge,
	// which the compositor may keep for itself.
	if px := nx + x; f.W > best.W && px > best.X+best.W-1-edgePad {
		nx -= px - (best.X + best.W - 1 - edgePad)
	}
	if py := ny + y; f.H > best.H && py > best.Y+best.H-1-edgePad {
		ny -= py - (best.Y + best.H - 1 - edgePad)
	}
	return nx, ny, nx != f.X || ny != f.Y
}

// edgePad is how far from the edge of the screen bringInside leaves a point
// of a window that does not fit.
const edgePad = 8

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
