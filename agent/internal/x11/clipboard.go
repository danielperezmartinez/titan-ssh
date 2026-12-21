package x11

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"
)

// The CLIPBOARD selection (ADR-0038), as ICCCM describes it: what another
// client copies is converted to this client's window (with INCR when it is
// large), and what this client offers is converted for whoever pastes it.
// The PRIMARY selection is not shared. The clipboard needs a connection of
// its own: NewClipboard switches it to the asynchronous mode (Serve).
// Content never goes to the log.

// ClipUser is who shares the clipboard.
type ClipUser struct {
	// MaxText and MaxImage bound what Got receives, in bytes.
	MaxText, MaxImage int
	// Want tells whether what was just copied is for Got.
	Want func(image bool) bool
	// Got receives a copy, on a goroutine of its own; whole is false, and
	// data empty, when it is longer than the bound.
	Got func(image bool, data []byte, whole bool)
}

// More core requests and events.
const (
	opCreateWindow           = 1
	opChangeWindowAttributes = 2
	opInternAtom             = 16
	opChangeProperty         = 18
	opDeleteProperty         = 19
	opGetProperty            = 20
	opSetSelectionOwner      = 22
	opGetSelectionOwner      = 23
	opConvertSelection       = 24
	opSendEvent              = 25

	evPropertyNotify   = 28
	evSelectionClear   = 29
	evSelectionRequest = 30
	evSelectionNotify  = 31

	cwEventMask          = 0x800
	propertyChangeMask   = 1 << 22
	propModeReplace      = 0
	propModeAppend       = 2
	propNewValue         = 0
	propDeleted          = 1
	xfixesSetOwnerNotify = 1
)

// clipTimeout bounds each step of a transfer; an app may have to compress
// an image first.
const clipTimeout = 20 * time.Second

// Clipboard shares the CLIPBOARD selection.
type Clipboard struct {
	x     *Conn
	win   uint32
	chunk int // the most bytes of one ChangeProperty
	user  ClipUser
	xfix  uint8 // XFIXES' first event

	// Atoms.
	clipboard, targets, timestamp, multiple, incr, atom, integer, str uint32
	utf8, plainUTF8, plain, png, secret, prop, clock                  uint32

	clockMu sync.Mutex // one now() at a time
	mu      sync.Mutex
	read    func(image bool) []byte // what this client offers, nil if nothing
	offered []uint32
	owned   uint32      // when it took the selection
	notify  chan []byte // SelectionNotify to this client's window
	ticks   chan uint32 // timestamps of now()
	props   map[[2]uint32]chan uint8
	owners  chan []byte
}

// NewClipboard watches the clipboard of x's display: what is copied from now
// on goes to user, if it wants it at that moment and nothing marks it as a
// secret. Of a copy that is text and image, only the text. x must be a
// connection of the clipboard's own.
func NewClipboard(x *Conn, user ClipUser) (*Clipboard, error) {
	c := &Clipboard{x: x, user: user, notify: make(chan []byte, 4), ticks: make(chan uint32, 4), props: map[[2]uint32]chan uint8{}, owners: make(chan []byte, 16)}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	names := map[*uint32]string{
		&c.clipboard: "CLIPBOARD", &c.targets: "TARGETS", &c.timestamp: "TIMESTAMP", &c.multiple: "MULTIPLE",
		&c.incr: "INCR", &c.atom: "ATOM", &c.integer: "INTEGER", &c.str: "STRING",
		&c.utf8: "UTF8_STRING", &c.plainUTF8: "text/plain;charset=utf-8", &c.plain: "text/plain",
		&c.png: "image/png", &c.secret: "x-kde-passwordManagerHint",
		&c.prop: "_TITAN_SSH_CLIP_" + hex.EncodeToString(id[:]), &c.clock: "_TITAN_SSH_TIME",
	}
	for p, name := range names {
		a, err := x.InternAtom(name)
		if err != nil {
			return nil, err
		}
		*p = a
	}
	if err := x.XFixesInit(); err != nil {
		return nil, err
	}
	ext, err := x.QueryExtension("XFIXES")
	if err != nil {
		return nil, err
	}
	c.xfix = ext.FirstEvent
	if c.win, err = x.newID(); err != nil {
		return nil, err
	}
	req := request(36, opCreateWindow, 0)
	le.PutUint32(req[4:], c.win)
	le.PutUint32(req[8:], x.Setup.Root)
	le.PutUint16(req[16:], 1) // 1×1
	le.PutUint16(req[18:], 1)
	le.PutUint16(req[22:], 2) // InputOnly
	le.PutUint32(req[28:], cwEventMask)
	le.PutUint32(req[32:], propertyChangeMask)
	if err := x.sendOnly(req); err != nil {
		return nil, err
	}
	req = request(16, ext.Opcode, 2) // XFixesSelectSelectionInput
	le.PutUint32(req[4:], c.win)
	le.PutUint32(req[8:], c.clipboard)
	le.PutUint32(req[12:], xfixesSetOwnerNotify)
	if err := x.sendOnly(req); err != nil {
		return nil, err
	}
	if err := x.Sync(); err != nil {
		return nil, err
	}
	c.chunk = min(x.Setup.MaxRequestLen*4-64, 256*1024)
	done := x.Serve(c.event)
	go c.watch(done)
	return c, nil
}

// InternAtom returns the atom of name, creating it.
func (x *Conn) InternAtom(name string) (uint32, error) {
	req := request(8+len(name)+pad4(len(name)), opInternAtom, 0)
	le.PutUint16(req[4:], uint16(len(name)))
	copy(req[8:], name)
	reply, err := x.roundTrip(req)
	if err != nil {
		return 0, err
	}
	return le.Uint32(reply[8:]), nil
}

// event routes an event, on the reading goroutine.
func (c *Clipboard) event(ev []byte) {
	switch ev[0] & 0x7f {
	case c.xfix: // XFixesSelectionNotify
		if le.Uint32(ev[12:]) == c.clipboard {
			select {
			case c.owners <- ev:
			default:
			}
		}
	case evSelectionNotify:
		if le.Uint32(ev[8:]) == c.win {
			select {
			case c.notify <- ev:
			default:
			}
		}
	case evPropertyNotify:
		key := [2]uint32{le.Uint32(ev[4:]), le.Uint32(ev[8:])}
		c.mu.Lock()
		ch := c.props[key]
		c.mu.Unlock()
		if ch != nil {
			select {
			case ch <- ev[16]:
			default:
			}
		}
		if key == [2]uint32{c.win, c.clock} && ev[16] == propNewValue {
			select {
			case c.ticks <- le.Uint32(ev[12:]):
			default:
			}
		}
	case evSelectionRequest:
		ev := append([]byte(nil), ev...)
		go c.serve(ev)
	case evSelectionClear:
		c.mu.Lock()
		if le.Uint32(ev[4:]) >= c.owned {
			c.read, c.offered = nil, nil
		}
		c.mu.Unlock()
	}
}

// watch fetches each copy of another client, one after the other.
func (c *Clipboard) watch(done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case ev := <-c.owners:
			owner, ts := le.Uint32(ev[8:]), le.Uint32(ev[20:])
			if owner == 0 || owner == c.win {
				continue
			}
			c.fetch(ts)
		}
	}
}

// listen registers for the PropertyNotify of (win, atom) until stop.
func (c *Clipboard) listen(win, atom uint32) (<-chan uint8, func()) {
	ch := make(chan uint8, 64)
	key := [2]uint32{win, atom}
	c.mu.Lock()
	c.props[key] = ch
	c.mu.Unlock()
	return ch, func() {
		c.mu.Lock()
		if c.props[key] == ch {
			delete(c.props, key)
		}
		c.mu.Unlock()
	}
}

// fetch takes what was just copied, as of ts.
func (c *Clipboard) fetch(ts uint32) {
	list, typ, err := c.convert(c.targets, ts, 64*1024)
	if err != nil || typ != c.atom || len(list)%4 != 0 {
		return
	}
	var targets []uint32
	for i := 0; i+4 <= len(list); i += 4 {
		targets = append(targets, le.Uint32(list[i:]))
	}
	if slices.Contains(targets, c.secret) {
		return
	}
	image, target, limit := false, uint32(0), c.user.MaxText
	for _, t := range []uint32{c.utf8, c.plainUTF8, c.plain} {
		if slices.Contains(targets, t) {
			target = t
			break
		}
	}
	if target == 0 && slices.Contains(targets, c.png) {
		image, target, limit = true, c.png, c.user.MaxImage
	}
	if target == 0 || !c.user.Want(image) {
		return
	}
	data, _, err := c.convert(target, ts, limit)
	switch {
	case errors.Is(err, errTooLong):
		go c.user.Got(image, nil, false)
	case err != nil || len(data) == 0:
	default:
		go c.user.Got(image, data, true)
	}
}

var (
	errTooLong = errors.New("x11: the selection is longer than allowed")
	errRefused = errors.New("x11: the selection was not converted")
)

// convert asks the owner of the clipboard for target into this client's
// window, and reads it, with INCR if the owner sends it so.
func (c *Clipboard) convert(target, ts uint32, limit int) ([]byte, uint32, error) {
	for len(c.notify) > 0 {
		<-c.notify
	}
	if err := c.deleteProperty(c.win, c.prop); err != nil {
		return nil, 0, err
	}
	props, stop := c.listen(c.win, c.prop)
	defer stop()
	req := request(24, opConvertSelection, 0)
	le.PutUint32(req[4:], c.win)
	le.PutUint32(req[8:], c.clipboard)
	le.PutUint32(req[12:], target)
	le.PutUint32(req[16:], c.prop)
	le.PutUint32(req[20:], ts)
	if err := c.x.sendOnly(req); err != nil {
		return nil, 0, err
	}
	select {
	case ev := <-c.notify:
		if le.Uint32(ev[20:]) == 0 {
			return nil, 0, errRefused
		}
	case <-time.After(clipTimeout):
		return nil, 0, errRefused
	}
	// What the property did until now (the INCR announcement among it)
	// came before the SelectionNotify.
	for len(props) > 0 {
		<-props
	}
	data, typ, err := c.getProperty(c.win, c.prop, limit)
	if err != nil || typ != c.incr {
		return data, typ, err
	}
	// INCR: each piece arrives as a new value, the last one empty.
	var all []byte
	for {
		select {
		case state := <-props:
			if state != propNewValue {
				continue
			}
		case <-time.After(clipTimeout):
			return nil, 0, errRefused
		}
		piece, ptyp, err := c.getProperty(c.win, c.prop, limit-len(all))
		if err != nil {
			return nil, 0, err
		}
		if len(piece) == 0 {
			return all, ptyp, nil
		}
		typ = ptyp
		all = append(all, piece...)
	}
}

// getProperty reads and deletes a property of at most limit bytes.
func (c *Clipboard) getProperty(win, prop uint32, limit int) ([]byte, uint32, error) {
	req := request(24, opGetProperty, 1) // delete
	le.PutUint32(req[4:], win)
	le.PutUint32(req[8:], prop)
	le.PutUint32(req[20:], uint32(limit/4+2))
	reply, err := c.x.roundTrip(req)
	if err != nil {
		return nil, 0, err
	}
	format, typ, after := int(reply[1]), le.Uint32(reply[8:]), le.Uint32(reply[12:])
	n := int(le.Uint32(reply[16:])) * max(format/8, 1)
	if after > 0 || n > limit {
		_ = c.deleteProperty(win, prop)
		return nil, typ, errTooLong
	}
	if 32+n > len(reply) {
		return nil, typ, errors.New("x11: short GetProperty reply")
	}
	return reply[32 : 32+n], typ, nil
}

func (c *Clipboard) deleteProperty(win, prop uint32) error {
	req := request(12, opDeleteProperty, 0)
	le.PutUint32(req[4:], win)
	le.PutUint32(req[8:], prop)
	return c.x.sendOnly(req)
}

func (c *Clipboard) changeProperty(mode uint8, win, prop, typ uint32, format int, data []byte) error {
	req := request(24+len(data)+pad4(len(data)), opChangeProperty, mode)
	le.PutUint32(req[4:], win)
	le.PutUint32(req[8:], prop)
	le.PutUint32(req[12:], typ)
	req[16] = byte(format)
	le.PutUint32(req[20:], uint32(len(data)/(format/8)))
	copy(req[24:], data)
	return c.x.sendOnly(req)
}

// now is a timestamp of the server, from a PropertyNotify of this client's
// own (ICCCM: a selection is not taken at CurrentTime).
func (c *Clipboard) now() (uint32, error) {
	c.clockMu.Lock()
	defer c.clockMu.Unlock()
	for len(c.ticks) > 0 {
		<-c.ticks
	}
	if err := c.changeProperty(propModeAppend, c.win, c.clock, c.str, 8, nil); err != nil {
		return 0, err
	}
	select {
	case ts := <-c.ticks:
		return ts, nil
	case <-time.After(5 * time.Second):
		return 0, errors.New("x11: no timestamp from the server")
	}
}

// Offer makes the clipboard hold text, an image or both, which read gives
// each time a client pastes it. It is marked as a secret, so that the
// clipboard history (Klipper) does not keep it.
func (c *Clipboard) Offer(text, image bool, read func(image bool) []byte) error {
	var types []uint32
	if image {
		types = append(types, c.png)
	}
	if text {
		types = append(types, c.utf8, c.plainUTF8, c.plain)
	}
	if len(types) == 0 {
		return nil
	}
	ts, err := c.now()
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.read, c.offered, c.owned = read, types, ts
	c.mu.Unlock()
	req := request(16, opSetSelectionOwner, 0)
	le.PutUint32(req[4:], c.win)
	le.PutUint32(req[8:], c.clipboard)
	le.PutUint32(req[12:], ts)
	if err := c.x.sendOnly(req); err != nil {
		return err
	}
	req = request(8, opGetSelectionOwner, 0)
	le.PutUint32(req[4:], c.clipboard)
	reply, err := c.x.roundTrip(req)
	if err != nil {
		return err
	}
	if le.Uint32(reply[8:]) != c.win {
		return errors.New("x11: the clipboard was not taken")
	}
	return nil
}

// serve answers a SelectionRequest of a client that pastes.
func (c *Clipboard) serve(ev []byte) {
	ts, requestor, selection, target, prop := le.Uint32(ev[4:]), le.Uint32(ev[12:]), le.Uint32(ev[16:]), le.Uint32(ev[20:]), le.Uint32(ev[24:])
	if prop == 0 { // an obsolete client
		prop = target
	}
	c.mu.Lock()
	read, offered, owned := c.read, c.offered, c.owned
	c.mu.Unlock()
	answer := func(ok bool) {
		p := prop
		if !ok {
			p = 0
		}
		req := request(44, opSendEvent, 0)
		le.PutUint32(req[4:], requestor)
		e := req[12:]
		e[0] = evSelectionNotify
		le.PutUint32(e[4:], ts)
		le.PutUint32(e[8:], requestor)
		le.PutUint32(e[12:], selection)
		le.PutUint32(e[16:], target)
		le.PutUint32(e[20:], p)
		_ = c.x.sendOnly(req)
	}
	if read == nil || selection != c.clipboard || (ts != 0 && ts < owned) {
		answer(false)
		return
	}
	var (
		data   []byte
		typ    = target
		format = 8
	)
	switch {
	case target == c.targets:
		typ, format = c.atom, 32
		for _, a := range append([]uint32{c.targets, c.timestamp, c.secret}, offered...) {
			data = le.AppendUint32(data, a)
		}
	case target == c.timestamp:
		typ, format = c.integer, 32
		data = le.AppendUint32(nil, owned)
	case target == c.secret:
		typ, data = c.str, []byte("secret")
	case !slices.Contains(offered, target):
	case target == c.png:
		data = read(true)
	default:
		data = read(false)
	}
	if len(data) == 0 {
		answer(false)
		return
	}
	if len(data) <= c.chunk {
		answer(c.changeProperty(propModeReplace, requestor, prop, typ, format, data) == nil)
		return
	}
	c.sendIncr(requestor, prop, typ, data, answer)
}

// sendIncr gives data in pieces, each once the requestor deleted the one
// before (ICCCM's INCR).
func (c *Clipboard) sendIncr(requestor, prop, typ uint32, data []byte, answer func(bool)) {
	req := request(16, opChangeWindowAttributes, 0)
	le.PutUint32(req[4:], requestor)
	le.PutUint32(req[8:], cwEventMask)
	le.PutUint32(req[12:], propertyChangeMask)
	if err := c.x.sendOnly(req); err != nil {
		answer(false)
		return
	}
	props, stop := c.listen(requestor, prop)
	defer stop()
	if err := c.changeProperty(propModeReplace, requestor, prop, c.incr, 32, le.AppendUint32(nil, uint32(len(data)))); err != nil {
		answer(false)
		return
	}
	answer(true)
	for sent := 0; ; {
		deleted := false
		for !deleted {
			select {
			case state := <-props:
				deleted = state == propDeleted
			case <-time.After(clipTimeout):
				return
			}
		}
		end := min(sent+c.chunk, len(data))
		if err := c.changeProperty(propModeReplace, requestor, prop, typ, 8, data[sent:end]); err != nil || sent == end {
			return
		}
		sent = end
	}
}
