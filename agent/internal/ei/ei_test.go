//go:build linux

package ei

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// server is the other end: it plays an EIS server by hand.
type server struct {
	t *testing.T
	c net.Conn
}

func (s server) send(object uint64, opcode uint32, args ...any) {
	s.t.Helper()
	if _, err := s.c.Write(message(object, opcode, args...)); err != nil {
		s.t.Error(err)
	}
}

// want reads the next request and checks whose it is.
func (s server) want(object uint64, opcode uint32) *args {
	s.t.Helper()
	_ = s.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	head := make([]byte, headerSize)
	if _, err := io.ReadFull(s.c, head); err != nil {
		s.t.Errorf("waiting for %d.%d: %v", object, opcode, err)
		return &args{}
	}
	ne := binary.NativeEndian
	body := make([]byte, ne.Uint32(head[8:])-headerSize)
	_, _ = io.ReadFull(s.c, body)
	if o, op := ne.Uint64(head), ne.Uint32(head[12:]); o != object || op != opcode {
		s.t.Errorf("request %d.%d, want %d.%d", o, op, object, opcode)
	}
	return &args{b: body}
}

const (
	conID, seatID, devID, scrollID = uint64(0xff00000000000001), uint64(0xff00000000000002), uint64(0xff00000000000003), uint64(0xff00000000000004)
)

func (s server) handshake() {
	s.send(0, 0, uint32(1))
	s.want(0, 0)
	if v := s.want(0, 2).u32(); v != contextSender {
		s.t.Errorf("context type %d", v)
	}
	if n := s.want(0, 3).str(); n != "test" {
		s.t.Errorf("name %q", n)
	}
	for range 8 {
		s.want(0, 4)
	}
	s.want(0, 1)
	s.send(0, 2, uint32(1), conID, uint32(1))
	s.send(conID, 1, seatID, uint32(1))
	s.send(seatID, 1, "seat")
	s.send(seatID, 2, uint64(1<<1), ifPointer)
	s.send(seatID, 2, uint64(1<<3), "ei_keyboard")
	s.send(seatID, 2, uint64(1<<5), ifScroll)
	s.send(seatID, 3)
	if caps := s.want(seatID, 1).u64(); caps != 1<<1|1<<5 {
		s.t.Errorf("bound %#x: the keyboard must stay out", caps)
	}
}

func (s server) device() {
	s.send(seatID, 4, devID, uint32(1))
	s.send(devID, 1, "dev")
	s.send(devID, 5, scrollID, ifScroll, uint32(1))
	s.send(devID, 6)
	s.send(devID, 7, uint32(9))
	if serial := s.want(devID, 1).u32(); serial != 9 {
		s.t.Errorf("start_emulating with serial %d", serial)
	}
}

func TestWheel(t *testing.T) {
	a, b := net.Pipe()
	s := server{t, b}
	go func() {
		s.handshake()
		s.device()
	}()
	w, err := open(a, "test", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	errc := make(chan error, 1)
	go func() { errc <- w.Scroll(0, -30) }()
	r := s.want(scrollID, 2)
	if x, y := int32(r.u32()), int32(r.u32()); x != 0 || y != -30 {
		t.Errorf("scrolled %d,%d", x, y)
	}
	s.want(devID, 3)
	if err := <-errc; err != nil {
		t.Fatal(err)
	}

	s.send(conID, 3, uint64(77), uint32(1))
	s.want(77, 0) // the ping is answered

	s.send(devID, 8, uint32(10)) // paused
	s.send(conID, 3, uint64(78), uint32(1))
	s.want(78, 0)
	if err := w.Scroll(0, 120); !errors.Is(err, ErrNotReady) {
		t.Errorf("scroll while paused: %v", err)
	}
}

func TestNoDevice(t *testing.T) {
	a, b := net.Pipe()
	go server{t, b}.handshake()
	if _, err := open(a, "test", 200*time.Millisecond); !errors.Is(err, ErrNotReady) {
		t.Errorf("open without a device: %v", err)
	}
}

func TestBrokenServer(t *testing.T) {
	for _, bad := range [][]byte{
		message(0, 2, uint32(1)),                                     // a connection without its id
		{0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0},             // shorter than its header
		{0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0}, // huge
	} {
		a, b := net.Pipe()
		go func() { _, _ = b.Write(bad) }()
		if _, err := open(a, "test", 5*time.Second); err == nil || errors.Is(err, ErrNotReady) {
			t.Errorf("% x accepted: %v", bad, err)
		}
	}
}
