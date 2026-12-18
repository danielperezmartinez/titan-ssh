// Package clip shares a desktop's clipboard with a titan-ssh client, text and
// images, over the APPS_CLIP_* frames (ADR-0036, ADR-0038). The remote apps
// (`--apps`) and the remote desktop (`--screen`) both use it:
//
//   - From the client: APPS_CLIP_OFFER makes the host's clipboard the
//     client's, saying only whether it is text, an image or both. The content
//     is asked for (APPS_CLIP_GET) each time an app of the host pastes it, and
//     kept nowhere; the host's clipboard history is told to leave it out.
//   - To the client: what is copied on the host while the Link wants it (a
//     window it serves has the focus, for the remote apps), unless a password
//     manager marks it as secret. In the automatic mode a text goes at once
//     (APPS_CLIP_TEXT) and an image is offered; in the manual mode both are
//     only offered (APPS_CLIP_OFFER with kind, id and size), and the client
//     brings them when the user asks.
//
// What is offered to the client goes in pieces, and the client asks for each
// one: there is never more than one ahead of the screen's frames or the
// input. A piece is as long as the link takes in well under a second
// (PieceSize).
//
// The content never goes to the log.
package clip

import (
	"bytes"
	"errors"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// User is who a Backend shares its clipboard with; kinds are
// protocol.ClipText and protocol.ClipImage.
type User struct {
	// Want tells whether what was just copied is for Got.
	Want func(kind uint8) bool
	// Got receives a copy; whole is false, and data empty, when it is longer
	// than protocol.MaxClipText or protocol.MaxClipImage.
	Got func(kind uint8, data []byte, whole bool)
}

// Backend is a desktop's clipboard.
type Backend interface {
	// ShareClipboard gives u what is copied from now on.
	ShareClipboard(u User) error
	// OfferClipboard makes the clipboard hold something of these kinds
	// (bits), which read gives when it is pasted.
	OfferClipboard(kinds uint8, read func(kind uint8) []byte) error
}

// NoticeTooLong: what was copied on the host is longer than MaxClipText or
// MaxClipImage.
const NoticeTooLong = "E_APP_CLIP_SIZE"

const (
	// textAnswer bounds the wait for the client's text: the app that pastes
	// is waiting too.
	textAnswer = 3 * time.Second
	// imageStart and imageNext bound the wait for an image's first piece,
	// which the client may have to compress first, and for each other.
	imageStart = 20 * time.Second
	imageNext  = 10 * time.Second
	// keptAuto is how long, in the automatic mode, an image copied on the
	// host waits for the client to ask for its next piece. In the manual mode
	// it waits until something else is copied: the user may bring it later.
	keptAuto = time.Minute
)

// PieceSize is how long the next piece may be, after one of last bytes (0 at
// the start) whose next was asked for took later. RemoteClipboard, in the
// client, does the same.
func PieceSize(last int, took time.Duration) int {
	switch {
	case last == 0:
		return pieceStart
	case took < pieceFast:
		return min(2*last, protocol.ClipPiece)
	case took > pieceSlow:
		return max(last/2, PieceMin)
	}
	return last
}

const (
	pieceStart = 64 * 1024
	// PieceMin is the shortest piece PieceSize gives.
	PieceMin  = 32 * 1024
	pieceFast = 200 * time.Millisecond
	pieceSlow = 600 * time.Millisecond
)

// errNotShared: an offer before ShareClipboard.
var errNotShared = errors.New("clip: the clipboard is not shared")

func kindOf(image bool) uint8 {
	if image {
		return protocol.ClipImage
	}
	return protocol.ClipText
}

// PNGHeader starts every PNG.
var PNGHeader = []byte("\x89PNG\r\n\x1a\n")

// Link is one client's share of a Backend's clipboard.
type Link struct {
	b    Backend
	emit func(protocol.Frame) error
	fail func(error)
	done <-chan struct{}
	want func(kind uint8) bool
	logf func(format string, args ...any)

	mu      sync.Mutex
	started bool // the backend's clipboard is being watched
	on      bool // the client shares its own
	images  bool // the client takes images too
	manual  bool // copies of the host are offered, not sent
	waiting []chan string

	nextID uint32
	pull   *pull // the image being pasted on the host
	push   *push // the last copy of the host, offered to the client
}

// Options build a Link.
type Options struct {
	// Emit sends a frame to the client (and flushes it); an error goes to
	// Fail.
	Emit func(protocol.Frame) error
	Fail func(error)
	// Done closes when the connection ends.
	Done <-chan struct{}
	// Want, if not nil, tells whether a copy of the host is for the client
	// right now, besides being shared.
	Want func(kind uint8) bool
	// Logf, if not nil, gets what goes wrong, never the content.
	Logf func(format string, args ...any)
}

// pull is an image of the client as it arrives.
type pull struct {
	id      uint32
	data    []byte
	total   uint32
	timer   *time.Timer
	waiting []chan []byte
}

// push is a copy of the host for the client to ask for.
type push struct {
	id    uint32
	kind  uint8
	data  []byte
	timer *time.Timer // nil: kept until something else is copied
	piece int         // the last piece's size, and when it went
	sent  time.Time
}

// New makes the Link of a connection; b may be nil, a desktop without a
// clipboard to share.
func New(b Backend, opt Options) *Link {
	return &Link{b: b, emit: opt.Emit, fail: opt.Fail, done: opt.Done, want: opt.Want, logf: opt.Logf}
}

func (l *Link) log(format string, args ...any) {
	if l.logf != nil {
		l.logf(format, args...)
	}
}

func (l *Link) send(f protocol.Frame) {
	if err := l.emit(f); err != nil && l.fail != nil {
		l.fail(err)
	}
}

// Set starts or stops sharing the clipboards, and reports whether they are.
// images: the client takes images; manual: copies of the host are offered,
// not sent.
func (l *Link) Set(on, images, manual bool) bool {
	if l.b == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.images, l.manual = images, manual
	l.on = on && l.started
	if !l.on {
		l.dropPush()
	}
	if !on || l.started {
		return l.on
	}
	if err := l.b.ShareClipboard(User{Want: l.wants, Got: l.copied}); err != nil {
		l.log("clipboard: %v", err)
		return false
	}
	l.started, l.on = true, true
	return true
}

// Shared reports whether the clipboards are shared now.
func (l *Link) Shared() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.on
}

// Handle takes a frame of the client; false if it is not a clipboard one.
func (l *Link) Handle(f protocol.Frame) bool {
	switch f.Type {
	case protocol.TypeAppsClipOffer:
		l.offered(f)
	case protocol.TypeAppsClipText:
		l.answer(string(f.Bytes))
	case protocol.TypeAppsClipGet:
		l.sendPiece(f)
	case protocol.TypeAppsClipData:
		l.imagePiece(f)
	default:
		return false
	}
	return true
}

// wants tells whether what was just copied is for the client.
func (l *Link) wants(kind uint8) bool {
	l.mu.Lock()
	takes := l.on && (kind != protocol.ClipImage || l.images)
	l.mu.Unlock()
	return takes && (l.want == nil || l.want(kind))
}

// copied tells the client what was copied on the host: in the automatic
// mode a text goes at once, and anything else when the client asks.
func (l *Link) copied(kind uint8, data []byte, whole bool) {
	l.mu.Lock()
	manual := l.manual
	l.mu.Unlock()
	switch {
	case !whole:
		l.send(protocol.Frame{Type: protocol.TypeAppsNotice, Reason: NoticeTooLong + " what was copied is too big to share"})
	case kind == protocol.ClipImage && !bytes.HasPrefix(data, PNGHeader):
	case kind == protocol.ClipImage || manual:
		l.send(protocol.Frame{Type: protocol.TypeAppsClipOffer, Flags: kind, Seq: l.keep(kind, data, manual), Total: uint32(len(data))})
	default:
		l.mu.Lock()
		l.dropPush()
		l.mu.Unlock()
		l.send(protocol.Frame{Type: protocol.TypeAppsClipText, Bytes: data})
	}
}

// keep holds a copy of the host until the client has it.
func (l *Link) keep(kind uint8, data []byte, manual bool) uint32 {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dropPush()
	l.nextID++
	p := &push{id: l.nextID, kind: kind, data: data}
	if !manual {
		p.timer = time.AfterFunc(keptAuto, func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.push == p {
				l.push = nil
			}
		})
	}
	l.push = p
	return p.id
}

// dropPush forgets the copy on its way to the client. Called under mu.
func (l *Link) dropPush() {
	if l.push != nil {
		if l.push.timer != nil {
			l.push.timer.Stop()
		}
		l.push = nil
	}
}

// sendPiece answers the client's APPS_CLIP_GET with the piece it asks for.
func (l *Link) sendPiece(f protocol.Frame) {
	if f.Flags != protocol.ClipImage && f.Flags != protocol.ClipText {
		return
	}
	out := protocol.Frame{Type: protocol.TypeAppsClipData, Seq: f.Seq, From: f.From}
	l.mu.Lock()
	if p := l.push; l.on && p != nil && p.id == f.Seq && p.kind == f.Flags && f.From < uint32(len(p.data)) {
		p.piece = PieceSize(p.piece, time.Since(p.sent))
		p.sent = time.Now()
		end := min(int(f.From)+p.piece, len(p.data))
		out.Total, out.Bytes = uint32(len(p.data)), p.data[f.From:end]
		if p.timer != nil {
			p.timer.Reset(keptAuto)
			if end == len(p.data) {
				l.dropPush()
			}
		}
	}
	l.mu.Unlock()
	l.send(out)
}

// offered makes the host's clipboard the client's.
func (l *Link) offered(f protocol.Frame) {
	if l.b == nil || !l.Shared() {
		return
	}
	kinds := f.Flags & (protocol.ClipText | protocol.ClipImage)
	if f.Flags == 0 { // a client before version 6
		kinds = protocol.ClipText
	}
	if kinds == 0 {
		return
	}
	err := l.b.OfferClipboard(kinds, func(kind uint8) []byte {
		if kind == protocol.ClipImage {
			return l.pasteImage()
		}
		return []byte(l.pasteText())
	})
	if err != nil {
		l.log("clipboard: %v", err)
	}
}

// answer gives the client's text to those who pasted.
func (l *Link) answer(text string) {
	l.mu.Lock()
	ws := l.waiting
	l.waiting = nil
	l.mu.Unlock()
	for _, w := range ws {
		w <- text
	}
}

// pasteText asks the client for its text; empty when it gives none in time.
func (l *Link) pasteText() string {
	if !l.Shared() {
		return ""
	}
	w := make(chan string, 1)
	l.mu.Lock()
	l.waiting = append(l.waiting, w)
	ask := len(l.waiting) == 1
	l.mu.Unlock()
	if ask {
		if err := l.emit(protocol.Frame{Type: protocol.TypeAppsClipGet}); err != nil {
			if l.fail != nil {
				l.fail(err)
			}
			return ""
		}
	}
	select {
	case text := <-w:
		return text
	case <-l.done:
	case <-time.After(textAnswer):
		// The next paste asks again.
		l.answer("")
	}
	return ""
}

// pasteImage asks the client for its image, a PNG; nil when it gives none.
// Those who paste while it arrives share it.
func (l *Link) pasteImage() []byte {
	w := make(chan []byte, 1)
	l.mu.Lock()
	if !l.on {
		l.mu.Unlock()
		return nil
	}
	p := l.pull
	ask := p == nil
	if ask {
		l.nextID++
		p = &pull{id: l.nextID}
		p.timer = time.AfterFunc(imageStart, func() { l.pulled(p, nil) })
		l.pull = p
	}
	p.waiting = append(p.waiting, w)
	l.mu.Unlock()
	if ask {
		if err := l.emit(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: p.id}); err != nil {
			if l.fail != nil {
				l.fail(err)
			}
			return nil
		}
	}
	select {
	case data := <-w:
		return data
	case <-l.done:
		return nil
	}
}

// pulled ends p: data goes to those who pasted.
func (l *Link) pulled(p *pull, data []byte) {
	l.mu.Lock()
	if l.pull != p {
		l.mu.Unlock()
		return
	}
	l.pull = nil
	p.timer.Stop()
	ws := p.waiting
	l.mu.Unlock()
	for _, w := range ws {
		w <- data
	}
}

// imagePiece takes a piece of the client's image and asks for the next.
func (l *Link) imagePiece(f protocol.Frame) {
	l.mu.Lock()
	p := l.pull
	// Of a paste that gave up, or a piece not asked for.
	if p == nil || f.Seq != p.id || (f.Total != 0 && f.From != uint32(len(p.data))) {
		l.mu.Unlock()
		return
	}
	if len(p.data) == 0 {
		p.total = f.Total
	}
	have := len(p.data) + len(f.Bytes)
	if f.Total == 0 || f.Total != p.total || p.total > protocol.MaxClipImage || len(f.Bytes) == 0 || have > int(p.total) {
		l.mu.Unlock()
		l.pulled(p, nil)
		return
	}
	p.data = append(p.data, f.Bytes...)
	p.timer.Reset(imageNext)
	data := p.data
	l.mu.Unlock()
	if have == int(p.total) {
		if !bytes.HasPrefix(data, PNGHeader) {
			data = nil
		}
		l.pulled(p, data)
		return
	}
	l.send(protocol.Frame{Type: protocol.TypeAppsClipGet, Flags: protocol.ClipImage, Seq: p.id, From: uint32(have)})
}
