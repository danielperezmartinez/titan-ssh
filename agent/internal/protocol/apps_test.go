package protocol

import (
	"encoding/hex"
	"reflect"
	"testing"
)

// The wire bytes of each remote apps frame. The Kotlin codec's test checks
// the same hex strings, which keeps the two in lockstep.
var appsGolden = []struct {
	f   Frame
	hex string
}{
	{Frame{Type: TypeAppsHello, Version: 1, Quality: QualityAuto, Bytes: []byte("a\nb")}, "170000000501ff610a62"},
	{Frame{Type: TypeAppsHello, Version: 2, Quality: QualityAuto, Flags: AppsHover, Bytes: []byte("a\nb")}, "170000000602ff01610a62"},
	{Frame{Type: TypeAppsCatalog}, "1800000000"},
	{Frame{Type: TypeAppsWindow, Window: 7, Flags: WindowActive, AppID: "ab", Title: "T"},
		"190000000e000000070000000001000261" + "6254"},
	{Frame{Type: TypeAppsWindowGone, Window: 7}, "1a0000000400000007"},
	{Frame{Type: TypeAppsSize, Window: 1, Width: 800, Height: 600, ContentY: 28, ContentW: 800, ContentH: 572},
		"1b00000010000000010320025800000" + "01c0320023c"},
	{Frame{Type: TypeAppsTile, Window: 2, X: 64, Width: 64, Height: 32, Encoding: EncodingFill, Bytes: []byte{1, 2, 3}},
		"1c000000100000000200400000004000200001" + "0203"},
	{Frame{Type: TypeAppsFrameEnd, Window: 3, Seq: 9}, "1d000000080000000300000009"},
	{Frame{Type: TypeAppsAck, Window: 3, Seq: 9}, "1e000000080000000300000009"},
	{Frame{Type: TypeAppsPointer, Window: 4, X: 300, Y: 2}, "1f0000000800000004012c0002"},
	{Frame{Type: TypeAppsFocus, Window: 5}, "200000000400000005"},
	{Frame{Type: TypeAppsClose, Window: 5}, "210000000400000005"},
	{Frame{Type: TypeAppsResize, Window: 6, Width: 800, Height: 600}, "220000000800000006" + "03200258"},
	{Frame{Type: TypeAppsLaunch, Bytes: []byte("ab")}, "23000000026162"},
	{Frame{Type: TypeAppsNotice, Reason: "E x"}, "2400000003452078"},
	{Frame{Type: TypeAppsShape, Window: 8, Rects: []Rect{{960, 68, 449, 463}}}, "250000000c00000008" + "03c0004401c101cf"},
	{Frame{Type: TypeAppsShape, Window: 8}, "250000000400000008"},
	{Frame{Type: TypeAppsAction, Window: 9, Action: WindowActionMaximize}, "26000000050000000903"},
	{Frame{Type: TypeAppsSize, Window: 1, Width: 800, Height: 600, ContentY: 28, ContentW: 800, ContentH: 572, Scale: 315},
		"1b00000012000000010320025800000" + "01c0320023c013b"},
	{Frame{Type: TypeAppsReady, Version: 4, Flags: AppsReadyClipboard}, "27000000020401"},
	{Frame{Type: TypeAppsClipOffer}, "2800000000"},
	{Frame{Type: TypeAppsClipGet}, "2900000000"},
	{Frame{Type: TypeAppsClipText, Bytes: []byte("ñ")}, "2a00000002c3b1"},
	{Frame{Type: TypeAppsScreen, Window: 9, Width: 412, Height: 900, Scale: 315}, "2b0000000a00000009019c0384013b"},
	{Frame{Type: TypeAppsHide, Width: 2560, Height: 1440, Flags: HideShown, Bytes: []byte("a\nb")}, "2c000000080a0005a001610a62"},
	{Frame{Type: TypeAppsShown, Flags: 1}, "2d0000000101"},
	{Frame{Type: TypeAppsClipOffer, Flags: ClipText | ClipImage}, "280000000103"},
	{Frame{Type: TypeAppsClipOffer, Flags: ClipImage, Seq: 7, Total: 300000}, "28000000090200000007000493e0"},
	{Frame{Type: TypeAppsClipGet, Flags: ClipImage, Seq: 7, From: 262144}, "29000000090200000007" + "00040000"},
	{Frame{Type: TypeAppsClipData, Seq: 7, Total: 3, From: 1, Bytes: []byte{8, 9}}, "2e0000000e0000000700000003000000010809"},
	{Frame{Type: TypeAppsClipData, Seq: 7}, "2e0000000c000000070000000000000000"},
}

func TestAppsFramesGolden(t *testing.T) {
	for _, g := range appsGolden {
		got := hex.EncodeToString(Encode(g.f))
		if got != g.hex {
			t.Errorf("Encode(%d) = %s, want %s", g.f.Type, got, g.hex)
		}
		raw, _ := hex.DecodeString(g.hex)
		frames, err := (&Decoder{}).Feed(raw)
		if err != nil || len(frames) != 1 {
			t.Fatalf("decode %s: %v %v", g.hex, frames, err)
		}
		if g.f.Bytes == nil && len(frames[0].Bytes) == 0 {
			frames[0].Bytes = nil
		}
		if !reflect.DeepEqual(frames[0], g.f) {
			t.Errorf("decode %s = %+v, want %+v", g.hex, frames[0], g.f)
		}
	}
}

func TestAppsFramesTooShort(t *testing.T) {
	for _, typ := range []Type{TypeAppsHello, TypeAppsWindow, TypeAppsWindowGone, TypeAppsSize, TypeAppsTile,
		TypeAppsFrameEnd, TypeAppsAck, TypeAppsPointer, TypeAppsFocus, TypeAppsClose, TypeAppsResize, TypeAppsAction,
		TypeAppsReady, TypeAppsScreen, TypeAppsHide, TypeAppsClipData} {
		if _, err := (&Decoder{}).Feed([]byte{byte(typ), 0, 0, 0, 1, 0}); err == nil {
			t.Errorf("type %d accepted a 1-byte payload", typ)
		}
	}
	// An app id longer than the payload.
	bad := Encode(Frame{Type: TypeAppsWindow, Window: 1, AppID: "abc"})
	bad = bad[:len(bad)-1]
	bad[4]--
	if _, err := (&Decoder{}).Feed(bad); err == nil {
		t.Error("APPS_WINDOW with a short app id accepted")
	}
}
