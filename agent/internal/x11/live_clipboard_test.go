//go:build unix

package x11

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/graphical"
)

// TestLiveClipboard runs against the user's real X session when
// TITAN_X11_LIVE=1 and xclip is installed (tools/test-x11, as the user
// demo): it offers text, long text (INCR) and an image to xclip, and takes
// what xclip copies.
func TestLiveClipboard(t *testing.T) {
	if os.Getenv("TITAN_X11_LIVE") != "1" {
		t.Skip("set TITAN_X11_LIVE=1 to run against the user's X session")
	}
	if _, err := exec.LookPath("xclip"); err != nil {
		t.Skip("no xclip")
	}
	s, err := graphical.Find()
	if err != nil || s.Kind != graphical.X11 {
		t.Skip("no X11 session")
	}
	d, err := ParseDisplay(s.Display)
	if err != nil {
		t.Fatal(err)
	}
	x, err := Dial(d, s.Xauthority)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	type copy struct {
		image bool
		data  []byte
		whole bool
	}
	got := make(chan copy, 4)
	cb, err := NewClipboard(x, ClipUser{
		MaxText: 1 << 20, MaxImage: 32 << 20,
		Want: func(bool) bool { return true },
		Got:  func(image bool, data []byte, whole bool) { got <- copy{image, data, whole} },
	})
	if err != nil {
		t.Fatal(err)
	}
	xclip := func(stdin []byte, args ...string) []byte {
		t.Helper()
		cmd := exec.Command("xclip", append([]string{"-selection", "clipboard"}, args...)...)
		cmd.Env = append(os.Environ(), "DISPLAY="+s.Display, "XAUTHORITY="+s.Xauthority)
		if stdin != nil {
			cmd.Stdin = bytes.NewReader(stdin)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			go func() { _ = cmd.Wait() }()
			return nil
		}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("xclip %v: %v", args, err)
		}
		return out
	}

	reads := 0
	offer := func(text, image []byte) {
		t.Helper()
		err := cb.Offer(text != nil, image != nil, func(img bool) []byte {
			reads++
			if img {
				return image
			}
			return text
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	offer([]byte("año\n2"), nil)
	if out := xclip(nil, "-o"); string(out) != "año\n2" {
		t.Errorf("pasted %q", out)
	}
	if out := xclip(nil, "-o", "-t", "TARGETS"); !strings.Contains(string(out), "x-kde-passwordManagerHint") {
		t.Errorf("targets %q", out)
	}
	long := bytes.Repeat([]byte("0123456789"), 100_000) // 1 MB: INCR
	offer(long, nil)
	if out := xclip(nil, "-o"); !bytes.Equal(out, long) {
		t.Errorf("pasted %d bytes of %d", len(out), len(long))
	}
	pic := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{7}, 600_000)...)
	offer([]byte("alt"), pic)
	if out := xclip(nil, "-o", "-t", "image/png"); !bytes.Equal(out, pic) {
		t.Errorf("pasted an image of %d bytes", len(out))
	}
	if reads == 0 {
		t.Error("never read")
	}

	// What xclip copies comes here.
	xclip([]byte("desde xclip"), "-i")
	select {
	case c := <-got:
		if c.image || string(c.data) != "desde xclip" {
			t.Errorf("got %v %q", c.image, c.data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the copy never came")
	}
	xclip(long, "-i")
	select {
	case c := <-got:
		if !bytes.Equal(c.data, long) {
			t.Errorf("got %d bytes of %d", len(c.data), len(long))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the long copy never came")
	}
	xclip(pic, "-i", "-t", "image/png")
	select {
	case c := <-got:
		if !c.image || !bytes.Equal(c.data, pic) {
			t.Errorf("got image %v of %d bytes", c.image, len(c.data))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the image never came")
	}
	xclip(bytes.Repeat([]byte("x"), 2<<20), "-i")
	select {
	case c := <-got:
		if c.whole {
			t.Error("took more than the bound")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the too long copy never came")
	}
}
