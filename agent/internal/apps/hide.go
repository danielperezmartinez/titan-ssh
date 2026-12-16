package apps

import (
	"strings"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// A client can keep the windows of some of its published apps off the host's
// monitors (APPS_HIDE, ADR-0037): the agent holds them on a screen nobody
// sees, the new ones too, while the session lasts. A key of the host brings
// them all to the monitors, and hides them again, for who sits at it.

// Hider is a Backend that can hide windows.
type Hider interface {
	Screener
	// Hide moves the window, at the size it has, to a screen nobody sees of
	// at least w×h pixels. Unplace puts it back.
	Hide(id string, w, h int) error
	// Evict brings a window that opened on that screen to a monitor.
	Evict(id string) error
	// HostKey takes the key of the host that shows and hides the windows:
	// pressed is called on each press, until the backend closes.
	HostKey(pressed func()) error
}

// NoticeHideFailed tells that a window stays on the host's monitor.
const NoticeHideFailed = "E_APP_HIDE"

// hiding is what the client asked to hide.
type hiding struct {
	apps []App
	w, h int
	// shown: the host's key brought the windows back for now.
	shown bool
	// keyed: the host's key was asked for.
	keyed bool
}

// onHide takes an APPS_HIDE.
func (s *server) onHide(f protocol.Frame) {
	b, ok := s.b.(Hider)
	if !ok {
		return
	}
	catalog := s.b.Catalog()
	var hide []App
	for _, id := range strings.Split(string(f.Bytes), "\n") {
		if id = strings.TrimSpace(id); id != "" {
			hide = append(hide, findApp(catalog, id))
		}
	}
	s.mu.Lock()
	s.hide.apps, s.hide.w, s.hide.h = hide, f.Width, f.Height
	s.hide.shown = f.Flags&protocol.HideShown != 0
	key := len(hide) > 0 && !s.hide.keyed
	if key {
		s.hide.keyed = true
	}
	s.mu.Unlock()
	poke(s.resync)
	if key {
		// Off the reader: it waits for the host's shortcut service.
		go func() {
			if err := b.HostKey(s.hostKey); err != nil {
				debugf("apps: no host key for hidden windows: %v", err)
			}
		}()
	}
}

// hostKey shows every hidden window on the monitors, or hides them again.
func (s *server) hostKey() {
	s.mu.Lock()
	if len(s.hide.apps) == 0 {
		s.mu.Unlock()
		return
	}
	s.hide.shown = !s.hide.shown
	f := protocol.Frame{Type: protocol.TypeAppsShown}
	if s.hide.shown {
		f.Flags = 1
	}
	s.mu.Unlock()
	if err := s.out.emit(f); err != nil {
		s.fail(err)
	}
	poke(s.resync)
}

// hideOrders is what to do for the windows to be where the client wants
// them. A window is moved only when that changes: the host's user, or
// another session, may have taken it elsewhere. Called under s.mu.
func (s *server) hideOrders() []screenOrder {
	var out []screenOrder
	for id, sv := range s.windows {
		want := false
		if !s.hide.shown {
			for _, a := range s.hide.apps {
				want = want || a.Matches(sv.win.AppID, sv.win.Resource)
			}
		}
		if want == sv.hidden {
			continue
		}
		sv.hidden = want
		if want {
			out = append(out, screenOrder{id: id, hide: true, w: s.hide.w, h: s.hide.h})
		} else {
			out = append(out, screenOrder{id: id})
		}
	}
	return out
}

func findApp(catalog []App, id string) App {
	for _, a := range catalog {
		if a.ID == id {
			return a
		}
	}
	return App{ID: id}
}
