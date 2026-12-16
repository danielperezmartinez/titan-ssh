package apps

import (
	"fmt"
	"strings"
	"testing"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

type hideBackend struct {
	shareBackend
	press func()
}

func (b *hideBackend) Hide(id string, w, h int) error {
	b.call(fmt.Sprintf("hide %s %d %d", id, w, h))
	return nil
}
func (b *hideBackend) Evict(id string) error { b.call("evict " + id); return nil }
func (b *hideBackend) HostKey(pressed func()) error {
	b.smu.Lock()
	b.press = pressed
	b.smu.Unlock()
	b.call("key")
	return nil
}

func (b *hideBackend) count(call string) int {
	n := 0
	for _, c := range strings.Split(b.log(), "; ") {
		if c == call {
			n++
		}
	}
	return n
}

func TestHiddenAppsAndTheHostKey(t *testing.T) {
	b := &hideBackend{shareBackend: shareBackend{fakeBackend: newFakeBackend(konsole, dolphin)}}
	c := startSession(t, b, "org.kde.konsole")
	c.until(protocol.TypeAppsWindow, nil)
	// A window the client does not show must not stay where nobody sees it.
	eventually(t, "evicted", func() bool { return b.count("evict "+dolphin.ID) > 0 })
	hide := protocol.Frame{Type: protocol.TypeAppsHide, Width: 1920, Height: 1080, Bytes: []byte("org.kde.konsole")}
	c.send(hide)
	eventually(t, "hidden", func() bool { return b.count("hide k1 1920 1080") == 1 && b.count("key") == 1 })
	// A window that opens later is hidden without asking again.
	second := konsole
	second.ID = "k9"
	b.mu.Lock()
	b.windows = append(b.windows, second)
	b.caps["k9"] = b.caps["k1"]
	b.mu.Unlock()
	b.changed <- struct{}{}
	eventually(t, "new window hidden", func() bool { return b.count("hide k9 1920 1080") == 1 })

	b.press()
	if f := c.until(protocol.TypeAppsShown, nil); f.Flags != 1 {
		t.Fatalf("shown = %+v", f)
	}
	eventually(t, "back on the monitor", func() bool { return b.count("unplace k1") == 1 && b.count("unplace k9") == 1 })
	b.press()
	if f := c.until(protocol.TypeAppsShown, nil); f.Flags != 0 {
		t.Fatalf("shown = %+v", f)
	}
	eventually(t, "hidden again", func() bool { return b.count("hide k1 1920 1080") == 2 })

	// The client shows them, and then the host's key has nothing to do.
	hide.Bytes = nil
	c.send(hide)
	eventually(t, "shown by the client", func() bool { return b.count("unplace k1") == 2 })
	b.press()
	c.none(protocol.TypeAppsShown, 50*1000*1000)
	if b.count("key") != 1 {
		t.Errorf("calls: %s", b.log())
	}
}

func TestHiddenAppsStayShownAfterADrop(t *testing.T) {
	b := &hideBackend{shareBackend: shareBackend{fakeBackend: newFakeBackend(konsole)}}
	c := startSession(t, b, "org.kde.konsole")
	c.until(protocol.TypeAppsWindow, nil)
	c.send(protocol.Frame{Type: protocol.TypeAppsHide, Width: 1920, Height: 1080, Flags: protocol.HideShown, Bytes: []byte("org.kde.konsole")})
	eventually(t, "key", func() bool { return b.count("key") == 1 })
	b.press()
	if f := c.until(protocol.TypeAppsShown, nil); f.Flags != 0 {
		t.Fatalf("shown = %+v", f)
	}
	eventually(t, "hidden", func() bool { return b.count("hide k1 1920 1080") == 1 })
	if b.count("unplace k1") != 0 {
		t.Errorf("calls: %s", b.log())
	}
}
