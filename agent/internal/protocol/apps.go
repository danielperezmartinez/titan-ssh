package protocol

import (
	"encoding/binary"
	"io"
)

// Remote apps frames (ADR-0034): what a remote apps session exchanges with
// `titan-agent --apps`. Every window of a published app travels on its own
// as tiles, with its own flow control; the input frames of input.go
// (POINTER_BUTTON, SCROLL, TEXT, KEY) also travel on this connection and go
// to the window the last APPS_POINTER or APPS_FOCUS named. Nothing is
// replayed: after a drop, a new connection gets every window again.
//
// Payloads, big-endian:
//
//	APPS_HELLO        version u8, quality u8,        client -> agent, first frame; quality as SCREEN_HELLO;
//	                  [flags u8 from version 2],     flags as AppsHover; only windows of these apps are
//	                  app ids (UTF-8, '\n' between)  served
//	APPS_CATALOG      JSON                           agent -> client: the host's apps; empty from the client
//	                                                 asks for it
//	APPS_WINDOW       window u32, parent u32,        a window appeared or changed; parent 0 = none
//	                  flags u8, appIdLen u16, appId,
//	                  title (UTF-8, the rest)
//	APPS_WINDOW_GONE  window u32                     the window closed
//	APPS_SIZE         window u32, w u16, h u16,      the window's frame size, and where the window itself
//	                  cx u16, cy u16, cw u16, ch u16 (its client area) is inside it; the rest of the frame
//	                  [scale u16 from version 4]     is popups. scale: frame pixels per logical pixel of
//	                                                 the host, in 120ths. A whole frame follows
//	APPS_TILE         window u32, then SCREEN_TILE   one rectangle of the window's next frame
//	APPS_FRAME_END    window u32, seq u32            the window's frame is complete: show it
//	APPS_ACK          window u32, seq u32            client -> agent: the window's frame seq was shown
//	APPS_POINTER      window u32, x u16, y u16       client -> agent: the pointer over that point of the
//	                                                 window's frame; buttons and scroll then act there
//	APPS_FOCUS        window u32                     client -> agent: activate the window; keys go to it
//	APPS_CLOSE        window u32                     client -> agent: close the window
//	APPS_RESIZE       window u32, w u16, h u16       client -> agent: resize the client area, in frame pixels
//	APPS_LAUNCH       app id (UTF-8)                 client -> agent: start the published app
//	APPS_NOTICE       `<code> <message>`             agent -> client: something the user should know
//	                                                 (a launch that failed), not fatal
//	APPS_SHAPE        window u32, then per rect      the opaque parts of the frame outside the client
//	                  x u16, y u16, w u16, h u16     area (popups); the rest of it is transparent. Sent
//	                                                 before an APPS_FRAME_END whenever it changes
//	APPS_ACTION       window u32, action u8          agent -> client (version 3): what the client's use of
//	                                                 the app just did to the window (its own title bar
//	                                                 dragged, its maximize button...), for the client to do
//	                                                 to its own window; WindowAction*
//	APPS_READY        version u8, flags u8           agent -> client (version 4): the answer to APPS_HELLO;
//	                                                 the client sends the frames below only after it. flags
//	                                                 as AppsReady*
//	APPS_CLIP_OFFER   [kinds u8 from version 6],     client -> agent: the client's clipboard has something
//	                  [id u32, total u32]            new, of these kinds (Clip*; empty is text). It becomes
//	                                                 the host's, without its content. agent -> client
//	                                                 (version 6), with id and total: an image of that many
//	                                                 bytes was copied in a window of a published app; in
//	                                                 the manual mode (AppsClipManual) a text too
//	APPS_CLIP_GET     [kind u8, id u32, from u32     whoever pastes asks for the content; empty is the
//	                  from version 6]                client's text. An image, or an offered text, goes in pieces, each asked for
//	                                                 once the one before is here, so that it never holds
//	                                                 back the windows or the input. id is the offer's for
//	                                                 an image of the host, and the agent's own, new in
//	                                                 each paste, for one of the client
//	APPS_CLIP_TEXT    text (UTF-8)                   client -> agent: the answer to APPS_CLIP_GET, empty if
//	                                                 there is none to give; agent -> client: text copied in
//	                                                 a window of a published app. At most MaxClipText
//	APPS_CLIP_DATA    id u32, total u32, from u32,   the answer to APPS_CLIP_GET of an image (version 6), or of
//	                  bytes                          an offered text: its bytes from there on, at most
//	                                                 ClipPiece. An image is a PNG of at most MaxClipImage.
//	                                                 total 0: there is none to give
//	APPS_SCREEN       window u32, w u16, h u16,      client -> agent: show the window on a screen of its own
//	                  scale u16                      that nobody sees, its client area w×h logical pixels
//	                                                 drawn at scale 120ths; w 0 puts it back where it was
//	APPS_HIDE         w u16, h u16, flags u8,        client -> agent (version 5): keep the windows of these
//	                  app ids (UTF-8, '\n' between)  apps, and no others, off the host's monitors, on a
//	                                                 screen nobody sees of at least w×h pixels. flags as
//	                                                 HideShown
//	APPS_SHOWN        shown u8                       agent -> client (version 5): the host's key brought
//	                                                 those windows to the monitors (1) or hid them again (0)

// AppsVersion is the remote apps protocol version this side speaks.
const AppsVersion = 7

// APPS_HELLO flags (version 2 on).
const (
	// AppsHover: the host's pointer follows a plain hover over the window
	// with the focus, not only presses, drags and scrolls.
	AppsHover uint8 = 1 << 0
	// AppsClipboard: text goes between the two clipboards, and images from
	// version 6 on.
	AppsClipboard uint8 = 1 << 1
	// AppsClipManual: with AppsClipboard, the manual mode (ADR-0038): what is
	// copied on the host is offered (APPS_CLIP_OFFER with kind, id and
	// total, text too) instead of sent, and the client brings it with
	// APPS_CLIP_GET, piece by piece as an image; the client offers its own
	// only when the user chooses to.
	AppsClipManual uint8 = 1 << 2
	// AppsDrop: the client drops on the windows (version 7, drop.go). The
	// remote desktop's SCREEN_HELLO has ScreenDrop instead.
	AppsDrop uint8 = 1 << 3
)

// APPS_READY flags.
const (
	// AppsReadyClipboard: the host's clipboard can be shared, and the client
	// asked for it.
	AppsReadyClipboard uint8 = 1 << 0
	// AppsReadyClipManual: the clipboard is shared in the manual mode the
	// client asked for. An agent without it would send what is copied.
	AppsReadyClipManual uint8 = 1 << 1
	// AppsReadyDrop: the client asked to drop, and the agent can let a drop go
	// on this host, or at least leave the files in its downloads folder.
	AppsReadyDrop uint8 = 1 << 2
)

// APPS_HIDE flags.
const (
	// HideShown: the host's key had the windows on the monitors (APPS_SHOWN)
	// before this connection, and they stay there until it is pressed again.
	HideShown uint8 = 1 << 0
)

// MaxClipText bounds the text that goes between the clipboards.
const MaxClipText = 1024 * 1024

// What a clipboard holds, as bits.
const (
	ClipText  uint8 = 1 << 0
	ClipImage uint8 = 1 << 1
)

const (
	// MaxClipImage bounds the PNG that goes between the clipboards.
	MaxClipImage = 32 * 1024 * 1024
	// ClipPiece bounds the bytes of an APPS_CLIP_DATA.
	ClipPiece = 256 * 1024
)

// ScaleUnit is what APPS_SIZE and APPS_SCREEN call a scale of 1, as
// Wayland's fractional scales.
const ScaleUnit = 120

// MaxAppsPayload bounds a frame's payload on a remote apps connection: the
// catalog carries the apps' icons.
const MaxAppsPayload = 8 * 1024 * 1024

// APPS_WINDOW flags.
const (
	WindowActive uint8 = 1 << 0 // the window has the host's focus
	WindowDialog uint8 = 1 << 1 // a transient window of its parent
	WindowBare   uint8 = 1 << 2 // the host puts no frame on it: the app draws its own, or none
)

// APPS_ACTION actions.
const (
	// WindowActionMove: the press the client holds began to move the window.
	// The agent has already let go of it on the host; the client moves its
	// own window until the button is up.
	WindowActionMove     uint8 = 1
	WindowActionMinimize uint8 = 2
	WindowActionMaximize uint8 = 3
	WindowActionRestore  uint8 = 4 // no longer maximized
)

// Rect is a rectangle of a window's frame, in pixels.
type Rect struct{ X, Y, W, H int }

func isApps(t Type) bool { return t >= TypeAppsHello && t <= TypeAppsClipData }

func encodeApps(f Frame) []byte {
	be := binary.BigEndian
	win := func(n int) []byte {
		b := make([]byte, 4+n)
		be.PutUint32(b, f.Window)
		return b
	}
	switch f.Type {
	case TypeAppsHello:
		if f.Version >= 2 {
			return append([]byte{f.Version, f.Quality, f.Flags}, f.Bytes...)
		}
		return append([]byte{f.Version, f.Quality}, f.Bytes...)
	case TypeAppsCatalog, TypeAppsLaunch, TypeAppsClipText:
		return append([]byte(nil), f.Bytes...)
	case TypeAppsClipOffer:
		switch {
		case f.Flags == 0:
			return nil
		case f.Total == 0:
			return []byte{f.Flags}
		}
		return be.AppendUint32(be.AppendUint32([]byte{f.Flags}, f.Seq), f.Total)
	case TypeAppsClipGet:
		if f.Flags == 0 {
			return nil
		}
		return be.AppendUint32(be.AppendUint32([]byte{f.Flags}, f.Seq), f.From)
	case TypeAppsClipData:
		b := be.AppendUint32(be.AppendUint32(be.AppendUint32(nil, f.Seq), f.Total), f.From)
		return append(b, f.Bytes...)
	case TypeAppsReady:
		return []byte{f.Version, f.Flags}
	case TypeAppsHide:
		b := be.AppendUint16(nil, uint16(f.Width))
		b = be.AppendUint16(b, uint16(f.Height))
		return append(append(b, f.Flags), f.Bytes...)
	case TypeAppsShown:
		return []byte{f.Flags}
	case TypeAppsNotice:
		return []byte(f.Reason)
	case TypeAppsWindow:
		b := win(4 + 1 + 2)
		be.PutUint32(b[4:], f.Parent)
		b[8] = f.Flags
		be.PutUint16(b[9:], uint16(len(f.AppID)))
		b = append(b, f.AppID...)
		return append(b, f.Title...)
	case TypeAppsWindowGone, TypeAppsFocus, TypeAppsClose:
		return win(0)
	case TypeAppsSize:
		b := win(12)
		for i, v := range []int{f.Width, f.Height, f.ContentX, f.ContentY, f.ContentW, f.ContentH} {
			be.PutUint16(b[4+2*i:], uint16(v))
		}
		if f.Scale > 0 {
			b = be.AppendUint16(b, f.Scale)
		}
		return b
	case TypeAppsScreen:
		b := win(6)
		for i, v := range []int{f.Width, f.Height, int(f.Scale)} {
			be.PutUint16(b[4+2*i:], uint16(v))
		}
		return b
	case TypeAppsTile:
		tile := encodeScreen(Frame{Type: TypeScreenTile, X: f.X, Y: f.Y, Width: f.Width, Height: f.Height, Encoding: f.Encoding, Bytes: f.Bytes})
		return append(win(0), tile...)
	case TypeAppsFrameEnd, TypeAppsAck:
		b := win(4)
		be.PutUint32(b[4:], f.Seq)
		return b
	case TypeAppsShape:
		b := win(8 * len(f.Rects))
		for i, r := range f.Rects {
			for j, v := range []int{r.X, r.Y, r.W, r.H} {
				be.PutUint16(b[4+8*i+2*j:], uint16(v))
			}
		}
		return b
	case TypeAppsAction:
		return append(win(0), f.Action)
	case TypeAppsPointer, TypeAppsResize:
		b := win(4)
		x, y := f.X, f.Y
		if f.Type == TypeAppsResize {
			x, y = f.Width, f.Height
		}
		be.PutUint16(b[4:], uint16(x))
		be.PutUint16(b[6:], uint16(y))
		return b
	}
	return nil
}

func decodeApps(f Frame, p []byte) (Frame, error) {
	be := binary.BigEndian
	need := map[Type]int{
		TypeAppsHello: 2, TypeAppsWindow: 11, TypeAppsWindowGone: 4, TypeAppsSize: 16,
		TypeAppsTile: 4 + 9, TypeAppsFrameEnd: 8, TypeAppsAck: 8, TypeAppsPointer: 8,
		TypeAppsFocus: 4, TypeAppsClose: 4, TypeAppsResize: 8, TypeAppsShape: 4, TypeAppsAction: 5,
		TypeAppsReady: 2, TypeAppsScreen: 10,
		TypeAppsHide: 5, TypeAppsShown: 1, TypeAppsClipData: 12,
	}[f.Type]
	if len(p) < need {
		return f, io.ErrUnexpectedEOF
	}
	if need >= 4 && f.Type != TypeAppsHide && f.Type != TypeAppsClipData {
		f.Window = be.Uint32(p)
	}
	switch f.Type {
	case TypeAppsHello:
		f.Version, f.Quality = p[0], p[1]
		rest := p[2:]
		if f.Version >= 2 && len(rest) > 0 {
			f.Flags, rest = rest[0], rest[1:]
		}
		f.Bytes = append([]byte(nil), rest...)
	case TypeAppsClipOffer:
		if len(p) >= 1 {
			f.Flags = p[0]
		}
		if len(p) >= 9 {
			f.Seq, f.Total = be.Uint32(p[1:]), be.Uint32(p[5:])
		}
	case TypeAppsClipGet:
		if len(p) >= 9 {
			f.Flags, f.Seq, f.From = p[0], be.Uint32(p[1:]), be.Uint32(p[5:])
		}
	case TypeAppsClipData:
		f.Seq, f.Total, f.From = be.Uint32(p), be.Uint32(p[4:]), be.Uint32(p[8:])
		f.Bytes = append([]byte(nil), p[12:]...)
	case TypeAppsReady:
		f.Version, f.Flags = p[0], p[1]
	case TypeAppsHide:
		f.Width, f.Height, f.Flags = int(be.Uint16(p)), int(be.Uint16(p[2:])), p[4]
		f.Bytes = append([]byte(nil), p[5:]...)
	case TypeAppsShown:
		f.Flags = p[0]
	case TypeAppsScreen:
		f.Width, f.Height, f.Scale = int(be.Uint16(p[4:])), int(be.Uint16(p[6:])), be.Uint16(p[8:])
	case TypeAppsCatalog, TypeAppsLaunch, TypeAppsClipText:
		f.Bytes = append([]byte(nil), p...)
	case TypeAppsNotice:
		f.Reason = string(p)
	case TypeAppsWindow:
		f.Parent = be.Uint32(p[4:])
		f.Flags = p[8]
		n := int(be.Uint16(p[9:]))
		if len(p) < 11+n {
			return f, io.ErrUnexpectedEOF
		}
		f.AppID = string(p[11 : 11+n])
		f.Title = string(p[11+n:])
	case TypeAppsSize:
		v := func(i int) int { return int(be.Uint16(p[4+2*i:])) }
		f.Width, f.Height, f.ContentX, f.ContentY, f.ContentW, f.ContentH = v(0), v(1), v(2), v(3), v(4), v(5)
		if len(p) >= 18 {
			f.Scale = be.Uint16(p[16:])
		}
	case TypeAppsTile:
		t, err := decodeScreen(Frame{Type: TypeScreenTile}, p[4:])
		if err != nil {
			return f, err
		}
		f.X, f.Y, f.Width, f.Height, f.Encoding, f.Bytes = t.X, t.Y, t.Width, t.Height, t.Encoding, t.Bytes
	case TypeAppsFrameEnd, TypeAppsAck:
		f.Seq = be.Uint32(p[4:])
	case TypeAppsPointer:
		f.X, f.Y = int(be.Uint16(p[4:])), int(be.Uint16(p[6:]))
	case TypeAppsResize:
		f.Width, f.Height = int(be.Uint16(p[4:])), int(be.Uint16(p[6:]))
	case TypeAppsAction:
		f.Action = p[4]
	case TypeAppsShape:
		for q := p[4:]; len(q) >= 8; q = q[8:] {
			v := func(i int) int { return int(be.Uint16(q[2*i:])) }
			f.Rects = append(f.Rects, Rect{v(0), v(1), v(2), v(3)})
		}
	}
	return f, nil
}
