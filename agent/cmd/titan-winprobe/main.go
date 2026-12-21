//go:build linux

// Command titan-winprobe is a development probe for the remote apps task: it
// lists the windows KWin reports through org_kde_plasma_window_management,
// captures one of them through zkde_screencast_unstable_v1 and PipeWire, and
// can drive it with org_kde_kwin_fake_input following a small script, saving
// frames as PNG. It is not shipped.
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/pipewire"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

type window struct {
	obj            uint32
	uuid           string
	title          string
	appID          string
	resource       string
	pid            uint32
	state          uint32
	x, y           int32
	w, h           uint32
	cx, cy         int32 // client geometry (without the decoration)
	cw, ch         uint32
	parent         uint32
	ready          bool
	announcedReady bool
}

func (w *window) String() string {
	return fmt.Sprintf("%-38s pid=%-7d app=%-28q res=%-14q state=%#07x geo=%d,%d %dx%d client=%d,%d %dx%d parent=%d %q",
		w.uuid, w.pid, w.appID, w.resource, w.state, w.x, w.y, w.w, w.h, w.cx, w.cy, w.cw, w.ch, w.parent, w.title)
}

const (
	stateActive     = 0x1
	stateSkipTaskbr = 0x1000
)

func main() {
	stream := flag.String("stream", "", "capture the first window whose app id, resource name or title contains this")
	pidFlag := flag.Int("pid", 0, "capture the first window of this process")
	frames := flag.Int("frames", 3, "frames to save when there is no script")
	every := flag.Duration("every", 2*time.Second, "time between saved frames when there is no script")
	out := flag.String("out", ".", "directory for the PNG files")
	pointer := flag.String("pointer", "hidden", "pointer in the frames: hidden, embedded or metadata")
	script := flag.String("script", "", "steps separated by ';': activate, wait:<duration>, type:<text>, key:<Return|Escape|Tab>, chord:<ctrl+alt+shift+c> (modifiers held around one key), click:<x>,<y>[,right], snap, pixels:<x,y x,y ...>")
	flag.Parse()

	runtime := os.Getenv("XDG_RUNTIME_DIR")
	conn, err := wayland.Dial(wayland.SocketPath(runtime, os.Getenv("WAYLAND_DISPLAY")))
	check(err)
	defer conn.Close()

	var mu sync.Mutex
	windows := map[uint32]*window{}
	initial := true

	wmGlobal, ok := conn.Find("org_kde_plasma_window_management")
	if !ok {
		fail("no org_kde_plasma_window_management")
	}
	var wm uint32
	wm, ver, err := conn.Bind(wmGlobal, 18, func(op uint16, m *wayland.Message) {
		if op != 4 { // window_with_uuid
			return
		}
		m.Uint()
		uuid := m.String()
		w := &window{uuid: uuid}
		id, err := conn.Create(func(op uint16, m *wayland.Message) {
			mu.Lock()
			defer mu.Unlock()
			switch op {
			case 0:
				w.title = m.String()
			case 1:
				w.appID = m.String()
			case 2:
				w.state = m.Uint()
			case 5:
				delete(windows, w.obj)
				if !initial {
					logf("window gone: %s", w)
				}
			case 6:
				w.ready = true
				if !initial && !w.announcedReady {
					w.announcedReady = true
					logf("window new: %s", w)
				}
			case 7:
				w.parent = m.Uint()
			case 8:
				w.x, w.y, w.w, w.h = m.Int(), m.Int(), m.Uint(), m.Uint()
			case 10:
				w.pid = m.Uint()
			case 16:
				w.resource = m.String()
			case 17:
				w.cx, w.cy, w.cw, w.ch = m.Int(), m.Int(), m.Uint(), m.Uint()
			}
		}, wm, 2, wayland.New{}, uuid) // get_window_by_uuid
		check(err)
		mu.Lock()
		w.obj = id
		windows[id] = w
		mu.Unlock()
	})
	check(err)
	logf("window management v%d", ver)
	for i := 0; i < 3; i++ {
		check(conn.Roundtrip())
	}

	mu.Lock()
	initial = false
	list := make([]*window, 0, len(windows))
	for _, w := range windows {
		list = append(list, w)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].obj < list[j].obj })
	var target *window
	for _, w := range list {
		fmt.Println(w)
		if target != nil || w.state&stateSkipTaskbr != 0 {
			continue
		}
		if *pidFlag != 0 && int(w.pid) == *pidFlag ||
			*stream != "" && (strings.Contains(w.appID, *stream) || strings.Contains(w.resource, *stream) || strings.Contains(w.title, *stream)) {
			target = w
		}
	}
	mu.Unlock()
	if *stream == "" && *pidFlag == 0 {
		return
	}
	if target == nil {
		fail("no window matches")
	}
	logf("streaming %s %q", target.uuid, target.title)

	scGlobal, ok := conn.Find("zkde_screencast_unstable_v1")
	if !ok {
		fail("no zkde_screencast_unstable_v1")
	}
	sc, _, err := conn.Bind(scGlobal, 1, func(uint16, *wayland.Message) {})
	check(err)
	nodeCh := make(chan uint32, 1)
	errCh := make(chan string, 1)
	_, err = conn.Create(func(op uint16, m *wayland.Message) {
		switch op {
		case 0:
			errCh <- "closed"
		case 1:
			nodeCh <- m.Uint()
		case 2:
			errCh <- m.String()
		}
	}, sc, 1, wayland.New{}, target.uuid, pointerMode(*pointer)) // stream_window
	check(err)
	var node uint32
	select {
	case node = <-nodeCh:
	case e := <-errCh:
		fail("stream failed: " + e)
	case <-time.After(5 * time.Second):
		fail("no stream node")
	case <-conn.Done():
		fail(fmt.Sprint("wayland: ", conn.Err()))
	}
	logf("pipewire node %d", node)

	ctx := context.Background()
	sock, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: filepath.Join(runtime, "pipewire-0"), Net: "unix"})
	check(err)
	f, err := sock.File()
	check(err)
	sock.Close()
	if os.Getenv("TITAN_AGENT_DEBUG") != "" {
		pipewire.Debugf = func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }
	}
	// The connection owns its own descriptor: f's finalizer would close
	// the one it hands out.
	fd, err := unix.Dup(int(f.Fd()))
	check(err)
	f.Close()
	pw, err := pipewire.NewConn(ctx, fd, "titan-winprobe")
	check(err)
	defer pw.Close()
	st, err := pw.Consume(ctx, node, "titan-winprobe-window")
	check(err)
	check(st.WaitFrame(5 * time.Second))

	shot := 0
	snap := func() {
		w, h := st.Size()
		buf := make([]uint32, w*h)
		if !st.Read(buf, w, h) {
			logf("size changed, no frame")
			return
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for p, v := range buf {
			img.Set(p%w, p/w, color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
		}
		name := filepath.Join(*out, fmt.Sprintf("window-%d.png", shot))
		shot++
		pf, err := os.Create(name)
		check(err)
		check(png.Encode(pf, img))
		pf.Close()
		mu.Lock()
		logf("%s %dx%d (%s)", name, w, h, target)
		mu.Unlock()
	}

	if *script == "" {
		for i := 0; i < *frames; i++ {
			if i > 0 {
				time.Sleep(*every)
			}
			snap()
		}
		return
	}

	fi := newFakeInput(conn)
	for _, step := range strings.Split(*script, ";") {
		verb, arg, _ := strings.Cut(strings.TrimSpace(step), ":")
		logf("step %s %q", verb, arg)
		if verb == "type" || verb == "key" || verb == "chord" {
			// Never type into another window: the target must have the focus.
			check(conn.Roundtrip())
			mu.Lock()
			active := target.state&stateActive != 0
			mu.Unlock()
			if !active {
				fail("the target window lost the focus; stopping before typing")
			}
		}
		switch verb {
		case "activate":
			check(conn.Request(target.obj, 0, uint32(stateActive), uint32(stateActive))) // set_state
			check(conn.Roundtrip())
		case "wait":
			d, err := time.ParseDuration(arg)
			check(err)
			time.Sleep(d)
		case "type":
			for _, r := range arg {
				fi.keysym(runeKeysym(r))
			}
		case "key":
			ks, ok := namedKeys[arg]
			if !ok {
				fail("unknown key " + arg)
			}
			fi.keysym(ks)
		case "chord":
			names := strings.Split(arg, "+")
			var held []uint32
			for _, n := range names[:len(names)-1] {
				ks, ok := modifierKeys[n]
				if !ok {
					fail("unknown modifier " + n)
				}
				held = append(held, ks)
			}
			last := names[len(names)-1]
			ks, ok := namedKeys[last]
			if !ok {
				ks = runeKeysym([]rune(last)[0])
			}
			fi.chord(held, ks)
		case "combo":
			// combo:Control_L+Shift_L+v, pressed in order and released backwards.
			var held []uint32
			for _, name := range strings.Split(arg, "+") {
				ks, ok := namedKeys[name]
				if !ok {
					ks = runeKeysym([]rune(name)[0])
				}
				held = append(held, ks)
				check(conn.Request(fi.obj, 12, ks, uint32(1)))
				check(conn.Roundtrip())
				time.Sleep(30 * time.Millisecond)
			}
			for i := len(held) - 1; i >= 0; i-- {
				check(conn.Request(fi.obj, 12, held[i], uint32(0)))
			}
			check(conn.Roundtrip())
		case "click":
			parts := strings.Split(arg, ",")
			if len(parts) < 2 {
				fail("click needs x,y")
			}
			x, err := strconv.ParseFloat(parts[0], 64)
			check(err)
			y, err := strconv.ParseFloat(parts[1], 64)
			check(err)
			button := uint32(0x110) // BTN_LEFT
			if len(parts) > 2 && parts[2] == "right" {
				button = 0x111 // BTN_RIGHT
			}
			mu.Lock()
			gx, gy := float64(target.cx)+x, float64(target.cy)+y
			mu.Unlock()
			fi.click(gx, gy, button)
		case "drag":
			// drag:x0,y0,x1,y1[,hold] relative to the client area; hold
			// (a duration) keeps the button down at the end.
			parts := strings.Split(arg, ",")
			var hold time.Duration
			if len(parts) == 5 {
				var err error
				hold, err = time.ParseDuration(parts[4])
				check(err)
				parts = parts[:4]
			}
			if len(parts) != 4 {
				fail("drag needs x0,y0,x1,y1[,hold]")
			}
			v := make([]float64, 4)
			for i, p := range parts {
				n, err := strconv.ParseFloat(p, 64)
				check(err)
				v[i] = n
			}
			mu.Lock()
			cx, cy := float64(target.cx), float64(target.cy)
			mu.Unlock()
			fi.drag(cx+v[0], cy+v[1], cx+v[2], cy+v[3], hold)
		case "snap":
			snap()
		case "raw":
			// The raw ARGB frame, little-endian u32, after a w,h header.
			w, h := st.Size()
			buf := make([]uint32, w*h)
			if st.ReadARGB(buf, w, h) {
				b := make([]byte, 8+4*len(buf))
				binary.LittleEndian.PutUint32(b, uint32(w))
				binary.LittleEndian.PutUint32(b[4:], uint32(h))
				for i, v := range buf {
					binary.LittleEndian.PutUint32(b[8+4*i:], v)
				}
				check(os.WriteFile(arg, b, 0o600))
				logf("raw %dx%d to %s", w, h, arg)
			}
		case "pixels":
			// The raw ARGB of a few points, to see what fills the frame
			// around a popup.
			w, h := st.Size()
			buf := make([]uint32, w*h)
			if st.ReadARGB(buf, w, h) {
				for _, pt := range strings.Split(arg, " ") {
					xs, ys, _ := strings.Cut(pt, ",")
					x, _ := strconv.Atoi(xs)
					y, _ := strconv.Atoi(ys)
					if x >= 0 && y >= 0 && x < w && y < h {
						logf("pixel %d,%d of %dx%d = %#08x", x, y, w, h, buf[y*w+x])
					}
				}
			}
		case "list":
			mu.Lock()
			for _, w := range windows {
				logf("  %s", w)
			}
			mu.Unlock()
		default:
			fail("unknown step " + verb)
		}
		check(conn.Roundtrip())
	}
}

// fakeInput drives org_kde_kwin_fake_input.
type fakeInput struct {
	conn *wayland.Conn
	obj  uint32
}

func newFakeInput(conn *wayland.Conn) *fakeInput {
	g, ok := conn.Find("org_kde_kwin_fake_input")
	if !ok {
		fail("no org_kde_kwin_fake_input")
	}
	obj, ver, err := conn.Bind(g, 6, func(uint16, *wayland.Message) {})
	check(err)
	check(conn.Request(obj, 0, "titan-ssh", "remote apps probe")) // authenticate
	check(conn.Roundtrip())
	logf("fake input v%d", ver)
	return &fakeInput{conn: conn, obj: obj}
}

func (f *fakeInput) keysym(ks uint32) {
	check(f.conn.Request(f.obj, 12, ks, uint32(1))) // keyboard_keysym pressed
	check(f.conn.Request(f.obj, 12, ks, uint32(0))) // released
	check(f.conn.Roundtrip())
	time.Sleep(15 * time.Millisecond)
}

// chord presses mods, then ks, and lets them go in the other order.
func (f *fakeInput) chord(mods []uint32, ks uint32) {
	for _, m := range mods {
		check(f.conn.Request(f.obj, 12, m, uint32(1)))
	}
	check(f.conn.Request(f.obj, 12, ks, uint32(1)))
	check(f.conn.Request(f.obj, 12, ks, uint32(0)))
	for i := len(mods) - 1; i >= 0; i-- {
		check(f.conn.Request(f.obj, 12, mods[i], uint32(0)))
	}
	check(f.conn.Roundtrip())
	time.Sleep(15 * time.Millisecond)
}

func (f *fakeInput) click(x, y float64, button uint32) {
	check(f.conn.Request(f.obj, 9, wayland.Fixed(x), wayland.Fixed(y))) // pointer_motion_absolute
	check(f.conn.Roundtrip())
	time.Sleep(50 * time.Millisecond)
	check(f.conn.Request(f.obj, 2, button, uint32(1))) // button pressed
	check(f.conn.Request(f.obj, 2, button, uint32(0))) // released
	check(f.conn.Roundtrip())
}

// drag presses the left button at (x0, y0), moves to (x1, y1) in steps and
// releases there: a window's edge, a selection.
func (f *fakeInput) drag(x0, y0, x1, y1 float64, hold time.Duration) {
	check(f.conn.Request(f.obj, 9, wayland.Fixed(x0), wayland.Fixed(y0)))
	check(f.conn.Roundtrip())
	time.Sleep(80 * time.Millisecond)
	check(f.conn.Request(f.obj, 2, uint32(0x110), uint32(1)))
	check(f.conn.Roundtrip())
	for i := 1; i <= 20; i++ {
		t := float64(i) / 20
		check(f.conn.Request(f.obj, 9, wayland.Fixed(x0+(x1-x0)*t), wayland.Fixed(y0+(y1-y0)*t)))
		check(f.conn.Roundtrip())
		time.Sleep(20 * time.Millisecond)
	}
	// Held at the end, moving a little, for a drag that starts late.
	for end := time.Now().Add(hold); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		check(f.conn.Request(f.obj, 9, wayland.Fixed(x1+float64(time.Now().UnixMilli()/50%2)), wayland.Fixed(y1)))
		check(f.conn.Roundtrip())
	}
	check(f.conn.Request(f.obj, 2, uint32(0x110), uint32(0)))
	check(f.conn.Roundtrip())
}

var modifierKeys = map[string]uint32{"ctrl": 0xffe3, "alt": 0xffe9, "shift": 0xffe1}

var namedKeys = map[string]uint32{"Return": 0xff0d, "Escape": 0xff1b, "Tab": 0xff09, "BackSpace": 0xff08, "Control_L": 0xffe3, "Shift_L": 0xffe1, "Insert": 0xff63}

// runeKeysym is the X keysym of r: Latin-1 maps to itself, the rest to the
// Unicode range.
func runeKeysym(r rune) uint32 {
	if r >= 0x20 && r <= 0x7e || r >= 0xa0 && r <= 0xff {
		return uint32(r)
	}
	return 0x01000000 | uint32(r)
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s "+format+"\n", append([]any{time.Now().Format("15:04:05.000")}, args...)...)
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "titan-winprobe:", msg)
	os.Exit(1)
}

// pointerMode is the zkde_screencast pointer mode named s.
func pointerMode(s string) uint32 {
	switch s {
	case "hidden":
		return 1
	case "embedded":
		return 2
	case "metadata":
		return 4
	}
	fail("unknown pointer mode " + s)
	return 0
}
