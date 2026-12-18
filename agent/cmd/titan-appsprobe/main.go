// Command titan-appsprobe is a development client of the remote apps
// protocol (ADR-0034): it runs `titan-agent --apps` (locally, or any command
// that reaches one, such as ssh), publishes apps, rebuilds every window from
// its tiles, acknowledges its frames, can drive one with a small script and
// saves the windows as PNG. It is not shipped.
package main

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

type win struct {
	num     uint32
	appID   string
	title   string
	flags   uint8
	parent  uint32
	img     *image.RGBA
	content protocol.Rect
	shape   []protocol.Rect
	frames  int
}

func main() {
	publish := flag.String("apps", "", "app ids to publish, comma separated")
	catalog := flag.Bool("catalog", false, "print the host's catalog (without icons) and exit")
	script := flag.String("script", "", "steps separated by ';': wait:<d>, launch:<id>, snap, focus:<app>, text:<s> (<app> may be @last, the newest window), key:<code>, click:<app>,<x>,<y>, move:<app>,<x>,<y> (no click), scroll:<app>,<x>,<y>,<120ths of a notch, > 0 up>, down, up, resize:<app>,<w>,<h>, screen:<app>,<w>,<h>,<scale in 120ths> (w 0 puts it back), copy:<s> (into the client's clipboard), copyimg:<PNG file> (the same, an image), ctrl:<code>, chord:<code>,<modifiers>, hide:<w>,<h>,<flags>,<app>... , close:<app>")
	out := flag.String("out", ".", "directory for the PNG files")
	quality := flag.Int("quality", 0, "0 lossless, 1..100 JPEG")
	hover := flag.Bool("hover", true, "the host's pointer follows a plain hover")
	display := flag.String("display", "", "serve in this process the KWin at this Wayland socket (a nested one), instead of running a command")
	runtimeDir := flag.String("runtime-dir", os.Getenv("XDG_RUNTIME_DIR"), "with -display: where its socket and pipewire-0 are")
	bus := flag.String("bus", "", "with -display: its session bus address")
	listen := flag.String("listen", "", "with -display: serve it to the clients that connect to this loopback address, and drive nothing")
	flag.StringVar(&dropDir, "drop-dir", "", "with -display: keep what is dropped in this folder (ADR-0039); empty: no drops")
	flag.Parse()
	cursorDir = *out
	if *listen != "" {
		check(listenNested(*listen, *display, *runtimeDir, *bus))
		return
	}
	var stdin io.WriteCloser
	var stdout io.Reader
	var err error
	if *display != "" {
		stdin, stdout, err = serveNested(*display, *runtimeDir, *bus)
		check(err)
	} else {
		if flag.NArg() == 0 {
			fail("usage: titan-appsprobe [flags] -- <command that runs titan-agent --apps>")
		}
		cmd := exec.Command(flag.Arg(0), flag.Args()[1:]...)
		cmd.Stderr = os.Stderr
		stdin, err = cmd.StdinPipe()
		check(err)
		stdout, err = cmd.StdoutPipe()
		check(err)
		check(cmd.Start())
		defer func() { stdin.Close(); _ = cmd.Wait() }()
	}

	var mu sync.Mutex
	wmu := sync.Mutex{}
	send := func(f protocol.Frame) {
		wmu.Lock()
		defer wmu.Unlock()
		_, _ = stdin.Write(protocol.Encode(f))
	}
	windows := map[uint32]*win{}
	catalogCh := make(chan []byte, 1)
	readDone := make(chan struct{})

	go func() {
		defer close(readDone)
		dec := &protocol.Decoder{Max: protocol.MaxAppsPayload}
		buf := make([]byte, 256*1024)
		for {
			n, err := stdout.Read(buf)
			frames, derr := dec.Feed(buf[:n])
			for _, f := range frames {
				mu.Lock()
				handle(f, windows, send, catalogCh)
				mu.Unlock()
			}
			if derr != nil {
				logf("decode: %v", derr)
				return
			}
			if err != nil {
				if err != io.EOF {
					logf("read: %v", err)
				}
				return
			}
		}
	}()

	apps := strings.ReplaceAll(*publish, ",", "\n")
	helloFlags := protocol.AppsClipboard | protocol.AppsDrop
	if *hover {
		helloFlags |= protocol.AppsHover
	}
	send(protocol.Frame{Type: protocol.TypeAppsHello, Version: protocol.AppsVersion, Quality: uint8(*quality), Flags: helloFlags, Bytes: []byte(apps)})
	if *catalog {
		send(protocol.Frame{Type: protocol.TypeAppsCatalog})
		select {
		case data := <-catalogCh:
			var list []map[string]any
			check(json.Unmarshal(data, &list))
			for _, a := range list {
				icon := len(fmt.Sprint(a["icon"]))
				fmt.Printf("%-45s %-30q wmClass=%-25q icon=%v(%d b64)\n", a["id"], a["name"], a["wmClass"], a["iconType"], icon)
			}
		case <-time.After(10 * time.Second):
			fail("no catalog")
		}
		return
	}

	find := func(app string) *win {
		mu.Lock()
		defer mu.Unlock()
		var best *win
		if app == "@last" {
			for _, w := range windows {
				if best == nil || w.num > best.num {
					best = w
				}
			}
			return best
		}
		for _, w := range windows {
			if (strings.Contains(w.appID, app) || strings.Contains(w.title, app)) && (best == nil || w.num < best.num) {
				best = w
			}
		}
		return best
	}
	shot := 0
	snap := func() {
		mu.Lock()
		defer mu.Unlock()
		for _, w := range windows {
			if w.img == nil {
				continue
			}
			name := filepath.Join(*out, fmt.Sprintf("apps-%d-win%d.png", shot, w.num))
			f, err := os.Create(name)
			check(err)
			check(png.Encode(f, w.img))
			f.Close()
			logf("%s %q %q %dx%d content=%v shape=%v frames=%d", name, w.appID, w.title, w.img.Rect.Dx(), w.img.Rect.Dy(), w.content, w.shape, w.frames)
		}
		shot++
	}
	for _, step := range strings.Split(*script, ";") {
		step = strings.TrimSpace(step)
		if step == "" {
			continue
		}
		verb, arg, _ := strings.Cut(step, ":")
		logf("step %s %q", verb, arg)
		args := strings.Split(arg, ",")
		target := func() *win {
			w := find(args[0])
			if w == nil {
				fail("no window for " + args[0])
			}
			return w
		}
		switch verb {
		case "wait":
			d, err := time.ParseDuration(arg)
			check(err)
			time.Sleep(d)
		case "expect":
			w := find(args[0])
			if w == nil || len(args) < 2 || !strings.Contains(w.appID, args[1]) {
				fail("the window " + args[0] + " is not of " + strings.Join(args[1:], ","))
			}
			logf("window %d %q %q", w.num, w.appID, w.title)
		case "launch":
			send(protocol.Frame{Type: protocol.TypeAppsLaunch, Bytes: []byte(arg)})
		case "snap":
			snap()
		case "focus":
			send(protocol.Frame{Type: protocol.TypeAppsFocus, Window: target().num})
		case "text":
			send(protocol.Frame{Type: protocol.TypeText, Bytes: []byte(arg)})
		case "key":
			code, err := strconv.Atoi(arg)
			check(err)
			if code < 0 || code > 0xffff {
				fail("bad key code")
			}
			send(protocol.Frame{Type: protocol.TypeKey, Key: uint16(code), Action: protocol.ActionPress})
		case "click":
			w := target()
			x, y := atoi16(args[1]), atoi16(args[2])
			button := protocol.ButtonLeft
			if len(args) > 3 && args[3] == "right" {
				button = protocol.ButtonRight
			}
			send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: w.num, X: x, Y: y})
			send(protocol.Frame{Type: protocol.TypePointerButton, Button: button, Pressed: true})
			send(protocol.Frame{Type: protocol.TypePointerButton, Button: button, Pressed: false})
		case "move":
			send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: target().num, X: atoi16(args[1]), Y: atoi16(args[2])})
		case "scroll":
			// scroll:<app>,<x>,<y>,<120ths of a notch> (> 0 up)
			dy, err := strconv.ParseInt(args[3], 10, 16)
			check(err)
			send(protocol.Frame{Type: protocol.TypeAppsPointer, Window: target().num, X: atoi16(args[1]), Y: atoi16(args[2])})
			send(protocol.Frame{Type: protocol.TypeScroll, DY: int16(dy)})
		case "down", "up":
			send(protocol.Frame{Type: protocol.TypePointerButton, Button: protocol.ButtonLeft, Pressed: verb == "down"})
		case "resize":
			send(protocol.Frame{Type: protocol.TypeAppsResize, Window: target().num, Width: atoi16(args[1]), Height: atoi16(args[2])})
		case "screen":
			// screen:<app>,w,h,<scale in 120ths>; w 0 puts the window back.
			send(protocol.Frame{Type: protocol.TypeAppsScreen, Window: target().num, Width: atoi16(args[1]), Height: atoi16(args[2]), Scale: uint16(atoi16(args[3]))})
		case "hide":
			// hide:<w>,<h>,<flags>,<app>...: those apps' windows, and no others.
			send(protocol.Frame{Type: protocol.TypeAppsHide, Width: atoi16(args[0]), Height: atoi16(args[1]), Flags: uint8(atoi16(args[2])), Bytes: []byte(strings.Join(args[3:], "\n"))})
		case "copy":
			// The client's clipboard from now on.
			clipText, clipImage = arg, nil
			send(protocol.Frame{Type: protocol.TypeAppsClipOffer, Flags: protocol.ClipText})
		case "copyimg":
			data, err := os.ReadFile(arg)
			check(err)
			clipText, clipImage = "", data
			send(protocol.Frame{Type: protocol.TypeAppsClipOffer, Flags: protocol.ClipImage})
		case "ctrl":
			code, err := strconv.Atoi(arg)
			check(err)
			send(protocol.Frame{Type: protocol.TypeKey, Key: uint16(code), Mods: protocol.ModCtrl, Action: protocol.ActionPress})
		case "chord":
			// chord:<code>,<modifiers>
			send(protocol.Frame{Type: protocol.TypeKey, Key: uint16(atoi16(args[0])), Mods: uint8(atoi16(args[1])), Action: protocol.ActionPress})
		case "close":
			send(protocol.Frame{Type: protocol.TypeAppsClose, Window: target().num})
		case "dragout":
			// dragout:<n>: the pointer left a window with the button held (after down, move)
			n, err := strconv.ParseUint(args[0], 10, 31)
			check(err)
			send(protocol.Frame{Type: protocol.TypeAppsDragOut, Seq: protocol.DragOutID | uint32(n)})
		case "drop":
			// drop:<app>,<x>,<y>,<file>... or drop:<app>,<x>,<y>,=<text>
			dropping = nil
			var items []protocol.DropItem
			for _, a := range args[3:] {
				if t, ok := strings.CutPrefix(a, "="); ok {
					dropping = append(dropping, []byte(t))
					items = append(items, protocol.DropItem{Kind: protocol.DropText, Size: uint64(len(t))})
					continue
				}
				data, err := os.ReadFile(a)
				check(err)
				dropping = append(dropping, data)
				items = append(items, protocol.DropItem{Kind: protocol.DropFile, Size: uint64(len(data)), Name: filepath.Base(a)})
			}
			send(protocol.Frame{Type: protocol.TypeAppsDrop, Seq: 1, Window: target().num, X: atoi16(args[1]), Y: atoi16(args[2]), Items: items})
		default:
			fail("unknown step " + verb)
		}
	}
	stdin.Close()
	select {
	case <-readDone:
	case <-time.After(3 * time.Second):
	}
}

func handle(f protocol.Frame, windows map[uint32]*win, send func(protocol.Frame), catalogCh chan []byte) {
	switch f.Type {
	case protocol.TypeAppsCatalog:
		select {
		case catalogCh <- f.Bytes:
		default:
		}
	case protocol.TypeAppsWindow:
		w := windows[f.Window]
		if w == nil {
			w = &win{num: f.Window}
			windows[f.Window] = w
			logf("window new %d %q %q parent=%d flags=%d", f.Window, f.AppID, f.Title, f.Parent, f.Flags)
		} else {
			logf("window changed %d %q flags=%d", f.Window, f.Title, f.Flags)
		}
		w.appID, w.title, w.flags, w.parent = f.AppID, f.Title, f.Flags, f.Parent
	case protocol.TypeAppsWindowGone:
		logf("window gone %d", f.Window)
		delete(windows, f.Window)
	case protocol.TypeAppsSize:
		if w := windows[f.Window]; w != nil {
			w.img = image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
			w.content = protocol.Rect{X: f.ContentX, Y: f.ContentY, W: f.ContentW, H: f.ContentH}
			logf("size %d %dx%d content=%v scale=%v", f.Window, f.Width, f.Height, w.content, float64(f.Scale)/protocol.ScaleUnit)
		}
	case protocol.TypeAppsShape:
		if w := windows[f.Window]; w != nil {
			w.shape = f.Rects
			logf("shape %d %v", f.Window, f.Rects)
		}
	case protocol.TypeAppsTile:
		if w := windows[f.Window]; w != nil && w.img != nil {
			if err := drawTile(w.img, f); err != nil {
				logf("tile %d: %v", f.Window, err)
			}
		}
	case protocol.TypeAppsFrameEnd:
		if w := windows[f.Window]; w != nil {
			w.frames++
		}
		send(protocol.Frame{Type: protocol.TypeAppsAck, Window: f.Window, Seq: f.Seq})
	case protocol.TypeCursorShape:
		logf("cursor %dx%d hot %d,%d %s", f.Width, f.Height, f.X, f.Y, saveCursor(f))
	case protocol.TypeAppsAction:
		logf("action %d %d", f.Window, f.Action)
	case protocol.TypeAppsReady:
		logf("ready version %d flags %d", f.Version, f.Flags)
	case protocol.TypeAppsClipGet:
		logf("the host pastes kind=%d id=%d from=%d", f.Flags, f.Seq, f.From)
		if f.Flags == protocol.ClipImage {
			d := protocol.Frame{Type: protocol.TypeAppsClipData, Seq: f.Seq, From: f.From}
			if from := int(f.From); from < len(clipImage) {
				d.Total = uint32(len(clipImage))
				d.Bytes = clipImage[from:min(from+protocol.ClipPiece, len(clipImage))]
			}
			send(d)
			return
		}
		send(protocol.Frame{Type: protocol.TypeAppsClipText, Bytes: []byte(clipText)})
	case protocol.TypeAppsClipText:
		logf("copied on the host: %q", f.Bytes)
	case protocol.TypeAppsClipOffer:
		logf("image copied on the host: id=%d, %d bytes", f.Seq, f.Total)
		hostImage = nil
		send(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: f.Seq})
	case protocol.TypeAppsClipData:
		hostImage = append(hostImage, f.Bytes...)
		if f.Total > 0 && len(hostImage) < int(f.Total) {
			send(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: f.Seq, From: uint32(len(hostImage))})
			return
		}
		name := filepath.Join(cursorDir, "clipboard.png")
		logf("image of the host: %d bytes in %s (%v)", len(hostImage), name, os.WriteFile(name, hostImage, 0o600))
	case protocol.TypeAppsShown:
		logf("shown on the host: %d", f.Flags)
	case protocol.TypeAppsNotice:
		logf("notice: %s", f.Reason)
	case protocol.TypeAppsDragOffer:
		logf("drag out %d: %d items", f.Seq&^protocol.DragOutID, len(f.Items))
		dragged = f.Items
		dir := filepath.Join(cursorDir, "dragout")
		_ = os.RemoveAll(dir)
		check(os.MkdirAll(dir, 0o755))
		for i, it := range f.Items {
			logf("  item %d: kind %d, %d bytes, %q", i, it.Kind, it.Size, it.Name)
			if it.Kind == protocol.DropFolder {
				check(os.MkdirAll(filepath.Join(dir, filepath.FromSlash(it.Name)), 0o755))
			} else if it.Size > 0 {
				// Not from this loop: an in-process agent's pipes have no buffer.
				go send(protocol.Frame{Type: protocol.TypeAppsDropGet, Seq: f.Seq, Item: uint16(i)})
			}
		}
	case protocol.TypeAppsDropData:
		if f.Seq&protocol.DragOutID == 0 || int(f.Item) >= len(dragged) {
			return
		}
		it := dragged[f.Item]
		name := it.Name
		if it.Kind == protocol.DropText {
			name = "texto.txt"
		}
		p := filepath.Join(cursorDir, "dragout", filepath.FromSlash(name))
		w, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o644)
		check(err)
		_, _ = w.WriteAt(f.Bytes, int64(f.At))
		w.Close()
		if len(f.Bytes) == 0 {
			logf("drag out item %d: the host gave no bytes", f.Item)
		} else if next := f.At + uint64(len(f.Bytes)); next < it.Size {
			go send(protocol.Frame{Type: protocol.TypeAppsDropGet, Seq: f.Seq, Item: f.Item, At: next})
		} else {
			logf("drag out item %d: read in %s", f.Item, p)
		}
	case protocol.TypeAppsDropGet:
		d := protocol.Frame{Type: protocol.TypeAppsDropData, Seq: f.Seq, Item: f.Item, At: f.At}
		if int(f.Item) < len(dropping) && f.At < uint64(len(dropping[f.Item])) {
			b := dropping[f.Item][f.At:]
			d.Bytes = b[:min(len(b), protocol.ClipPiece)]
		}
		send(d)
	case protocol.TypeAppsDropDone:
		logf("drop done: result %d %q", f.Action, f.Reason)
	}
}

// dropping is what the probe drops, item by item; dropDir where the host
// keeps what it is given.
var (
	dropping [][]byte
	dropDir  string
	dragged  []protocol.DropItem // what a drag out carries
)

// clipText is the probe's clipboard (a test text), given when the host pastes.
var clipText string

// clipImage is the same for an image, and hostImage the host's as it arrives.
var clipImage, hostImage []byte

// cursorDir is where the pointer's images are saved, and cursors counts them.
var (
	cursorDir string
	cursors   int
)

// saveCursor writes the image of a CURSOR_SHAPE as a PNG and returns its name.
func saveCursor(f protocol.Frame) string {
	zr, err := zlib.NewReader(bytes.NewReader(f.Bytes))
	if err != nil {
		return err.Error()
	}
	raw, err := io.ReadAll(zr)
	if err != nil || len(raw) < f.Width*f.Height*4 {
		return "(short image)"
	}
	img := image.NewNRGBA(image.Rect(0, 0, f.Width, f.Height))
	for i := 0; i < f.Width*f.Height; i++ {
		p := raw[i*4:]
		img.SetNRGBA(i%f.Width, i/f.Width, color.NRGBA{R: p[1], G: p[2], B: p[3], A: p[0]})
	}
	name := filepath.Join(cursorDir, fmt.Sprintf("cursor-%d.png", cursors))
	cursors++
	out, err := os.Create(name)
	if err != nil {
		return err.Error()
	}
	defer out.Close()
	if err := png.Encode(out, img); err != nil {
		return err.Error()
	}
	return name
}

func drawTile(img *image.RGBA, f protocol.Frame) error {
	r := image.Rect(f.X, f.Y, f.X+f.Width, f.Y+f.Height)
	switch f.Encoding {
	case protocol.EncodingFill:
		if len(f.Bytes) < 3 {
			return fmt.Errorf("short fill")
		}
		draw.Draw(img, r, image.NewUniform(color.RGBA{f.Bytes[0], f.Bytes[1], f.Bytes[2], 255}), image.Point{}, draw.Src)
	case protocol.EncodingZlib:
		zr, err := zlib.NewReader(bytes.NewReader(f.Bytes))
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(zr)
		if err != nil {
			return err
		}
		if len(raw) < f.Width*f.Height*3 {
			return fmt.Errorf("short zlib tile")
		}
		for y := 0; y < f.Height; y++ {
			for x := 0; x < f.Width; x++ {
				p := (y*f.Width + x) * 3
				img.SetRGBA(f.X+x, f.Y+y, color.RGBA{raw[p], raw[p+1], raw[p+2], 255})
			}
		}
	case protocol.EncodingJPEG:
		src, err := jpeg.Decode(bytes.NewReader(f.Bytes))
		if err != nil {
			return err
		}
		draw.Draw(img, r, src, image.Point{}, draw.Src)
	default:
		return fmt.Errorf("unknown encoding %d", f.Encoding)
	}
	return nil
}

func atoi16(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	check(err)
	if v < 0 || v > 0xffff {
		fail("out of range: " + s)
	}
	return v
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
	fmt.Fprintln(os.Stderr, "titan-appsprobe:", msg)
	os.Exit(1)
}
