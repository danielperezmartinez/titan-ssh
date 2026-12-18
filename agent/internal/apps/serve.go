package apps

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/clip"
	"hash/fnv"
	"image"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/drop"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/inject"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/screen"
)

// Rect is a rectangle in the desktop's logical coordinates.
type Rect struct{ X, Y, W, H int }

// Window is a host window as the backend reports it.
type Window struct {
	ID       string // stable while the window lives (KWin's UUID)
	AppID    string
	Resource string
	Title    string
	Parent   string // the ID of the window it is a transient of
	Active   bool
	// Bare tells that the host puts no frame on it: the app draws its own
	// title bar, or has none.
	Bare                 bool
	Minimized, Maximized bool
	// Frame is the window with its decoration; Client without it.
	Frame, Client Rect
	// Scale is the pixels per logical pixel of its stream: its screen's.
	// 0 counts as 1.
	Scale float64
}

// Capture is one window's stream of frames.
type Capture interface {
	// Size is the size of the last frame (0×0 before the first).
	Size() (w, h int)
	// ReadARGB copies the last frame into dst (0xAARRGGBB); false when it
	// has another size.
	ReadARGB(dst []uint32, w, h int) bool
	// Done is closed when the stream ends (the window closed).
	Done() <-chan struct{}
	Close()
}

// Cursorer is a Capture that also reports the pointer, visible only while it
// is over the window: its image is what the client shows over the copy.
type Cursorer interface {
	Cursor() screen.Cursor
}

// Backend is the compositor side of a session.
type Backend interface {
	Windows() []Window
	// Changed signals (coalesced) that the windows changed.
	Changed() <-chan struct{}
	// Done is closed when the backend can serve no more.
	Done() <-chan struct{}
	Open(id string) (Capture, error)
	// Activate gives the window the focus and returns once it has it.
	Activate(id string) error
	CloseWindow(id string) error
	// Resize gives the window a client area of w×h.
	Resize(id string, w, h int) error
	// Input injects at desktop coordinates (MoveTo).
	Input() inject.Injector
	// Catalog is the host's apps, icons loaded.
	Catalog() []App
	// Launch starts app on the host's desktop.
	Launch(app App) error
}

// Options tune a session; the zero value takes the defaults.
type Options struct {
	Interval     time.Duration // shortest time between two captures of a window
	IdleInterval time.Duration // once a window stops changing
	RefineAfter  time.Duration // still time before JPEG tiles go again lossless
	MaxInFlight  int           // frames per window waiting for their acknowledgement
	SyncInterval time.Duration // how often the window list is checked without a change signal
	HelloTimeout time.Duration
	// DropDir is where what the client drops is kept on the host (ADR-0039);
	// empty: the client cannot drop.
	DropDir string
}

func (o Options) withDefaults() Options {
	if o.Interval <= 0 {
		o.Interval = 33 * time.Millisecond
	}
	if o.IdleInterval <= 0 {
		o.IdleInterval = 100 * time.Millisecond
	}
	if o.RefineAfter <= 0 {
		o.RefineAfter = 400 * time.Millisecond
	}
	if o.MaxInFlight <= 0 {
		o.MaxInFlight = 2
	}
	if o.SyncInterval <= 0 {
		o.SyncInterval = time.Second
	}
	if o.HelloTimeout <= 0 {
		o.HelloTimeout = 15 * time.Second
	}
	return o
}

// Debugf, when set, logs what a session does (TITAN_AGENT_DEBUG).
var Debugf func(format string, args ...any)

func debugf(format string, args ...any) {
	if Debugf != nil {
		Debugf(format, args...)
	}
}

// ErrNoHello reports a client that never sent APPS_HELLO.
var ErrNoHello = errors.New("apps: the client sent no APPS_HELLO")

// Notice codes of APPS_NOTICE.
const (
	NoticeLaunchFailed = "E_APP_LAUNCH"
	NoticeNotPublished = "E_APP_NOT_PUBLISHED"
	NoticeStreamFailed = "E_APP_STREAM"
)

// Serve runs one remote apps connection until the client goes away or the
// backend ends.
func Serve(conn io.ReadWriter, b Backend, opt Options) error {
	s := &server{
		b: b, opt: opt.withDefaults(),
		out:     &writer{w: bufio.NewWriterSize(conn, 64*1024)},
		windows: map[string]*served{}, byNum: map[uint32]*served{},
		screens: make(chan screenOrder, 64), resync: make(chan struct{}, 1),
		strays: map[string]time.Time{},
		hello:  make(chan struct{}), done: make(chan struct{}), writeErr: make(chan error, 1),
	}
	s.clip = s.newClip()
	s.input = inject.NewHandler(b.Input(), &s.inputMu)
	defer s.input.Release()
	defer func() {
		s.mu.Lock()
		if s.drop != nil {
			s.drop.Close()
		}
		s.mu.Unlock()
	}()
	go s.read(conn)

	select {
	case <-s.hello:
	case <-s.done:
		return s.readErr
	case <-time.After(s.opt.HelloTimeout):
		return ErrNoHello
	}
	defer s.stopAll()
	go s.placeWindows()

	tick := time.NewTicker(s.opt.SyncInterval)
	defer tick.Stop()
	for {
		if err := s.sync(); err != nil {
			return err
		}
		select {
		case <-s.done:
			return s.readErr
		case <-b.Done():
			return errors.New("apps: the desktop connection ended")
		case err := <-s.writeErr:
			return err
		case <-b.Changed():
		case <-s.resync:
		case <-tick.C:
		}
	}
}

type server struct {
	b   Backend
	opt Options
	out *writer

	mu        sync.Mutex
	published []App
	windows   map[string]*served // by backend id
	byNum     map[uint32]*served
	next      uint32
	writeErr  chan error
	// The JPEG quality the client asked for (0 lossless).
	qualityLocked int
	// Whether the host's pointer follows a plain hover (APPS_HELLO flags).
	hover bool
	// The protocol version the client speaks.
	version uint8
	// The client's clipboard, while it shares it (clipboard.go).
	clip *clip.Link
	// What the client drops (drop.go), under mu; nil until it asks.
	drop   *drop.Receiver
	offers *drop.Offers
	// Windows for a screen of their own, in order (phone.go).
	screens chan screenOrder
	// What the client hides from the host's monitors (hide.go).
	hide   hiding
	resync chan struct{} // asks for a sync
	// The windows of other apps, and when each appeared; only sync uses it.
	strays map[string]time.Time

	inputMu sync.Mutex
	input   *inject.Handler
	// Where the client's pointer is (a window and a point of its frame),
	// and which window the keys go to.
	ptrWin   uint32
	ptrX     int
	ptrY     int
	ptrValid bool
	buttons  int
	focus    uint32
	// What the client's last press may do to its window (winops.go).
	press press

	// The pointer image the client has, as a hash.
	cursorMu   sync.Mutex
	cursorSum  uint64
	cursorSent bool

	hello   chan struct{}
	helloOK bool
	done    chan struct{}
	readErr error
}

// served is one window being sent to the client.
type served struct {
	num  uint32
	id   string   // the backend's
	win  Window   // under mu, and only sync writes it
	bare bareness // under server.mu
	// hidden: it was sent to the screen nobody sees. Under server.mu.
	hidden bool
	stop   chan struct{}
	wake   chan struct{}
	done   chan struct{}

	mu     sync.Mutex
	acked  uint32
	w, h   int     // the last frame's size
	scale  float64 // its pixels per logical pixel
	shape  []Rect  // its popups, frame pixels
	client Rect    // its client area, frame pixels
}

// fail ends the session with err (the first one wins): a window's sender
// could not write.
func (s *server) fail(err error) {
	select {
	case s.writeErr <- err:
	default:
	}
}

// writer is the connection's buffered writer, shared by the windows: each
// frame goes out whole.
type writer struct {
	mu sync.Mutex
	w  *bufio.Writer
}

func (o *writer) emit(frames ...protocol.Frame) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, f := range frames {
		if _, err := o.w.Write(protocol.Encode(f)); err != nil {
			return err
		}
	}
	return o.w.Flush()
}

// matches reports whether w belongs to a published app.
func (s *server) matches(w Window) bool {
	for _, a := range s.published {
		if a.Matches(w.AppID, w.Resource) {
			return true
		}
	}
	return false
}

// sync brings the served windows in line with the backend's.
func (s *server) sync() error {
	current := map[string]Window{}
	s.mu.Lock()
	var orders []screenOrder
	others := map[string]time.Time{}
	for _, w := range s.b.Windows() {
		if w.Frame.W <= 0 || w.Frame.H <= 0 {
			continue
		}
		if s.matches(w) {
			current[w.ID] = w
			continue
		}
		// The client does not show it, so it must not open where nobody sees it.
		since, known := s.strays[w.ID]
		if !known {
			since = time.Now()
		}
		others[w.ID] = since
		// A new window is told before it is in its place.
		if time.Since(since) < straySettle {
			orders = append(orders, screenOrder{id: w.ID, evict: true})
		}
	}
	s.strays = others
	var gone []*served
	for id, sv := range s.windows {
		if _, ok := current[id]; !ok {
			gone = append(gone, sv)
			delete(s.windows, id)
			delete(s.byNum, sv.num)
		}
	}
	var announce []protocol.Frame
	var start []*served
	var changed []change
	// Parents first, so a dialog's parent has its number when it is announced.
	ids := make([]string, 0, len(current))
	for id, w := range current {
		if w.Parent == "" {
			ids = append(ids, id)
		}
	}
	for id, w := range current {
		if w.Parent != "" {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		w := current[id]
		sv, ok := s.windows[id]
		if !ok {
			s.next++
			sv = &served{num: s.next, id: id, win: w, stop: make(chan struct{}), wake: make(chan struct{}, 1), done: make(chan struct{})}
			sv.bare.shown = w.Bare
			s.windows[id] = sv
			s.byNum[sv.num] = sv
			start = append(start, sv)
			announce = append(announce, s.windowFrame(sv))
			continue
		}
		sv.mu.Lock()
		old := sv.win
		sv.win = w
		sv.mu.Unlock()
		changed = append(changed, change{sv: sv, old: old, now: w})
		if sv.bare.update(w.Bare, time.Now()) || old.Title != w.Title || old.Active != w.Active || old.Parent != w.Parent || old.AppID != w.AppID {
			announce = append(announce, s.windowFrame(sv))
		}
	}
	version := s.version
	orders = append(orders, s.hideOrders()...)
	s.mu.Unlock()

	if version >= 3 {
		for _, c := range changed {
			announce = append(announce, s.windowActions(c)...)
		}
	}
	for _, sv := range gone {
		close(sv.stop)
		<-sv.done
		announce = append(announce, protocol.Frame{Type: protocol.TypeAppsWindowGone, Window: sv.num})
		s.order(screenOrder{id: sv.id})
	}
	for _, o := range orders {
		s.order(o)
	}
	if len(announce) > 0 {
		if err := s.out.emit(announce...); err != nil {
			return err
		}
	}
	for _, sv := range start {
		go s.serveWindow(sv)
	}
	return nil
}

// straySettle is how long a new window may take to be in its place.
const straySettle = 2 * time.Second

// windowFrame is the APPS_WINDOW of sv. Called under s.mu.
func (s *server) windowFrame(sv *served) protocol.Frame {
	w := sv.win
	f := protocol.Frame{Type: protocol.TypeAppsWindow, Window: sv.num, AppID: w.AppID, Title: w.Title}
	if w.Active {
		f.Flags |= protocol.WindowActive
	}
	if sv.bare.shown {
		f.Flags |= protocol.WindowBare
	}
	if p, ok := s.windows[w.Parent]; ok && w.Parent != "" {
		f.Parent = p.num
		f.Flags |= protocol.WindowDialog
	}
	return f
}

func (s *server) stopAll() {
	s.mu.Lock()
	all := make([]*served, 0, len(s.windows))
	for _, sv := range s.windows {
		all = append(all, sv)
	}
	s.windows, s.byNum = map[string]*served{}, map[uint32]*served{}
	s.mu.Unlock()
	for _, sv := range all {
		close(sv.stop)
		<-sv.done
	}
}

// serveWindow sends one window's frames until it is stopped or its stream
// ends.
func (s *server) serveWindow(sv *served) {
	defer close(sv.done)
	cap, err := s.b.Open(sv.id)
	if err != nil {
		_ = s.out.emit(protocol.Frame{Type: protocol.TypeAppsNotice, Reason: NoticeStreamFailed + " " + err.Error()})
		return
	}
	defer cap.Close()

	var (
		enc         *screen.Encoder
		argb, rgb   []uint32
		fw, fh      int
		seq         uint32
		lastChange  = time.Now()
		interval    = s.opt.Interval
		shape       []Rect
		client      Rect
		scale       float64
		shown       Window    // the window as its last frame showed it
		staleSince  time.Time // when its report stopped being of that frame
		emitTile    = func(f protocol.Frame) error { return s.out.emitOne(sv.num, f) }
		nextCapture time.Time
		cursorSeen  uint32
	)
	cursorer, _ := cap.(Cursorer)
	for {
		if cursorer != nil {
			if c := cursorer.Cursor(); c.Visible && c.Serial != cursorSeen && len(c.Pixels) > 0 {
				cursorSeen = c.Serial
				if err := s.sendCursor(c); err != nil {
					s.fail(err)
					return
				}
			}
		}

		sv.mu.Lock()
		credit := seq-sv.acked < uint32(s.opt.MaxInFlight)
		win := sv.win
		sv.mu.Unlock()

		if credit && !time.Now().Before(nextCapture) {
			w, h := cap.Size()
			if w > 0 && h > 0 {
				full := false
				if w != fw || h != fh || enc == nil {
					fw, fh = w, h
					enc = screen.NewEncoder(w, h)
					argb, rgb = make([]uint32, w*h), make([]uint32, w*h)
					full = true
				}
				if cap.ReadARGB(argb, w, h) {
					// The window has another size but its frame is still the old one.
					if !full && resized(shown, win) && !fits(win, w, h) {
						if staleSince.IsZero() {
							staleSince = time.Now()
						}
						if time.Since(staleSince) < staleFrame {
							win = shown
						}
					} else {
						staleSince = time.Time{}
					}
					shown = win
					ns := frameScale(win, w, h, scale)
					nc := clientIn(win, w, h, ns)
					if full || nc != client || ns != scale {
						client, scale = nc, ns
						if err := s.out.emit(protocol.Frame{Type: protocol.TypeAppsSize, Window: sv.num,
							Width: w, Height: h, ContentX: nc.X, ContentY: nc.Y, ContentW: nc.W, ContentH: nc.H,
							Scale: uint16(math.Round(ns * protocol.ScaleUnit))}); err != nil {
							s.fail(err)
							return
						}
					}
					np := popups(argb, w, h, win, scale)
					for i, p := range argb {
						if empty(p) {
							rgb[i] = 0
						} else {
							rgb[i] = p & 0xffffff
						}
					}
					quality := s.quality()
					n, err := enc.Encode(rgb, full, quality, emitTile)
					if err != nil {
						s.fail(err)
						return
					}
					shapeChanged := !sameRects(np, shape)
					if shapeChanged {
						debugf("apps: window %d frame %dx%d, window %v client %v, popups %v", sv.num, w, h, win.Frame, win.Client, np)
						shape = np
						if err := s.out.emit(shapeFrame(sv.num, shape)); err != nil {
							s.fail(err)
							return
						}
					}
					if n > 0 {
						lastChange = time.Now()
						interval = s.opt.Interval
					} else if time.Since(lastChange) >= s.opt.RefineAfter && enc.Lossy() {
						if n, err = enc.Refine(emitTile); err != nil {
							s.fail(err)
							return
						}
					} else if time.Since(lastChange) >= s.opt.RefineAfter {
						interval = s.opt.IdleInterval
					}
					sv.mu.Lock()
					sv.w, sv.h, sv.scale, sv.shape, sv.client = w, h, scale, shape, client
					sv.mu.Unlock()
					if n > 0 || shapeChanged || full {
						seq++
						if err := s.out.emit(protocol.Frame{Type: protocol.TypeAppsFrameEnd, Window: sv.num, Seq: seq}); err != nil {
							s.fail(err)
							return
						}
					}
				}
			}
			nextCapture = time.Now().Add(interval)
		}

		wait := time.Until(nextCapture)
		if !credit {
			wait = s.opt.IdleInterval
		}
		timer := time.NewTimer(max(wait, time.Millisecond))
		select {
		case <-sv.stop:
			timer.Stop()
			return
		case <-cap.Done():
			timer.Stop()
			return
		case <-sv.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// sendCursor sends the pointer's image unless it is the one the client has:
// every window's stream reports the same pointer as it crosses them.
func (s *server) sendCursor(c screen.Cursor) error {
	h := fnv.New64a()
	var b [4]byte
	for _, v := range []uint32{uint32(c.Width), uint32(c.Height), uint32(c.HotX), uint32(c.HotY)} {
		binary.BigEndian.PutUint32(b[:], v)
		h.Write(b[:])
	}
	for _, p := range c.Pixels {
		binary.BigEndian.PutUint32(b[:], p)
		h.Write(b[:])
	}
	sum := h.Sum64()
	s.cursorMu.Lock()
	if s.cursorSent && s.cursorSum == sum {
		s.cursorMu.Unlock()
		return nil
	}
	s.cursorSent, s.cursorSum = true, sum
	s.cursorMu.Unlock()
	debugf("apps: cursor %dx%d hot %d,%d", c.Width, c.Height, c.HotX, c.HotY)
	return s.out.emit(screen.CursorShape(c))
}

// emitOne sends a tile of window num: the encoder's SCREEN_TILE as an
// APPS_TILE, buffered (the frame end flushes).
func (o *writer) emitOne(num uint32, t protocol.Frame) error {
	f := protocol.Frame{Type: protocol.TypeAppsTile, Window: num, X: t.X, Y: t.Y, Width: t.Width, Height: t.Height, Encoding: t.Encoding, Bytes: t.Bytes}
	o.mu.Lock()
	defer o.mu.Unlock()
	_, err := o.w.Write(protocol.Encode(f))
	return err
}

func (s *server) quality() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.qualityLocked
}

// staleFrame is how long a frame may keep its size after its window changed
// before it counts as a frame of the new one (a menu made it bigger).
const staleFrame = 500 * time.Millisecond

func resized(a, b Window) bool {
	return a.Frame.W != b.Frame.W || a.Frame.H != b.Frame.H || a.Scale != b.Scale
}

// fits tells whether a w×h frame is exactly the window, no popups out of it.
func fits(win Window, w, h int) bool { return sizedAt(win, w, h, win.Scale) }

func sizedAt(win Window, w, h int, s float64) bool {
	if s <= 0 {
		s = 1
	}
	return abs(scaled(win.Frame.W, s)-w) <= 1 && abs(scaled(win.Frame.H, s)-h) <= 1
}

// frameScale is the pixels per logical pixel of a w×h frame of win: the one
// that gives its size, as the frame and the window's report change at
// different times; prev is the scale of the frame before. Popups that stick
// out make the frame bigger than any gives.
func frameScale(win Window, w, h int, prev float64) float64 {
	now := win.Scale
	if now <= 0 {
		now = 1
	}
	for _, s := range []float64{now, prev} {
		if s > 0 && sizedAt(win, w, h, s) {
			return s
		}
	}
	if prev > 0 && (w+1 < scaled(win.Frame.W, now) || h+1 < scaled(win.Frame.H, now)) {
		return prev
	}
	return now
}

// scaled is v logical pixels in pixels of scale s; logical is the way back.
func scaled(v int, s float64) int { return int(math.Round(float64(v) * s)) }

func logical(v int, s float64) int {
	if s <= 0 {
		return v
	}
	return int(math.Round(float64(v) / s))
}

// pixels is r in the pixels of a frame of scale s.
func (r Rect) pixels(s float64) Rect {
	x, y := scaled(r.X, s), scaled(r.Y, s)
	return Rect{X: x, Y: y, W: scaled(r.X+r.W, s) - x, H: scaled(r.Y+r.H, s) - y}
}

// clientIn is where the window's client area falls in a w×h frame of it of
// this scale: the frame starts at the window's decorated top left (popups
// sticking out add to the right and the bottom).
func clientIn(win Window, w, h int, scale float64) Rect {
	r := Rect{X: win.Client.X - win.Frame.X, Y: win.Client.Y - win.Frame.Y, W: win.Client.W, H: win.Client.H}
	if r.W <= 0 || r.H <= 0 {
		r = Rect{0, 0, win.Frame.W, win.Frame.H}
	}
	r = r.pixels(scale)
	r.X, r.Y = clamp(r.X, 0, w), clamp(r.Y, 0, h)
	r.W, r.H = clamp(r.W, 0, w-r.X), clamp(r.H, 0, h-r.Y)
	return r
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

// popupCell is the grid popups are found on.
const popupCell = 16

// edgeMargin is how far past its geometry, in logical pixels, a window may
// still draw: Breeze's
// one-pixel outline sits just outside it, and would join every cell around
// the window into one "popup".
const edgeMargin = 4

// popups finds the opaque parts of a frame outside the window (its frame
// geometry): the popups that stick out of it, as the bounding boxes of the
// connected opaque cells of a 16-pixel grid. KWin fills the rest of the
// frame with transparent black, which arrives as plain black when the
// stream's format has no alpha: so pure black counts as empty too (a menu
// is never pure black over a whole cell).
func popups(argb []uint32, w, h int, win Window, scale float64) []Rect {
	margin := int(math.Ceil(edgeMargin * scale))
	ew, eh := scaled(win.Frame.W, scale)+margin, scaled(win.Frame.H, scale)+margin
	if w <= ew && h <= eh {
		return nil
	}
	gw, gh := (w+popupCell-1)/popupCell, (h+popupCell-1)/popupCell
	opaque := make([]bool, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			x0, y0 := gx*popupCell, gy*popupCell
			if x0+popupCell <= ew && y0+popupCell <= eh {
				continue // wholly inside the window
			}
		cell:
			for y := y0; y < min(y0+popupCell, h); y++ {
				for x := x0; x < min(x0+popupCell, w); x++ {
					if (x >= ew || y >= eh) && !empty(argb[y*w+x]) {
						opaque[gy*gw+gx] = true
						break cell
					}
				}
			}
		}
	}
	var out []Rect
	seen := make([]bool, len(opaque))
	for i, o := range opaque {
		if !o || seen[i] {
			continue
		}
		b := image.Rect(i%gw, i/gw, i%gw+1, i/gw+1)
		stack := []int{i}
		seen[i] = true
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cx, cy := c%gw, c/gw
			b = b.Union(image.Rect(cx, cy, cx+1, cy+1))
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				nx, ny := cx+d[0], cy+d[1]
				if nx < 0 || ny < 0 || nx >= gw || ny >= gh {
					continue
				}
				n := ny*gw + nx
				if opaque[n] && !seen[n] {
					seen[n] = true
					stack = append(stack, n)
				}
			}
		}
		r := Rect{b.Min.X * popupCell, b.Min.Y * popupCell, b.Dx() * popupCell, b.Dy() * popupCell}
		r.W, r.H = min(r.W, w-r.X), min(r.H, h-r.Y)
		out = append(out, r)
	}
	return out
}

// empty tells a pixel of the frame that nothing covers.
func empty(p uint32) bool { return p>>24 == 0 || p&0xffffff == 0 }

func sameRects(a, b []Rect) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func shapeFrame(num uint32, rs []Rect) protocol.Frame {
	f := protocol.Frame{Type: protocol.TypeAppsShape, Window: num}
	for _, r := range rs {
		f.Rects = append(f.Rects, protocol.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H})
	}
	return f
}

// read handles the client's frames until the connection ends.
func (s *server) read(conn io.Reader) {
	defer close(s.done)
	dec := &protocol.Decoder{Max: protocol.MaxClipText}
	buf := make([]byte, 16*1024)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			frames, derr := dec.Feed(buf[:n])
			for _, f := range frames {
				s.handle(f)
			}
			if derr != nil {
				s.readErr = derr
				return
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				s.readErr = err
			}
			return
		}
	}
}

func (s *server) handle(f protocol.Frame) {
	if s.handleDrop(f) {
		return
	}
	switch f.Type {
	case protocol.TypeAppsHello:
		s.onHello(f)
	case protocol.TypeAppsCatalog:
		data, _ := json.Marshal(s.b.Catalog())
		if err := s.out.emit(protocol.Frame{Type: protocol.TypeAppsCatalog, Bytes: data}); err != nil {
			s.fail(err)
		}
	case protocol.TypeAppsAck:
		if sv := s.window(f.Window); sv != nil {
			sv.mu.Lock()
			if f.Seq > sv.acked {
				sv.acked = f.Seq
			}
			sv.mu.Unlock()
			poke(sv.wake)
		}
	case protocol.TypeAppsLaunch:
		s.launch(string(f.Bytes))
	case protocol.TypeAppsClose:
		if sv := s.window(f.Window); sv != nil {
			_ = s.b.CloseWindow(sv.id)
		}
	case protocol.TypeAppsResize:
		if sv := s.window(f.Window); sv != nil && f.Width > 0 && f.Height > 0 {
			sv.mu.Lock()
			scale := sv.scale
			sv.mu.Unlock()
			_ = s.b.Resize(sv.id, logical(f.Width, scale), logical(f.Height, scale))
		}
	case protocol.TypeAppsScreen:
		if sv := s.window(f.Window); sv != nil {
			s.order(screenOrder{id: sv.id, w: f.Width, h: f.Height, scale: float64(f.Scale) / protocol.ScaleUnit})
		}
	case protocol.TypeAppsHide:
		s.onHide(f)
	case protocol.TypeAppsClipOffer, protocol.TypeAppsClipText, protocol.TypeAppsClipGet, protocol.TypeAppsClipData:
		s.clip.Handle(f)
	default:
		s.handleInput(f)
	}
}

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (s *server) window(num uint32) *served {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byNum[num]
}

func (s *server) onHello(f protocol.Frame) {
	catalog := s.b.Catalog()
	var published []App
	for _, id := range strings.Split(string(f.Bytes), "\n") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		published = append(published, findApp(catalog, id))
	}
	s.mu.Lock()
	s.published = published
	s.version = f.Version
	s.hover = f.Flags&protocol.AppsHover != 0
	s.qualityLocked = int(f.Quality)
	if s.qualityLocked == protocol.QualityAuto {
		s.qualityLocked = 75
	}
	first := !s.helloOK
	s.helloOK = true
	s.mu.Unlock()
	if f.Version >= 4 {
		ready := protocol.Frame{Type: protocol.TypeAppsReady, Version: protocol.AppsVersion}
		manual := f.Flags&protocol.AppsClipManual != 0
		if s.clip.Set(f.Flags&protocol.AppsClipboard != 0, f.Version >= 6, manual) {
			ready.Flags |= protocol.AppsReadyClipboard
			if manual {
				ready.Flags |= protocol.AppsReadyClipManual
			}
		}
		if s.shareDrop(f.Version >= 7 && f.Flags&protocol.AppsDrop != 0) {
			ready.Flags |= protocol.AppsReadyDrop
		}
		if err := s.out.emit(ready); err != nil {
			s.fail(err)
		}
	}
	if first {
		close(s.hello)
	}
}

func (s *server) launch(id string) {
	s.mu.Lock()
	var app *App
	for i := range s.published {
		if s.published[i].ID == id {
			app = &s.published[i]
		}
	}
	s.mu.Unlock()
	var notice string
	switch {
	case app == nil:
		notice = NoticeNotPublished + " " + id + " is not published in this session"
	case app.Exec == "":
		notice = NoticeLaunchFailed + " " + id + " has no desktop entry on the host"
	default:
		if err := s.b.Launch(*app); err != nil {
			notice = NoticeLaunchFailed + " " + err.Error()
		}
	}
	if notice != "" {
		_ = s.out.emit(protocol.Frame{Type: protocol.TypeAppsNotice, Reason: notice})
	}
}
