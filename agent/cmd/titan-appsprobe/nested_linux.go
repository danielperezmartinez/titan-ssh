//go:build linux

package main

import (
	"io"
	"net"
	"os"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/apps"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/graphical"
)

// openNested connects to the KWin at display (a socket name under
// runtimeDir): a test compositor of its own, such as `kwin_wayland
// --virtual`, has its own pointer, so trying the input does not touch the
// real desktop.
func openNested(display, runtimeDir, bus string) (*apps.KDE, error) {
	if os.Getenv("TITAN_AGENT_DEBUG") != "" {
		apps.Debugf = func(format string, args ...any) { logf(format, args...) }
	}
	return apps.NewKDE(graphical.Session{
		Kind: graphical.Wayland, Desktop: "KDE", WaylandDisplay: display, RuntimeDir: runtimeDir, DBusAddress: bus,
	}, os.TempDir(), "titan-appsprobe")
}

// serveNested serves its windows from this process.
func serveNested(display, runtimeDir, bus string) (io.WriteCloser, io.Reader, error) {
	b, err := openNested(display, runtimeDir, bus)
	if err != nil {
		return nil, nil, err
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() {
		err := apps.Serve(struct {
			io.Reader
			io.Writer
		}{inR, outW}, b, apps.Options{DropDir: dropDir})
		b.Close()
		outW.CloseWithError(err)
	}()
	return inW, outR, nil
}

// listenNested serves its windows to the clients that connect to addr, with
// no authentication: only for a test desktop on a loopback address.
func listenNested(addr, display, runtimeDir, bus string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		b, err := openNested(display, runtimeDir, bus)
		if err != nil {
			return err
		}
		logf("client %s", c.RemoteAddr())
		err = apps.Serve(c, b, apps.Options{DropDir: dropDir})
		logf("client gone: %v", err)
		b.Close()
		c.Close()
	}
}
