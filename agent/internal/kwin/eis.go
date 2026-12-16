//go:build linux

package kwin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/dbus"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/ei"
	"golang.org/x/sys/unix"
)

// KWin's EIS server, the one behind its portal's ConnectToEIS. It is asked
// directly: a portal session connected to EIS takes no more Notify calls, and
// remote apps have no portal session.
const (
	eisPath = dbus.ObjectPath("/org/kde/KWin/EIS/RemoteDesktop")
	eisIf   = "org.kde.KWin.EIS.RemoteDesktop"
	// eisPointer is the portal's device type for a pointer.
	eisPointer = int32(2)
)

// wheelTimeout bounds the wait for KWin's EIS server and its device.
const wheelTimeout = time.Second

// Wheel turns the wheel of the host's pointer with real notches.
type Wheel struct {
	*ei.Wheel
	bus    *dbus.Conn
	cookie int32
}

// OpenWheel connects to the EIS server of the KWin on bus. An error means
// there is none (a Plasma too old), and scrolling has to go another way.
func OpenWheel(bus *dbus.Conn, name string) (*Wheel, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wheelTimeout)
	defer cancel()
	reply, err := bus.Call(ctx, kwinBus, eisPath, eisIf, "connectToEIS", "i", eisPointer)
	if err != nil {
		return nil, fmt.Errorf("kwin: connectToEIS: %w", err)
	}
	fd := -1
	var cookie int32
	if len(reply.Body) == 2 {
		idx, _ := reply.Body[0].(dbus.FDIndex)
		cookie, _ = reply.Body[1].(int32)
		if int(idx) < len(reply.Files) {
			fd = reply.Files[idx]
		}
	}
	for _, f := range reply.Files {
		if f != fd {
			unix.Close(f)
		}
	}
	if fd < 0 {
		return nil, errors.New("kwin: connectToEIS returned no descriptor")
	}
	w := &Wheel{bus: bus, cookie: cookie}
	if w.Wheel, err = ei.Open(fd, name, wheelTimeout); err != nil {
		w.disconnect()
		return nil, err
	}
	return w, nil
}

// Scroll turns the wheel by dx, dy in 1/120 of a notch, as inject.Injector
// has them: dy > 0 up, dx > 0 right.
func (w *Wheel) Scroll(dx, dy int) error { return w.Wheel.Scroll(int32(dx), int32(-dy)) }

// Close gives the device back.
func (w *Wheel) Close() {
	w.Wheel.Close()
	w.disconnect()
}

func (w *Wheel) disconnect() {
	_ = w.bus.Send(kwinBus, eisPath, eisIf, "disconnect", "i", w.cookie)
}
