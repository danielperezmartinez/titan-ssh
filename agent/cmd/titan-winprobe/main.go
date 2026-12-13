//go:build linux

// Command titan-winprobe is a development probe for the remote apps task: it
// lists the windows KWin reports through org_kde_plasma_window_management and
// captures one of them through zkde_screencast_unstable_v1 and PipeWire,
// saving the frames as PNG. It is not shipped.
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/pipewire"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/wayland"
)

type window struct {
	obj      uint32
	uuid     string
	title    string
	appID    string
	resource string
	pid      uint32
	state    uint32
	x, y     int32
	w, h     uint32
	parent   uint32
	ready    bool
}

func main() {
	stream := flag.String("stream", "", "capture the first window whose app id, resource name or title contains this")
	frames := flag.Int("frames", 3, "frames to save")
	every := flag.Duration("every", 2*time.Second, "time between saved frames")
	out := flag.String("out", ".", "directory for the PNG files")
	pointer := flag.String("pointer", "hidden", "pointer in the frames: hidden, embedded or metadata")
	flag.Parse()

	runtime := os.Getenv("XDG_RUNTIME_DIR")
	conn, err := wayland.Dial(wayland.SocketPath(runtime, os.Getenv("WAYLAND_DISPLAY")))
	check(err)
	defer conn.Close()

	var mu sync.Mutex
	windows := map[uint32]*window{}

	wmGlobal, ok := conn.Find("org_kde_plasma_window_management")
	if !ok {
		fail("no org_kde_plasma_window_management")
	}
	var wm uint32
	wm, ver, err := conn.Bind(wmGlobal, 16, func(op uint16, m *wayland.Message) {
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
			case 6:
				w.ready = true
			case 7:
				w.parent = m.Uint()
			case 8:
				w.x, w.y, w.w, w.h = m.Int(), m.Int(), m.Uint(), m.Uint()
			case 10:
				w.pid = m.Uint()
			case 16:
				w.resource = m.String()
			}
		}, wm, 2, wayland.New{}, uuid) // get_window_by_uuid
		check(err)
		mu.Lock()
		w.obj = id
		windows[id] = w
		mu.Unlock()
	})
	check(err)
	fmt.Fprintf(os.Stderr, "window management v%d\n", ver)
	for i := 0; i < 3; i++ {
		check(conn.Roundtrip())
	}

	mu.Lock()
	list := make([]*window, 0, len(windows))
	for _, w := range windows {
		list = append(list, w)
	}
	mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].obj < list[j].obj })
	var target *window
	for _, w := range list {
		fmt.Printf("%-38s pid=%-7d app=%-28q res=%-14q state=%#07x geo=%d,%d %dx%d parent=%d %q\n",
			w.uuid, w.pid, w.appID, w.resource, w.state, w.x, w.y, w.w, w.h, w.parent, w.title)
		if target == nil && *stream != "" && w.state&0x1000 == 0 &&
			(strings.Contains(w.appID, *stream) || strings.Contains(w.resource, *stream) || strings.Contains(w.title, *stream)) {
			target = w
		}
	}
	if *stream == "" {
		return
	}
	if target == nil {
		fail("no window matches " + *stream)
	}
	fmt.Fprintf(os.Stderr, "streaming %s %q\n", target.uuid, target.title)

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
	fmt.Fprintf(os.Stderr, "pipewire node %d\n", node)

	ctx := context.Background()
	sock, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: filepath.Join(runtime, "pipewire-0"), Net: "unix"})
	check(err)
	f, err := sock.File()
	check(err)
	sock.Close()
	if os.Getenv("TITAN_AGENT_DEBUG") != "" {
		pipewire.Debugf = func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }
	}
	pw, err := pipewire.NewConn(ctx, int(f.Fd()), "titan-winprobe")
	check(err)
	defer pw.Close()
	st, err := pw.Consume(ctx, node, "titan-winprobe-window")
	check(err)
	check(st.WaitFrame(5 * time.Second))
	for i := 0; i < *frames; i++ {
		if i > 0 {
			time.Sleep(*every)
		}
		w, h := st.Size()
		buf := make([]uint32, w*h)
		if !st.Read(buf, w, h) {
			fmt.Fprintln(os.Stderr, "size changed, retrying")
			continue
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for p, v := range buf {
			img.Set(p%w, p/w, color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
		}
		name := filepath.Join(*out, fmt.Sprintf("window-%d.png", i))
		pf, err := os.Create(name)
		check(err)
		check(png.Encode(pf, img))
		pf.Close()
		mu.Lock()
		fmt.Fprintf(os.Stderr, "%s %dx%d (window %dx%d state=%#x)\n", name, w, h, target.w, target.h, target.state)
		mu.Unlock()
	}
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
