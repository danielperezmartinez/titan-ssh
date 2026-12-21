package drop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// client answers a Receiver's asks from items' contents, in pieces of size.
type client struct {
	t      *testing.T
	r      *Receiver
	data   map[uint16][]byte
	piece  int
	frames chan protocol.Frame
}

func newClient(t *testing.T, dir string, place Place) *client {
	c := &client{t: t, data: map[uint16][]byte{}, piece: 3, frames: make(chan protocol.Frame, 100)}
	c.r = NewReceiver(dir, func(f protocol.Frame) error {
		c.frames <- f
		return nil
	}, place)
	return c
}

// run feeds the receiver until it says the drop is done.
func (c *client) run() protocol.Frame {
	for {
		select {
		case f := <-c.frames:
			switch f.Type {
			case protocol.TypeAppsDropDone:
				return f
			case protocol.TypeAppsDropGet:
				b := c.data[f.Item][f.At:]
				b = b[:min(len(b), c.piece)]
				c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: f.Seq, Item: f.Item, At: f.At, Bytes: b})
			}
		case <-time.After(5 * time.Second):
			c.t.Fatal("the drop never ended")
		}
	}
}

func TestDropWritesTheFilesAndPlacesThem(t *testing.T) {
	dir := t.TempDir()
	var got Content
	var at [3]int
	c := newClient(t, dir, func(w uint32, x, y int, ct Content) (uint8, error) {
		got, at = ct, [3]int{int(w), x, y}
		return protocol.DropDone, nil
	})
	c.data[0] = []byte("hola ñ")
	c.data[2] = []byte("contenido del fichero")
	items := []protocol.DropItem{
		{Kind: protocol.DropText, Size: uint64(len(c.data[0]))},
		{Kind: protocol.DropFolder, Name: "carpeta"},
		{Kind: protocol.DropFile, Size: uint64(len(c.data[2])), Name: "carpeta/a b.txt"},
		{Kind: protocol.DropFile, Name: "vacío.txt"},
	}
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 5, Window: 7, X: 10, Y: 20, Items: items})
	done := c.run()
	if done.Seq != 5 || done.Action != protocol.DropDone {
		t.Fatalf("done %+v", done)
	}
	if at != [3]int{7, 10, 20} || !got.HasText || got.Text != "hola ñ" || got.Image != "" {
		t.Fatalf("placed %+v at %v", got, at)
	}
	if len(got.Paths) != 2 || filepath.Base(got.Paths[0]) != "carpeta" || filepath.Base(got.Paths[1]) != "vacío.txt" {
		t.Fatalf("paths %v", got.Paths)
	}
	b, err := os.ReadFile(filepath.Join(got.Paths[0], "a b.txt"))
	if err != nil || string(b) != "contenido del fichero" {
		t.Fatalf("file %q %v", b, err)
	}
	if uri := string(got.Data(MimeURIList)); !strings.Contains(uri, "/carpeta\r\n") || !strings.HasPrefix(uri, "file:///") {
		t.Fatalf("uri list %q", uri)
	}
	if fi, _ := os.Stat(filepath.Dir(got.Paths[0])); fi.Mode().Perm() != 0o700 {
		t.Fatalf("drop folder mode %v", fi.Mode())
	}
}

func TestDropOfOnePNGOffersTheImage(t *testing.T) {
	c := newClient(t, t.TempDir(), func(_ uint32, _, _ int, ct Content) (uint8, error) {
		if ct.Image == "" || string(ct.Data(MimePNG)) != "png" {
			t.Errorf("image %+v", ct)
		}
		return protocol.DropDone, nil
	})
	c.data[0] = []byte("png")
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 1, Items: []protocol.DropItem{{Kind: protocol.DropFile, Size: 3, Name: "Captura.PNG"}}})
	if f := c.run(); f.Action != protocol.DropDone {
		t.Fatalf("done %+v", f)
	}
}

func TestDropRefusesBadDrops(t *testing.T) {
	for name, items := range map[string][]protocol.DropItem{
		"outside":   {{Kind: protocol.DropFile, Size: 1, Name: "../x"}},
		"absolute":  {{Kind: protocol.DropFile, Size: 1, Name: "/etc/x"}},
		"backslash": {{Kind: protocol.DropFile, Size: 1, Name: `a\..\x`}},
		"too big":   {{Kind: protocol.DropFile, Size: protocol.MaxDrop, Name: "a"}, {Kind: protocol.DropFile, Size: 1, Name: "b"}},
		"two texts": {{Kind: protocol.DropText, Size: 1}, {Kind: protocol.DropText, Size: 1}},
		"empty":     {},
	} {
		dir := t.TempDir()
		c := newClient(t, dir, func(uint32, int, int, Content) (uint8, error) {
			t.Errorf("%s: placed", name)
			return 0, nil
		})
		c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 2, Items: items})
		if f := c.run(); f.Action != protocol.DropFailed {
			t.Errorf("%s: %+v", name, f)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("%s: left %d entries", name, len(entries))
		}
	}
}

func TestDropCancelTakesTheFilesAway(t *testing.T) {
	dir := t.TempDir()
	c := newClient(t, dir, func(uint32, int, int, Content) (uint8, error) {
		t.Error("placed")
		return 0, nil
	})
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 3, Items: []protocol.DropItem{{Kind: protocol.DropFile, Size: 10, Name: "a"}}})
	if f := <-c.frames; f.Type != protocol.TypeAppsDropGet {
		t.Fatalf("%+v", f)
	}
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: 3, Bytes: []byte("12345")})
	<-c.frames
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDropCancel, Seq: 3})
	if f := c.run(); f.Action != protocol.DropCancelled {
		t.Fatalf("%+v", f)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("left %d entries", len(entries))
	}
}

func TestDropOutOfOrderPieceFails(t *testing.T) {
	c := newClient(t, t.TempDir(), func(uint32, int, int, Content) (uint8, error) { return 0, nil })
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 4, Items: []protocol.DropItem{{Kind: protocol.DropFile, Size: 10, Name: "a"}}})
	<-c.frames
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: 4, At: 3, Bytes: []byte("x")})
	if f := c.run(); f.Action != protocol.DropFailed {
		t.Fatalf("%+v", f)
	}
}

func TestDropUnsupportedSavesToDownloads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	os.MkdirAll(filepath.Join(home, "cfg"), 0o755)
	os.WriteFile(filepath.Join(home, "cfg", "user-dirs.dirs"), []byte("XDG_DOWNLOAD_DIR=\"$HOME/Descargas\"\n"), 0o644)
	os.MkdirAll(filepath.Join(home, "Descargas"), 0o755)
	os.WriteFile(filepath.Join(home, "Descargas", "a.txt"), nil, 0o644)
	c := newClient(t, filepath.Join(home, "drops"), func(uint32, int, int, Content) (uint8, error) { return 0, ErrUnsupported })
	c.data[0] = []byte("abc")
	c.r.Handle(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 6, Items: []protocol.DropItem{{Kind: protocol.DropFile, Size: 3, Name: "a.txt"}}})
	f := c.run()
	want := filepath.Join(home, "Descargas")
	if f.Action != protocol.DropSaved || f.Reason != want {
		t.Fatalf("%+v", f)
	}
	if b, _ := os.ReadFile(filepath.Join(want, "a (2).txt")); string(b) != "abc" {
		t.Fatalf("saved %q", b)
	}
}

func TestDropCleanRemovesOldDrops(t *testing.T) {
	dir := t.TempDir()
	old, young := filepath.Join(dir, "old"), filepath.Join(dir, "young")
	os.Mkdir(old, 0o700)
	os.Mkdir(young, 0o700)
	past := time.Now().Add(-25 * time.Hour)
	os.Chtimes(old, past, past)
	clean(dir, time.Now().Add(-keepFor))
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old drop kept")
	}
	if _, err := os.Stat(young); err != nil {
		t.Fatal("young drop removed")
	}
}
