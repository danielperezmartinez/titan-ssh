package apps

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/drop"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// dropBackend is a fakeBackend that records the drops it lets go.
type dropBackend struct {
	*fakeBackend
	mu    sync.Mutex
	at    [2]int
	files []string
}

func (b *dropBackend) Drop(x, y int, c drop.Content) (uint8, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.at = [2]int{x, y}
	for _, p := range c.Paths {
		data, _ := os.ReadFile(p)
		b.files = append(b.files, filepath.Base(p)+"="+string(data))
	}
	return protocol.DropDone, nil
}

func TestDropGoesToTheWindowsPoint(t *testing.T) {
	b := &dropBackend{fakeBackend: newFakeBackend(konsole)}
	c := startSessionWith(t, b, Options{DropDir: t.TempDir()}, "org.kde.konsole")
	win := c.until(protocol.TypeAppsWindow, nil).Window
	c.until(protocol.TypeAppsFrameEnd, nil)
	hello(c, protocol.AppsVersion, protocol.AppsDrop)
	c.until(protocol.TypeAppsReady, func(f protocol.Frame) bool { return f.Flags&protocol.AppsReadyDrop != 0 })

	c.send(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 1, Window: win, X: 10, Y: 40,
		Items: []protocol.DropItem{{Kind: protocol.DropFile, Size: 4, Name: "a.txt"}}})
	get := c.until(protocol.TypeAppsDropGet, nil)
	if get.Seq != 1 || get.Item != 0 || get.At != 0 {
		t.Fatalf("get %+v", get)
	}
	c.send(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: 1, Bytes: []byte("hola")})
	if f := c.until(protocol.TypeAppsDropDone, nil); f.Action != protocol.DropDone {
		t.Fatalf("done %+v", f)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.at != [2]int{110, 90} || len(b.files) != 1 || b.files[0] != "a.txt=hola" {
		t.Fatalf("dropped %v at %v", b.files, b.at)
	}
}

func TestDropOutsideTheWindowIsRefused(t *testing.T) {
	b := &dropBackend{fakeBackend: newFakeBackend(konsole)}
	c := startSessionWith(t, b, Options{DropDir: t.TempDir()}, "org.kde.konsole")
	win := c.until(protocol.TypeAppsWindow, nil).Window
	c.until(protocol.TypeAppsFrameEnd, nil)
	hello(c, protocol.AppsVersion, protocol.AppsDrop)
	c.until(protocol.TypeAppsReady, func(f protocol.Frame) bool { return f.Flags&protocol.AppsReadyDrop != 0 })
	// On the host's title bar: not the app's.
	c.send(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 2, Window: win, X: 10, Y: 5,
		Items: []protocol.DropItem{{Kind: protocol.DropText, Size: 1}}})
	c.until(protocol.TypeAppsDropGet, nil)
	c.send(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: 2, Bytes: []byte("x")})
	if f := c.until(protocol.TypeAppsDropDone, nil); f.Action != protocol.DropRefused {
		t.Fatalf("done %+v", f)
	}
}

func TestNoDropWithoutABackendThatDropsSavesFiles(t *testing.T) {
	// A backend without Dropper still takes drops: the files go to the
	// downloads folder.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "none"))
	c := startSessionWith(t, newFakeBackend(konsole), Options{DropDir: filepath.Join(home, "drops")}, "org.kde.konsole")
	win := c.until(protocol.TypeAppsWindow, nil).Window
	c.until(protocol.TypeAppsFrameEnd, nil)
	hello(c, protocol.AppsVersion, protocol.AppsDrop)
	c.until(protocol.TypeAppsReady, func(f protocol.Frame) bool { return f.Flags&protocol.AppsReadyDrop != 0 })
	c.send(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 3, Window: win, X: 10, Y: 40,
		Items: []protocol.DropItem{{Kind: protocol.DropFile, Size: 1, Name: "b.txt"}}})
	c.until(protocol.TypeAppsDropGet, nil)
	c.send(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: 3, Bytes: []byte("y")})
	f := c.until(protocol.TypeAppsDropDone, nil)
	if f.Action != protocol.DropSaved || f.Reason != filepath.Join(home, "Downloads") {
		t.Fatalf("done %+v", f)
	}
	if _, err := os.Stat(filepath.Join(home, "Downloads", "b.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestNoDropWithoutTheFlagOrAFolder(t *testing.T) {
	c := startSessionWith(t, newFakeBackend(konsole), Options{}, "org.kde.konsole")
	hello(c, protocol.AppsVersion, protocol.AppsDrop)
	c.until(protocol.TypeAppsReady, nil)
	if f := c.until(protocol.TypeAppsReady, nil); f.Flags&protocol.AppsReadyDrop != 0 {
		t.Fatalf("ready %+v", f)
	}
	c.until(protocol.TypeAppsFrameEnd, nil)
}
