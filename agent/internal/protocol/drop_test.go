package protocol

import (
	"encoding/hex"
	"reflect"
	"testing"
)

// The wire bytes of each drop frame. The Kotlin codec's test checks the same
// hex strings.
var dropGolden = []struct {
	f   Frame
	hex string
}{
	{Frame{Type: TypeAppsDrop, Seq: 1, Window: 7, X: 300, Y: 2, Items: []DropItem{
		{Kind: DropText, Size: 3},
		{Kind: DropFile, Size: 5, Name: "a/b"},
	}}, "3c00000027" + "00000001" + "00000007" + "012c" + "0002" + "0002" +
		"01" + "0000000000000003" + "0000" +
		"02" + "0000000000000005" + "0003" + "612f62"},
	{Frame{Type: TypeAppsDropGet, Seq: 1, Item: 2, At: 65536}, "3d0000000e" + "00000001" + "0002" + "0000000000010000"},
	{Frame{Type: TypeAppsDropData, Seq: 1, Item: 0, At: 0, Bytes: []byte("hi")}, "3e00000010" + "00000001" + "0000" + "0000000000000000" + "6869"},
	{Frame{Type: TypeAppsDropDone, Seq: 1, Action: DropSaved, Reason: "/d"}, "3f00000007" + "00000001" + "02" + "2f64"},
	{Frame{Type: TypeAppsDropCancel, Seq: 9}, "4000000004" + "00000009"},
	{Frame{Type: TypeAppsDragOut, Seq: DragOutID | 1}, "4100000004" + "80000001"},
	{Frame{Type: TypeAppsDragOffer, Seq: DragOutID | 1, Items: []DropItem{{Kind: DropText, Size: 2}}}, "4200000019" + "80000001" + "00000000" + "0000" + "0000" + "0001" + "01" + "0000000000000002" + "0000"},
}

func TestDropFramesGolden(t *testing.T) {
	for _, g := range dropGolden {
		got := hex.EncodeToString(Encode(g.f))
		if got != g.hex {
			t.Errorf("%v: encoded %s, want %s", g.f.Type, got, g.hex)
			continue
		}
		b, _ := hex.DecodeString(g.hex)
		f, err := decodePayload(g.f.Type, b[headerSize:])
		if err != nil {
			t.Fatalf("%v: %v", g.f.Type, err)
		}
		if g.f.Items != nil || f.Items != nil {
			if !reflect.DeepEqual(f.Items, g.f.Items) {
				t.Errorf("%v: items %+v, want %+v", g.f.Type, f.Items, g.f.Items)
			}
		}
		g.f.Items, f.Items = nil, nil
		if g.f.Bytes == nil && len(f.Bytes) == 0 {
			f.Bytes = nil
		}
		if !reflect.DeepEqual(f, g.f) {
			t.Errorf("%v: decoded %+v, want %+v", g.f.Type, f, g.f)
		}
	}
}

func TestDropFramesTooShort(t *testing.T) {
	for _, g := range dropGolden {
		b, _ := hex.DecodeString(g.hex)
		p := b[headerSize:]
		if _, err := decodePayload(g.f.Type, p[:len(p)-1]); err == nil && (g.f.Type == TypeAppsDrop || g.f.Type == TypeAppsDragOffer) {
			t.Errorf("%v: a cut item list decoded", g.f.Type)
		}
		if _, err := decodePayload(g.f.Type, p[:3]); err == nil {
			t.Errorf("%v: 3 bytes decoded", g.f.Type)
		}
	}
}
