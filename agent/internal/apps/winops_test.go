package apps

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// movingBackend is a fakeBackend that can also move windows.
type movingBackend struct{ *fakeBackend }

func (b movingBackend) Screens() []Rect { return []Rect{{0, 0, 1600, 1000}} }
func (b movingBackend) Move(id string, x, y int) error {
	b.inj.add(fmt.Sprintf("window to %d %d", x, y))
	return nil
}

func (b *fakeBackend) set(id string, f func(*Window)) {
	b.mu.Lock()
	for i := range b.windows {
		if b.windows[i].ID == id {
			f(&b.windows[i])
		}
	}
	b.mu.Unlock()
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

var bareWindow = Window{ID: "a", AppID: "org.kde.konsole", Active: true, Bare: true,
	Frame: Rect{100, 50, 400, 300}, Client: Rect{100, 50, 400, 300}}

func TestBareWindowsAreMarked(t *testing.T) {
	framed := bareWindow
	framed.ID, framed.Bare = "b", false
	framed.Client = Rect{100, 80, 400, 270}
	c := startSession(t, newFakeBackend(bareWindow, framed), "org.kde.konsole")
	flags := map[uint8]bool{}
	for range 2 {
		f := c.until(protocol.TypeAppsWindow, nil)
		flags[f.Flags&protocol.WindowBare] = true
	}
	if len(flags) != 2 {
		t.Errorf("one window has to be bare and the other not: %v", flags)
	}
}

// press puts the client's pointer at x, y of the window and presses.
func (c *client) press(win uint32, x, y int) {
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: win, X: x, Y: y})
	c.send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft, Pressed: true})
}

func (c *client) release() {
	c.send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft})
}

func waitLog(t *testing.T, b *fakeBackend, want string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(b.inj.lines(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("no %q in %q", want, b.inj.lines())
		}
		time.Sleep(5 * time.Millisecond)
	}
	return b.inj.lines()
}

func TestDraggingTheTitleBarHandsTheMoveToTheClient(t *testing.T) {
	b := newFakeBackend(bareWindow)
	c := startSession(t, movingBackend{b}, "org.kde.konsole")
	c.until(protocol.TypeAppsFrameEnd, nil)
	c.press(1, 50, 10)
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: 1, X: 60, Y: 12})
	waitLog(t, b, "to 160 62")
	b.set("a", func(w *Window) { w.Frame.X, w.Client.X = 110, 110 })
	f := c.until(protocol.TypeAppsAction, nil)
	if f.Window != 1 || f.Action != protocol.WindowActionMove {
		t.Fatalf("action %+v", f)
	}
	// The host lets go, and its window goes back.
	waitLog(t, b, "window to 100 50")
	// Until the button is up, nothing of the drag reaches the host.
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: 1, X: 90, Y: 12})
	c.release()
	c.press(1, 70, 70)
	log := waitLog(t, b, "to 180 120")
	if strings.Contains(log, "to 200 62") || strings.Count(log, "button 1 false") != 1 {
		t.Errorf("the drag went on at the host: %s", log)
	}
}

func TestStateChangesAfterAClickReachTheClient(t *testing.T) {
	b := newFakeBackend(bareWindow)
	c := startSession(t, b, "org.kde.konsole")
	c.until(protocol.TypeAppsFrameEnd, nil)
	// Done at the host: not the client's business.
	b.set("a", func(w *Window) { w.Maximized = true })
	time.Sleep(50 * time.Millisecond)
	c.press(1, 390, 10)
	c.release()
	waitLog(t, b, "button 1 false")
	b.set("a", func(w *Window) { w.Maximized = false })
	if f := c.until(protocol.TypeAppsAction, nil); f.Action != protocol.WindowActionRestore {
		t.Fatalf("action %d, want restore", f.Action)
	}
	b.set("a", func(w *Window) { w.Minimized = true })
	if f := c.until(protocol.TypeAppsAction, nil); f.Action != protocol.WindowActionMinimize {
		t.Fatalf("action %d, want minimize", f.Action)
	}
}

func TestMoved(t *testing.T) {
	p := press{frame: Rect{100, 100, 400, 300}}
	for _, c := range []struct {
		name string
		p    press
		w    Window
		want bool
	}{
		{"still", p, Window{Frame: p.frame}, false},
		{"moved", p, Window{Frame: Rect{110, 90, 400, 300}}, true},
		{"resized from the right", p, Window{Frame: Rect{100, 100, 450, 300}}, false},
		{"resized from the left", p, Window{Frame: Rect{80, 100, 420, 300}}, false},
		{"resized from the top left", p, Window{Frame: Rect{80, 90, 420, 310}}, false},
		{"pulled off a tile", p, Window{Frame: Rect{130, 110, 300, 200}}, true},
		{"maximized", p, Window{Frame: Rect{0, 0, 1600, 1000}, Maximized: true}, false},
		{"pulled off maximized", press{frame: Rect{0, 0, 1600, 1000}, max: true}, Window{Frame: Rect{300, 5, 400, 300}}, true},
	} {
		if got := moved(c.p, c.w); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestBarenessSettles(t *testing.T) {
	t0 := time.Now()
	b := bareness{shown: true}
	if b.update(false, t0) || b.update(true, t0.Add(time.Second)) || b.update(false, t0.Add(2*time.Second)) {
		t.Error("a passing change counted")
	}
	if !b.update(false, t0.Add(3*time.Second)) || b.shown {
		t.Error("a lasting change did not count")
	}
}
