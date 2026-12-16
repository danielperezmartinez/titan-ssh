package apps

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/kwin"
)

// hostShortcut shows the hidden windows on the monitors, and hides them again.
var hostShortcut = kwin.Shortcut{
	ComponentID: "titan-ssh", Component: "titan-ssh",
	ID: "toggle-hidden-windows", Name: "Mostrar u ocultar las ventanas que se usan desde otro equipo",
	Key: kwin.QtCtrl | kwin.QtAlt | kwin.QtShift | 'H',
}

func (k *KDE) HostKey(pressed func()) error {
	if k.bus == nil {
		return errors.New("no session bus")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	release, err := kwin.GrabShortcut(ctx, k.bus, hostShortcut, pressed)
	if err != nil {
		return err
	}
	k.screenMu.Lock()
	defer k.screenMu.Unlock()
	k.releaseKey = release
	return nil
}

func (k *KDE) Hide(id string, w, h int) error {
	if k.bus == nil {
		return errors.New("no session bus to move windows")
	}
	k.screenMu.Lock()
	defer k.screenMu.Unlock()
	win, ok := k.kw.Window(id)
	if !ok {
		return nil
	}
	if _, ok := k.placed[id]; ok {
		return nil
	}
	if k.onScreen(win) {
		// It opened there, as a dialog of a hidden window does: nowhere to go back to.
		k.placed[id] = home{}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), placeTimeout)
	defer cancel()
	h0 := home{at: win.Geometry, maximized: win.State&kwin.StateMaximized != 0, moved: time.Now()}
	scale := k.screenAt.scale
	if k.screen == nil {
		// Its monitor's, so it looks the same.
		scale = k.kw.ScaleOf(win.Geometry)
	}
	if err := k.makeRoom(ctx, logicalUp(w, scale), logicalUp(h, scale), win, scale); err != nil {
		return err
	}
	if now, ok := k.kw.Window(id); ok {
		win = now
	}
	k.placed[id] = h0
	if err := k.put(ctx, win, win.Client.W, win.Client.H); err != nil {
		delete(k.placed, id)
		k.closeUnused()
		return err
	}
	debugf("apps: hid %s in %v", win.AppID, time.Since(k.placed[id].moved).Round(time.Millisecond))
	return nil
}

// makeRoom has a screen of at least w×h logical pixels, where the client
// area of win fits too.
func (k *KDE) makeRoom(ctx context.Context, w, h int, win kwin.Window, scale float64) error {
	// With its title bar, so that KWin keeps none of it out.
	need := screenSize{max(w, win.Client.W), max(h, win.Client.H) + max(win.Geometry.H-win.Client.H, 0), scale}
	if k.screen != nil {
		if k.screenAt.w >= need.w && k.screenAt.h >= need.h {
			return nil
		}
		need.w, need.h = max(need.w, k.screenAt.w), max(need.h, k.screenAt.h)
	}
	return k.newScreen(ctx, need)
}

func logicalUp(v int, scale float64) int { return int(math.Ceil(float64(v) / scale)) }

func (k *KDE) Evict(id string) error {
	k.screenMu.Lock()
	defer k.screenMu.Unlock()
	win, ok := k.kw.Window(id)
	if !ok || k.bus == nil || !k.onScreen(win) || win.State&kwin.StateSkipTaskbar != 0 || win.AppID == "org.kde.plasmashell" {
		return nil
	}
	at, ok := k.onMonitor(win.Geometry)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), placeTimeout)
	defer cancel()
	return kwin.SetGeometry(ctx, k.bus, k.stateDir, id, at)
}

// onScreen tells whether win is on the screen nobody sees. Under screenMu.
func (k *KDE) onScreen(win kwin.Window) bool {
	if k.screen == nil {
		return false
	}
	return centerIn(win.Client, k.screen.Rect())
}

func centerIn(r, in kwin.Rect) bool {
	return inside(r.X+r.W/2, r.Y+r.H/2, Rect(in))
}

// onMonitor is r in the middle of the first monitor, no bigger than it.
func (k *KDE) onMonitor(r kwin.Rect) (kwin.Rect, bool) {
	ms := k.kw.Monitors(screenPrefix)
	if len(ms) == 0 {
		return r, false
	}
	m := ms[0]
	r.W, r.H = min(r.W, m.W), min(r.H, m.H)
	r.X, r.Y = m.X+(m.W-r.W)/2, m.Y+(m.H-r.H)/2
	return r, true
}

// backTo is where win goes when it leaves the screen nobody sees: where it
// was, if that is still on a screen.
func (k *KDE) backTo(h home, win kwin.Window) (kwin.Rect, bool) {
	if h.at.W > 0 {
		for _, s := range k.kw.Screens() {
			if centerIn(h.at, s) {
				return h.at, true
			}
		}
		return k.onMonitor(h.at)
	}
	return k.onMonitor(win.Geometry)
}
