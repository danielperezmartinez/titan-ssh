package clip

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

type fakeBackend struct {
	mu    sync.Mutex
	user  User
	kinds uint8
	read  func(uint8) []byte
}

func (b *fakeBackend) ShareClipboard(u User) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.user = u
	return nil
}

func (b *fakeBackend) OfferClipboard(kinds uint8, read func(uint8) []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.kinds, b.read = kinds, read
	return nil
}

// sink collects what a Link sends.
type sink struct {
	mu     sync.Mutex
	frames []protocol.Frame
}

func (s *sink) emit(f protocol.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames = append(s.frames, f)
	return nil
}

func (s *sink) take(t *testing.T) protocol.Frame {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.frames) == 0 {
		t.Fatal("nothing sent")
	}
	f := s.frames[0]
	s.frames = s.frames[1:]
	return f
}

func (s *sink) empty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.frames) == 0
}

func newLink(t *testing.T) (*Link, *fakeBackend, *sink) {
	b, out := &fakeBackend{}, &sink{}
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	return New(b, Options{Emit: out.emit, Done: done}), b, out
}

func TestManualOffersTextAndKeepsItUntilTheNextCopy(t *testing.T) {
	l, b, out := newLink(t)
	if !l.Set(true, true, true) {
		t.Fatal("not shared")
	}
	text := bytes.Repeat([]byte("añ"), 50_000)
	b.user.Got(protocol.ClipText, text, true)
	offer := out.take(t)
	if offer.Type != protocol.TypeAppsClipOffer || offer.Flags != protocol.ClipText || int(offer.Total) != len(text) {
		t.Fatalf("offer = %+v", offer)
	}
	bring := func() []byte {
		var all []byte
		for {
			l.Handle(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipText, Seq: offer.Seq, From: uint32(len(all))})
			f := out.take(t)
			if f.Type != protocol.TypeAppsClipData || f.Total == 0 {
				t.Fatalf("answer = %+v", f)
			}
			all = append(all, f.Bytes...)
			if len(all) >= int(f.Total) {
				return all
			}
		}
	}
	if got := bring(); !bytes.Equal(got, text) {
		t.Fatalf("brought %d bytes", len(got))
	}
	// Brought again: the user may bring it twice.
	if got := bring(); !bytes.Equal(got, text) {
		t.Fatalf("brought again %d bytes", len(got))
	}
	// Asked as an image: none.
	l.Handle(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: offer.Seq})
	if f := out.take(t); f.Total != 0 {
		t.Error("gave a text as an image")
	}
	// A newer copy takes its place.
	b.user.Got(protocol.ClipImage, append(append([]byte(nil), PNGHeader...), 1, 2, 3), true)
	if f := out.take(t); f.Flags != protocol.ClipImage || f.Seq == offer.Seq {
		t.Fatalf("offer = %+v", f)
	}
	l.Handle(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipText, Seq: offer.Seq})
	if f := out.take(t); f.Total != 0 {
		t.Error("gave a copy that is no longer the clipboard's")
	}
	// Not an image: nothing.
	b.user.Got(protocol.ClipImage, []byte("not a png"), true)
	if !out.empty() {
		t.Error("offered what is not a PNG")
	}
}

func TestAutomaticSendsTextAtOnce(t *testing.T) {
	l, b, out := newLink(t)
	l.Set(true, false, false)
	if b.user.Want(protocol.ClipImage) {
		t.Error("wants images the client does not take")
	}
	b.user.Got(protocol.ClipText, []byte("hola"), true)
	if f := out.take(t); f.Type != protocol.TypeAppsClipText || string(f.Bytes) != "hola" {
		t.Fatalf("sent %+v", f)
	}
	b.user.Got(protocol.ClipText, nil, false)
	if f := out.take(t); f.Type != protocol.TypeAppsNotice {
		t.Fatalf("sent %+v", f)
	}
	l.Set(false, false, false)
	if b.user.Want(protocol.ClipText) {
		t.Error("wants after it stopped")
	}
}

func TestOfferOfTheClientIsAskedForWhenPasted(t *testing.T) {
	l, b, out := newLink(t)
	l.Set(true, true, true)
	l.Handle(protocol.Frame{Type: protocol.TypeAppsClipOffer, Flags: protocol.ClipText})
	if b.kinds != protocol.ClipText {
		t.Fatalf("offered %d", b.kinds)
	}
	got := make(chan []byte)
	go func() { got <- b.read(protocol.ClipText) }()
	for deadline := time.Now().Add(2 * time.Second); out.empty(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never asked")
		}
	}
	if f := out.take(t); f.Type != protocol.TypeAppsClipGet {
		t.Fatalf("asked %+v", f)
	}
	l.Handle(protocol.Frame{Type: protocol.TypeAppsClipText, Bytes: []byte("x")})
	if g := <-got; string(g) != "x" {
		t.Errorf("pasted %q", g)
	}
}

func TestNoBackendSharesNothing(t *testing.T) {
	l := New(nil, Options{Emit: (&sink{}).emit})
	if l.Set(true, true, true) {
		t.Error("shared without a clipboard")
	}
	l.Handle(protocol.Frame{Type: protocol.TypeAppsClipOffer})
}

func TestPieceSizeFollowsTheLink(t *testing.T) {
	size := PieceSize(0, 0)
	for range 10 {
		size = PieceSize(size, 10*time.Millisecond)
	}
	if size != protocol.ClipPiece {
		t.Errorf("fast link: %d", size)
	}
	if got := PieceSize(size, 450*time.Millisecond); got != size {
		t.Errorf("steady link: %d", got)
	}
	for range 10 {
		size = PieceSize(size, time.Second)
	}
	if size != PieceMin {
		t.Errorf("slow link: %d", size)
	}
}
