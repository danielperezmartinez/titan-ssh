package apps

import (
	"bytes"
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
	user  ClipUser
	kinds uint8
	give  func(uint8) []byte
	calls []string
	fail  bool
}

func (b *shareBackend) ShareClipboard(u ClipUser) error {
	b.smu.Lock()
	defer b.smu.Unlock()
	b.user = u
	return nil
}

func (b *shareBackend) OfferClipboard(kinds uint8, read func(uint8) []byte) error {
	b.smu.Lock()
	defer b.smu.Unlock()
	b.kinds, b.give = kinds, read
	return nil
}

func (b *shareBackend) want() bool            { return b.user.Want(protocol.ClipText) }
func (b *shareBackend) got(s string, ok bool) { b.user.Got(protocol.ClipText, []byte(s), ok) }

// reader reads the offered text, nil before there is an offer.
func (b *shareBackend) reader() func() string {
	b.smu.Lock()
	defer b.smu.Unlock()
	if b.give == nil {
		return nil
	}
	give := b.give
	return func() string { return string(give(protocol.ClipText)) }
}

func (b *shareBackend) offered() uint8 {
	b.smu.Lock()
	defer b.smu.Unlock()
	return b.kinds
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

// testPNG is n bytes that start as a PNG does.
func testPNG(n int) []byte {
	b := append([]byte(nil), pngHeader...)
	for len(b) < n {
		b = append(b, byte(len(b)*7))
	}
	return b
}

func TestImageOfTheClientGoesInPiecesWhenPasted(t *testing.T) {
	b := &shareBackend{fakeBackend: newFakeBackend(konsole)}
	c := startSession(t, b, "org.kde.konsole")
	hello(c, 6, protocol.AppsClipboard)
	c.until(protocol.TypeAppsReady, func(f protocol.Frame) bool { return f.Flags != 0 })
	c.send(protocol.Frame{Type: protocol.TypeAppsClipOffer, Flags: protocol.ClipImage})
	eventually(t, "offered", func() bool { return b.offered() == protocol.ClipImage })

	pic := testPNG(2*protocol.ClipPiece + 100)
	got := make(chan []byte, 2)
	paste := func() { got <- b.give(protocol.ClipImage) }
	go paste()
	var id uint32
	for from, n := 0, 0; from < len(pic); n++ {
		f := c.until(protocol.TypeAppsClipGet, nil)
		if f.Flags != protocol.ClipImage || int(f.From) != from || (id != 0 && f.Seq != id) {
			t.Fatalf("asked for %+v, want from %d", f, from)
		}
		if n == 0 {
			id = f.Seq
			go paste() // another app, while it arrives: it is not asked for twice
			time.Sleep(20 * time.Millisecond)
		}
		// Of another paste: ignored.
		c.send(protocol.Frame{Type: protocol.TypeAppsClipData, Seq: id + 9, Total: 5, Bytes: []byte("other")})
		end := min(from+protocol.ClipPiece, len(pic))
		c.send(protocol.Frame{Type: protocol.TypeAppsClipData, Seq: id, Total: uint32(len(pic)), From: uint32(from), Bytes: pic[from:end]})
		from = end
	}
	for range 2 {
		if g := <-got; !bytes.Equal(g, pic) {
			t.Errorf("pasted %d bytes, want %d", len(g), len(pic))
		}
	}
	c.none(protocol.TypeAppsClipGet, 50*time.Millisecond)

	// None to give, too big, and not an image.
	for _, f := range []protocol.Frame{
		{},
		{Total: protocol.MaxClipImage + 1, Bytes: pngHeader},
		{Total: 5, Bytes: []byte("hello")},
		{Total: 5, Bytes: []byte("longer than told")},
	} {
		go paste()
		f.Type, f.Seq = protocol.TypeAppsClipData, c.until(protocol.TypeAppsClipGet, nil).Seq
		c.send(f)
		if g := <-got; g != nil {
			t.Errorf("%+v gave %d bytes", f, len(g))
		}
	}
}

func TestImageOfTheHostIsSentAsTheClientAsks(t *testing.T) {
	win := konsole
	win.Active = true
	b := &shareBackend{fakeBackend: newFakeBackend(win)}
	c := startSession(t, b, "org.kde.konsole")
	hello(c, 5, protocol.AppsClipboard)
	c.until(protocol.TypeAppsReady, func(f protocol.Frame) bool { return f.Flags != 0 })
	if b.user.Want(protocol.ClipImage) || !b.user.Want(protocol.ClipText) {
		t.Error("a client before version 6 takes text only")
	}
	hello(c, 6, protocol.AppsClipboard)
	c.until(protocol.TypeAppsReady, nil)
	if !b.user.Want(protocol.ClipImage) {
		t.Fatal("the image is not wanted")
	}
	pic := testPNG(protocol.ClipPiece + 1)
	b.user.Got(protocol.ClipImage, pic, true)
	offer := c.until(protocol.TypeAppsClipOffer, nil)
	if offer.Flags != protocol.ClipImage || int(offer.Total) != len(pic) {
		t.Fatalf("offer = %+v", offer)
	}
	c.none(protocol.TypeAppsClipData, 50*time.Millisecond)
	get := func(from int) protocol.Frame {
		c.send(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: offer.Seq, From: uint32(from)})
		return c.until(protocol.TypeAppsClipData, nil)
	}
	var all []byte
	for len(all) < len(pic) {
		f := get(len(all))
		if len(f.Bytes) == 0 || len(f.Bytes) > protocol.ClipPiece {
			t.Fatalf("a piece of %d bytes", len(f.Bytes))
		}
		all = append(all, f.Bytes...)
	}
	if !bytes.Equal(all, pic) {
		t.Error("sent another image")
	}
	if f := get(0); f.Total != 0 {
		t.Error("kept the image after it was sent")
	}
	// A newer copy takes its place.
	b.user.Got(protocol.ClipImage, pic, true)
	offer = c.until(protocol.TypeAppsClipOffer, nil)
	b.got("text", true)
	c.until(protocol.TypeAppsClipText, nil)
	if f := get(0); f.Total != 0 {
		t.Error("sent an image that is no longer the clipboard's")
	}
}

func TestPieceSizeFollowsTheLink(t *testing.T) {
	size := pieceSize(0, 0)
	for range 10 {
		size = pieceSize(size, 10*time.Millisecond)
	}
	if size != protocol.ClipPiece {
		t.Errorf("fast link: %d", size)
	}
	if got := pieceSize(size, 450*time.Millisecond); got != size {
		t.Errorf("steady link: %d", got)
	}
	for range 10 {
		size = pieceSize(size, time.Second)
	}
	if size != pieceMin {
		t.Errorf("slow link: %d", size)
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
