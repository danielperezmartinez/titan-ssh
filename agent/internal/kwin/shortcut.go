//go:build linux

package kwin

import (
	"context"
	"errors"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/dbus"
)

// KDE's global shortcuts (KGlobalAccel) over D-Bus.
const (
	accelBus       = "org.kde.kglobalaccel"
	accelPath      = dbus.ObjectPath("/kglobalaccel")
	accelIf        = "org.kde.KGlobalAccel"
	accelComponent = "org.kde.kglobalaccel.Component"
	// accelSetPresent: the action is in use; a key the user gave it before,
	// in the system's settings, wins over the one asked for.
	accelSetPresent = uint32(2)
)

// Shortcut is a key of the whole desktop. The user can change it in the
// system's settings, where it shows under Component as Name.
type Shortcut struct {
	ComponentID, ID string
	Component, Name string
	// Key is its default, as Qt writes it: modifiers and key in one number.
	Key int32
}

// Qt's modifiers for Shortcut.Key.
const (
	QtShift = 0x02000000
	QtCtrl  = 0x04000000
	QtAlt   = 0x08000000
)

func (s Shortcut) action() []string {
	return []string{s.ComponentID, s.ID, s.Component, s.Name}
}

// GrabShortcut has pressed called on each press of s, until the bus
// connection ends or release.
func GrabShortcut(ctx context.Context, bus *dbus.Conn, s Shortcut, pressed func()) (release func(), err error) {
	call := func(member, sig string, args ...any) (*dbus.Message, error) {
		return bus.Call(ctx, accelBus, accelPath, accelIf, member, sig, args...)
	}
	if _, err := call("doRegister", "as", s.action()); err != nil {
		return nil, err
	}
	reply, err := call("getComponent", "s", s.ComponentID)
	if err != nil {
		return nil, err
	}
	if len(reply.Body) == 0 {
		return nil, errors.New("kglobalaccel: no component")
	}
	path, ok := reply.Body[0].(dbus.ObjectPath)
	if !ok {
		return nil, errors.New("kglobalaccel: bad component path")
	}
	signals, stop, err := bus.Watch(ctx, accelBus, path, accelComponent, "globalShortcutPressed")
	if err != nil {
		return nil, err
	}
	if _, err := call("setShortcut", "asaiu", s.action(), []any{s.Key}, accelSetPresent); err != nil {
		stop()
		return nil, err
	}
	go func() {
		for m := range signals {
			if len(m.Body) >= 2 && m.Body[0] == s.ComponentID && m.Body[1] == s.ID {
				pressed()
			}
		}
	}()
	return func() {
		// The key goes back to the apps of the desktop.
		_ = bus.Send(accelBus, accelPath, accelIf, "setInactive", "as", s.action())
		stop()
	}, nil
}
