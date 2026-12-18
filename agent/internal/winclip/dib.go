// Package winclip is the Windows clipboard for the desktop helper (ADR-0038):
// text as CF_UNICODETEXT, images as the "PNG" format browsers and Office use,
// or as a device-independent bitmap (CF_DIB, CF_DIBV5), which every app
// understands. This file converts between DIBs and PNGs; it has no Windows
// calls, so it is tested everywhere.
package winclip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
)

// maxPixels bounds a bitmap: what a 32 MiB PNG may unfold to (ADR-0038).
const maxPixels = 50_000_000

var errDIB = errors.New("winclip: not a bitmap this reader knows")

// DIB compressions.
const (
	biRGB       = 0
	biBitfields = 3
)

// dibToPNG encodes a packed DIB (a BITMAPINFOHEADER or a later header, the
// masks and the pixels) as a PNG. It reads 24 and 32 bits per pixel, the
// formats of screenshots; a 32-bit one keeps its alpha when it has any.
func dibToPNG(dib []byte) ([]byte, error) {
	le := binary.LittleEndian
	if len(dib) < 40 {
		return nil, errDIB
	}
	size := int(le.Uint32(dib[0:]))
	w, h := int(int32(le.Uint32(dib[4:]))), int(int32(le.Uint32(dib[8:])))
	bpp, compression := int(le.Uint16(dib[14:])), le.Uint32(dib[16:])
	if size < 40 || size > len(dib) || w <= 0 || h == 0 || (bpp != 24 && bpp != 32) {
		return nil, errDIB
	}
	topDown := h < 0
	if topDown {
		h = -h
	}
	if int64(w)*int64(h) > maxPixels {
		return nil, errDIB
	}
	masks := [3]uint32{0xff0000, 0xff00, 0xff}
	alphaMask := uint32(0xff000000)
	off := size
	switch compression {
	case biRGB:
	case biBitfields:
		if size >= 52 { // the masks are in the header (V4, V5)
			masks = [3]uint32{le.Uint32(dib[40:]), le.Uint32(dib[44:]), le.Uint32(dib[48:])}
			if size >= 56 {
				alphaMask = le.Uint32(dib[52:])
			}
		} else {
			if len(dib) < off+12 {
				return nil, errDIB
			}
			masks = [3]uint32{le.Uint32(dib[off:]), le.Uint32(dib[off+4:]), le.Uint32(dib[off+8:])}
			off += 12
		}
	default:
		return nil, errDIB
	}
	if bpp == 24 {
		alphaMask = 0
	}
	stride := (w*bpp/8 + 3) &^ 3
	if len(dib) < off+stride*h {
		return nil, errDIB
	}
	px := dib[off:]
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	opaque := true
	if bpp == 32 && alphaMask != 0 {
		// Most apps leave the alpha at 0: then the bitmap is opaque.
		for y := 0; y < h && opaque; y++ {
			row := px[y*stride:]
			for x := 0; x < w; x++ {
				if le.Uint32(row[x*4:])&alphaMask != 0 {
					opaque = false
					break
				}
			}
		}
	}
	for y := 0; y < h; y++ {
		src := y
		if !topDown {
			src = h - 1 - y
		}
		row := px[src*stride:]
		for x := 0; x < w; x++ {
			var c color.NRGBA
			if bpp == 24 {
				c = color.NRGBA{R: row[x*3+2], G: row[x*3+1], B: row[x*3], A: 0xff}
			} else {
				v := le.Uint32(row[x*4:])
				c = color.NRGBA{R: channel(v, masks[0]), G: channel(v, masks[1]), B: channel(v, masks[2]), A: 0xff}
				if !opaque {
					c.A = channel(v, alphaMask)
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// channel is the 8 bits of v under mask.
func channel(v, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := 0
	for mask&1 == 0 {
		mask >>= 1
		shift++
	}
	bits := 0
	for m := mask; m&1 == 1; m >>= 1 {
		bits++
	}
	n := (v >> shift) & mask
	if bits >= 8 {
		return uint8(n >> (bits - 8))
	}
	return uint8(n * 255 / mask)
}

// pngToDIB decodes a PNG into a packed 32-bit DIB with a BITMAPINFOHEADER,
// bottom-up, with straight alpha in the fourth byte. Its size is checked in
// the header first.
func pngToDIB(data []byte) ([]byte, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, errDIB
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]byte, 40+w*h*4)
	le := binary.LittleEndian
	le.PutUint32(out[0:], 40)
	le.PutUint32(out[4:], uint32(w))
	le.PutUint32(out[8:], uint32(h))
	le.PutUint16(out[12:], 1)
	le.PutUint16(out[14:], 32)
	le.PutUint32(out[20:], uint32(w*h*4))
	for y := 0; y < h; y++ {
		row := out[40+(h-1-y)*w*4:]
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = c.B, c.G, c.R, c.A
		}
	}
	return out, nil
}
