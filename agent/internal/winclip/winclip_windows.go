package winclip

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The clipboard belongs to a window: a message-only one, on a thread of its
// own, hears every copy (AddClipboardFormatListener) and is the owner of what
// the client offers, which it renders only when an app pastes it (delayed
// rendering, WM_RENDERFORMAT). Content never goes to the log.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procAddClipboardFormatListener    = user32.NewProc("AddClipboardFormatListener")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procRemoveClipboardFormatListener = user32.NewProc("RemoveClipboardFormatListener")
	procOpenClipboard                 = user32.NewProc("OpenClipboard")
	procCloseClipboard                = user32.NewProc("CloseClipboard")
	procEmptyClipboard                = user32.NewProc("EmptyClipboard")
	procGetClipboardData              = user32.NewProc("GetClipboardData")
	procSetClipboardData              = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable    = user32.NewProc("IsClipboardFormatAvailable")
	procRegisterClipboardFormatW      = user32.NewProc("RegisterClipboardFormatW")
	procGetClipboardOwner             = user32.NewProc("GetClipboardOwner")
	procGlobalAlloc                   = kernel32.NewProc("GlobalAlloc")
	procGlobalFree                    = kernel32.NewProc("GlobalFree")
	procGlobalLock                    = kernel32.NewProc("GlobalLock")
	procGlobalUnlock                  = kernel32.NewProc("GlobalUnlock")
	procGlobalSize                    = kernel32.NewProc("GlobalSize")
	procGetModuleHandleW              = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmClose            = 0x0010
	wmDestroy          = 0x0002
	wmRenderFormat     = 0x0305
	wmRenderAllFormats = 0x0306
	wmDestroyClipboard = 0x0307
	wmClipboardUpdate  = 0x031D
	wmTimer            = 0x0113

	readTimer       = 1
	readDelayMillis = 100
	wmOffer         = 0x8000 + 1 // WM_APP + 1

	cfDIB         = 8
	cfUnicodeText = 13
	cfDIBV5       = 17

	gmemMoveable = 0x0002
	hwndMessage  = ^uintptr(2) // HWND_MESSAGE, -3
)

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

// Clipboard is the window station's clipboard.
type Clipboard struct {
	user ClipUser
	hwnd uintptr
	done chan struct{}

	// Registered formats.
	pngFormat, exclude, ignore, history uintptr

	mu     sync.Mutex
	read   func(image bool) []byte // what the client offers; nil if nothing
	text   bool
	image  bool
	pasted []byte // the image of the offer, once an app asked for it

	// The last copy given to the user: apps often announce one copy twice.
	last [sha256.Size]byte
}

// seen tells whether data is the copy last given to the user, and makes it
// the last one if not. Only on the window's thread.
func (c *Clipboard) seen(image bool, data []byte) bool {
	h := sha256.New()
	if image {
		h.Write([]byte{1})
	} else {
		h.Write([]byte{0})
	}
	h.Write(data)
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	if sum == c.last {
		return true
	}
	c.last = sum
	return false
}

// current is the one Clipboard of the process: the window procedure is a
// callback for the whole process.
var (
	current atomic.Pointer[Clipboard]
	wndProc = windows.NewCallback(windowProc)
)

// New watches the clipboard: what is copied from now on goes to user, if it
// wants it at that moment and nothing marks it as a secret. Of a copy that is
// text and image, only the text. One at a time per process.
func New(user ClipUser) (*Clipboard, error) {
	c := &Clipboard{user: user, done: make(chan struct{})}
	// Set before the window exists: its procedure runs while it is created.
	if !current.CompareAndSwap(nil, c) {
		return nil, errors.New("winclip: the clipboard is already watched")
	}
	c.pngFormat = registerFormat("PNG")
	c.exclude = registerFormat("ExcludeClipboardContentFromMonitorProcessing")
	c.ignore = registerFormat("Clipboard Viewer Ignore")
	c.history = registerFormat("CanIncludeInClipboardHistory")
	started := make(chan error, 1)
	go c.loop(started)
	if err := <-started; err != nil {
		current.CompareAndSwap(c, nil)
		return nil, err
	}
	return c, nil
}

func registerFormat(name string) uintptr {
	p, _ := windows.UTF16PtrFromString(name)
	r, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
	return r
}

type wndClassEx struct {
	size       uint32
	style      uint32
	proc       uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

var registerOnce sync.Once

const className = "TitanSshClipboard"

// loop creates the window and runs its messages until Close.
func (c *Clipboard) loop(started chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(c.done)
	instance, _, _ := procGetModuleHandleW.Call(0)
	name, _ := windows.UTF16PtrFromString(className)
	var regErr error
	registerOnce.Do(func() {
		wc := wndClassEx{proc: wndProc, instance: instance, className: name}
		wc.size = uint32(unsafe.Sizeof(wc))
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			regErr = fmt.Errorf("winclip: RegisterClassEx: %w", err)
		}
	})
	if regErr != nil {
		started <- regErr
		return
	}
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, instance, 0)
	if hwnd == 0 {
		started <- fmt.Errorf("winclip: CreateWindowEx: %w", err)
		return
	}
	c.hwnd = hwnd
	if r, _, err := procAddClipboardFormatListener.Call(hwnd); r == 0 {
		procDestroyWindow.Call(hwnd)
		started <- fmt.Errorf("winclip: AddClipboardFormatListener: %w", err)
		return
	}
	started <- nil
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// Close stops watching the clipboard; what it offered stays only if an app
// already pasted it.
func (c *Clipboard) Close() {
	procPostMessageW.Call(c.hwnd, wmClose, 0, 0)
	<-c.done
	current.CompareAndSwap(c, nil)
}

func windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	if c := current.Load(); c != nil && c.hwnd == hwnd {
		switch message {
		case wmClipboardUpdate:
			// The app that copies may not be done with the clipboard yet, and
			// announces some copies twice: read it a little later, once.
			procSetTimer.Call(hwnd, readTimer, readDelayMillis, 0)
			return 0
		case wmTimer:
			if wParam == readTimer {
				procKillTimer.Call(hwnd, readTimer)
				c.changed()
				return 0
			}
		case wmOffer:
			c.last = [sha256.Size]byte{} // after its own offer, any copy is new
			_ = c.takeOwnership()
			return 0
		case wmRenderFormat:
			c.render(wParam)
			return 0
		case wmRenderAllFormats:
			// Leaving: what was not pasted goes with the agent.
			if openClipboard(hwnd) {
				if owner, _, _ := procGetClipboardOwner.Call(); owner == hwnd {
					procEmptyClipboard.Call()
				}
				procCloseClipboard.Call()
			}
			return 0
		case wmDestroyClipboard:
			c.mu.Lock()
			c.read, c.pasted = nil, nil
			c.mu.Unlock()
			return 0
		case wmClose:
			procRemoveClipboardFormatListener.Call(hwnd)
			procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

// openClipboard opens the clipboard for hwnd, waiting a little for another
// app that has it open.
func openClipboard(hwnd uintptr) bool {
	for range 20 {
		if r, _, _ := procOpenClipboard.Call(hwnd); r != 0 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func available(format uintptr) bool {
	if format == 0 {
		return false
	}
	r, _, _ := procIsClipboardFormatAvailable.Call(format)
	return r != 0
}

// globalBytes copies the memory of a global handle, nil if it holds more
// than limit bytes (and too is true).
func globalBytes(h uintptr, limit int) (data []byte, tooLong bool) {
	if h == 0 {
		return nil, false
	}
	size, _, _ := procGlobalSize.Call(h)
	if int(size) > limit {
		return nil, true
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil, false
	}
	defer procGlobalUnlock.Call(h)
	src := unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), int(size))
	return append([]byte(nil), src...), false
}

// changed takes what another app just copied.
func (c *Clipboard) changed() {
	if owner, _, _ := procGetClipboardOwner.Call(); owner == c.hwnd {
		return
	}
	if !openClipboard(c.hwnd) {
		return
	}
	defer procCloseClipboard.Call()
	if available(c.exclude) || available(c.ignore) {
		return // a password manager's
	}
	u := c.user
	switch {
	case available(cfUnicodeText):
		if !u.Want(false) {
			return
		}
		h, _, _ := procGetClipboardData.Call(cfUnicodeText)
		// UTF-16 takes at most 2 bytes per byte of UTF-8 here, but up to 4
		// can go: the bound is checked again after the conversion.
		raw, tooLong := globalBytes(h, 4*u.MaxText+2)
		if tooLong {
			go u.Got(false, nil, false)
			return
		}
		text := utf16Text(raw)
		switch {
		case len(text) == 0:
		case len(text) > u.MaxText:
			go u.Got(false, nil, false)
		case c.seen(false, text):
		default:
			go u.Got(false, text, true)
		}
	case available(c.pngFormat):
		if !u.Want(true) {
			return
		}
		h, _, _ := procGetClipboardData.Call(c.pngFormat)
		data, tooLong := globalBytes(h, u.MaxImage)
		switch {
		case tooLong:
			go u.Got(true, nil, false)
		case !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		case c.seen(true, data):
		default:
			go u.Got(true, data, true)
		}
	case available(cfDIBV5) || available(cfDIB):
		if !u.Want(true) {
			return
		}
		format := uintptr(cfDIBV5)
		if !available(format) {
			format = cfDIB
		}
		h, _, _ := procGetClipboardData.Call(format)
		dib, _ := globalBytes(h, 4*maxPixels+1024)
		if dib == nil || c.seen(true, dib) {
			return
		}
		go func() {
			data, err := dibToPNG(dib)
			switch {
			case err != nil:
			case len(data) > u.MaxImage:
				u.Got(true, nil, false)
			default:
				u.Got(true, data, true)
			}
		}()
	}
}

// utf16Text is a NUL-terminated UTF-16LE text as UTF-8.
func utf16Text(raw []byte) []byte {
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		u := uint16(raw[i]) | uint16(raw[i+1])<<8
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return []byte(string(utf16.Decode(units)))
}

// Offer makes the clipboard hold text, an image or both, which read gives
// each time an app pastes it. It is kept out of the clipboard history and
// of the apps that watch the clipboard, as a password manager's copies.
func (c *Clipboard) Offer(text, image bool, read func(image bool) []byte) error {
	if !text && !image {
		return nil
	}
	c.mu.Lock()
	c.read, c.text, c.image, c.pasted = read, text, image, nil
	c.mu.Unlock()
	// The window's thread may be rendering the last offer for an app, waiting
	// for the client, whose frames come on the goroutine that offers: this
	// one does not wait for it.
	if r, _, err := procPostMessageW.Call(c.hwnd, wmOffer, 0, 0); r == 0 {
		return fmt.Errorf("winclip: PostMessage: %w", err)
	}
	return nil
}

// takeOwnership empties the clipboard and announces the offer's formats,
// on the window's thread.
func (c *Clipboard) takeOwnership() error {
	c.mu.Lock()
	read, text, image := c.read, c.text, c.image
	c.mu.Unlock()
	// Emptying it destroys this window's last offer (WM_DESTROYCLIPBOARD),
	// which forgets read: it is put back after.
	defer func() {
		c.mu.Lock()
		if c.read == nil {
			c.read = read
		}
		c.mu.Unlock()
	}()
	if !openClipboard(c.hwnd) {
		return errors.New("winclip: the clipboard is busy")
	}
	defer procCloseClipboard.Call()
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("winclip: EmptyClipboard: %w", err)
	}
	if image {
		procSetClipboardData.Call(c.pngFormat, 0)
		procSetClipboardData.Call(cfDIB, 0)
	}
	if text {
		procSetClipboardData.Call(cfUnicodeText, 0)
	}
	setGlobal(c.exclude, []byte{0, 0, 0, 0})
	setGlobal(c.history, []byte{0, 0, 0, 0})
	return nil
}

// setGlobal puts data in the clipboard as format.
func setGlobal(format uintptr, data []byte) bool {
	if format == 0 {
		return false
	}
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(max(len(data), 1)))
	if h == 0 {
		return false
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return false
	}
	copy(unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), len(data)), data)
	procGlobalUnlock.Call(h)
	if r, _, _ := procSetClipboardData.Call(format, h); r == 0 {
		procGlobalFree.Call(h)
		return false
	}
	return true
}

// render gives an app that pastes the offer in format: the client sends it
// now, while the app waits.
func (c *Clipboard) render(format uintptr) {
	c.mu.Lock()
	read := c.read
	c.mu.Unlock()
	if read == nil {
		return
	}
	switch format {
	case cfUnicodeText:
		text := read(false)
		units := utf16.Encode([]rune(string(text)))
		raw := make([]byte, 0, 2*len(units)+2)
		for _, u := range units {
			raw = append(raw, byte(u), byte(u>>8))
		}
		setGlobal(format, append(raw, 0, 0))
	case c.pngFormat, cfDIB:
		c.mu.Lock()
		png := c.pasted
		c.mu.Unlock()
		if png == nil {
			png = read(true)
			c.mu.Lock()
			c.pasted = png
			c.mu.Unlock()
		}
		if len(png) == 0 {
			return
		}
		if format == c.pngFormat {
			setGlobal(format, png)
			return
		}
		if dib, err := pngToDIB(png); err == nil {
			setGlobal(format, dib)
		}
	}
}
