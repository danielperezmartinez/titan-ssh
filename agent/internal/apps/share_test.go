package apps

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// shareBackend is a fakeBackend with a clipboard and screens of its own.
type shareBackend struct {
	*fakeBackend
	smu   sync.Mutex
	want  func() bool
	got   func(string, bool)
	read  func() string
	calls []string
	fail  bool
}

func (b *shareBackend) ShareClipboard(_ int, want func() bool, got func(string, bool)) error {
	b.smu.Lock()
	defer b.smu.Unlock()
	b.want, b.got = want, got
	return nil
}

func (b *shareBackend) OfferClipboard(read func() string) error {
	b.smu.Lock()
	defer b.smu.Unlock()
	b.read = read
	return nil
}

func (b *shareBackend) reader() func() string {
	b.smu.Lock()
	defer b.smu.Unlock()
	return b.read
}

func (b *shareBackend) call(s string) { b.smu.Lock(); b.calls = append(b.calls, s); b.smu.Unlock() }
func (b *shareBackend) log() string {
	b.smu.Lock()
	defer b.smu.Unlock()
	return strings.Join(b.calls, "; ")
}

func (b *shareBackend) Place(id string, w, h int, scale float64) error {
	if b.fail {
		return fmt.Errorf("no screens")
	}
	b.call(fmt.Sprintf("place %s %d %d %v", id, w, h, scale))
	return nil
}
func (b *shareBackend) Unplace(id string) error { b.call("unplace " + id); return nil }
func (b *shareBackend) Resize(id string, w, h int) error {
	b.call(fmt.Sprintf("resize %s %d %d", id, w, h))
	return nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never: " + what)
		}
	}
}

func hello(c *client, version uint8, flags uint8) {
	c.send(protocol.Frame{Type: protocol.TypeAppsHello, Version: version, Flags: flags, Bytes: []byte("org.kde.konsole")})
}

func TestClipboardGoesOnlyWhenPasted(t *testing.T) {
	b := &shareBackend{fakeBackend: newFakeBackend(konsole)}
	c := startSession(t, b, "org.kde.konsole")
	if f := c.until(protocol.TypeAppsReady, nil); f.Version != protocol.AppsVersion || f.Flags != 0 {
		t.Fatalf("ready = %+v", f)
	}
	// Not asked to share: an offer does nothing.
	c.send(protocol.Frame{Type: protocol.TypeAppsClipOffer})
	hello(c, 4, protocol.AppsClipboard)
	if f := c.until(protocol.TypeAppsReady, nil); f.Flags != protocol.AppsReadyClipboard {
		t.Fatalf("ready = %+v", f)
	}
	if b.reader() != nil {
		t.Fatal("offered without sharing")
	}
	c.send(protocol.Frame{Type: protocol.TypeAppsClipOffer})
	eventually(t, "offered", func() bool { return b.reader() != nil })
	c.none(protocol.TypeAppsClipGet, 50*time.Millisecond)

	text := make(chan string, 1)
	go func() { text <- b.reader()() }()
	c.until(protocol.TypeAppsClipGet, nil)
	c.send(protocol.Frame{Type: protocol.TypeAppsClipText, Bytes: []byte("año\n2")})
	if got := <-text; got != "año\n2" {
		t.Errorf("pasted %q", got)
	}
	// Longer than an input frame may be.
	long := strings.Repeat("x", 100_000)
	go func() { text <- b.reader()() }()
	c.until(protocol.TypeAppsClipGet, nil)
	c.send(protocol.Frame{Type: protocol.TypeAppsClipText, Bytes: []byte(long)})
	if got := <-text; got != long {
		t.Errorf("pasted %d bytes", len(got))
	}
}

func TestCopiesOfOtherAppsStayOnTheHost(t *testing.T) {
	ours, other := konsole, dolphin
	other.Active = true
	b := &shareBackend{fakeBackend: newFakeBackend(ours, other)}
	c := startSession(t, b, "org.kde.konsole")
	hello(c, 4, protocol.AppsClipboard)
	c.until(protocol.TypeAppsReady, func(f protocol.Frame) bool { return f.Flags != 0 })
	if b.want() {
		t.Error("takes what an unpublished app copied")
	}
	b.mu.Lock()
	b.windows[0].Active, b.windows[1].Active = true, false
	b.mu.Unlock()
	if !b.want() {
		t.Error("ignores what the published app copied")
	}
	b.got("hola", true)
	if f := c.until(protocol.TypeAppsClipText, nil); string(f.Bytes) != "hola" {
		t.Errorf("copied %q", f.Bytes)
	}
	b.got("", false)
	if f := c.until(protocol.TypeAppsNotice, nil); !strings.HasPrefix(f.Reason, NoticeClipTooLong) {
		t.Errorf("notice %q", f.Reason)
	}
	hello(c, 4, 0)
	c.until(protocol.TypeAppsReady, func(f protocol.Frame) bool { return f.Flags == 0 })
	if b.want() {
		t.Error("shares after the client stopped")
	}
}

func TestOlderClientsGetNoReady(t *testing.T) {
	b := &shareBackend{fakeBackend: newFakeBackend(konsole)}
	c := startSession(t, b, "org.kde.konsole")
	c.until(protocol.TypeAppsReady, nil)
	hello(c, 3, protocol.AppsClipboard)
	c.none(protocol.TypeAppsReady, 100*time.Millisecond)
}

func TestWindowOnAScreenOfItsOwn(t *testing.T) {
	b := &shareBackend{fakeBackend: newFakeBackend(konsole)}
	c := startSession(t, b, "org.kde.konsole")
	w := c.until(protocol.TypeAppsWindow, nil)
	c.send(protocol.Frame{Type: protocol.TypeAppsScreen, Window: w.Window, Width: 412, Height: 900, Scale: 315})
	c.send(protocol.Frame{Type: protocol.TypeAppsScreen, Window: w.Window})
	eventually(t, "placed and back", func() bool { return b.log() == "place k1 412 900 2.625; unplace k1" })
	b.fail = true
	c.send(protocol.Frame{Type: protocol.TypeAppsScreen, Window: w.Window, Width: 412, Height: 900, Scale: 315})
	eventually(t, "resized where it is", func() bool { return strings.HasSuffix(b.log(), "; resize k1 412 900") })
	// A window that closes leaves its screen.
	b.remove("k1")
	eventually(t, "left its screen", func() bool { return strings.HasSuffix(b.log(), "; unplace k1") })
}

func TestScaledWindow(t *testing.T) {
	win := konsole
	win.Scale = 1.5
	b := &shareBackend{fakeBackend: newFakeBackend(win)}
	b.caps["k1"].w, b.caps["k1"].h = 300, 180
	c := startSession(t, b, "org.kde.konsole")
	w := c.until(protocol.TypeAppsWindow, nil)
	size := c.until(protocol.TypeAppsSize, nil)
	if size.Width != 300 || size.ContentY != 42 || size.ContentW != 300 || size.ContentH != 138 || size.Scale != 180 {
		t.Fatalf("size = %+v", size)
	}
	c.until(protocol.TypeAppsFrameEnd, nil)
	// Frame pixels go to the desktop's logical ones.
	c.send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.Window, X: 150, Y: 90})
	c.send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft, Pressed: true})
	waitInput(t, b.inj, "to 200 110; button 1 true")
	c.send(protocol.Frame{Type: protocol.TypeAppsResize, Window: w.Window, Width: 600, Height: 450})
	eventually(t, "resized in logical pixels", func() bool { return b.log() == "resize k1 400 300" })
}

func TestFrameScale(t *testing.T) {
	win := Window{Frame: Rect{0, 0, 412, 936}, Scale: 2.625}
	for _, c := range []struct {
		name string
		w, h int
		prev float64
		want float64
	}{
		{"the window's", 1082, 2457, 1, 2.625},
		{"the window moved, its frame not yet", 412, 936, 1, 1},
		{"a menu makes it bigger", 1300, 2457, 2.625, 2.625},
		{"too small for the new scale", 640, 516, 1, 1},
	} {
		if got := frameScale(win, c.w, c.h, c.prev); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
