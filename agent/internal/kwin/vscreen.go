//go:build linux

package kwin

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

// Screen is a screen of the desktop that no monitor shows (ADR-0036): the
// windows on it are drawn at its scale, not at a monitor's. It lives as long
// as the connection, and when it goes KWin takes its windows back to where
// they were.
type Screen struct {
	c      *Conn
	stream uint32
	name   string
	scale  float64
}

// screenTimeout bounds the wait for a new screen to be in place.
const screenTimeout = 3 * time.Second

// AddScreen adds a screen of w×h logical pixels at scale (pixels per logical
// pixel). KWin keeps a configuration per screen name, so names should be few.
func (c *Conn) AddScreen(ctx context.Context, name string, w, h int, scale float64) (*Screen, error) {
	if c.scVersion < 2 {
		return nil, ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, screenTimeout)
	defer cancel()
	made := make(chan struct{})
	var once sync.Once
	failed := make(chan string, 1)
	// stream_virtual_output. Nobody reads the stream: it is what keeps the
	// screen there.
	id, err := c.wl.Create(func(op uint16, m *wayland.Message) {
		why := "the screen closed"
		switch op {
		case 1: // created
			once.Do(func() { close(made) })
			return
		case 2: // failed
			why = m.String()
		case 0: // closed
		default:
			return
		}
		select {
		case failed <- why:
		default:
		}
	}, c.sc, 3, wayland.New{}, name, int32(w), int32(h), wayland.Fixed(scale), uint32(PointerHidden))
	if err != nil {
		return nil, err
	}
	s := &Screen{c: c, stream: id, name: screenPrefix + name, scale: scale}
	select {
	case <-made:
	case why := <-failed:
		s.Close()
		return nil, errors.New("kwin: new screen: " + why)
	case <-c.wl.Done():
		return nil, c.wl.Err()
	case <-ctx.Done():
		s.Close()
		return nil, ctx.Err()
	}
	// KWin gives it the scale this name had last, or 1.
	if err := c.setScale(ctx, s.name, scale); err != nil {
		s.Close()
		return nil, err
	}
	for {
		if o, ok := s.output(); ok && math.Abs(outputScale(o)-scale) < 0.02 {
			return s, nil
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-ctx.Done():
			s.Close()
			return nil, fmt.Errorf("kwin: the new screen did not take scale %v", scale)
		}
	}
}

func (s *Screen) output() (wayland.Output, bool) {
	outs, _ := s.c.outs.List()
	for _, o := range outs {
		if o.Name == s.name {
			return o, true
		}
	}
	return wayland.Output{}, false
}

// screenPrefix is what KWin puts before the name of such a screen.
const screenPrefix = "Virtual-"

// ScreenNames are the names, as given to AddScreen, of the screens like it
// that the desktop has.
func (c *Conn) ScreenNames() []string {
	outs, _ := c.outs.List()
	var names []string
	for _, o := range outs {
		if n, ok := strings.CutPrefix(o.Name, screenPrefix); ok {
			names = append(names, n)
		}
	}
	return names
}

// Rect is where the screen is in the desktop, in logical pixels; empty once
// it is gone.
func (s *Screen) Rect() Rect {
	o, _ := s.output()
	return Rect{X: o.Logical.Min.X, Y: o.Logical.Min.Y, W: o.Logical.Dx(), H: o.Logical.Dy()}
}

// Close takes the screen away.
func (s *Screen) Close() {
	_ = s.c.wl.Request(s.stream, 0) // close
	s.c.wl.Forget(s.stream)
}

// outputScale is an output's pixels per logical pixel, 0 if not known.
func outputScale(o wayland.Output) float64 {
	w := o.Width
	if o.Transform&1 == 1 { // 90 or 270 degrees
		w = o.Height
	}
	if o.Logical.Dx() <= 0 {
		return 0
	}
	// The logical size is rounded: KWin's scales are 120ths.
	return math.Round(float64(w)/float64(o.Logical.Dx())*scaleSteps) / scaleSteps
}

// scaleSteps is the finest scale KWin has.
const scaleSteps = 120

// ScaleOf is the scale of the screen r is on (the one with its middle, or
// else the most of it), which is the scale of the window's stream.
func (c *Conn) ScaleOf(r Rect) float64 {
	outs, _ := c.outs.List()
	best, area := 1.0, 0
	mx, my := r.X+r.W/2, r.Y+r.H/2
	for _, o := range outs {
		l := o.Logical
		s := outputScale(o)
		if s <= 0 {
			continue
		}
		if mx >= l.Min.X && mx < l.Max.X && my >= l.Min.Y && my < l.Max.Y {
			return s
		}
		w := min(r.X+r.W, l.Max.X) - max(r.X, l.Min.X)
		h := min(r.Y+r.H, l.Max.Y) - max(r.Y, l.Min.Y)
		if a := max(w, 0) * max(h, 0); a > area {
			best, area = s, a
		}
	}
	return best
}

// Output management, as Plasma's settings use it: the devices come from
// kde_output_device_registry_v2, or as globals before it existed.
const (
	ifaceOutputManagement = "kde_output_management_v2"
	ifaceOutputRegistry   = "kde_output_device_registry_v2"
	ifaceOutputDevice     = "kde_output_device_v2"
	// The version of both that this code knows the events of.
	outputDeviceVersion = 21
)

// setScale gives the screen name a scale.
func (c *Conn) setScale(ctx context.Context, name string, scale float64) error {
	type device struct {
		id   uint32
		name string
	}
	var mu sync.Mutex
	var devices []*device
	add := func(id uint32) (*device, wayland.Handler) {
		d := &device{id: id}
		mu.Lock()
		devices = append(devices, d)
		mu.Unlock()
		return d, func(op uint16, m *wayland.Message) {
			if op == 14 { // name
				mu.Lock()
				d.name = m.String()
				mu.Unlock()
			}
		}
	}
	// A connection of its own: the devices' many events end with it.
	wl, err := wayland.Dial(c.path)
	if err != nil {
		return err
	}
	defer wl.Close()
	mg, ok := wl.Find(ifaceOutputManagement)
	if !ok {
		return ErrUnsupported
	}
	if g, ok := wl.Find(ifaceOutputRegistry); ok {
		_, _, err = wl.Bind(g, outputDeviceVersion, func(op uint16, m *wayland.Message) {
			if op == 1 { // output
				id := m.Uint()
				_, h := add(id)
				wl.Serve(id, h)
			}
		})
		if err != nil {
			return err
		}
	}
	for _, g := range wl.Globals() {
		if g.Interface != ifaceOutputDevice {
			continue
		}
		d, h := add(0)
		id, _, err := wl.Bind(g, outputDeviceVersion, h)
		if err != nil {
			return err
		}
		mu.Lock()
		d.id = id
		mu.Unlock()
	}
	mgr, _, err := wl.Bind(mg, 2, nil)
	if err != nil {
		return err
	}
	for i := 0; i < 2; i++ {
		if err := wl.Roundtrip(); err != nil {
			return err
		}
	}
	mu.Lock()
	var dev uint32
	var known []string
	for _, d := range devices {
		known = append(known, d.name)
		if d.name == name {
			dev = d.id
		}
	}
	mu.Unlock()
	if dev == 0 {
		return fmt.Errorf("kwin: no screen %s among %s", name, strings.Join(known, ", "))
	}
	done := make(chan bool, 1)
	conf, err := wl.Create(func(op uint16, _ *wayland.Message) {
		if op <= 1 { // applied, failed
			select {
			case done <- op == 0:
			default:
			}
		}
	}, mgr, 0, wayland.New{}) // create_configuration
	if err != nil {
		return err
	}
	if err := wl.Request(conf, 4, wayland.Object(dev), wayland.Fixed(scale)); err != nil { // scale
		return err
	}
	if err := wl.Request(conf, 5); err != nil { // apply
		return err
	}
	select {
	case ok := <-done:
		if !ok {
			return errors.New("kwin: the scale of the new screen was refused")
		}
		return nil
	case <-wl.Done():
		return wl.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
