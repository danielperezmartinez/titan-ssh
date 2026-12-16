package apps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/kwin"
)

// screenSize is a screen's size in logical pixels, and its scale.
type screenSize struct {
	w, h  int
	scale float64
}

// fits tells whether a window of w×h at scale can use it: the keyboard of
// the phone only makes it shorter.
func (s screenSize) fits(w, h int, scale float64) bool {
	return s.w == w && s.h >= h && s.scale == scale
}

// home is where a placed window was; empty for one that opened on the screen.
type home struct {
	at        kwin.Rect
	maximized bool
	moved     time.Time // when it was taken from there
}

// movedSettle is how long KWin may take to report a moved window in place.
const movedSettle = time.Second

// screenNames are the names of the screen nobody sees. KWin remembers each
// one, so they are always the same few: a new size needs a new screen while
// the old one still has the windows, and a phone and a computer may be
// connected at once.
var screenNames = [4]string{screenPrefix + "1", screenPrefix + "2", screenPrefix + "3", screenPrefix + "4"}

const screenPrefix = "titan-ssh-"

const placeTimeout = 6 * time.Second

func (k *KDE) Place(id string, w, h int, scale float64) error {
	if k.bus == nil {
		return errors.New("no session bus to move windows")
	}
	k.screenMu.Lock()
	defer k.screenMu.Unlock()
	win, ok := k.kw.Window(id)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), placeTimeout)
	defer cancel()
	if _, ok := k.placed[id]; !ok {
		k.placed[id] = home{at: win.Geometry, maximized: win.State&kwin.StateMaximized != 0, moved: time.Now()}
	}
	if k.screen == nil || !k.screenAt.fits(w, h, scale) {
		if err := k.newScreen(ctx, screenSize{w, h, scale}); err != nil {
			if k.screen == nil {
				delete(k.placed, id)
			}
			return err
		}
	}
	return k.put(ctx, win, w, h)
}

// newScreen replaces the screen by one of size s, with the windows of the
// old one.
func (k *KDE) newScreen(ctx context.Context, s screenSize) error {
	taken := map[string]bool{}
	for _, n := range k.kw.ScreenNames() {
		taken[n] = true
	}
	name := ""
	for _, n := range screenNames {
		if !taken[n] {
			name = n
			break
		}
	}
	if name == "" {
		return errors.New("other sessions have their screens here already")
	}
	before := k.kw.Windows()
	screen, err := k.kw.AddScreen(ctx, name, s.w, s.h, s.scale)
	if err != nil {
		return err
	}
	debugf("apps: screen %s %dx%d at %v in %v", name, s.w, s.h, s.scale, screen.Rect())
	old := k.screen
	k.screen, k.screenAt = screen, s
	if old == nil {
		k.settle(ctx, before, nil)
		return nil
	}
	on := old.Rect()
	var mine []string
	for _, win := range before {
		if _, ok := k.placed[win.UUID]; ok && centerIn(win.Client, on) {
			mine = append(mine, win.UUID)
		}
	}
	k.settle(ctx, before, mine)
	old.Close()
	k.settle(ctx, before, mine)
	return nil
}

// settle undoes what KWin does on its own when a screen comes or goes: it
// takes each window to where it was the last time the desktop had those same
// screens, so a window of the host's user could end where nobody sees it. The
// windows in mine go to the screen; the rest, where they were before.
func (k *KDE) settle(ctx context.Context, before []kwin.Window, mine []string) {
	if err := k.kw.Sync(); err != nil {
		return
	}
	for _, was := range before {
		win, ok := k.kw.Window(was.UUID)
		if !ok {
			continue
		}
		if slices.Contains(mine, was.UUID) {
			if !k.onScreen(win) {
				_ = k.put(ctx, win, min(was.Client.W, k.screenAt.w), min(was.Client.H, k.screenAt.h))
			}
		} else if k.onScreen(win) {
			debugf("apps: KWin took %s to the hidden screen: back to %v", win.AppID, was.Geometry)
			_ = kwin.SetGeometry(ctx, k.bus, k.stateDir, was.UUID, was.Geometry)
		}
	}
	_ = k.kw.Sync()
}

// put gives win a client area of w×h that starts at the corner of the
// screen: its decoration, which the client does not show, is off it.
func (k *KDE) put(ctx context.Context, win kwin.Window, w, h int) error {
	r := kwin.FrameFor(win, w, h)
	at := k.screen.Rect()
	if at.W == 0 {
		return errors.New("the screen is gone")
	}
	r.X = at.X - (win.Client.X - win.Geometry.X)
	r.Y = at.Y - (win.Client.Y - win.Geometry.Y)
	if win.Geometry == r {
		return nil
	}
	if win.State&kwin.StateMaximized != 0 {
		if err := kwin.SetMaximized(ctx, k.bus, k.stateDir, win.UUID, false); err != nil {
			return err
		}
	}
	return kwin.SetGeometry(ctx, k.bus, k.stateDir, win.UUID, r)
}

func (k *KDE) Unplace(id string) error {
	k.screenMu.Lock()
	defer k.screenMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), placeTimeout)
	defer cancel()
	return k.unplace(ctx, id)
}

// unplace puts a window back, and takes the screen away after the last one.
// Called under screenMu.
func (k *KDE) unplace(ctx context.Context, id string) error {
	h, ok := k.placed[id]
	if !ok {
		return nil
	}
	delete(k.placed, id)
	var err error
	win, open := k.kw.Window(id)
	// Somebody took it from here meanwhile, at the host or from another
	// device: it stays where they put it.
	if open && (k.onScreen(win) || time.Since(h.moved) < movedSettle) {
		if at, ok := k.backTo(h, win); ok {
			err = kwin.SetGeometry(ctx, k.bus, k.stateDir, id, at)
		}
		if err == nil && h.maximized {
			err = kwin.SetMaximized(ctx, k.bus, k.stateDir, id, true)
		}
		if err != nil {
			err = fmt.Errorf("window %s: %w", id, err)
		}
	}
	k.closeUnused()
	return err
}

// closeUnused takes the screen away once no window is on it.
func (k *KDE) closeUnused() {
	if len(k.placed) == 0 && k.screen != nil {
		k.screen.Close()
		k.screen = nil
	}
}

// unplaceAll puts every window back: the session ends. If the agent is
// killed instead, KWin does it when the screen goes.
func (k *KDE) unplaceAll() {
	k.screenMu.Lock()
	defer k.screenMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for id := range k.placed {
		if err := k.unplace(ctx, id); err != nil {
			debugf("apps: %v", err)
		}
	}
}
