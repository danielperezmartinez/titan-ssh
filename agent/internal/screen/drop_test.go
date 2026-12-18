package screen

import (
	"net"
	"os"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/drop"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

func TestServeLetsADropGoOnTheDesktop(t *testing.T) {
	w, h, px := testScreen()
	cp := &fakeCapturer{w: w, h: h, px: px}
	type placed struct {
		x, y int
		c    drop.Content
	}
	got := make(chan placed, 1)
	opt := Options{Interval: 5 * time.Millisecond, DropDir: t.TempDir(), Drop: func(x, y int, c drop.Content) (uint8, error) {
		got <- placed{x, y, c}
		return protocol.DropDone, nil
	}}
	cli, srv := net.Pipe()
	defer cli.Close()
	go func() { _ = Serve(srv, cp, nil, opt); srv.Close() }()
	r := &reader{t: t, c: cli}
	send := func(f protocol.Frame) { go func() { _, _ = cli.Write(protocol.Encode(f)) }() }
	send(protocol.Frame{Type: protocol.TypeScreenHello, Version: 2, Quality: protocol.QualityAuto, Flags: protocol.ScreenDrop})
	ready, _ := r.until(protocol.TypeAppsReady)
	if ready.Flags != protocol.AppsReadyDrop {
		t.Fatalf("ready = %+v", ready)
	}
	send(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 1, X: 30, Y: 40, Items: []protocol.DropItem{{Kind: protocol.DropFile, Size: 3, Name: "a.txt"}}})
	get, _ := r.until(protocol.TypeAppsDropGet)
	send(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: get.Seq, Item: get.Item, At: get.At, Bytes: []byte("uno")})
	done, _ := r.until(protocol.TypeAppsDropDone)
	if done.Action != protocol.DropDone {
		t.Fatalf("done = %+v", done)
	}
	p := <-got
	if p.x != 30 || p.y != 40 || len(p.c.Paths) != 1 {
		t.Fatalf("placed %+v", p)
	}
	if b, err := os.ReadFile(p.c.Paths[0]); err != nil || string(b) != "uno" {
		t.Fatalf("file %q %v", b, err)
	}
	// A window's number is not the desktop's.
	send(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 2, Window: 3, Items: []protocol.DropItem{{Kind: protocol.DropText, Size: 1}}})
	get, _ = r.until(protocol.TypeAppsDropGet)
	send(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: get.Seq, Item: get.Item, At: get.At, Bytes: []byte("x")})
	if done, _ = r.until(protocol.TypeAppsDropDone); done.Action != protocol.DropRefused {
		t.Fatalf("done = %+v", done)
	}
}

func TestServeTakesNoDropsWithoutAFolder(t *testing.T) {
	w, h, px := testScreen()
	cp := &fakeCapturer{w: w, h: h, px: px}
	cli, srv := net.Pipe()
	defer cli.Close()
	go func() { _ = Serve(srv, cp, nil, Options{Interval: 5 * time.Millisecond}); srv.Close() }()
	r := &reader{t: t, c: cli}
	go func() {
		_, _ = cli.Write(protocol.Encode(protocol.Frame{Type: protocol.TypeScreenHello, Version: 2, Quality: protocol.QualityAuto, Flags: protocol.ScreenDrop}))
	}()
	if ready, _ := r.until(protocol.TypeAppsReady); ready.Flags != 0 {
		t.Fatalf("ready = %+v", ready)
	}
}
