//go:build linux

package clip

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

// TestLiveWaylandClipboard runs against a real compositor (KWin, sway) when
// TITAN_WAYLAND_LIVE=1, with XDG_RUNTIME_DIR, WAYLAND_DISPLAY and
// wl-clipboard: the agent's own connection offers a text and an image to
// wl-paste and takes what wl-copy copies.
func TestLiveWaylandClipboard(t *testing.T) {
	if os.Getenv("TITAN_WAYLAND_LIVE") != "1" {
		t.Skip("set TITAN_WAYLAND_LIVE=1 to run against the session's compositor")
	}
	b, closeClip, err := DialWayland(wayland.SocketPath(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY")))
	if err != nil {
		t.Fatal(err)
	}
	defer closeClip()
	type copied struct {
		kind uint8
		data []byte
	}
	got := make(chan copied, 4)
	if err := b.ShareClipboard(User{Want: func(uint8) bool { return true }, Got: func(kind uint8, data []byte, whole bool) { got <- copied{kind, data} }}); err != nil {
		t.Fatal(err)
	}
	run := func(stdin []byte, name string, args ...string) []byte {
		cmd := exec.Command(name, args...)
		if stdin != nil {
			// wl-copy stays behind serving the copy: no pipe to wait on.
			cmd.Stdin = bytes.NewReader(stdin)
			if err := cmd.Run(); err != nil {
				t.Fatalf("%s %v: %v", name, args, err)
			}
			return nil
		}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %v: %v", name, args, err)
		}
		return out
	}
	pic := append(append([]byte(nil), PNGHeader...), bytes.Repeat([]byte{9}, 300_000)...)
	if err := b.OfferClipboard(protocol.ClipText|protocol.ClipImage, func(kind uint8) []byte {
		if kind == protocol.ClipImage {
			return pic
		}
		return []byte("año")
	}); err != nil {
		t.Fatal(err)
	}
	if out := run(nil, "wl-paste", "-n"); string(out) != "año" {
		t.Errorf("pasted %q", out)
	}
	if out := run(nil, "wl-paste", "-t", "image/png"); !bytes.Equal(out, pic) {
		t.Errorf("pasted an image of %d bytes", len(out))
	}
	run([]byte("desde wl-copy"), "wl-copy")
	select {
	case c := <-got:
		if c.kind != protocol.ClipText || string(c.data) != "desde wl-copy" {
			t.Errorf("got %d %q", c.kind, c.data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the copy never came")
	}
	run(pic, "wl-copy", "-t", "image/png")
	select {
	case c := <-got:
		if c.kind != protocol.ClipImage || !bytes.Equal(c.data, pic) {
			t.Errorf("got %d of %d bytes", c.kind, len(c.data))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the image never came")
	}
}
