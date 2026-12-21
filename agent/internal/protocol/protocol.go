// Package protocol implements the titan-ssh level-3 agent wire protocol
// (ADR-0008). It is the exact mirror of the client-side codec in
// shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/AgentProtocol.kt —
// keep the two in lockstep.
//
// Frame layout (binary, big-endian, length-prefixed):
//
//	+--------+-----------------+-------------------+
//	| type   | length (u32 BE) | payload[length]   |
//	| 1 byte | 4 bytes         | length bytes      |
//	+--------+-----------------+-------------------+
package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// MaxPayload bounds a single frame's payload to guard memory on malformed input.
const MaxPayload = 16 * 1024 * 1024

// headerSize is the fixed frame header: 1-byte type + 4-byte length.
const headerSize = 5

// helloOKCreated is bit 0 of HELLO_OK's trailing flags byte (see Frame.Created).
const helloOKCreated = 0x01

// inputReadyBlocked is bit 0 of INPUT_READY's optional flags byte (see
// Frame.Blocked).
const inputReadyBlocked = 0x01

// Type is the one-byte wire code identifying a frame.
type Type uint8

const (
	TypeHello      Type = 1 // client -> agent
	TypeHelloOK    Type = 2 // agent -> client
	TypeData       Type = 3 // agent -> client
	TypeInput      Type = 4 // client -> agent
	TypeResize     Type = 5 // client -> agent
	TypeReplayFrom Type = 6 // client -> agent
	TypeAck        Type = 7 // client -> agent
	TypeBye        Type = 8 // either direction

	// Input frames (input.go), on an `--input` connection only.
	TypePointerMove   Type = 9  // client -> agent
	TypePointerButton Type = 10 // client -> agent
	TypeScroll        Type = 11 // client -> agent
	TypeText          Type = 12 // client -> agent
	TypeKey           Type = 13 // client -> agent
	TypeInputReady    Type = 14 // agent -> client

	// Screen frames (screen.go), on a `--screen` connection only.
	TypeScreenHello    Type = 15 // client -> agent
	TypeScreenSize     Type = 16 // agent -> client
	TypeScreenTile     Type = 17 // agent -> client
	TypeScreenFrameEnd Type = 18 // agent -> client
	TypeScreenAck      Type = 19 // client -> agent
	TypeCursorShape    Type = 20 // agent -> client
	TypeCursorPos      Type = 21 // agent -> client
	TypePointerTo      Type = 22 // client -> agent

	// Remote apps frames (ADR-0034); payloads in apps.go.
	TypeAppsHello      Type = 23 // client -> agent
	TypeAppsCatalog    Type = 24 // both
	TypeAppsWindow     Type = 25 // agent -> client
	TypeAppsWindowGone Type = 26 // agent -> client
	TypeAppsSize       Type = 27 // agent -> client
	TypeAppsTile       Type = 28 // agent -> client
	TypeAppsFrameEnd   Type = 29 // agent -> client
	TypeAppsAck        Type = 30 // client -> agent
	TypeAppsPointer    Type = 31 // client -> agent
	TypeAppsFocus      Type = 32 // client -> agent
	TypeAppsClose      Type = 33 // client -> agent
	TypeAppsResize     Type = 34 // client -> agent
	TypeAppsLaunch     Type = 35 // client -> agent
	TypeAppsNotice     Type = 36 // agent -> client
	TypeAppsShape      Type = 37 // agent -> client
	TypeAppsAction     Type = 38 // agent -> client
	TypeAppsReady      Type = 39 // agent -> client
	TypeAppsClipOffer  Type = 40 // client -> agent
	TypeAppsClipGet    Type = 41 // agent -> client
	TypeAppsClipText   Type = 42 // both
	TypeAppsScreen     Type = 43 // client -> agent
	TypeAppsHide       Type = 44 // client -> agent
	TypeAppsShown      Type = 45 // agent -> client
	TypeAppsClipData   Type = 46 // both

	// Drag and drop (drop.go); 47..59 are the remote desktop's.
	TypeAppsDrop       Type = 60 // client -> agent
	TypeAppsDropGet    Type = 61 // agent -> client
	TypeAppsDropData   Type = 62 // client -> agent
	TypeAppsDropDone   Type = 63 // agent -> client
	TypeAppsDropCancel Type = 64 // client -> agent
	TypeAppsDragOut    Type = 65 // client -> agent
	TypeAppsDragOffer  Type = 66 // agent -> client
)

// ErrUnknownType and ErrFrameTooLarge are protocol violations from a peer.
var (
	ErrUnknownType   = errors.New("protocol: unknown frame type")
	ErrFrameTooLarge = errors.New("protocol: frame length out of range")
)

// Frame is a decoded protocol frame. Exactly one of the typed fields is
// meaningful, per Type.
type Frame struct {
	Type Type

	// Hello
	SessionID  string
	LastOffset uint64
	// Hello / Resize
	Cols uint16
	Rows uint16
	// HelloOK
	HeadOffset uint64
	TailOffset uint64
	// Created is true when this attach created the session (a fresh PTY), so
	// the client runs its start scripts; false when it re-attached to a live one.
	Created bool
	// Data
	Offset uint64
	// Data / Input / Text
	Bytes []byte
	// ReplayFrom / Ack
	OffsetArg uint64
	// Bye: why the agent refuses the session, as `<code> <message>` of the
	// TITAN_AGENT_ERROR contract (ADR-0009); empty for a plain goodbye. It is
	// an optional payload, so a peer that predates it reads an ordinary BYE.
	Reason string

	// PointerMove / Scroll: relative motion (units in input.go).
	DX int16
	DY int16
	// PointerButton
	Button  uint8
	Pressed bool
	// Key
	Key    uint16
	Mods   uint8
	Action uint8
	// InputReady: input cannot reach the desktop right now (it is locked, or
	// a secure desktop such as UAC is in front).
	Blocked bool

	// Screen frames (screen.go).
	// ScreenHello: the client's protocol version and quality.
	Version uint8
	Quality uint8
	// ScreenSize, ScreenTile, CursorShape: a size; ScreenTile, PointerTo,
	// CursorPos, CursorShape (hot spot): a position.
	X, Y          int
	Width, Height int
	// ScreenTile: how Bytes is encoded (Encoding*).
	Encoding uint8
	// ScreenFrameEnd, ScreenAck: the frame's sequence number.
	Seq uint32
	// CursorPos: whether the cursor is shown.
	Visible bool

	// Remote apps frames (apps.go).
	// The window a frame is about.
	Window uint32
	// AppsWindow: its parent window (0 = none), Window* flags, app id and title.
	Parent uint32
	Flags  uint8
	AppID  string
	Title  string
	// AppsSize: where the window's client area is inside its frame.
	ContentX, ContentY, ContentW, ContentH int
	// AppsSize, AppsScreen: pixels per logical pixel, in 120ths (0 = not told).
	Scale uint16
	// AppsClipOffer, AppsClipGet, AppsClipData: the image's size, and where
	// in it a piece starts. Seq names the image and Flags says what is meant.
	Total, From uint32
	// AppsShape: the popups outside the client area, in frame pixels.
	Rects []Rect

	// Drop frames (drop.go): Seq names the drop; Item is one of its Items,
	// At where in it a piece starts. AppsDropDone: Action is the result,
	// Reason its detail.
	Items []DropItem
	Item  uint16
	At    uint64
}

// Encode serializes f (header + payload) into a new byte slice.
func Encode(f Frame) []byte {
	payload := encodePayload(f)
	out := make([]byte, headerSize+len(payload))
	out[0] = byte(f.Type)
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[headerSize:], payload)
	return out
}

func encodePayload(f Frame) []byte {
	switch f.Type {
	case TypeHello:
		sid := []byte(f.SessionID)
		buf := make([]byte, 2+len(sid)+8+2+2)
		binary.BigEndian.PutUint16(buf[0:2], uint16(len(sid)))
		p := 2 + copy(buf[2:], sid)
		binary.BigEndian.PutUint64(buf[p:], f.LastOffset)
		p += 8
		binary.BigEndian.PutUint16(buf[p:], f.Cols)
		p += 2
		binary.BigEndian.PutUint16(buf[p:], f.Rows)
		return buf
	case TypeHelloOK:
		buf := make([]byte, 17)
		binary.BigEndian.PutUint64(buf[0:8], f.HeadOffset)
		binary.BigEndian.PutUint64(buf[8:16], f.TailOffset)
		if f.Created {
			buf[16] = helloOKCreated
		}
		return buf
	case TypeData:
		buf := make([]byte, 8+len(f.Bytes))
		binary.BigEndian.PutUint64(buf[0:8], f.Offset)
		copy(buf[8:], f.Bytes)
		return buf
	case TypeInput:
		return append([]byte(nil), f.Bytes...)
	case TypeResize:
		buf := make([]byte, 4)
		binary.BigEndian.PutUint16(buf[0:2], f.Cols)
		binary.BigEndian.PutUint16(buf[2:4], f.Rows)
		return buf
	case TypeReplayFrom:
		buf := make([]byte, 8)
		binary.BigEndian.PutUint64(buf, f.OffsetArg)
		return buf
	case TypeAck:
		buf := make([]byte, 8)
		binary.BigEndian.PutUint64(buf, f.OffsetArg)
		return buf
	case TypeBye:
		if f.Reason == "" {
			return nil
		}
		return []byte(f.Reason)
	case TypePointerMove, TypeScroll:
		buf := make([]byte, 4)
		binary.BigEndian.PutUint16(buf[0:2], uint16(f.DX))
		binary.BigEndian.PutUint16(buf[2:4], uint16(f.DY))
		return buf
	case TypePointerButton:
		buf := []byte{f.Button, 0}
		if f.Pressed {
			buf[1] = 1
		}
		return buf
	case TypeText:
		return append([]byte(nil), f.Bytes...)
	case TypeKey:
		buf := make([]byte, 4)
		binary.BigEndian.PutUint16(buf[0:2], f.Key)
		buf[2], buf[3] = f.Mods, f.Action
		return buf
	case TypeInputReady:
		if f.Blocked {
			return []byte{inputReadyBlocked}
		}
		return nil
	default:
		if isDrop(f.Type) {
			return encodeDrop(f)
		}
		if isApps(f.Type) {
			return encodeApps(f)
		}
		return encodeScreen(f)
	}
}

func decodePayload(t Type, payload []byte) (Frame, error) {
	f := Frame{Type: t}
	switch t {
	case TypeHello:
		if len(payload) < 2 {
			return f, io.ErrUnexpectedEOF
		}
		sidLen := int(binary.BigEndian.Uint16(payload[0:2]))
		if len(payload) < 2+sidLen+8+2+2 {
			return f, io.ErrUnexpectedEOF
		}
		p := 2
		f.SessionID = string(payload[p : p+sidLen])
		p += sidLen
		f.LastOffset = binary.BigEndian.Uint64(payload[p:])
		p += 8
		f.Cols = binary.BigEndian.Uint16(payload[p:])
		p += 2
		f.Rows = binary.BigEndian.Uint16(payload[p:])
	case TypeHelloOK:
		if len(payload) < 16 {
			return f, io.ErrUnexpectedEOF
		}
		f.HeadOffset = binary.BigEndian.Uint64(payload[0:8])
		f.TailOffset = binary.BigEndian.Uint64(payload[8:16])
		// The flags byte is optional: agents before it sent only the two offsets.
		f.Created = len(payload) > 16 && payload[16]&helloOKCreated != 0
	case TypeData:
		if len(payload) < 8 {
			return f, io.ErrUnexpectedEOF
		}
		f.Offset = binary.BigEndian.Uint64(payload[0:8])
		f.Bytes = append([]byte(nil), payload[8:]...)
	case TypeInput:
		f.Bytes = append([]byte(nil), payload...)
	case TypeResize:
		if len(payload) < 4 {
			return f, io.ErrUnexpectedEOF
		}
		f.Cols = binary.BigEndian.Uint16(payload[0:2])
		f.Rows = binary.BigEndian.Uint16(payload[2:4])
	case TypeReplayFrom:
		if len(payload) < 8 {
			return f, io.ErrUnexpectedEOF
		}
		f.OffsetArg = binary.BigEndian.Uint64(payload)
	case TypeAck:
		if len(payload) < 8 {
			return f, io.ErrUnexpectedEOF
		}
		f.OffsetArg = binary.BigEndian.Uint64(payload)
	case TypeBye:
		f.Reason = string(payload) // empty for a plain goodbye
	case TypePointerMove, TypeScroll:
		if len(payload) < 4 {
			return f, io.ErrUnexpectedEOF
		}
		f.DX = int16(binary.BigEndian.Uint16(payload[0:2]))
		f.DY = int16(binary.BigEndian.Uint16(payload[2:4]))
	case TypePointerButton:
		if len(payload) < 2 {
			return f, io.ErrUnexpectedEOF
		}
		f.Button, f.Pressed = payload[0], payload[1] != 0
	case TypeText:
		f.Bytes = append([]byte(nil), payload...)
	case TypeKey:
		if len(payload) < 4 {
			return f, io.ErrUnexpectedEOF
		}
		f.Key = binary.BigEndian.Uint16(payload[0:2])
		f.Mods, f.Action = payload[2], payload[3]
	case TypeInputReady:
		// An optional flags byte; unknown bits are room for later flags.
		f.Blocked = len(payload) > 0 && payload[0]&inputReadyBlocked != 0
	default:
		if isScreen(t) {
			return decodeScreen(f, payload)
		}
		if isApps(t) {
			return decodeApps(f, payload)
		}
		if isDrop(t) {
			return decodeDrop(f, payload)
		}
		return f, fmt.Errorf("%w: %d", ErrUnknownType, t)
	}
	return f, nil
}

// Decoder reassembles frames from an arbitrarily chunked byte stream. It is not
// safe for concurrent use; drive it from a single reader goroutine.
type Decoder struct {
	// Max bounds a frame's payload; 0 means MaxPayload.
	Max int
	buf []byte
}

// Feed appends chunk and returns every frame that became complete. Leftover
// bytes are retained for the next call.
func (d *Decoder) Feed(chunk []byte) ([]Frame, error) {
	if len(chunk) == 0 {
		return nil, nil
	}
	limit := d.Max
	if limit <= 0 {
		limit = MaxPayload
	}
	d.buf = append(d.buf, chunk...)
	var frames []Frame
	off := 0
	for len(d.buf)-off >= headerSize {
		length := int(binary.BigEndian.Uint32(d.buf[off+1 : off+5]))
		if length < 0 || length > limit {
			return frames, fmt.Errorf("%w: %d", ErrFrameTooLarge, length)
		}
		if len(d.buf)-off-headerSize < length {
			break // wait for more bytes
		}
		t := Type(d.buf[off])
		payload := d.buf[off+headerSize : off+headerSize+length]
		f, err := decodePayload(t, payload)
		if err != nil {
			return frames, err
		}
		frames = append(frames, f)
		off += headerSize + length
	}
	if off > 0 {
		d.buf = append([]byte(nil), d.buf[off:]...)
	}
	return frames, nil
}
