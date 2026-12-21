package apps

import (
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/inject"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/screen"
)

// fakeCapture is a window's stream: a solid frame of its size.
type fakeCapture struct {
	mu   sync.Mutex
	w, h int
	px   uint32
	done chan struct{}
	cur  screen.Cursor
}

func (c *fakeCapture) Cursor() screen.Cursor { c.mu.Lock(); defer c.mu.Unlock(); return c.cur }
func (c *fakeCapture) setCursor(cur screen.Cursor) {
	c.mu.Lock()
	c.cur = cur
	c.mu.Unlock()
}

func (c *fakeCapture) Size() (int, int) { c.mu.Lock(); defer c.mu.Unlock(); return c.w, c.h }
func (c *fakeCapture) ReadARGB(dst []uint32, w, h int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if w != c.w || h != c.h {
		return false
	}
	for i := range dst[:w*h] {
		dst[i] = c.px
	}
	return true
}
func (c *fakeCapture) Done() <-chan struct{} { return c.done }
func (c *fakeCapture) Close()                {}

type fakeInjector struct {
	mu  sync.Mutex
	log []string
}

func (f *fakeInjector) add(s string) { f.mu.Lock(); f.log = append(f.log, s); f.mu.Unlock() }
func (f *fakeInjector) lines() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.log, "; ")
}
func (f *fakeInjector) Move(dx, dy int) error { f.add(fmt.Sprintf("move %d %d", dx, dy)); return nil }
func (f *fakeInjector) MoveTo(x, y int) error { f.add(fmt.Sprintf("to %d %d", x, y)); return nil }
func (f *fakeInjector) Button(b uint8, d bool) error {
	f.add(fmt.Sprintf("button %d %v", b, d))
	return nil
}
func (f *fakeInjector) Scroll(dx, dy int) error {
	f.add(fmt.Sprintf("scroll %d %d", dx, dy))
	return nil
}
func (f *fakeInjector) Text(s string) error { f.add("text " + s); return nil }
func (f *fakeInjector) Key(k uint16, m, a uint8) error {
	f.add(fmt.Sprintf("key %d %d %d", k, m, a))
	return nil
}
func (f *fakeInjector) Blocked() bool { return false }

type fakeBackend struct {
	mu        sync.Mutex
	windows   []Window
	caps      map[string]*fakeCapture
	changed   chan struct{}
	done      chan struct{}
	inj       *fakeInjector
	activated []string
	refuse    map[string]bool // windows that cannot take the focus
	launched  []string
}

func newFakeBackend(ws ...Window) *fakeBackend {
	b := &fakeBackend{windows: ws, caps: map[string]*fakeCapture{}, changed: make(chan struct{}, 1),
		done: make(chan struct{}), inj: &fakeInjector{}, refuse: map[string]bool{}}
	for _, w := range ws {
		b.caps[w.ID] = &fakeCapture{w: w.Frame.W, h: w.Frame.H, px: 0xff336699, done: make(chan struct{})}
	}
	return b
}

func (b *fakeBackend) Windows() []Window {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Window(nil), b.windows...)
}
func (b *fakeBackend) Changed() <-chan struct{} { return b.changed }
func (b *fakeBackend) Done() <-chan struct{}    { return b.done }
func (b *fakeBackend) Open(id string) (Capture, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.caps[id], nil
}
func (b *fakeBackend) Activate(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.refuse[id] {
		return fmt.Errorf("no focus")
	}
	b.activated = append(b.activated, id)
	return nil
}
func (b *fakeBackend) CloseWindow(string) error      { return nil }
func (b *fakeBackend) Resize(string, int, int) error { return nil }
func (b *fakeBackend) Input() inject.Injector        { return b.inj }
func (b *fakeBackend) Catalog() []App {
	return []App{{ID: "org.kde.konsole", Name: "Konsole", WMClass: "konsole", Exec: "konsole"}}
}
func (b *fakeBackend) Launch(a App) error {
	b.mu.Lock()
	b.launched = append(b.launched, a.ID)
	b.mu.Unlock()
	return nil
}

func (b *fakeBackend) remove(id string) {
	b.mu.Lock()
	for i, w := range b.windows {
		if w.ID == id {
			b.windows = append(b.windows[:i], b.windows[i+1:]...)
			break
		}
	}
	b.mu.Unlock()
	b.changed <- struct{}{}
}

// client is the test's end of the connection.
type client struct {
	t      *testing.T
	conn   net.Conn
	frames chan protocol.Frame
}

func startSession(t *testing.T, b Backend, apps ...string) *client {
	t.Helper()
	return startSessionWith(t, b, Options{}, apps...)
}

func startSessionWith(t *testing.T, b Backend, opt Options, apps ...string) *client {
	t.Helper()
	a, z := net.Pipe()
	errc := make(chan error, 1)
	opt.SyncInterval = 20 * time.Millisecond
	go func() { errc <- Serve(a, b, opt) }()
	c := &client{t: t, conn: z, frames: make(chan protocol.Frame, 1024)}
	go func() {
		dec := &protocol.Decoder{Max: protocol.MaxAppsPayload}
		buf := make([]byte, 64*1024)
		for {
			n, err := z.Read(buf)
			fs, _ := dec.Feed(buf[:n])
			for _, f := range fs {
				c.frames <- f
			}
			if err != nil {
				close(c.frames)
				return
			}
		}
	}()
	t.Cleanup(func() {
		z.Close()
		select {
		case <-errc:
		case <-time.After(2 * time.Second):
			t.Error("Serve did not end after the client left")
		}
	})
	c.send(protocol.Frame{Type: protocol.TypeAppsHello, Version: protocol.AppsVersion, Quality: 0, Bytes: []byte(strings.Join(apps, "\n"))})
	return c
}

func (c *client) send(f protocol.Frame) {
	c.t.Helper()
	if _, err := c.conn.Write(protocol.Encode(f)); err != nil {
		c.t.Fatal(err)
	}
}

// until reads frames until one of type t that ok accepts.
func (c *client) until(t protocol.Type, ok func(protocol.Frame) bool) protocol.Frame {
	c.t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case f, open := <-c.frames:
			if !open {
				c.t.Fatalf("connection closed waiting for type %d", t)
			}
			if f.Type == t && (ok == nil || ok(f)) {
				return f
			}
		case <-deadline:
			c.t.Fatalf("no frame of type %d", t)
		}
	}
}

var (
	konsole = Window{ID: "k1", AppID: "org.kde.konsole", Resource: "konsole", Title: "Konsole",
		Frame: Rect{100, 50, 200, 120}, Client: Rect{100, 78, 200, 92}}
	dolphin = Window{ID: "d1", AppID: "org.kde.dolphin", Resource: "dolphin", Title: "Dolphin",
		Frame: Rect{0, 0, 100, 100}, Client: Rect{0, 0, 100, 100}}
)

func TestServesOnlyPublishedWindows(t *testing.T) {
	b := newFakeBackend(konsole, dolphin)
	c := startSession(t, b, "org.kde.konsole")
	w := c.until(protocol.TypeAppsWindow, nil)
	if w.AppID != "org.kde.konsole" || w.Title != "Konsole" || w.Window == 0 {
		t.Fatalf("window = %+v", w)
	}
	size := c.until(protocol.TypeAppsSize, nil)
	if size.Window != w.Window || size.Width != 200 || size.Height != 120 ||
		size.ContentX != 0 || size.ContentY != 28 || size.ContentW != 200 || size.ContentH != 92 {
		t.Fatalf("size = %+v", size)
	}
	tile := c.until(protocol.TypeAppsTile, nil)
	if tile.Window != w.Window || tile.Encoding != protocol.EncodingFill {
		t.Fatalf("tile = %+v", tile)
	}
	end := c.until(protocol.TypeAppsFrameEnd, nil)
	c.send(protocol.Frame{Type: protocol.TypeAppsAck, Window: w.Window, Seq: end.Seq})

	b.remove("k1")
	gone := c.until(protocol.TypeAppsWindowGone, nil)
	if gone.Window != w.Window {
		t.Fatalf("gone = %+v", gone)
	}
}

func TestInputStaysInsideTheWindow(t *testing.T) {
	b := newFakeBackend(konsole)
	c := startSession(t, b, "org.kde.konsole")
	w := c.until(protocol.TypeAppsWindow, nil)
	c.until(protocol.TypeAppsFrameEnd, nil)

	// On the title bar (the host's decoration): not the client area.
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.Window, X: 10, Y: 5})
	c.send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft, Pressed: true})
	// Inside: the window is activated, the pointer goes to the desktop point.
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.Window, X: 10, Y: 40})
	c.send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft, Pressed: true})
	c.send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft, Pressed: false})
	// Keys before any APPS_FOCUS go nowhere; after it, to the window.
	c.send(protocol.Frame{Type: protocol.TypeText, Bytes: []byte("lost")})
	c.send(protocol.Frame{Type: protocol.TypeAppsFocus, Window: w.Window})
	c.send(protocol.Frame{Type: protocol.TypeText, Bytes: []byte("hola")})

	want := "to 110 90; button 1 true; to 110 90; button 1 false; text hola"
	waitFor := func() string {
		deadline := time.Now().Add(2 * time.Second)
		for b.inj.lines() != want && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		return b.inj.lines()
	}
	if got := waitFor(); got != want {
		t.Fatalf("input = %q\nwant    %q", got, want)
	}
	// A window that cannot take the focus gets no keys.
	b.mu.Lock()
	b.refuse["k1"] = true
	b.mu.Unlock()
	c.send(protocol.Frame{Type: protocol.TypeText, Bytes: []byte("stolen")})
	time.Sleep(100 * time.Millisecond)
	if got := b.inj.lines(); got != want {
		t.Errorf("after losing the focus: input = %q", got)
	}
}

func TestLaunchOnlyPublishedApps(t *testing.T) {
	b := newFakeBackend()
	c := startSession(t, b, "org.kde.konsole")
	c.send(protocol.Frame{Type: protocol.TypeAppsLaunch, Bytes: []byte("org.kde.dolphin")})
	n := c.until(protocol.TypeAppsNotice, nil)
	if !strings.HasPrefix(n.Reason, NoticeNotPublished) {
		t.Errorf("notice = %q", n.Reason)
	}
	c.send(protocol.Frame{Type: protocol.TypeAppsLaunch, Bytes: []byte("org.kde.konsole")})
	c.send(protocol.Frame{Type: protocol.TypeAppsCatalog})
	cat := c.until(protocol.TypeAppsCatalog, nil)
	if !strings.Contains(string(cat.Bytes), `"wmClass":"konsole"`) {
		t.Errorf("catalog = %s", cat.Bytes)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.launched) != 1 || b.launched[0] != "org.kde.konsole" {
		t.Errorf("launched = %v", b.launched)
	}
}

func TestPopupsOutsideTheWindow(t *testing.T) {
	// A 100×50 window whose frame grew to 180×120 for a menu at
	// (90..170, 20..100); the rest of the growth is transparent.
	win := Window{Frame: Rect{0, 0, 100, 50}}
	w, h := 180, 120
	px := make([]uint32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch {
			case x < 100 && y < 50:
				px[y*w+x] = 0xff000000
			case x >= 90 && x < 170 && y >= 20 && y < 100:
				px[y*w+x] = 0xffffffff
			}
		}
	}
	got := popups(px, w, h, win, 1)
	if len(got) != 1 || got[0] != (Rect{80, 16, 96, 96}) {
		t.Errorf("popups = %v", got)
	}
	// The same frame from a stream without alpha: the empty part is opaque
	// black.
	for i, p := range px {
		if p == 0 {
			px[i] = 0xff000000
		}
	}
	if got := popups(px, w, h, win, 1); len(got) != 1 || got[0] != (Rect{80, 16, 96, 96}) {
		t.Errorf("popups without alpha = %v", got)
	}
	// The window's one-pixel outline just outside its geometry is not a
	// popup and does not join the cells around it.
	for y := 0; y < 51; y++ {
		px[y*w+100] = 0xff535659
	}
	for x := 0; x < 101; x++ {
		px[50*w+x] = 0xff535659
	}
	if got := popups(px, w, h, win, 1); len(got) != 1 || got[0] != (Rect{80, 16, 96, 96}) {
		t.Errorf("popups with the outline = %v", got)
	}
	if popups(px[:100*50], 100, 50, win, 1) != nil {
		t.Error("a frame of the window's size has no popups outside")
	}
}

var _ io.ReadWriter = (net.Conn)(nil)

// none fails if a frame of type t comes within d.
func (c *client) none(t protocol.Type, d time.Duration) {
	c.t.Helper()
	deadline := time.After(d)
	for {
		select {
		case f, open := <-c.frames:
			if open && f.Type == t {
				c.t.Fatalf("unexpected frame %+v", f)
			}
			if !open {
				return
			}
		case <-deadline:
			return
		}
	}
}

func TestCursorShapeOnceAcrossWindows(t *testing.T) {
	dolphinWin := dolphin
	dolphinWin.AppID = "org.kde.konsole" // two windows of the published app
	b := newFakeBackend(konsole, dolphinWin)
	arrow := screen.Cursor{Visible: true, Serial: 1, Width: 2, Height: 1, HotX: 1, Pixels: []uint32{0xff000000, 0x80ffffff}}
	b.caps["k1"].setCursor(arrow)
	b.caps["d1"].setCursor(arrow)
	c := startSession(t, b, "org.kde.konsole")
	f := c.until(protocol.TypeCursorShape, nil)
	if f.Width != 2 || f.Height != 1 || f.X != 1 || f.Y != 0 {
		t.Fatalf("cursor = %+v", f)
	}
	c.none(protocol.TypeCursorShape, 300*time.Millisecond)

	ibeam := screen.Cursor{Visible: true, Serial: 2, Width: 1, Height: 2, Pixels: []uint32{0xff000000, 0xff000000}}
	b.caps["k1"].setCursor(ibeam)
	f = c.until(protocol.TypeCursorShape, nil)
	if f.Width != 1 || f.Height != 2 {
		t.Fatalf("cursor = %+v", f)
	}
}

func TestBringInside(t *testing.T) {
	screens := []Rect{{0, 0, 1920, 1080}, {1920, 0, 1280, 1024}}
	cases := []struct {
		name   string
		f      Rect
		x, y   int
		nx, ny int
		move   bool
	}{
		{"on screen", Rect{100, 100, 400, 300}, 10, 10, 100, 100, false},
		{"off the right edge", Rect{3000, 100, 400, 300}, 350, 10, 2800, 100, true},
		{"below the bottom", Rect{100, 900, 400, 300}, 10, 250, 100, 780, true},
		{"off the left edge", Rect{-200, 100, 400, 300}, 50, 10, 0, 100, true},
		{"taller than the screen", Rect{100, 0, 400, 2000}, 10, 1500, 100, -429, true},
		{"partly off, point on", Rect{1700, 500, 400, 300}, 10, 10, 1700, 500, false},
	}
	for _, c := range cases {
		nx, ny, move := bringInside(c.f, c.x, c.y, screens)
		if nx != c.nx || ny != c.ny || move != c.move {
			t.Errorf("%s: got %d,%d %v, want %d,%d %v", c.name, nx, ny, move, c.nx, c.ny, c.move)
		}
	}
	if _, _, move := bringInside(Rect{5000, 0, 10, 10}, 1, 1, nil); move {
		t.Error("moved without screens")
	}
}

// moverBackend is a fakeBackend with monitors that moves windows.
type moverBackend struct {
	*fakeBackend
	screens []Rect
	moves   []string
}

func (m *moverBackend) Screens() []Rect { return m.screens }
func (m *moverBackend) Move(id string, x, y int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.moves = append(m.moves, fmt.Sprintf("%s %d %d", id, x, y))
	for i, w := range m.windows {
		if w.ID == id {
			dx, dy := x-w.Frame.X, y-w.Frame.Y
			w.Frame.X, w.Frame.Y = x, y
			w.Client.X, w.Client.Y = w.Client.X+dx, w.Client.Y+dy
			m.windows[i] = w
		}
	}
	return nil
}

// waitInput waits until the injector's log is want.
func waitInput(t *testing.T, inj *fakeInjector, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for inj.lines() != want && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := inj.lines(); got != want {
		t.Fatalf("input = %q\nwant    %q", got, want)
	}
}

func TestClickOffScreenMovesTheWindowIn(t *testing.T) {
	b := &moverBackend{fakeBackend: newFakeBackend(konsole), screens: []Rect{{0, 0, 250, 1000}}}
	c := startSession(t, b, "org.kde.konsole")
	w := c.until(protocol.TypeAppsWindow, nil)
	c.until(protocol.TypeAppsFrameEnd, nil)
	// x 180 of a frame at 100 is 280: off the 250 wide screen.
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.Window, X: 180, Y: 40})
	c.send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft, Pressed: true})
	waitInput(t, b.inj, "to 230 90; button 1 true")
	b.mu.Lock()
	moves := strings.Join(b.moves, "; ")
	b.mu.Unlock()
	if moves != "k1 50 50" {
		t.Fatalf("moves = %q", moves)
	}
}

func TestHoverFollowsOnlyWhenAskedAndFocused(t *testing.T) {
	active := konsole
	active.Active = true
	b := newFakeBackend(active)
	c := startSession(t, b, "org.kde.konsole")
	w := c.until(protocol.TypeAppsWindow, nil)
	c.until(protocol.TypeAppsFrameEnd, nil)
	// Without the flag, a hover moves nothing even with the focus.
	c.send(protocol.Frame{Type: protocol.TypeAppsFocus, Window: w.Window})
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.Window, X: 10, Y: 40})
	time.Sleep(100 * time.Millisecond)
	if got := b.inj.lines(); got != "" {
		t.Fatalf("hover without the flag: %q", got)
	}
	c.send(protocol.Frame{Type: protocol.TypeAppsHello, Version: protocol.AppsVersion, Flags: protocol.AppsHover, Bytes: []byte("org.kde.konsole")})
	time.Sleep(50 * time.Millisecond)
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.Window, X: 20, Y: 40})
	// On the title bar: not followed.
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.Window, X: 20, Y: 5})
	waitInput(t, b.inj, "to 120 90")
}
