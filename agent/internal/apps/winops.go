package apps

import (
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// An app that draws its own title bar asks the host to move, minimize or
// maximize the host's window, and the client's window would not follow. No
// protocol says which part of a window is its title bar, so the agent
// watches what the client's clicks do to the host's window and tells the
// client to do it to its own (APPS_ACTION):
//
//   - The window starts moving while the client holds the press: the agent
//     lets go of the button on the host, puts the window back, and the client
//     moves its window from there. Following the host's window instead would
//     move the client's under its own pointer, which is what places the
//     host's: a loop.
//   - It is minimized, maximized or restored just after a click.
//
// What the person at the host does to the window stays on the host.

// actionWindow is how long after a click a change of the window's state is
// taken as its doing.
const actionWindow = time.Second

// press is the client's last press on a window.
type press struct {
	win    uint32
	at     time.Time // when it went down, or up once it is
	down   bool
	x, y   int  // where, in the window's frame
	frame  Rect // the host's window at the press
	max    bool // whether it was maximized then
	moving bool // the client is moving its window until the button is up
}

// change is a window before and after a report of the backend.
type change struct {
	sv       *served
	old, now Window
}

// bareness is whether a window is shown as bare. The decoration and the size
// of a window come in separate reports, so a change counts only once it
// lasts: the client has to open its window again for it.
type bareness struct {
	shown bool
	since time.Time // when the backend started to say otherwise
}

const bareSettle = 500 * time.Millisecond

// update takes the backend's latest report and tells whether shown changed.
func (b *bareness) update(now bool, t time.Time) bool {
	if now == b.shown {
		b.since = time.Time{}
		return false
	}
	if b.since.IsZero() {
		b.since = t
		return false
	}
	if t.Sub(b.since) < bareSettle {
		return false
	}
	b.shown, b.since = now, time.Time{}
	return true
}

// pressed notes the window under the press that just went down.
func (s *server) pressed() {
	s.inputMu.Lock()
	num := s.ptrWin
	s.inputMu.Unlock()
	sv := s.window(num)
	if sv == nil {
		return
	}
	sv.mu.Lock()
	win := sv.win
	sv.mu.Unlock()
	if now, ok := s.current(win.ID); ok {
		win = now
	}
	s.inputMu.Lock()
	if s.buttons == 1 {
		s.press = press{win: num, at: time.Now(), down: true, x: s.ptrX, y: s.ptrY, frame: win.Frame, max: win.Maximized}
	}
	s.inputMu.Unlock()
}

// released notes that a button went up, and reports whether it was the press
// of a move the client did on its own: the host let go of it already.
func (s *server) released() bool {
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	moving := s.press.moving
	s.press.down, s.press.moving, s.press.at = false, false, time.Now()
	return moving
}

// windowActions is what the client's press did to a window, from c.
func (s *server) windowActions(c change) []protocol.Frame {
	s.inputMu.Lock()
	p := s.press
	mine := p.win == c.sv.num && !p.moving && (p.down || time.Since(p.at) < actionWindow)
	move := mine && p.down && s.buttons > 0 && moved(p, c.now) &&
		max(abs(s.ptrX-p.x), abs(s.ptrY-p.y)) >= dragStart
	if move {
		s.press.moving = true
		s.buttons = 0
	}
	s.inputMu.Unlock()
	if !mine {
		return nil
	}
	var out []protocol.Frame
	action := func(a uint8) {
		debugf("apps: window %d action %d", c.sv.num, a)
		out = append(out, protocol.Frame{Type: protocol.TypeAppsAction, Window: c.sv.num, Action: a})
	}
	switch {
	case c.now.Minimized && !c.old.Minimized:
		action(protocol.WindowActionMinimize)
	case c.now.Maximized && !c.old.Maximized:
		action(protocol.WindowActionMaximize)
	case !c.now.Maximized && c.old.Maximized:
		action(protocol.WindowActionRestore)
	}
	if move {
		action(protocol.WindowActionMove)
		s.input.Release()
		if m, ok := s.b.(Mover); ok && !p.max {
			go func() {
				// Once the compositor has ended its own move.
				time.Sleep(moveEnd)
				_ = m.Move(c.now.ID, p.frame.X, p.frame.Y)
			}()
		}
	}
	return out
}

// dragStart is how far the pointer goes before a press can be a drag: a
// double click on a title bar also changes the window's place.
const dragStart = 2

func abs(v int) int { return max(v, -v) }

// moveEnd is how long the compositor gets to end the move of a window after
// the button that held it is up.
const moveEnd = 50 * time.Millisecond

// moved reports whether the host is moving the window since press p, not
// resizing it from an edge, which leaves the opposite one where it was.
func moved(p press, w Window) bool {
	a, b := p.frame, w.Frame
	if a.X == b.X && a.Y == b.Y {
		return false
	}
	if a.W == b.W && a.H == b.H {
		return true
	}
	if p.max || w.Maximized {
		return !w.Maximized
	}
	return !((a.X == b.X || a.X+a.W == b.X+b.W) && (a.Y == b.Y || a.Y+a.H == b.Y+b.H))
}
