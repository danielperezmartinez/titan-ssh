//go:build linux

package apps

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/dbus"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/graphical"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/inject"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/kwin"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/pipewire"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/screen"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
	"golang.org/x/sys/unix"
)

// KDE is the Backend for KDE Plasma on Wayland (ADR-0034 §3).
type KDE struct {
	sess     graphical.Session
	stateDir string
	kw       *kwin.Conn
	pw       *pipewire.Conn
	bus      *dbus.Conn
	inj      *inject.Portal
	wheel    *kwin.Wheel
	done     chan struct{}
	clip     *wayland.Clipboard

	// The screen nobody sees and the windows on it (phone_linux.go).
	screenMu sync.Mutex
	screen   *kwin.Screen
	screenAt screenSize
	placed   map[string]home
	// releaseKey gives the host's key back (hide_linux.go).
	releaseKey func()

	catalogOnce sync.Once
	catalog     []App
}

// streamTimeout bounds the wait for a window's stream and its first frame.
const streamTimeout = 5 * time.Second

// NewKDE connects to the session's KWin, PipeWire and session bus.
// kwin.ErrUnsupported means the compositor is not a KWin with the window
// protocols.
func NewKDE(s graphical.Session, stateDir, name string) (*KDE, error) {
	kw, err := kwin.Dial(wayland.SocketPath(s.RuntimeDir, s.WaylandDisplay))
	if err != nil {
		return nil, err
	}
	k := &KDE{sess: s, stateDir: stateDir, kw: kw, done: make(chan struct{}), placed: map[string]home{}}
	ok := false
	defer func() {
		if !ok {
			k.Close()
		}
	}()
	sock, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: filepath.Join(s.RuntimeDir, "pipewire-0"), Net: "unix"})
	if err != nil {
		return nil, err
	}
	f, err := sock.File()
	sock.Close()
	if err != nil {
		return nil, err
	}
	// NewConn owns the descriptor from here; f must not close it.
	fd, err := dupFd(f)
	if err != nil {
		return nil, err
	}
	if k.pw, err = pipewire.NewConn(context.Background(), fd, name); err != nil {
		return nil, err
	}
	if s.DBusAddress != "" {
		// Without the session bus resizing is lost, and the wheel's notches.
		k.bus, _ = dbus.Dial(s.DBusAddress)
	}
	in := kw.Input()
	k.inj = inject.NewPortal(in, func(x, y int) (uint32, float64, float64, bool) {
		return 0, float64(x), float64(y), true
	}, 1)
	k.inj.SmoothScroll = in.SmoothScroll
	if k.bus != nil {
		if w, err := kwin.OpenWheel(k.bus, name); err == nil {
			k.wheel = w
			k.inj.Wheel = w.Scroll
		}
	}
	go func() {
		select {
		case <-kw.Done():
		case <-k.pw.Done():
		}
		close(k.done)
	}()
	ok = true
	return k, nil
}

// Close ends the connections.
func (k *KDE) Close() {
	k.unplaceAll()
	k.screenMu.Lock()
	if k.releaseKey != nil {
		k.releaseKey()
	}
	k.screenMu.Unlock()
	if k.pw != nil {
		k.pw.Close()
	}
	if k.wheel != nil {
		k.wheel.Close()
	}
	if k.bus != nil {
		k.bus.Close()
	}
	k.kw.Close()
}

func (k *KDE) Windows() []Window {
	ws := k.kw.Windows()
	out := make([]Window, 0, len(ws))
	for _, w := range ws {
		out = append(out, Window{
			ID: w.UUID, AppID: w.AppID, Resource: w.Resource, Title: w.Title, Parent: w.Parent,
			Active: w.Active(), Bare: w.Bare,
			Minimized: w.State&kwin.StateMinimized != 0, Maximized: w.State&kwin.StateMaximized != 0,
			Frame: Rect(w.Geometry), Client: Rect(w.Client), Scale: k.kw.ScaleOf(w.Geometry),
		})
	}
	return out
}

func (k *KDE) ShareClipboard(u ClipUser) error {
	c, err := k.kw.Clipboard(wayland.ClipUser{
		MaxText: protocol.MaxClipText, MaxImage: protocol.MaxClipImage,
		Want: func(kind wayland.ClipKind) bool { return u.Want(clipBit(kind)) },
		Got:  func(kind wayland.ClipKind, data []byte, whole bool) { u.Got(clipBit(kind), data, whole) },
	})
	if err == nil {
		k.clip = c
	}
	return err
}

func (k *KDE) OfferClipboard(kinds uint8, read func(kind uint8) []byte) error {
	if k.clip == nil {
		return wayland.ErrNoClipboard
	}
	var ks []wayland.ClipKind
	for _, kind := range []wayland.ClipKind{wayland.ClipText, wayland.ClipImage} {
		if kinds&clipBit(kind) != 0 {
			ks = append(ks, kind)
		}
	}
	return k.clip.Offer(ks, func(kind wayland.ClipKind) []byte { return read(clipBit(kind)) })
}

// clipBit is kind as the protocol says it.
func clipBit(kind wayland.ClipKind) uint8 {
	if kind == wayland.ClipImage {
		return protocol.ClipImage
	}
	return protocol.ClipText
}

func (k *KDE) Changed() <-chan struct{} { return k.kw.Changed() }
func (k *KDE) Done() <-chan struct{}    { return k.done }

// kdeCapture is a window's PipeWire stream and the KWin stream behind it.
type kdeCapture struct {
	*pipewire.Stream
	stop func()
}

// Cursor is the pointer while it is over the window: KWin only gives it then.
func (c kdeCapture) Cursor() screen.Cursor {
	pc := c.Stream.Cursor()
	return screen.Cursor{X: pc.X, Y: pc.Y, Visible: pc.Visible, Serial: pc.Serial,
		Width: pc.Width, Height: pc.Height, HotX: pc.HotX, HotY: pc.HotY, Pixels: pc.Pixels}
}

func (c kdeCapture) Close() {
	c.Stream.Close()
	c.stop()
}

func (k *KDE) Open(id string) (Capture, error) {
	ctx, cancel := context.WithTimeout(context.Background(), streamTimeout)
	defer cancel()
	node, stop, err := k.kw.StreamWindow(ctx, id, kwin.PointerMetadata)
	if err != nil {
		return nil, err
	}
	st, err := k.pw.Consume(ctx, node, "titan-apps-"+id)
	if err != nil {
		stop()
		return nil, err
	}
	if err := st.WaitFrame(streamTimeout); err != nil {
		st.Close()
		stop()
		return nil, err
	}
	return kdeCapture{Stream: st, stop: stop}, nil
}

// activateTimeout bounds the wait for a window to take the focus.
const activateTimeout = 300 * time.Millisecond

func (k *KDE) Activate(id string) error    { return k.kw.Activate(id, activateTimeout) }
func (k *KDE) CloseWindow(id string) error { return k.kw.CloseWindow(id) }

func (k *KDE) Resize(id string, w, h int) error {
	if k.bus == nil {
		return nil
	}
	win, ok := k.kw.Window(id)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	k.screenMu.Lock()
	defer k.screenMu.Unlock()
	if _, ok := k.placed[id]; ok && k.onScreen(win) && (w > k.screenAt.w || h > k.screenAt.h) {
		// Bigger than the screen nobody sees: that one grows first.
		if err := k.makeRoom(ctx, w, h, win, k.screenAt.scale); err != nil {
			return err
		}
		return k.put(ctx, win, w, h)
	}
	return kwin.SetGeometry(ctx, k.bus, k.stateDir, id, kwin.FrameFor(win, w, h))
}

func (k *KDE) Input() inject.Injector { return k.inj }

func (k *KDE) Screens() []Rect {
	ss := k.kw.Screens()
	out := make([]Rect, len(ss))
	for i, r := range ss {
		out[i] = Rect(r)
	}
	return out
}

func (k *KDE) Move(id string, x, y int) error {
	if k.bus == nil {
		return errors.New("apps: no session bus to move windows")
	}
	win, ok := k.kw.Window(id)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return kwin.SetGeometry(ctx, k.bus, k.stateDir, id, kwin.Rect{X: x, Y: y, W: win.Geometry.W, H: win.Geometry.H})
}

func (k *KDE) Catalog() []App {
	k.catalogOnce.Do(func() {
		home, _ := os.UserHomeDir()
		dirs := DataDirs(home)
		k.catalog = Catalog(dirs)
		LoadIcons(k.catalog, dirs, kdeIconTheme(home))
	})
	return k.catalog
}

func (k *KDE) Launch(app App) error { return Launch(app, k.sess) }

// kdeIconTheme is the icon theme in the user's kdeglobals ([Icons] Theme),
// breeze by default.
func kdeIconTheme(home string) string {
	f, err := os.Open(filepath.Join(home, ".config", "kdeglobals"))
	if err != nil {
		return "breeze"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	inIcons := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inIcons = line == "[Icons]"
			continue
		}
		if k, v, ok := strings.Cut(line, "="); inIcons && ok && strings.TrimSpace(k) == "Theme" {
			return strings.TrimSpace(v)
		}
	}
	return "breeze"
}

// dupFd returns a copy of f's descriptor that the caller owns, and closes f
// (whose finalizer would otherwise close the descriptor under the caller).
func dupFd(f *os.File) (int, error) {
	defer f.Close()
	return unix.Dup(int(f.Fd()))
}
