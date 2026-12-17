package apps

import (
	"bytes"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// The two clipboards as one (ADR-0036), text and images (ADR-0038):
//
//   - From the client: APPS_CLIP_OFFER makes the host's clipboard the
//     client's, saying only whether it is text, an image or both. The content
//     is asked for (APPS_CLIP_GET) each time an app of the host pastes it, and
//     kept nowhere; the host's clipboard history is told to leave it out.
//   - To the client: what is copied while a window it is served has the
//     focus. What is copied in the host's other apps, and what a password
//     manager marks as secret, stays there.
//
// An image goes in pieces, and whoever wants it asks for each one: there is
// never more than one ahead of the windows' frames or the input. A piece is as
// long as the link takes in well under a second (pieceSize).
//
// The content never goes to the log.

// ClipUser is who a Backend shares its clipboard with; kinds are
// protocol.ClipText and protocol.ClipImage.
type ClipUser struct {
	// Want tells whether what was just copied is for Got.
	Want func(kind uint8) bool
	// Got receives a copy; whole is false, and data empty, when it is longer
	// than protocol.MaxClipText or protocol.MaxClipImage.
	Got func(kind uint8, data []byte, whole bool)
}

// Clipboarder is a Backend with a clipboard.
type Clipboarder interface {
	// ShareClipboard gives u what is copied from now on.
	ShareClipboard(u ClipUser) error
	// OfferClipboard makes the clipboard hold something of these kinds
	// (bits), which read gives when it is pasted.
	OfferClipboard(kinds uint8, read func(kind uint8) []byte) error
}

// NoticeClipTooLong: what was copied on the host is longer than MaxClipText
// or MaxClipImage.
const NoticeClipTooLong = "E_APP_CLIP_SIZE"

const (
	// clipAnswer bounds the wait for the client's text: the app that pastes
	// is waiting too.
	clipAnswer = 3 * time.Second
	// clipImageStart and clipImageNext bound the wait for an image's first
	// piece, which the client may have to compress first, and for each other.
	clipImageStart = 20 * time.Second
	clipImageNext  = 10 * time.Second
	// clipImageKept is how long an image copied on the host waits for the
	// client to ask for its next piece.
	clipImageKept = time.Minute
)

// pieceSize is how long the next piece of an image may be, after one of last
// bytes (0 at the start) whose next was asked for took later. RemoteClipboard,
// in the client, does the same.
func pieceSize(last int, took time.Duration) int {
	switch {
	case last == 0:
		return pieceStart
	case took < pieceFast:
		return min(2*last, protocol.ClipPiece)
	case took > pieceSlow:
		return max(last/2, pieceMin)
	}
	return last
}

const (
	pieceStart = 64 * 1024
	pieceMin   = 32 * 1024
	pieceFast  = 200 * time.Millisecond
	pieceSlow  = 600 * time.Millisecond
)

var pngHeader = []byte("\x89PNG\r\n\x1a\n")

type clipboard struct {
	mu      sync.Mutex
	started bool // the backend's clipboard is being watched
	on      bool // the client shares its own
	images  bool // the client takes images too
	waiting []chan string

	nextID uint32
	pull   *clipPull // the image being pasted on the host
	push   *clipPush // the last image copied on the host, on its way
}

// clipPull is an image of the client as it arrives.
type clipPull struct {
	id      uint32
	data    []byte
	total   uint32
	timer   *time.Timer
	waiting []chan []byte
}

// clipPush is an image of the host for the client to ask for.
type clipPush struct {
	id    uint32
	data  []byte
	timer *time.Timer
	piece int // the last piece's size, and when it went
	sent  time.Time
}

func (c *clipboard) shared() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.on
}

// answer gives the client's text to those who pasted.
func (c *clipboard) answer(text string) {
	c.mu.Lock()
	ws := c.waiting
	c.waiting = nil
	c.mu.Unlock()
	for _, w := range ws {
		w <- text
	}
}

// shareClip starts or stops sharing the clipboards, and reports whether they
// are.
func (s *server) shareClip(on, images bool) bool {
	b, ok := s.b.(Clipboarder)
	if !ok {
		return false
	}
	s.clip.mu.Lock()
	defer s.clip.mu.Unlock()
	s.clip.images = images
	s.clip.on = on && s.clip.started
	if !s.clip.on {
		s.clip.dropPush()
	}
	if !on || s.clip.started {
		return s.clip.on
	}
	if err := b.ShareClipboard(ClipUser{Want: s.wantsClip, Got: s.copied}); err != nil {
		debugf("apps: clipboard: %v", err)
		return false
	}
	s.clip.started, s.clip.on = true, true
	return true
}

// wantsClip tells whether what was just copied is for the client: a window
// it is served has the focus.
func (s *server) wantsClip(kind uint8) bool {
	s.clip.mu.Lock()
	takes := s.clip.on && (kind != protocol.ClipImage || s.clip.images)
	s.clip.mu.Unlock()
	if !takes {
		return false
	}
	ws := s.b.Windows()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range ws {
		if w.Active {
			return s.matches(w)
		}
	}
	return false
}

// copied tells the client what was copied in one of its windows: a text goes
// at once, an image when the client asks.
func (s *server) copied(kind uint8, data []byte, whole bool) {
	var f protocol.Frame
	switch {
	case !whole:
		f = protocol.Frame{Type: protocol.TypeAppsNotice, Reason: NoticeClipTooLong + " what was copied is too big to share"}
	case kind == protocol.ClipImage:
		if !bytes.HasPrefix(data, pngHeader) {
			return
		}
		f = protocol.Frame{Type: protocol.TypeAppsClipOffer, Flags: kind, Seq: s.clip.keep(data), Total: uint32(len(data))}
	default:
		s.clip.mu.Lock()
		s.clip.dropPush()
		s.clip.mu.Unlock()
		f = protocol.Frame{Type: protocol.TypeAppsClipText, Bytes: data}
	}
	if err := s.out.emit(f); err != nil {
		s.fail(err)
	}
}

// keep holds an image copied on the host until the client has it.
func (c *clipboard) keep(data []byte) uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropPush()
	c.nextID++
	p := &clipPush{id: c.nextID, data: data}
	p.timer = time.AfterFunc(clipImageKept, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.push == p {
			c.push = nil
		}
	})
	c.push = p
	return p.id
}

// dropPush forgets the image on its way to the client. Called under mu.
func (c *clipboard) dropPush() {
	if c.push != nil {
		c.push.timer.Stop()
		c.push = nil
	}
}

// sendImage answers the client's APPS_CLIP_GET with the piece it asks for.
func (s *server) sendImage(f protocol.Frame) {
	if f.Flags != protocol.ClipImage {
		return
	}
	out := protocol.Frame{Type: protocol.TypeAppsClipData, Seq: f.Seq, From: f.From}
	s.clip.mu.Lock()
	if p := s.clip.push; s.clip.on && p != nil && p.id == f.Seq && f.From < uint32(len(p.data)) {
		p.piece = pieceSize(p.piece, time.Since(p.sent))
		p.sent = time.Now()
		end := min(int(f.From)+p.piece, len(p.data))
		out.Total, out.Bytes = uint32(len(p.data)), p.data[f.From:end]
		p.timer.Reset(clipImageKept)
		if end == len(p.data) {
			s.clip.dropPush()
		}
	}
	s.clip.mu.Unlock()
	if err := s.out.emit(out); err != nil {
		s.fail(err)
	}
}

// offerClip makes the host's clipboard the client's.
func (s *server) offerClip(f protocol.Frame) {
	b, ok := s.b.(Clipboarder)
	if !ok || !s.clip.shared() {
		return
	}
	kinds := f.Flags & (protocol.ClipText | protocol.ClipImage)
	if f.Flags == 0 { // a client before version 6
		kinds = protocol.ClipText
	}
	if kinds == 0 {
		return
	}
	err := b.OfferClipboard(kinds, func(kind uint8) []byte {
		if kind == protocol.ClipImage {
			return s.pasteImage()
		}
		return []byte(s.pasteClip())
	})
	if err != nil {
		debugf("apps: clipboard: %v", err)
	}
}

// pasteClip asks the client for its text; empty when it gives none in time.
func (s *server) pasteClip() string {
	if !s.clip.shared() {
		return ""
	}
	w := make(chan string, 1)
	s.clip.mu.Lock()
	s.clip.waiting = append(s.clip.waiting, w)
	ask := len(s.clip.waiting) == 1
	s.clip.mu.Unlock()
	if ask {
		if err := s.out.emit(protocol.Frame{Type: protocol.TypeAppsClipGet}); err != nil {
			s.fail(err)
			return ""
		}
	}
	select {
	case text := <-w:
		return text
	case <-s.done:
	case <-time.After(clipAnswer):
		// The next paste asks again.
		s.clip.answer("")
	}
	return ""
}

// pasteImage asks the client for its image, a PNG; nil when it gives none.
// Those who paste while it arrives share it.
func (s *server) pasteImage() []byte {
	w := make(chan []byte, 1)
	s.clip.mu.Lock()
	if !s.clip.on {
		s.clip.mu.Unlock()
		return nil
	}
	p := s.clip.pull
	ask := p == nil
	if ask {
		s.clip.nextID++
		p = &clipPull{id: s.clip.nextID}
		p.timer = time.AfterFunc(clipImageStart, func() { s.clip.pulled(p, nil) })
		s.clip.pull = p
	}
	p.waiting = append(p.waiting, w)
	s.clip.mu.Unlock()
	if ask {
		if err := s.out.emit(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: p.id}); err != nil {
			s.fail(err)
			return nil
		}
	}
	select {
	case data := <-w:
		return data
	case <-s.done:
		return nil
	}
}

// pulled ends p: data goes to those who pasted.
func (c *clipboard) pulled(p *clipPull, data []byte) {
	c.mu.Lock()
	if c.pull != p {
		c.mu.Unlock()
		return
	}
	c.pull = nil
	p.timer.Stop()
	ws := p.waiting
	c.mu.Unlock()
	for _, w := range ws {
		w <- data
	}
}

// imagePiece takes a piece of the client's image and asks for the next.
func (s *server) imagePiece(f protocol.Frame) {
	s.clip.mu.Lock()
	p := s.clip.pull
	// Of a paste that gave up, or a piece not asked for.
	if p == nil || f.Seq != p.id || (f.Total != 0 && f.From != uint32(len(p.data))) {
		s.clip.mu.Unlock()
		return
	}
	if len(p.data) == 0 {
		p.total = f.Total
	}
	have := len(p.data) + len(f.Bytes)
	if f.Total == 0 || f.Total != p.total || p.total > protocol.MaxClipImage || len(f.Bytes) == 0 || have > int(p.total) {
		s.clip.mu.Unlock()
		s.clip.pulled(p, nil)
		return
	}
	p.data = append(p.data, f.Bytes...)
	p.timer.Reset(clipImageNext)
	data := p.data
	s.clip.mu.Unlock()
	if have == int(p.total) {
		if !bytes.HasPrefix(data, pngHeader) {
			data = nil
		}
		s.clip.pulled(p, data)
		return
	}
	if err := s.out.emit(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: p.id, From: uint32(have)}); err != nil {
		s.fail(err)
	}
}
