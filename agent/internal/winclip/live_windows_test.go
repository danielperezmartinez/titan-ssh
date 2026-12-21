package winclip

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveClipboard runs on the signed-in user's desktop (not an SSH
// session's session 0) when TITAN_WINCLIP_LIVE=1: it offers text and an image
// to PowerShell's clipboard cmdlets and Windows Forms, and takes what they
// copy.
func TestLiveClipboard(t *testing.T) {
	if os.Getenv("TITAN_WINCLIP_LIVE") != "1" {
		t.Skip("set TITAN_WINCLIP_LIVE=1 on the user's desktop")
	}
	type copied struct {
		image bool
		data  []byte
		whole bool
	}
	got := make(chan copied, 8)
	c, err := New(ClipUser{
		MaxText: 1 << 20, MaxImage: 32 << 20,
		Want: func(bool) bool { return true },
		Got:  func(image bool, data []byte, whole bool) { got <- copied{image, data, whole} },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ps := func(script string) string {
		t.Helper()
		out, err := exec.Command("powershell", "-NoProfile", "-STA", "-Command",
			"[Console]::OutputEncoding=[Text.Encoding]::UTF8; Add-Type -AssemblyName System.Windows.Forms,System.Drawing; "+script).CombinedOutput()
		if err != nil {
			t.Fatalf("powershell: %v: %s", err, out)
		}
		return strings.TrimRight(string(out), "\r\n")
	}

	reads := 0
	if err := c.Offer(true, false, func(bool) []byte { reads++; return []byte("año ✓") }); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if out := ps("Get-Clipboard -Raw"); out != "año ✓" {
		t.Errorf("pasted %q", out)
	}
	if reads == 0 {
		t.Error("never read")
	}

	img := image.NewNRGBA(image.Rect(0, 0, 64, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 64; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(4 * x), G: uint8(6 * y), B: 90, A: 255})
		}
	}
	var pic bytes.Buffer
	_ = png.Encode(&pic, img)
	if err := c.Offer(false, true, func(bool) []byte { return pic.Bytes() }); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	dir := t.TempDir()
	pasted := filepath.Join(dir, "pasted.png")
	ps(`$i=[Windows.Forms.Clipboard]::GetImage(); if ($i) { $i.Save('` + pasted + `', [Drawing.Imaging.ImageFormat]::Png); 'ok' } else { 'none' }`)
	if f, err := os.Open(pasted); err != nil {
		t.Errorf("no image pasted: %v", err)
	} else {
		back, err := png.Decode(f)
		f.Close()
		if err != nil || back.Bounds().Dx() != 64 || back.Bounds().Dy() != 40 {
			t.Errorf("pasted image %v, %v", back, err)
		}
	}
	// Drained: the offers' own updates are not copies.
	select {
	case cp := <-got:
		t.Errorf("took its own offer: %v %d bytes", cp.image, len(cp.data))
	default:
	}

	ps("Set-Clipboard -Value 'desde Windows ñ'")
	select {
	case cp := <-got:
		if cp.image || string(cp.data) != "desde Windows ñ" {
			t.Errorf("got %v %q", cp.image, cp.data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the text never came")
	}
	src := filepath.Join(dir, "src.png")
	_ = os.WriteFile(src, pic.Bytes(), 0o600)
	ps(`[Windows.Forms.Clipboard]::SetImage([Drawing.Image]::FromFile('` + src + `'))`)
	select {
	case cp := <-got:
		back, err := png.Decode(bytes.NewReader(cp.data))
		if !cp.image || err != nil || back.Bounds().Dx() != 64 {
			t.Errorf("got image %v of %d bytes: %v", cp.image, len(cp.data), err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the image never came")
	}
}
