// Package drop receives what the client drops on a remote window or desktop
// (ADR-0039): it asks for the items piece by piece, as the clipboard's images
// (ADR-0038), writes the files to a private folder of the host and, once
// everything is here, hands the content to the server to let it go at the
// point with a real drag. Nothing here logs the content or the names.
package drop

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// ErrUnsupported reports a host that cannot take a drag from the agent: the
// files then go to the downloads folder.
var ErrUnsupported = errors.New("drop: this host cannot take a drag from the agent")

// Content is what was dropped, all of it on the host.
type Content struct {
	// Paths are the files and folders dropped, at their top level.
	Paths []string
	// Text is the text dropped; HasText tells whether there is some.
	Text    string
	HasText bool
	// Image is the one PNG file dropped, when that is all there is.
	Image string
}

// Place lets c go at x, y of window (0: of the desktop). It returns
// protocol.DropDone or protocol.DropRefused, or ErrUnsupported.
type Place func(window uint32, x, y int, c Content) (uint8, error)

// Notice codes of a DropFailed.
const (
	NoticeTooBig   = "E_DROP_SIZE"
	NoticeBadItem  = "E_DROP_ITEM"
	NoticeBusy     = "E_DROP_BUSY"
	NoticeWrite    = "E_DROP_WRITE"
	NoticeFailed   = "E_DROP_FAILED"
	NoticeTextOnly = "E_DROP_TEXT"
)

// idleTimeout ends a drop whose client stopped answering.
const idleTimeout = time.Minute

// keepFor is how long a drop's files stay in the folder: the app that took
// them may copy them later, or keep reading them.
const keepFor = 24 * time.Hour

// Receiver takes the drops of one connection, one at a time.
type Receiver struct {
	dir   string
	emit  func(protocol.Frame) error
	place Place

	mu  sync.Mutex
	cur *transfer
}

type transfer struct {
	id      uint32
	window  uint32
	x, y    int
	items   []protocol.DropItem
	dir     string // the drop's own folder
	item    int    // the one being received
	have    uint64
	file    *os.File
	text    []byte
	content Content
	idle    *time.Timer
	placing bool // everything is here: it is being let go
}

// NewReceiver keeps the files under dir (created 0700), and removes what is
// there from more than a day ago. emit sends a frame to the client.
func NewReceiver(dir string, emit func(protocol.Frame) error, place Place) *Receiver {
	r := &Receiver{dir: dir, emit: emit, place: place}
	go clean(dir, time.Now().Add(-keepFor))
	return r
}

// Handle takes the drop frames of the client; false for any other frame.
func (r *Receiver) Handle(f protocol.Frame) bool {
	switch f.Type {
	case protocol.TypeAppsDrop, protocol.TypeAppsDropData, protocol.TypeAppsDropCancel:
	default:
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch f.Type {
	case protocol.TypeAppsDrop:
		r.start(f)
	case protocol.TypeAppsDropData:
		r.piece(f)
	case protocol.TypeAppsDropCancel:
		if t := r.cur; t != nil && t.id == f.Seq && !t.placing {
			r.end(t, protocol.DropCancelled, "")
		}
	}
	return true
}

// Close abandons the drop on its way.
func (r *Receiver) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.cur; t != nil && !t.placing {
		r.cur = nil
		t.discard()
	}
}

func (r *Receiver) done(id uint32, result uint8, detail string) {
	_ = r.emit(protocol.Frame{Type: protocol.TypeAppsDropDone, Seq: id, Action: result, Reason: detail})
}

// The methods below run with mu held.

func (r *Receiver) start(f protocol.Frame) {
	if r.cur != nil {
		r.done(f.Seq, protocol.DropFailed, NoticeBusy+" another drop is on its way")
		return
	}
	if err := check(f.Items); err != nil {
		r.done(f.Seq, protocol.DropFailed, err.Error())
		return
	}
	t := &transfer{id: f.Seq, window: f.Window, x: f.X, y: f.Y, items: f.Items, item: -1}
	if needsFolder(f.Items) {
		dir, err := newDropDir(r.dir)
		if err != nil {
			r.done(f.Seq, protocol.DropFailed, NoticeWrite+" "+err.Error())
			return
		}
		t.dir = dir
	}
	r.cur = t
	t.idle = time.AfterFunc(idleTimeout, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.end(t, protocol.DropCancelled, "")
	})
	r.next(t)
}

// check refuses a drop that is too big or names a file outside its folder.
func check(items []protocol.DropItem) error {
	if len(items) == 0 || len(items) > protocol.MaxDropItems {
		return errors.New(NoticeBadItem + " nothing, or too many items, dropped")
	}
	var total uint64
	texts := 0
	for _, it := range items {
		total += it.Size
		switch it.Kind {
		case protocol.DropText:
			texts++
			if it.Size > protocol.MaxClipText || texts > 1 {
				return errors.New(NoticeBadItem + " the text dropped is too long")
			}
		case protocol.DropFile, protocol.DropFolder:
			if !safeName(it.Name) {
				return errors.New(NoticeBadItem + " a name that cannot be a file")
			}
		default:
			return errors.New(NoticeBadItem + " an item of an unknown kind")
		}
	}
	if total > protocol.MaxDrop {
		return errors.New(NoticeTooBig + " what was dropped is bigger than 1 GiB")
	}
	return nil
}

// safeName tells whether name is a relative path that stays inside the drop's
// folder on every system, with '/' between its parts.
func safeName(name string) bool {
	if name == "" || len(name) > 4096 || strings.ContainsAny(name, "\\:*?\"<>|\x00") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, ". ") != part {
			return false
		}
		for _, c := range part {
			if c < 0x20 {
				return false
			}
		}
	}
	return true
}

func needsFolder(items []protocol.DropItem) bool {
	for _, it := range items {
		if it.Kind != protocol.DropText {
			return true
		}
	}
	return false
}

func newDropDir(base string) (string, error) {
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	dir := filepath.Join(base, hex.EncodeToString(b[:]))
	return dir, os.Mkdir(dir, 0o700)
}

// next asks for the next item that has bytes, making the folders and empty
// files on the way; with none left, the drop goes.
func (r *Receiver) next(t *transfer) {
	for {
		t.item++
		if t.item >= len(t.items) {
			r.finish(t)
			return
		}
		it := t.items[t.item]
		t.have = 0
		switch it.Kind {
		case protocol.DropFolder:
			// Inside the drop's own folder (0700): with the modes a file
			// of the user's has, which an app that copies it keeps.
			if err := os.MkdirAll(t.path(it.Name), 0o755); err != nil {
				r.end(t, protocol.DropFailed, NoticeWrite+" "+err.Error())
				return
			}
			continue
		case protocol.DropFile:
			p := t.path(it.Name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				r.end(t, protocol.DropFailed, NoticeWrite+" "+err.Error())
				return
			}
			fl, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				r.end(t, protocol.DropFailed, NoticeWrite+" "+err.Error())
				return
			}
			t.file = fl
		}
		if it.Size == 0 {
			t.closeFile()
			continue
		}
		r.ask(t)
		return
	}
}

func (r *Receiver) ask(t *transfer) {
	if err := r.emit(protocol.Frame{Type: protocol.TypeAppsDropGet, Seq: t.id, Item: uint16(t.item), At: t.have}); err != nil {
		r.end(t, protocol.DropCancelled, "")
	}
}

func (r *Receiver) piece(f protocol.Frame) {
	t := r.cur
	if t == nil || t.id != f.Seq {
		return
	}
	if int(f.Item) != t.item || f.At != t.have || t.item < 0 {
		r.end(t, protocol.DropFailed, NoticeFailed+" the client does not keep to the protocol")
		return
	}
	it := t.items[t.item]
	if len(f.Bytes) == 0 {
		// The client could not read it (a file that went away).
		r.end(t, protocol.DropCancelled, "")
		return
	}
	if uint64(len(f.Bytes)) > it.Size-t.have || len(f.Bytes) > protocol.ClipPiece {
		r.end(t, protocol.DropFailed, NoticeFailed+" the client sent more than it said")
		return
	}
	t.idle.Reset(idleTimeout)
	if it.Kind == protocol.DropText {
		t.text = append(t.text, f.Bytes...)
	} else if _, err := t.file.Write(f.Bytes); err != nil {
		r.end(t, protocol.DropFailed, NoticeWrite+" "+err.Error())
		return
	}
	t.have += uint64(len(f.Bytes))
	if t.have < it.Size {
		r.ask(t)
		return
	}
	if it.Kind == protocol.DropText {
		t.content.Text, t.content.HasText = string(t.text), true
	} else if err := t.closeFile(); err != nil {
		r.end(t, protocol.DropFailed, NoticeWrite+" "+err.Error())
		return
	}
	r.next(t)
}

func (t *transfer) path(name string) string {
	return filepath.Join(t.dir, filepath.FromSlash(name))
}

func (t *transfer) closeFile() error {
	if t.file == nil {
		return nil
	}
	err := t.file.Close()
	t.file = nil
	return err
}

// discard takes away what came of a drop that did not go.
func (t *transfer) discard() {
	if t.idle != nil {
		t.idle.Stop()
	}
	_ = t.closeFile()
	if t.dir != "" {
		_ = os.RemoveAll(t.dir)
	}
}

// finish lets everything go at the point, off the reading goroutine: the
// drag waits for the compositor and for the app that takes it.
func (r *Receiver) finish(t *transfer) {
	t.idle.Stop()
	t.placing = true
	seen := map[string]bool{}
	for _, it := range t.items {
		if it.Kind == protocol.DropText {
			continue
		}
		top, _, _ := strings.Cut(it.Name, "/")
		if !seen[top] {
			seen[top] = true
			t.content.Paths = append(t.content.Paths, t.path(top))
		}
	}
	if len(t.items) == 1 && t.items[0].Kind == protocol.DropFile && strings.EqualFold(filepath.Ext(t.items[0].Name), ".png") {
		t.content.Image = t.content.Paths[0]
	}
	go func() {
		result, err := r.place(t.window, t.x, t.y, t.content)
		detail := ""
		switch {
		case errors.Is(err, ErrUnsupported):
			if len(t.content.Paths) == 0 {
				result, detail = protocol.DropFailed, NoticeTextOnly+" this host cannot take dropped text"
				break
			}
			folder, err := SaveToDownloads(t.content.Paths)
			if err != nil {
				result, detail = protocol.DropFailed, NoticeWrite+" "+err.Error()
			} else {
				result, detail = protocol.DropSaved, folder
			}
		case err != nil:
			result, detail = protocol.DropFailed, NoticeFailed+" "+err.Error()
		}
		r.mu.Lock()
		if r.cur == t {
			r.cur = nil
		}
		r.mu.Unlock()
		if result == protocol.DropFailed && t.dir != "" {
			_ = os.RemoveAll(t.dir)
		}
		r.done(t.id, result, detail)
	}()
}

// end ends t, if it is still the drop on its way.
func (r *Receiver) end(t *transfer, result uint8, detail string) {
	if r.cur != t {
		return
	}
	r.cur = nil
	t.discard()
	r.done(t.id, result, detail)
}

// clean removes the drops older than before.
func clean(dir string, before time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && info.ModTime().Before(before) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}
