package drop

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

func TestOfferFilesFoldersAndText(t *testing.T) {
	dir := t.TempDir()
	tree := filepath.Join(dir, "carpeta")
	if err := os.MkdirAll(filepath.Join(tree, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	big := bytes.Repeat([]byte("x"), protocol.ClipPiece+10)
	mustWrite(t, filepath.Join(tree, "sub", "b.bin"), big)
	mustWrite(t, filepath.Join(dir, "a.txt"), []byte("uno"))
	list := FileURI(filepath.Join(dir, "a.txt")) + "\r\n# comment\r\n" + FileURI(tree) + "\r\nhttps://example.com/x\r\n"
	o, err := NewOffer(map[string][]byte{UriList: []byte(list), "text/plain": []byte("hola")})
	if err != nil {
		t.Fatal(err)
	}
	want := []protocol.DropItem{
		{Kind: protocol.DropFile, Size: 3, Name: "a.txt"},
		{Kind: protocol.DropFolder, Name: "carpeta"},
		{Kind: protocol.DropFolder, Name: "carpeta/sub"},
		{Kind: protocol.DropFile, Size: uint64(len(big)), Name: "carpeta/sub/b.bin"},
		{Kind: protocol.DropText, Size: 4},
	}
	got := o.Items()
	if len(got) != len(want) {
		t.Fatalf("items %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("item %d: %+v, want %+v", i, got[i], want[i])
		}
	}

	var sent []protocol.Frame
	s := NewOffers(func(f protocol.Frame) error { sent = append(sent, f); return nil })
	id := protocol.DragOutID | 7
	if err := s.Add(id, o); err != nil {
		t.Fatal(err)
	}
	if sent[0].Type != protocol.TypeAppsDragOffer || len(sent[0].Items) != 5 {
		t.Fatalf("offer %+v", sent[0])
	}
	var read []byte
	for len(read) < len(big) {
		if !s.Handle(protocol.Frame{Type: protocol.TypeAppsDropGet, Seq: id, Item: 3, At: uint64(len(read))}) {
			t.Fatal("not handled")
		}
		piece := sent[len(sent)-1]
		if len(piece.Bytes) == 0 || len(piece.Bytes) > protocol.ClipPiece {
			t.Fatalf("piece of %d", len(piece.Bytes))
		}
		read = append(read, piece.Bytes...)
	}
	if !bytes.Equal(read, big) {
		t.Fatal("file bytes differ")
	}
	s.Handle(protocol.Frame{Type: protocol.TypeAppsDropGet, Seq: id, Item: 4})
	if string(sent[len(sent)-1].Bytes) != "hola" {
		t.Fatalf("text %q", sent[len(sent)-1].Bytes)
	}
	// A drop of the client's own is not this one's; a given-up offer has no bytes.
	if s.Handle(protocol.Frame{Type: protocol.TypeAppsDropGet, Seq: 7}) {
		t.Fatal("took a client drop's frame")
	}
	s.Handle(protocol.Frame{Type: protocol.TypeAppsDropCancel, Seq: id})
	s.Handle(protocol.Frame{Type: protocol.TypeAppsDropGet, Seq: id, Item: 0})
	if len(sent[len(sent)-1].Bytes) != 0 {
		t.Fatal("cancelled offer still read")
	}
}

func TestOfferImageOnlyWithoutFiles(t *testing.T) {
	o, err := NewOffer(map[string][]byte{"image/png": []byte("\x89PNG")})
	if err != nil {
		t.Fatal(err)
	}
	if it := o.Items(); len(it) != 1 || it[0].Name != "imagen.png" || it[0].Size != 4 {
		t.Fatalf("items %+v", it)
	}
	w := Wanted([]string{"text/plain", "image/png", "UTF8_STRING", "x-special/gnome-copied-files", UriList})
	if len(w) != 3 || w[0] != UriList || w[1] != "image/png" || w[2] != "UTF8_STRING" {
		t.Fatalf("wanted %v", w)
	}
}

func mustWrite(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
