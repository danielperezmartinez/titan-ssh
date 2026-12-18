//go:build linux

package kwin

import (
	"image"
	"os"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

// Input is org_kde_kwin_fake_input as an inject.PortalDevice: the pointer in
// the compositor's logical coordinates (the stream argument is ignored: there
// is one coordinate space), evdev buttons and keysyms. It moves the host's
// one real pointer and types into whatever window has the focus, so the
// caller keeps it inside the windows it serves (ADR-0034 §3).
type Input struct{ c *Conn }

// Input returns the connection's input device.
func (c *Conn) Input() *Input { return &Input{c: c} }

func (i *Input) req(op uint16, args ...any) error {
	if err := i.c.wl.Request(i.c.fi, op, args...); err != nil {
		return err
	}
	return nil
}

// PointerMotion moves the pointer by dx, dy logical pixels.
func (i *Input) PointerMotion(dx, dy float64) error {
	return i.req(1, wayland.Fixed(dx), wayland.Fixed(dy))
}

// PointerMotionAbsolute puts the pointer at x, y of the desktop.
func (i *Input) PointerMotionAbsolute(_ uint32, x, y float64) error {
	return i.req(9, wayland.Fixed(x), wayland.Fixed(y))
}

// PointerButton presses or releases an evdev button.
func (i *Input) PointerButton(code int32, pressed bool) error {
	return i.req(2, uint32(code), boolState(pressed))
}

// axisPerNotch is how much of a fake input axis one wheel notch is: KWin
// takes it as the wl_pointer axis value, 15 per notch.
const axisPerNotch = 15

// PointerAxisDiscrete scrolls whole notches: axis 0 vertical (steps > 0
// down), 1 horizontal (steps > 0 right).
func (i *Input) PointerAxisDiscrete(axis uint32, steps int32) error {
	return i.req(3, axis, wayland.Fixed(float64(steps)*axisPerNotch))
}

// SmoothScroll scrolls in the units of inject.Portal.SmoothScroll (10 per
// notch; dy > 0 up, dx > 0 right).
func (i *Input) SmoothScroll(dx, dy float64) error {
	const perUnit = axisPerNotch / 10.0
	if dy != 0 {
		if err := i.req(3, uint32(0), wayland.Fixed(-dy*perUnit)); err != nil {
			return err
		}
	}
	if dx != 0 {
		return i.req(3, uint32(1), wayland.Fixed(dx*perUnit))
	}
	return nil
}

// KeyboardKeysym presses or releases the key of a keysym; KWin types any
// keysym, whatever the layout.
func (i *Input) KeyboardKeysym(sym int32, pressed bool) error {
	return i.req(12, uint32(sym), boolState(pressed))
}

func boolState(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// Drop drags content of these MIME types onto point p of the desktop and
// lets it go there (wayland.Drop), with this connection's fake input.
func (c *Conn) Drop(p image.Point, mimes []string, send func(mime string, w *os.File)) (wayland.DropResult, error) {
	return wayland.Drop(c.wl, c.outs, c.Input(), p, mimes, send)
}

// Catch takes a drag of the host's going on under the pointer at p
// (wayland.Catch).
func (c *Conn) Catch(p image.Point, want func([]string) []string, limit func(string) int) (*wayland.Caught, error) {
	return wayland.Catch(c.wl, c.outs, c.Input(), p, want, limit)
}
