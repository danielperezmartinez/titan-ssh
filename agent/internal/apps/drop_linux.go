//go:build linux

package apps

import (
	"image"
	"os"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/drop"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

// Drop lets c go at x, y with a drag of KWin's (wayland.Drop).
func (k *KDE) Drop(x, y int, c drop.Content) (uint8, error) {
	return WaylandDrop(k.kw.Drop, x, y, c)
}

// WaylandDrop lets c go at x, y through a wayland.Drop of the caller's.
func WaylandDrop(dropAt func(image.Point, []string, func(string, *os.File)) (wayland.DropResult, error), x, y int, c drop.Content) (uint8, error) {
	res, err := dropAt(image.Pt(x, y), c.Mimes(), func(mime string, w *os.File) {
		defer w.Close()
		_, _ = w.Write(c.Data(mime))
	})
	switch {
	case err == wayland.ErrNoDrag:
		return 0, drop.ErrUnsupported
	case err != nil:
		return 0, err
	case res == wayland.DropRefused:
		return protocol.DropRefused, nil
	}
	return protocol.DropDone, nil
}

// Catch takes the drag going on at x, y with KWin's pointer (wayland.Catch).
func (k *KDE) Catch(x, y int) (*drop.Offer, error) {
	return WaylandCatch(k.kw.Catch, x, y)
}

// WaylandCatch takes a drag at x, y through a wayland.Catch of the caller's.
func WaylandCatch(catch func(image.Point, func([]string) []string, func(string) int) (*wayland.Caught, error), x, y int) (*drop.Offer, error) {
	got, err := catch(image.Pt(x, y), drop.Wanted, drop.Limit)
	switch {
	case err == wayland.ErrNoDrag:
		return nil, drop.ErrUnsupported
	case err != nil:
		return nil, err
	case got == nil:
		return nil, nil
	}
	return drop.NewOffer(got.Data)
}
