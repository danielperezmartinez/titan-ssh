package protocol

import (
	"encoding/binary"
	"io"
)

// Drag and drop frames (ADR-0039): what the client drops on a window of a
// published app, or on the remote desktop, goes up in pieces that the agent
// asks for one at a time, as the clipboard's images (ADR-0038), and is let go
// on the host with a real drag at the same point. They travel on a remote
// apps connection from version 7, and on a remote desktop one whose client
// set ScreenDrop.
//
// Payloads, big-endian:
//
//	APPS_DROP         id u32, window u32, x u16,     client -> agent: these items were dropped at x, y of
//	                  y u16, count u16, then per     the window's frame (window 0: of the remote desktop's
//	                  item kind u8, size u64,        frame). An item is text (its name empty) or a file,
//	                  nameLen u16, name (UTF-8)      named by its path inside what was dropped, '/' between
//	                                                 folders; a folder is an item of its own, size 0
//	APPS_DROP_GET     id u32, item u16, from u64     agent -> client: the next piece of an item
//	APPS_DROP_DATA    id u32, item u16, from u64,    client -> agent: the item's bytes from there on, at
//	                  bytes                          most ClipPiece; none when it cannot give them (the drop
//	                                                 ends)
//	APPS_DROP_DONE    id u32, result u8,             agent -> client: how the drop ended (Drop*); detail is
//	                  detail (UTF-8)                 the folder for DropSaved, a `<code> <message>` for
//	                                                 DropFailed
//	APPS_DROP_CANCEL  id u32                         client -> agent: the user gave up the drop
//	APPS_DRAG_OUT     id u32                         client -> agent: a drag that began in a window left it
//	                                                 with the button held; the agent takes it from the host
//	APPS_DRAG_OFFER   as APPS_DROP, with window,     agent -> client: what that drag carries; no items when
//	                  x and y 0                      nothing was dragged. The client asks for the items with
//	                                                 APPS_DROP_GET, and the agent answers APPS_DROP_DATA: ids
//	                                                 of a drag out have DragOutID set

// Drop item kinds.
const (
	DropText   uint8 = 1
	DropFile   uint8 = 2
	DropFolder uint8 = 3
)

// APPS_DROP_DONE results.
const (
	// DropDone: the app under the point took it.
	DropDone uint8 = 0
	// DropRefused: nothing under the point takes it.
	DropRefused uint8 = 1
	// DropSaved: the host cannot take a drag from the agent; the files were
	// left in the folder of the detail.
	DropSaved uint8 = 2
	// DropFailed: it could not be dropped; the detail says why.
	DropFailed uint8 = 3
	// DropCancelled: the client gave it up, or stopped giving pieces.
	DropCancelled uint8 = 4
)

// MaxDrop bounds what one drop carries, all its items together.
const MaxDrop = 1 << 30

// MaxDropItems bounds the items of a drop.
const MaxDropItems = 4096

// DropItem is one thing dropped.
type DropItem struct {
	Kind uint8
	Size uint64
	Name string
}

// DragOutID marks the ids of drags out, which the client numbers.
const DragOutID uint32 = 1 << 31

func isDrop(t Type) bool { return t >= TypeAppsDrop && t <= TypeAppsDragOffer }

func encodeDrop(f Frame) []byte {
	be := binary.BigEndian
	b := be.AppendUint32(nil, f.Seq)
	switch f.Type {
	case TypeAppsDrop, TypeAppsDragOffer:
		b = be.AppendUint32(b, f.Window)
		b = be.AppendUint16(b, uint16(f.X))
		b = be.AppendUint16(b, uint16(f.Y))
		b = be.AppendUint16(b, uint16(len(f.Items)))
		for _, it := range f.Items {
			b = append(b, it.Kind)
			b = be.AppendUint64(b, it.Size)
			b = be.AppendUint16(b, uint16(len(it.Name)))
			b = append(b, it.Name...)
		}
	case TypeAppsDropGet, TypeAppsDropData:
		b = be.AppendUint16(b, f.Item)
		b = be.AppendUint64(b, f.At)
		b = append(b, f.Bytes...)
	case TypeAppsDropDone:
		b = append(b, f.Action)
		b = append(b, f.Reason...)
	}
	return b
}

func decodeDrop(f Frame, p []byte) (Frame, error) {
	be := binary.BigEndian
	need := map[Type]int{TypeAppsDrop: 14, TypeAppsDragOffer: 14, TypeAppsDropGet: 14, TypeAppsDropData: 14, TypeAppsDropDone: 5, TypeAppsDropCancel: 4, TypeAppsDragOut: 4}[f.Type]
	if len(p) < need {
		return f, io.ErrUnexpectedEOF
	}
	f.Seq = be.Uint32(p)
	switch f.Type {
	case TypeAppsDrop, TypeAppsDragOffer:
		f.Window = be.Uint32(p[4:])
		f.X, f.Y = int(be.Uint16(p[8:])), int(be.Uint16(p[10:]))
		n := int(be.Uint16(p[12:]))
		q := p[14:]
		f.Items = make([]DropItem, 0, n)
		for range n {
			if len(q) < 11 {
				return f, io.ErrUnexpectedEOF
			}
			it := DropItem{Kind: q[0], Size: be.Uint64(q[1:])}
			l := int(be.Uint16(q[9:]))
			if len(q) < 11+l {
				return f, io.ErrUnexpectedEOF
			}
			it.Name = string(q[11 : 11+l])
			f.Items = append(f.Items, it)
			q = q[11+l:]
		}
	case TypeAppsDropGet, TypeAppsDropData:
		f.Item, f.At = be.Uint16(p[4:]), be.Uint64(p[6:])
		if f.Type == TypeAppsDropData {
			f.Bytes = append([]byte(nil), p[14:]...)
		}
	case TypeAppsDropDone:
		f.Action, f.Reason = p[4], string(p[5:])
	}
	return f, nil
}
