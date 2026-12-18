package screen

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/clip"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

type fakeClipboard struct {
	mu    sync.Mutex
	user  clip.User
	kinds uint8
}

func (c *fakeClipboard) ShareClipboard(u clip.User) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.user = u
	return nil
}

func (c *fakeClipboard) OfferClipboard(kinds uint8, read func(uint8) []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kinds = kinds
	return nil
}

func (c *fakeClipboard) offered() uint8 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.kinds
}

func TestServeSharesTheClipboardWhenAsked(t *testing.T) {
	w, h, px := testScreen()
	cp := &fakeCapturer{w: w, h: h, px: px}
	cb := &fakeClipboard{}
	cli, srv := net.Pipe()
	defer cli.Close()
	go func() { _ = Serve(srv, cp, nil, Options{Interval: 5 * time.Millisecond, Clipboard: cb}); srv.Close() }()
	r := &reader{t: t, c: cli}
	go func() {
		_, _ = cli.Write(protocol.Encode(protocol.Frame{Type: protocol.TypeScreenHello, Version: 2, Quality: protocol.QualityAuto,
			Flags: protocol.ScreenClipboard | protocol.ScreenClipManual}))
	}()
	ready, _ := r.until(protocol.TypeAppsReady)
	if ready.Flags != protocol.AppsReadyClipboard|protocol.AppsReadyClipManual {
		t.Fatalf("ready = %+v", ready)
	}
	// In the manual mode a text copied on the host is only offered.
	go cb.user.Got(protocol.ClipText, []byte("hola"), true)
	offer, _ := r.until(protocol.TypeAppsClipOffer)
	if offer.Flags != protocol.ClipText || offer.Total != 4 {
		t.Fatalf("offer = %+v", offer)
	}
	go func() {
		_, _ = cli.Write(protocol.Encode(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipText, Seq: offer.Seq}))
	}()
	data, _ := r.until(protocol.TypeAppsClipData)
	if string(data.Bytes) != "hola" || data.Total != 4 {
		t.Fatalf("data = %+v", data)
	}
	go func() {
		_, _ = cli.Write(protocol.Encode(protocol.Frame{Type: protocol.TypeAppsClipOffer, Flags: protocol.ClipImage}))
	}()
	for deadline := time.Now().Add(2 * time.Second); cb.offered() != protocol.ClipImage; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the client's offer never reached the clipboard")
		}
	}
}

func TestServeWithoutClipboardSaysSo(t *testing.T) {
	w, h, px := testScreen()
	cp := &fakeCapturer{w: w, h: h, px: px}
	cli, srv := net.Pipe()
	defer cli.Close()
	go func() { _ = Serve(srv, cp, nil, Options{Interval: 5 * time.Millisecond}); srv.Close() }()
	r := &reader{t: t, c: cli}
	go func() {
		_, _ = cli.Write(protocol.Encode(protocol.Frame{Type: protocol.TypeScreenHello, Version: 2, Flags: protocol.ScreenClipboard}))
	}()
	if ready, _ := r.until(protocol.TypeAppsReady); ready.Flags != 0 {
		t.Fatalf("ready = %+v", ready)
	}
}
