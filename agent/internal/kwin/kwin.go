//go:build linux

// Package kwin is the remote apps backend for KDE Plasma on Wayland
// (ADR-0034 §3): the windows KWin reports through
// org_kde_plasma_window_management, a PipeWire stream per window through
// zkde_screencast_unstable_v1, input through org_kde_kwin_fake_input, and
// moving and resizing through a KWin script loaded over D-Bus. It speaks
// these protocols with the agent's own Wayland client; no cgo.
package kwin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

// ErrUnsupported reports a compositor that is not KWin, or a KWin without
// the protocols this backend needs.
var ErrUnsupported = errors.New("kwin: the compositor does not offer the KDE window protocols")

// Interface names.
const (
	ifaceWindowManagement = "org_kde_plasma_window_management"
	ifaceScreencast       = "zkde_screencast_unstable_v1"
	ifaceFakeInput        = "org_kde_kwin_fake_input"
)

// Window states (org_kde_plasma_window_management.state).
const (
	StateActive      = 0x1
	StateMinimized   = 0x2
	StateMaximized   = 0x4
	StateSkipTaskbar = 0x1000
)

// Rect is a rectangle in the compositor's logical coordinates.
type Rect struct{ X, Y, W, H int }

// Window is a window as KWin reports it.
type Window struct {
	UUID     string
	Title    string
	AppID    string
	Resource string
	PID      uint32
	State    uint32
	// Geometry is the window with its decoration; Client without it.
	Geometry, Client Rect
	// Bare tells that KWin puts no decoration on it: the app draws its own
	// title bar, or has none. False when KWin does not say (before v18).
	Bare bool
	// Parent is the UUID of the window this one is a transient of, if any.
	Parent string
}

// Active reports whether the window has the focus.
func (w Window) Active() bool { return w.State&StateActive != 0 }

type window struct {
	Window
	obj       uint32
	parentObj uint32
	ready     bool
}

// Conn is a connection to KWin with the three protocols bound.
type Conn struct {
	wl   *wayland.Conn
	path string // its socket
	wm   uint32
	sc   uint32
	fi   uint32
	// scVersion is the version of the screencast protocol.
	scVersion uint32
	// outs are the monitors, to tell where the pointer can reach.
	outs *wayland.Outputs

	mu      sync.Mutex
	windows map[uint32]*window // by object id
	changed chan struct{}
}

// Dial connects to the compositor at socket and binds the protocols. It
// returns once KWin has reported every window.
func Dial(socket string) (*Conn, error) {
	wl, err := wayland.Dial(socket)
	if err != nil {
		return nil, err
	}
	c := &Conn{wl: wl, path: socket, windows: map[uint32]*window{}, changed: make(chan struct{}, 1)}
	ok := false
	defer func() {
		if !ok {
			wl.Close()
		}
	}()
	wmG, has1 := wl.Find(ifaceWindowManagement)
	scG, has2 := wl.Find(ifaceScreencast)
	fiG, has3 := wl.Find(ifaceFakeInput)
	if !has1 || !has2 || !has3 || wmG.Version < 16 {
		return nil, ErrUnsupported
	}
	if c.wm, _, err = wl.Bind(wmG, 18, c.managerEvent); err != nil {
		return nil, err
	}
	if c.sc, c.scVersion, err = wl.Bind(scG, 2, func(uint16, *wayland.Message) {}); err != nil {
		return nil, err
	}
	if c.fi, _, err = wl.Bind(fiG, 6, func(uint16, *wayland.Message) {}); err != nil {
		return nil, err
	}
	if err := wl.Request(c.fi, 0, "titan-ssh", "remote apps"); err != nil { // authenticate
		return nil, err
	}
	if c.outs, err = wayland.WatchOutputs(wl, nil); err != nil {
		return nil, err
	}
	// The windows come in the first roundtrip; their properties in the next.
	for i := 0; i < 3; i++ {
		if err := wl.Roundtrip(); err != nil {
			return nil, err
		}
	}
	ok = true
	return c, nil
}

// Close ends the connection.
func (c *Conn) Close() error { return c.wl.Close() }

// Clipboard shares the desktop's clipboard: see wayland.NewClipboard. What
// is copied and typed through the same connection keeps its order.
func (c *Conn) Clipboard(limit int, want func() bool, got func(text string, whole bool)) (*wayland.Clipboard, error) {
	return wayland.NewClipboard(c.wl, limit, want, got)
}

// Screens are the monitors' places in the desktop, in logical pixels.
func (c *Conn) Screens() []Rect { return c.screens(func(string) bool { return true }) }

// Monitors are the screens but for those AddScreen made with a name that
// starts with prefix, this connection's and any other's.
func (c *Conn) Monitors(prefix string) []Rect {
	return c.screens(func(name string) bool { return !strings.HasPrefix(name, screenPrefix+prefix) })
}

func (c *Conn) screens(want func(name string) bool) []Rect {
	outs, _ := c.outs.List()
	rs := make([]Rect, 0, len(outs))
	for _, o := range outs {
		if !want(o.Name) {
			continue
		}
		l := o.Logical
		if l.Dx() > 0 && l.Dy() > 0 {
			rs = append(rs, Rect{X: l.Min.X, Y: l.Min.Y, W: l.Dx(), H: l.Dy()})
		}
	}
	return rs
}

// Sync waits until KWin has told everything up to now.
func (c *Conn) Sync() error { return c.wl.Roundtrip() }

// Done is closed when the connection ends.
func (c *Conn) Done() <-chan struct{} { return c.wl.Done() }

// Err is why the connection ended.
func (c *Conn) Err() error { return c.wl.Err() }

// Changed signals (coalesced) that some window appeared, changed or went.
func (c *Conn) Changed() <-chan struct{} { return c.changed }

func (c *Conn) poke() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

func (c *Conn) managerEvent(op uint16, m *wayland.Message) {
	if op != 4 { // window_with_uuid
		return
	}
	m.Uint()
	uuid := m.String()
	w := &window{Window: Window{UUID: uuid}}
	id, err := c.wl.Create(func(op uint16, m *wayland.Message) { c.windowEvent(w, op, m) },
		c.wm, 2, wayland.New{}, uuid) // get_window_by_uuid
	if err != nil {
		return
	}
	c.mu.Lock()
	w.obj = id
	c.windows[id] = w
	c.mu.Unlock()
}

func (c *Conn) windowEvent(w *window, op uint16, m *wayland.Message) {
	c.mu.Lock()
	notify := w.ready
	switch op {
	case 0:
		w.Title = m.String()
	case 1:
		w.AppID = m.String()
	case 2:
		w.State = m.Uint()
	case 5: // unmapped
		delete(c.windows, w.obj)
		notify = true
	case 6: // initial_state
		w.ready, notify = true, true
	case 7:
		w.parentObj = m.Uint()
	case 8:
		w.Geometry = Rect{int(m.Int()), int(m.Int()), int(m.Uint()), int(m.Uint())}
	case 10:
		w.PID = m.Uint()
	case 16:
		w.Resource = m.String()
	case 17:
		w.Client = Rect{int(m.Int()), int(m.Int()), int(m.Uint()), int(m.Uint())}
	default:
		notify = false
	}
	c.mu.Unlock()
	if op == 5 {
		_ = c.wl.Request(w.obj, 7) // destroy
		c.wl.Forget(w.obj)
	}
	if notify {
		c.poke()
	}
}

// Windows is every window KWin has fully reported, in no order.
func (c *Conn) Windows() []Window {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Window, 0, len(c.windows))
	for _, w := range c.windows {
		if !w.ready {
			continue
		}
		v := w.Window
		if p, ok := c.windows[w.parentObj]; ok && w.parentObj != 0 {
			v.Parent = p.UUID
		}
		if v.Client.W == 0 {
			v.Client = v.Geometry
		} else {
			v.Bare = v.Client == v.Geometry
		}
		out = append(out, v)
	}
	return out
}

// Window is the window with uuid, if KWin still has it.
func (c *Conn) Window(uuid string) (Window, bool) {
	for _, w := range c.Windows() {
		if w.UUID == uuid {
			return w, true
		}
	}
	return Window{}, false
}

func (c *Conn) object(uuid string) (uint32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, w := range c.windows {
		if w.UUID == uuid {
			return id, true
		}
	}
	return 0, false
}

// Activate gives the window the focus (and raises it), and waits until KWin
// says it has it or timeout.
func (c *Conn) Activate(uuid string, timeout time.Duration) error {
	obj, ok := c.object(uuid)
	if !ok {
		return fmt.Errorf("kwin: no window %s", uuid)
	}
	if w, _ := c.Window(uuid); w.Active() {
		return nil
	}
	if err := c.wl.Request(obj, 0, uint32(StateActive|StateMinimized), uint32(StateActive)); err != nil { // set_state
		return err
	}
	deadline := time.Now().Add(timeout)
	for {
		if err := c.wl.Roundtrip(); err != nil {
			return err
		}
		if w, ok := c.Window(uuid); ok && w.Active() {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("kwin: window %s did not take the focus", uuid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// CloseWindow asks the window to close, as its close button would.
func (c *Conn) CloseWindow(uuid string) error {
	obj, ok := c.object(uuid)
	if !ok {
		return nil
	}
	return c.wl.Request(obj, 4) // close
}

// Pointer modes of a window stream.
const (
	PointerHidden   = 1
	PointerEmbedded = 2
	PointerMetadata = 4
)

// StreamWindow asks KWin for a PipeWire stream of the window and returns its
// node id, and a function that ends the stream.
func (c *Conn) StreamWindow(ctx context.Context, uuid string, pointer uint32) (uint32, func(), error) {
	node := make(chan uint32, 1)
	failed := make(chan string, 1)
	id, err := c.wl.Create(func(op uint16, m *wayland.Message) {
		switch op {
		case 0: // closed
			select {
			case failed <- "the stream closed":
			default:
			}
		case 1: // created
			select {
			case node <- m.Uint():
			default:
			}
		case 2: // failed
			select {
			case failed <- m.String():
			default:
			}
		}
	}, c.sc, 1, wayland.New{}, uuid, pointer) // stream_window
	if err != nil {
		return 0, nil, err
	}
	stop := func() {
		_ = c.wl.Request(id, 0) // close
		c.wl.Forget(id)
	}
	select {
	case n := <-node:
		return n, stop, nil
	case why := <-failed:
		stop()
		return 0, nil, fmt.Errorf("kwin: stream of window %s: %s", uuid, why)
	case <-c.wl.Done():
		return 0, nil, c.wl.Err()
	case <-ctx.Done():
		stop()
		return 0, nil, ctx.Err()
	}
}
