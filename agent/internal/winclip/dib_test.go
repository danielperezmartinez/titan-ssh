package winclip

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testImage(alpha bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 5, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			a := uint8(0xff)
			if alpha {
				a = uint8(40 * (x + 1))
			}
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(50 * x), G: uint8(80 * y), B: 7, A: a})
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func samePixels(t *testing.T, data []byte, want *image.NRGBA) {
	t.Helper()
	got, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			g := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
			if g != want.NRGBAAt(x, y) {
				t.Fatalf("pixel %d,%d = %v, want %v", x, y, g, want.NRGBAAt(x, y))
			}
		}
	}
}

func TestPNGThroughDIB(t *testing.T) {
	for _, alpha := range []bool{false, true} {
		img := testImage(alpha)
		dib, err := pngToDIB(encodePNG(t, img))
		if err != nil {
			t.Fatal(err)
		}
		back, err := dibToPNG(dib)
		if err != nil {
			t.Fatal(err)
		}
		samePixels(t, back, img)
	}
}

func TestOpaqueDIBWithZeroAlpha(t *testing.T) {
	// A screenshot: 32 bits with the alpha bytes left at 0.
	img := testImage(false)
	dib, _ := pngToDIB(encodePNG(t, img))
	for i := 40 + 3; i < len(dib); i += 4 {
		dib[i] = 0
	}
	back, err := dibToPNG(dib)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, back, img)
}

func Test24BitTopDownDIB(t *testing.T) {
	img := testImage(false)
	stride := (5*3 + 3) &^ 3
	dib := make([]byte, 40+stride*3)
	le := binary.LittleEndian
	le.PutUint32(dib[0:], 40)
	le.PutUint32(dib[4:], 5)
	le.PutUint32(dib[8:], uint32(0xffffffff-2)) // -3: top-down
	le.PutUint16(dib[12:], 1)
	le.PutUint16(dib[14:], 24)
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			c := img.NRGBAAt(x, y)
			p := 40 + y*stride + x*3
			dib[p], dib[p+1], dib[p+2] = c.B, c.G, c.R
		}
	}
	back, err := dibToPNG(dib)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, back, img)
}

func TestBadDIBs(t *testing.T) {
	for _, dib := range [][]byte{nil, make([]byte, 39), make([]byte, 40)} {
		if _, err := dibToPNG(dib); err == nil {
			t.Errorf("%d bytes taken", len(dib))
		}
	}
}
