//go:build linux

package wayland

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// ErrNoDrag reports a compositor without what Drop needs: a layer shell to
// put a surface of its own under the pointer, and a data device.
var ErrNoDrag = errors.New("wayland: the compositor cannot take a drag from a client without windows")

// DragPointer is the host's pointer as the caller injects it: absolute
// position in the compositor's logical coordinates and evdev buttons.
type DragPointer interface {
	PointerMotionAbsolute(stream uint32, x, y float64) error
	PointerButton(code int32, pressed bool) error
}

// DropResult is how a Drop ended.
type DropResult int

const (
	// DropDone: the app under the point took the drop and finished it.
	DropDone DropResult = iota
	// DropRefused: nothing under the point takes any of the types.
	DropRefused
)

// btnLeft is evdev's BTN_LEFT.
const btnLeft = 0x110

// dragSize is the side of the surface the drag starts from, in logical pixels.
const dragSize = 8

// acceptTimeout bounds the wait for the app beneath to accept a type.
const acceptTimeout = 1500 * time.Millisecond

// dropTimeout bounds every wait for the compositor, and the app's reading of
// what was dropped.
const dropTimeout = 5 * time.Second

// Drop drags content of these MIME types from nowhere onto point p of the
// desktop and lets it go there, as a user dragging it from another app would
// (ADR-0039): a tiny transparent surface of its own on the overlay layer
// under p takes a press of ptr, which starts a drag on the seat; the surface
// then stops taking the pointer, so that the app beneath gets the drag and,
// with the release, the drop. send writes the content of one type to w, on a
// goroutine of its own; it owns w. outs locates p on a monitor.
//
// It moves the host's one pointer and presses its left button: the caller
// keeps p inside what it serves.
func Drop(c *Conn, outs *Outputs, ptr DragPointer, p image.Point, mimes []string, send func(mime string, w *os.File)) (DropResult, error) {
	d, err := newDrag(c, outs, ptr, p, dragSize)
	if err != nil {
		return 0, err
	}
	defer d.close()

	// The pointer onto it, and a press: its serial starts the drag.
	fx, fy := float64(p.X), float64(p.Y)
	if err := ptr.PointerMotionAbsolute(0, fx, fy); err != nil {
		return 0, err
	}
	if _, err := d.wait(evEnter); err != nil {
		return 0, err
	}
	if err := ptr.PointerButton(btnLeft, true); err != nil {
		return 0, err
	}
	d.pressed = true
	serial, err := d.wait(evPress)
	if err != nil {
		return 0, err
	}

	if d.source, err = c.Create(func(op uint16, m *Message) { d.sourceEvent(op, m, send) }, d.ddm, 0, New{}); err != nil { // create_data_source
		return 0, err
	}
	for _, t := range mimes {
		_ = c.Request(d.source, 0, t) // offer
	}
	_ = c.Request(d.source, 2, uint32(1|2))                                                                // set_actions: copy, move
	if err := c.Request(d.device, 0, Object(d.source), Object(d.surface), Object(0), serial); err != nil { // start_drag
		return 0, err
	}
	// The surface gives the pointer up, so the drag goes to what is beneath.
	region, err := c.Create(nil, d.comp, 1, New{}) // create_region, empty
	if err != nil {
		return 0, err
	}
	_ = c.Request(d.surface, 5, Object(region)) // set_input_region
	_ = c.Request(region, 0)                    // destroy
	c.Forget(region)
	_ = c.Request(d.surface, 6) // commit
	if err := c.Roundtrip(); err != nil {
		return 0, err
	}
	// Moves make the compositor look again under the pointer, and give the
	// app beneath the motion it waits for before it accepts a type; Qt takes
	// a while. Without an accepted type the release only cancels.
	deadline := time.Now().Add(acceptTimeout)
	for i := 0; time.Now().Before(deadline); i++ {
		_ = ptr.PointerMotionAbsolute(0, fx+float64(i%2), fy)
		_ = c.Roundtrip()
		if d.accepted() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = ptr.PointerMotionAbsolute(0, fx, fy)
	_ = c.Roundtrip()
	d.pressed = false
	if err := ptr.PointerButton(btnLeft, false); err != nil {
		return 0, err
	}
	for {
		ev, err := d.next()
		if err != nil {
			return 0, err
		}
		switch ev.kind {
		case evFinished:
			return DropDone, nil
		case evCancelled:
			return DropRefused, nil
		}
	}
}

// newDrag maps a transparent size×size surface of its own on the overlay
// layer, centred on p, with a pointer and a data device of the seat.
func newDrag(c *Conn, outs *Outputs, ptr DragPointer, p image.Point, size int) (*drag, error) {
	need := func(iface string) (Global, error) {
		g, ok := c.Find(iface)
		if !ok {
			return g, ErrNoDrag
		}
		return g, nil
	}
	compG, err := need("wl_compositor")
	if err != nil {
		return nil, err
	}
	shmG, err := need("wl_shm")
	if err != nil {
		return nil, err
	}
	layerG, err := need("zwlr_layer_shell_v1")
	if err != nil {
		return nil, err
	}
	seatG, err := need("wl_seat")
	if err != nil {
		return nil, err
	}
	ddmG, err := need("wl_data_device_manager")
	if err != nil {
		return nil, err
	}
	out, ok := outputAt(outs, p)
	if !ok {
		return nil, errors.New("wayland: the drop point is on no monitor")
	}

	d := &drag{c: c, ptr: ptr, events: make(chan dragEvent, 16)}
	ok = false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	if d.comp, _, err = c.Bind(compG, 4, nil); err != nil {
		return nil, err
	}
	if d.shm, _, err = c.Bind(shmG, 1, nil); err != nil {
		return nil, err
	}
	if d.layer, d.layerVersion, err = c.Bind(layerG, 3, nil); err != nil {
		return nil, err
	}
	if d.seat, d.seatVersion, err = c.Bind(seatG, 5, nil); err != nil {
		return nil, err
	}
	if d.ddm, _, err = c.Bind(ddmG, 3, nil); err != nil {
		return nil, err
	}
	if d.pointer, err = c.Create(d.pointerEvent, d.seat, 0, New{}); err != nil { // get_pointer
		return nil, err
	}
	if d.device, err = c.Create(d.deviceEvent, d.ddm, 1, New{}, Object(d.seat)); err != nil { // get_data_device
		return nil, err
	}

	// The surface, centred on p, on the monitor's overlay layer.
	if d.surface, err = c.Create(nil, d.comp, 0, New{}); err != nil { // create_surface
		return nil, err
	}
	left, top := p.X-out.Logical.Min.X-size/2, p.Y-out.Logical.Min.Y-size/2
	if d.ls, err = c.Create(d.layerEvent, d.layer, 0, New{}, Object(d.surface), Object(out.ID), uint32(3), "titan-ssh-drop"); err != nil { // get_layer_surface, overlay
		return nil, err
	}
	_ = c.Request(d.ls, 0, uint32(size), uint32(size))                  // set_size
	_ = c.Request(d.ls, 1, uint32(1|4))                                 // set_anchor: top, left
	_ = c.Request(d.ls, 2, int32(-1))                                   // set_exclusive_zone: ignore panels
	_ = c.Request(d.ls, 3, int32(top), int32(0), int32(0), int32(left)) // set_margin
	_ = c.Request(d.ls, 4, uint32(0))                                   // set_keyboard_interactivity: none
	if err := c.Request(d.surface, 6); err != nil {                     // commit
		return nil, err
	}
	serial, err := d.wait(evConfigure)
	if err != nil {
		return nil, err
	}
	_ = c.Request(d.ls, 6, serial) // ack_configure
	if d.buf, err = NewShmBuffer(c, d.shm, size, size, 4*size, FormatARGB8888); err != nil {
		return nil, err
	}
	// Fully transparent: the surface takes the pointer, nobody sees it.
	clear(d.buf.Data)
	_ = c.Request(d.surface, 1, Object(d.buf.ID), int32(0), int32(0)) // attach
	_ = c.Request(d.surface, 2, int32(0), int32(0), int32(size), int32(size))
	if err := c.Request(d.surface, 6); err != nil { // commit
		return nil, err
	}
	if err := c.Roundtrip(); err != nil {
		return nil, err
	}
	ok = true
	return d, nil

}

// outputAt is the monitor that has p.
func outputAt(outs *Outputs, p image.Point) (Output, bool) {
	list, _ := outs.List()
	i := slices.IndexFunc(list, func(o Output) bool { return p.In(o.Logical) })
	if i < 0 {
		return Output{}, false
	}
	return list[i], true
}

type dragEventKind int

const (
	evConfigure dragEventKind = iota
	evClosed
	evEnter
	evPress
	evFinished
	evCancelled
	evDragEnter
)

type dragEvent struct {
	kind   dragEventKind
	serial uint32
}

type drag struct {
	c                                    *Conn
	comp, shm, layer, seat, ddm          uint32
	pointer, device, surface, ls, source uint32
	buf                                  *ShmBuffer
	events                               chan dragEvent
	pressed                              bool
	seatVersion, layerVersion            uint32
	ptr                                  DragPointer
	mu                                   sync.Mutex
	target                               bool // the app beneath accepts a type
	offers                               map[uint32][]string
	entered, enterSerial                 uint32 // the offer of the drag over the surface
	once                                 sync.Once
}

func (d *drag) accepted() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.target
}

func (d *drag) post(e dragEvent) {
	select {
	case d.events <- e:
	default:
	}
}

func (d *drag) next() (dragEvent, error) {
	select {
	case e := <-d.events:
		return e, nil
	case <-d.c.Done():
		return dragEvent{}, d.c.Err()
	case <-time.After(dropTimeout):
		return dragEvent{}, errors.New("wayland: the compositor did not answer the drag")
	}
}

// wait returns the serial of the next event of kind, skipping others.
func (d *drag) wait(kind dragEventKind) (uint32, error) {
	for {
		e, err := d.next()
		if err != nil {
			return 0, err
		}
		if e.kind == kind {
			return e.serial, nil
		}
		if e.kind == evClosed || e.kind == evCancelled {
			return 0, errors.New("wayland: the compositor took the drag surface away")
		}
	}
}

func (d *drag) layerEvent(op uint16, m *Message) {
	switch op {
	case 0: // configure
		d.post(dragEvent{kind: evConfigure, serial: m.Uint()})
	case 1: // closed
		d.post(dragEvent{kind: evClosed})
	}
}

func (d *drag) pointerEvent(op uint16, m *Message) {
	switch op {
	case 0: // enter
		serial, surface := m.Uint(), m.Uint()
		if surface == d.surface {
			d.post(dragEvent{kind: evEnter, serial: serial})
		}
	case 3: // button
		serial, _, button, state := m.Uint(), m.Uint(), m.Uint(), m.Uint()
		if button == btnLeft && state == 1 {
			d.post(dragEvent{kind: evPress, serial: serial})
		}
	}
}

func (d *drag) deviceEvent(op uint16, m *Message) {
	switch op {
	case 0: // data_offer: of a drag that enters next, or of the selection
		id := m.Uint()
		d.mu.Lock()
		if d.offers == nil {
			d.offers = map[uint32][]string{}
		}
		d.offers[id] = nil
		d.mu.Unlock()
		d.c.Serve(id, func(op uint16, m *Message) {
			if op == 0 { // offer
				t := m.String()
				d.mu.Lock()
				d.offers[id] = append(d.offers[id], t)
				d.mu.Unlock()
			}
		})
	case 1: // enter: serial, surface, x, y, offer
		serial, surface := m.Uint(), m.Uint()
		_, _ = m.Fixed(), m.Fixed()
		offer := m.Uint()
		if surface == d.surface && offer != 0 {
			d.mu.Lock()
			d.entered, d.enterSerial = offer, serial
			d.mu.Unlock()
			d.post(dragEvent{kind: evDragEnter, serial: serial})
		}
	case 5: // selection: not this one's. Not from the event loop, which
		// a request waits on.
		if id := m.Uint(); id != 0 {
			go d.dropOffer(id)
		}
	}
}

// dropOffer destroys an offer of the compositor's, once.
func (d *drag) dropOffer(id uint32) {
	d.mu.Lock()
	_, ok := d.offers[id]
	delete(d.offers, id)
	d.mu.Unlock()
	if !ok {
		return
	}
	_ = d.c.Request(id, 2) // destroy
	d.c.Forget(id)
}

func (d *drag) sourceEvent(op uint16, m *Message, send func(string, *os.File)) {
	switch op {
	case 1: // send
		mime, fd := m.String(), m.Fd()
		if fd < 0 {
			return
		}
		_ = unix.SetNonblock(fd, true)
		w := os.NewFile(uintptr(fd), "drop")
		go func() {
			_ = w.SetWriteDeadline(time.Now().Add(dropTimeout))
			send(mime, w)
		}()
	case 0: // target: the type the app beneath would take, or none
		d.mu.Lock()
		d.target = m.String() != ""
		d.mu.Unlock()
	case 2: // cancelled
		d.post(dragEvent{kind: evCancelled})
	case 4: // dnd_finished
		d.post(dragEvent{kind: evFinished})
	}
}

// close takes every object away, and lets the button go if a failure left it
// pressed.
func (d *drag) close() {
	d.mu.Lock()
	offers := make([]uint32, 0, len(d.offers))
	for id := range d.offers {
		offers = append(offers, id)
	}
	d.mu.Unlock()
	for _, id := range offers {
		d.dropOffer(id)
	}
	if d.pressed {
		_ = d.ptr.PointerButton(btnLeft, false)
	}
	destroy := func(id uint32, op uint16) {
		if id != 0 {
			_ = d.c.Request(id, op)
			d.c.Forget(id)
		}
	}
	// Globals without a destructor in the version bound are only forgotten:
	// a request they do not have would end the connection.
	forget := func(id uint32) {
		if id != 0 {
			d.c.Forget(id)
		}
	}
	destroy(d.source, 1)
	destroy(d.ls, 7)
	destroy(d.surface, 0)
	if d.buf != nil {
		d.buf.Destroy()
	}
	destroy(d.device, 2) // release (v2, the manager's version 3)
	if d.seatVersion >= 3 {
		destroy(d.pointer, 1) // release
	} else {
		forget(d.pointer)
	}
	if d.seatVersion >= 5 {
		destroy(d.seat, 3) // release
	} else {
		forget(d.seat)
	}
	if d.layerVersion >= 3 {
		destroy(d.layer, 1)
	} else {
		forget(d.layer)
	}
	forget(d.ddm)
	forget(d.shm)
	forget(d.comp)
}

// ErrNothingDragged: no drag came over the point.
var ErrNothingDragged = errors.New("wayland: no drag under the pointer")

// Caught is what a drag of the host offered, read without letting it go.
type Caught struct {
	// Mimes are every type it offered; Data what was read of the wanted ones.
	Mimes []string
	Data  map[string][]byte
}

// catchSize is the side of the surface that catches a drag: big enough for
// the pointer to land on it at once.
const catchSize = 64

// Catch takes the drag an app of the host has going under the pointer, at p
// (ADR-0039): its own surface under p gets the drag, reads the types want
// chooses (each up to limit bytes) and refuses it, so that the release the
// caller then sends cancels it on the host. ErrNothingDragged when no drag
// came over p.
func Catch(c *Conn, outs *Outputs, ptr DragPointer, p image.Point, want func(mimes []string) []string, limit func(mime string) int) (*Caught, error) {
	d, err := newDrag(c, outs, ptr, p, catchSize)
	if err != nil {
		return nil, err
	}
	defer d.close()
	fx, fy := float64(p.X), float64(p.Y)
	deadline := time.Now().Add(acceptTimeout)
	entered := false
	for i := 0; !entered && time.Now().Before(deadline); i++ {
		_ = ptr.PointerMotionAbsolute(0, fx+float64(i%2), fy)
		_ = c.Roundtrip()
		d.mu.Lock()
		entered = d.entered != 0
		d.mu.Unlock()
		if !entered {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if !entered {
		d.mu.Lock()
		n := len(d.offers)
		d.mu.Unlock()
		return nil, fmt.Errorf("%w (%d offers seen)", ErrNothingDragged, n)
	}
	d.mu.Lock()
	offer, serial := d.entered, d.enterSerial
	mimes := slices.Clone(d.offers[offer])
	d.mu.Unlock()
	got := &Caught{Mimes: mimes, Data: map[string][]byte{}}
	for _, mime := range want(mimes) {
		data, err := receive(c, offer, serial, mime, limit(mime))
		if err == nil {
			got.Data[mime] = data
		}
	}
	// No type and no action: letting go over the surface cancels the drag.
	_ = c.Request(offer, 4, uint32(0), uint32(0)) // set_actions
	_ = c.Roundtrip()
	return got, nil
}

// receive reads mime of the offer of a drag over the surface, at most limit
// bytes.
func receive(c *Conn, offer, serial uint32, mime string, limit int) ([]byte, error) {
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		return nil, err
	}
	_ = unix.SetNonblock(p[1], false)
	_ = c.Request(offer, 0, serial, mime)         // accept
	_ = c.Request(offer, 4, uint32(1), uint32(1)) // set_actions: copy
	err := c.Request(offer, 1, mime, Fd(p[1]))    // receive
	unix.Close(p[1])
	r := os.NewFile(uintptr(p[0]), "drag")
	defer r.Close()
	if err != nil {
		return nil, err
	}
	_ = c.Roundtrip()
	_ = r.SetReadDeadline(time.Now().Add(catchTimeout))
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("wayland: what is dragged is too big")
	}
	return data, nil
}

// catchTimeout bounds the reading of one type of a caught drag.
const catchTimeout = 10 * time.Second
