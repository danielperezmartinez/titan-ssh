package drop

import (
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// UriList is the MIME type of a drag's files.
const UriList = "text/uri-list"

// OfferTypes are the types of a host's drag that an offer reads, the best
// first: its files, else an image, and its text.
var OfferTypes = append([]string{UriList, "image/png"}, TextTypes...)

// Wanted picks the types of mimes that NewOffer uses.
func Wanted(mimes []string) []string {
	var w []string
	text := false
	for _, t := range OfferTypes {
		for _, m := range mimes {
			if m != t {
				continue
			}
			isText := t != UriList && t != "image/png"
			if isText && text {
				continue
			}
			text = text || isText
			w = append(w, t)
		}
	}
	return w
}

// Limit is the most bytes a type of a drag is read up to.
func Limit(mime string) int {
	switch mime {
	case "image/png":
		return protocol.MaxClipImage
	case UriList:
		return 1 << 20
	}
	return protocol.MaxClipText
}

// source is an item of an offer: text in memory, or a file or folder of the
// host.
type source struct {
	item protocol.DropItem
	text []byte
	path string
}

// Offer is what a drag taken from the host carries (ADR-0039), as items the
// client reads by pieces.
type Offer struct {
	items []source
}

// NewOffer makes the offer of a drag's data, read by type: its local files
// (folders with all they hold), else its PNG image, and its text. Nil items
// when nothing of it can go to the client.
func NewOffer(data map[string][]byte) (*Offer, error) {
	o := &Offer{}
	var total uint64
	add := func(s source) error {
		if len(o.items) >= protocol.MaxDropItems {
			return errors.New("drop: too many files")
		}
		total += s.item.Size
		if total > protocol.MaxDrop {
			return errors.New("drop: too big")
		}
		o.items = append(o.items, s)
		return nil
	}
	if list, ok := data[UriList]; ok {
		for _, p := range localPaths(string(list)) {
			if err := o.addTree(p, add); err != nil {
				return nil, err
			}
		}
	}
	if png, ok := data["image/png"]; ok && len(o.items) == 0 && len(png) > 0 {
		if err := add(source{item: protocol.DropItem{Kind: protocol.DropFile, Size: uint64(len(png)), Name: "imagen.png"}, text: png}); err != nil {
			return nil, err
		}
	}
	for _, t := range TextTypes {
		if b, ok := data[t]; ok && len(b) > 0 && utf8.Valid(b) {
			if err := add(source{item: protocol.DropItem{Kind: protocol.DropText, Size: uint64(len(b))}, text: b}); err != nil {
				return nil, err
			}
			break
		}
	}
	return o, nil
}

// Items are the offer's items, as the client sees them.
func (o *Offer) Items() []protocol.DropItem {
	items := make([]protocol.DropItem, len(o.items))
	for i, s := range o.items {
		items[i] = s.item
	}
	return items
}

// addTree adds p, and everything in it if it is a folder, named from p's
// base name on.
func (o *Offer) addTree(p string, add func(source) error) error {
	root := filepath.Dir(p)
	return filepath.WalkDir(p, func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, at)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			return add(source{item: protocol.DropItem{Kind: protocol.DropFolder, Name: name}})
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return add(source{item: protocol.DropItem{Kind: protocol.DropFile, Size: uint64(info.Size()), Name: name}, path: at})
		}
		return nil // links, devices: not files to give
	})
}

// localPaths are the paths of a URI list's file:// URIs of this host.
func localPaths(list string) []string {
	var paths []string
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
			continue
		}
		p := filepath.FromSlash(u.Path)
		if len(p) > 2 && p[0] == '\\' && p[2] == ':' { // file:///C:/x on Windows
			p = p[1:]
		}
		if path.Clean(u.Path) == "/" {
			continue
		}
		paths = append(paths, filepath.Clean(p))
	}
	return paths
}

// read gives the bytes of item i from at on, at most protocol.ClipPiece.
func (o *Offer) read(i int, at uint64) ([]byte, error) {
	if i < 0 || i >= len(o.items) {
		return nil, errors.New("drop: no such item")
	}
	s := o.items[i]
	if at > s.item.Size {
		return nil, errors.New("drop: past the end")
	}
	n := min(s.item.Size-at, protocol.ClipPiece)
	if s.path == "" {
		return s.text[at : at+n], nil
	}
	f, err := os.Open(s.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, n)
	got, err := f.ReadAt(b, int64(at))
	if err != nil && !(errors.Is(err, io.EOF) && uint64(got) == n) {
		return nil, err
	}
	return b, nil
}

// Offers keeps the drags a connection took from the host until the client
// has read them, or for a while.
type Offers struct {
	emit func(protocol.Frame) error

	mu     sync.Mutex
	offers map[uint32]*heldOffer
}

type heldOffer struct {
	o    *Offer
	used time.Time
}

// NewOffers keeps offers for a connection that sends with emit.
func NewOffers(emit func(protocol.Frame) error) *Offers {
	return &Offers{emit: emit, offers: map[uint32]*heldOffer{}}
}

// Add tells the client about the drag id and keeps o for it; a nil o says
// nothing was dragged.
func (s *Offers) Add(id uint32, o *Offer) error {
	f := protocol.Frame{Type: protocol.TypeAppsDragOffer, Seq: id}
	if o != nil {
		f.Items = o.Items()
	}
	s.mu.Lock()
	s.expire(time.Now())
	if len(f.Items) > 0 {
		s.offers[id] = &heldOffer{o: o, used: time.Now()}
	}
	s.mu.Unlock()
	return s.emit(f)
}

// Handle answers the client's frames about a drag out (ids with
// protocol.DragOutID); false for any other.
func (s *Offers) Handle(f protocol.Frame) bool {
	if f.Seq&protocol.DragOutID == 0 {
		return false
	}
	switch f.Type {
	case protocol.TypeAppsDropGet:
		s.mu.Lock()
		h := s.offers[f.Seq]
		if h != nil {
			h.used = time.Now()
		}
		s.mu.Unlock()
		var b []byte
		if h != nil {
			var err error
			if b, err = h.o.read(int(f.Item), f.At); err != nil {
				b = nil
			}
		}
		// No bytes tell the client this item cannot be read.
		_ = s.emit(protocol.Frame{Type: protocol.TypeAppsDropData, Seq: f.Seq, Item: f.Item, At: f.At, Bytes: b})
		return true
	case protocol.TypeAppsDropCancel:
		s.mu.Lock()
		delete(s.offers, f.Seq)
		s.mu.Unlock()
		return true
	}
	return false
}

// offerFor is how long an offer stays after its last read.
const offerFor = 10 * time.Minute

func (s *Offers) expire(now time.Time) {
	for id, h := range s.offers {
		if now.Sub(h.used) > offerFor {
			delete(s.offers, id)
		}
	}
}
