//go:build linux

package kwin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/dbus"
)

// No Wayland protocol lets a client move or resize another's window, but
// KWin runs scripts loaded over D-Bus: a one-line script sets the window's
// frameGeometry and is unloaded at once.

const (
	kwinBus       = "org.kde.KWin"
	scriptingPath = dbus.ObjectPath("/Scripting")
	scriptingIf   = "org.kde.kwin.Scripting"
	scriptIf      = "org.kde.kwin.Script"
)

// geometryScript is the script that gives the window with uuid the frame
// geometry r.
func geometryScript(uuid string, r Rect) string {
	id, _ := json.Marshal(uuid)
	return fmt.Sprintf("const w = workspace.windowList().find(w => w.internalId.toString() === %s);\n"+
		"if (w) { w.frameGeometry = {x: %d, y: %d, width: %d, height: %d}; }\n", id, r.X, r.Y, r.W, r.H)
}

// SetGeometry gives the window with uuid the frame geometry r (decoration
// included), through a script KWin loads from a file in dir.
func SetGeometry(ctx context.Context, bus *dbus.Conn, dir, uuid string, r Rect) error {
	if r.W <= 0 || r.H <= 0 {
		return fmt.Errorf("kwin: bad geometry %v", r)
	}
	return runScript(ctx, bus, dir, geometryScript(uuid, r))
}

// SetMaximized maximizes the window with uuid, or ends it.
func SetMaximized(ctx context.Context, bus *dbus.Conn, dir, uuid string, on bool) error {
	id, _ := json.Marshal(uuid)
	return runScript(ctx, bus, dir, fmt.Sprintf("const w = workspace.windowList().find(w => w.internalId.toString() === %s);\n"+
		"if (w) { w.setMaximize(%v, %v); }\n", id, on, on))
}

// runScript runs a script once in KWin, which loads it from a file in dir.
func runScript(ctx context.Context, bus *dbus.Conn, dir, source string) error {
	f, err := os.CreateTemp(dir, "kwin-geometry-*.js")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	_, err = f.WriteString(source)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	name := "titan-" + filepath.Base(path)
	reply, err := bus.Call(ctx, kwinBus, scriptingPath, scriptingIf, "loadScript", "ss", path, name)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = bus.Call(context.WithoutCancel(ctx), kwinBus, scriptingPath, scriptingIf, "unloadScript", "s", name)
	}()
	if len(reply.Body) == 0 {
		return fmt.Errorf("kwin: loadScript gave no id")
	}
	id, ok := reply.Body[0].(int32)
	if !ok || id < 0 {
		return fmt.Errorf("kwin: loadScript failed (%v)", reply.Body[0])
	}
	_, err = bus.Call(ctx, kwinBus, scriptingPath+dbus.ObjectPath("/Script"+strconv.Itoa(int(id))), scriptIf, "run", "")
	return err
}

// FrameFor is the frame geometry that gives w a client area of cw×ch at its
// current place, keeping its decoration.
func FrameFor(w Window, cw, ch int) Rect {
	dw, dh := w.Geometry.W-w.Client.W, w.Geometry.H-w.Client.H
	return Rect{X: w.Geometry.X, Y: w.Geometry.Y, W: cw + max(dw, 0), H: ch + max(dh, 0)}
}
