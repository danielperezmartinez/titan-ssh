//go:build linux

// Package ei is a minimal sender of the EI protocol (libei's wire protocol),
// in pure Go: it asks an EIS server, the compositor, for a device that
// scrolls, and turns its wheel.
//
// KWin's other input ways (org_kde_kwin_fake_input, and its portal's Notify
// methods, which end in it) reach the apps as a wl_pointer.axis alone, with
// neither a source nor notches. The protocol allows that, but GPUI apps (Zed)
// drop it. A wheel turned through EI arrives as a real one, with its notches.
package ei

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Interfaces, as the protocol names them.
const (
	ifConnection = "ei_connection"
	ifCallback   = "ei_callback"
	ifPingpong   = "ei_pingpong"
	ifSeat       = "ei_seat"
	ifDevice     = "ei_device"
	ifPointer    = "ei_pointer"
	ifScroll     = "ei_scroll"
	ifButton     = "ei_button"
	ifHandshake  = "ei_handshake"
)

const (
	headerSize = 16
	// maxMessage bounds a message: the ones for this client are tiny.
	maxMessage = 64 * 1024
	// writeTimeout bounds a write to a server that stopped reading.
	writeTimeout = 2 * time.Second

	contextSender = uint32(2)
)

// ErrNotReady reports a wheel that cannot turn now: the server paused or
// removed the device, or the connection ended.
var ErrNotReady = errors.New("ei: no device to scroll with")

// device is an ei_device the server offered.
type device struct {
	id, scroll uint64
	resumed    bool
}

// Wheel is a connection to an EIS server with a device that scrolls.
type Wheel struct {
	conn  net.Conn
	name  string
	ready chan struct{} // closed when a device can first be used
	done  chan struct{} // closed when the connection ends
	err   error         // why, once done is closed

	mu       sync.Mutex
	objects  map[uint64]string // interface of each live object
	caps     map[uint64]uint64 // per seat, the capabilities to bind
	devices  map[uint64]*device
	serial   uint32
	sequence uint32
	isReady  bool
}

// Open speaks EI on fd, which it owns from here, as name, and waits up to
// timeout for a device that scrolls.
func Open(fd int, name string, timeout time.Duration) (*Wheel, error) {
	f := os.NewFile(uintptr(fd), "eis")
	conn, err := net.FileConn(f)
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("ei: %w", err)
	}
	return open(conn, name, timeout)
}

func open(conn net.Conn, name string, timeout time.Duration) (*Wheel, error) {
	w := &Wheel{
		conn: conn, name: name, ready: make(chan struct{}), done: make(chan struct{}),
		objects: map[uint64]string{0: ifHandshake}, caps: map[uint64]uint64{}, devices: map[uint64]*device{},
	}
	go func() {
		w.err = w.read()
		conn.Close()
		close(w.done)
	}()
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-w.ready:
		return w, nil
	case <-w.done:
		return nil, w.err
	case <-t.C:
		w.Close()
		return nil, ErrNotReady
	}
}

// Close ends the connection.
func (w *Wheel) Close() {
	w.conn.Close()
	<-w.done
}

// Scroll turns the wheel by dx, dy in 1/120 of a notch: dy > 0 down, dx > 0
// right, as the protocol has them.
func (w *Wheel) Scroll(dx, dy int32) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case <-w.done:
		return ErrNotReady
	default:
	}
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts); err != nil {
		return err
	}
	for _, d := range w.devices {
		if d.scroll == 0 || !d.resumed {
			continue
		}
		return w.write(append(
			message(d.scroll, 2, uint32(dx), uint32(dy)),           // scroll_discrete
			message(d.id, 3, w.serial, uint64(ts.Nano()/1000))...)) // frame
	}
	return ErrNotReady
}

// message encodes a request: uint32, uint64 and string arguments.
func message(object uint64, opcode uint32, args ...any) []byte {
	ne := binary.NativeEndian
	b := make([]byte, headerSize)
	for _, a := range args {
		switch v := a.(type) {
		case uint32:
			b = ne.AppendUint32(b, v)
		case uint64:
			b = ne.AppendUint64(b, v)
		case string:
			b = ne.AppendUint32(b, uint32(len(v)+1))
			b = append(b, v...)
			b = append(b, make([]byte, 4-len(v)%4)...) // the NUL and the padding
		}
	}
	ne.PutUint64(b, object)
	ne.PutUint32(b[8:], uint32(len(b)))
	ne.PutUint32(b[12:], opcode)
	return b
}

// write sends whole messages; the caller holds mu.
func (w *Wheel) write(b []byte) error {
	_ = w.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := w.conn.Write(b); err != nil {
		// Half a message may be out: nothing after it would make sense.
		w.conn.Close()
		return err
	}
	return nil
}

func (w *Wheel) read() error {
	ne := binary.NativeEndian
	head := make([]byte, headerSize)
	for {
		if _, err := io.ReadFull(w.conn, head); err != nil {
			return err
		}
		size := ne.Uint32(head[8:])
		if size < headerSize || size > maxMessage {
			return fmt.Errorf("ei: message of %d bytes", size)
		}
		body := make([]byte, size-headerSize)
		if _, err := io.ReadFull(w.conn, body); err != nil {
			return err
		}
		w.mu.Lock()
		err := w.event(ne.Uint64(head), ne.Uint32(head[12:]), &args{b: body})
		w.mu.Unlock()
		if err != nil {
			return err
		}
	}
}

// event answers one event; the caller holds mu.
func (w *Wheel) event(object uint64, opcode uint32, a *args) error {
	iface := w.objects[object]
	switch iface {
	case ifHandshake:
		switch opcode {
		case 0: // handshake_version
			b := message(0, 0, uint32(1))
			b = append(b, message(0, 2, contextSender)...)
			b = append(b, message(0, 3, w.name)...)
			for _, i := range []string{ifConnection, ifCallback, ifPingpong, ifSeat, ifDevice, ifPointer, ifScroll, ifButton} {
				b = append(b, message(0, 4, i, uint32(1))...)
			}
			return w.write(append(b, message(0, 1)...)) // finish
		case 2: // connection
			w.serial = a.u32()
			w.objects[a.u64()] = ifConnection
			delete(w.objects, 0)
		}
	case ifConnection:
		switch opcode {
		case 0: // disconnected
			a.u32()
			reason, why := a.u32(), a.str()
			return fmt.Errorf("ei: disconnected (%d) %s", reason, why)
		case 1: // seat
			w.objects[a.u64()] = ifSeat
		case 3: // ping
			if id := a.u64(); a.err == nil {
				return w.write(message(id, 0, uint64(0))) // done
			}
		}
	case ifSeat:
		switch opcode {
		case 0: // destroyed
			w.serial = a.u32()
			delete(w.objects, object)
			delete(w.caps, object)
		case 2: // capability
			mask := a.u64()
			switch a.str() {
			case ifPointer, ifScroll, ifButton:
				w.caps[object] |= mask
			}
		case 3: // done
			return w.write(message(object, 1, w.caps[object])) // bind
		case 4: // device
			id := a.u64()
			w.objects[id] = ifDevice
			w.devices[id] = &device{id: id}
		}
	case ifDevice:
		d := w.devices[object]
		switch opcode {
		case 0: // destroyed
			w.serial = a.u32()
			delete(w.objects, object)
			delete(w.devices, object)
		case 5: // interface
			id, name := a.u64(), a.str()
			w.objects[id] = name
			if name == ifScroll {
				d.scroll = id
			}
		case 7: // resumed
			w.serial = a.u32()
			if a.err != nil || d.scroll == 0 {
				break
			}
			w.sequence++
			if err := w.write(message(object, 1, w.serial, w.sequence)); err != nil { // start_emulating
				return err
			}
			d.resumed = true
			if !w.isReady {
				w.isReady = true
				close(w.ready)
			}
		case 8: // paused
			w.serial = a.u32()
			d.resumed = false
		}
	case ifScroll:
		if opcode == 0 { // destroyed
			w.serial = a.u32()
			delete(w.objects, object)
			for _, d := range w.devices {
				if d.scroll == object {
					d.scroll = 0
				}
			}
		}
	}
	return a.err
}

// args reads an event's arguments; after the first bad one, err stays set
// and the rest are zero.
type args struct {
	b   []byte
	err error
}

func (a *args) take(n int) []byte {
	if a.err != nil || n < 0 || n > len(a.b) {
		a.err = io.ErrUnexpectedEOF
		return nil
	}
	b := a.b[:n]
	a.b = a.b[n:]
	return b
}

func (a *args) u32() uint32 {
	if b := a.take(4); b != nil {
		return binary.NativeEndian.Uint32(b)
	}
	return 0
}

func (a *args) u64() uint64 {
	if b := a.take(8); b != nil {
		return binary.NativeEndian.Uint64(b)
	}
	return 0
}

func (a *args) str() string {
	n := int(a.u32())
	if n == 0 || a.err != nil {
		return "" // a null string
	}
	b := a.take((n + 3) / 4 * 4)
	if b == nil {
		return ""
	}
	return string(b[:n-1])
}
