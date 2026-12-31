package desktop

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/ebitengine/purego"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const (
	x11KeyPress        = 2
	x11GenericEvent    = 35
	x11ButtonPressed   = 4 // XI_ButtonPress
	x11ButtonReleased  = 5 // XI_ButtonRelease
	maxUnmatchedClicks = 32
)

// x11Event is the start of XGenericEventCookie. A C long is as large as a
// uintptr on Linux.
type x11Event struct {
	kind              int32
	serial            uintptr
	sent              int32
	display           uintptr
	extension, evtype int32
	cookie            uint32
	data              *x11DeviceEvent
}

// x11DeviceEvent is the start of XIDeviceEvent.
type x11DeviceEvent struct {
	kind                   int32
	serial                 uintptr
	sent                   int32
	display                uintptr
	extension, evtype      int32
	time                   uintptr
	device, source, detail int32
	root, window           uintptr
}

// x11KeyEvent is XKeyEvent.
type x11KeyEvent struct {
	kind                    int32
	serial                  uintptr
	sent                    int32
	display                 uintptr
	window, root, subwindow uintptr
	time                    uintptr
	x, y, xRoot, yRoot      int32
	state, keycode          uint32
}

// buttonChange identifies a press or release of a mouse button. The number of
// the button is left out, as only the pointer has the buttons swapped for
// left-handed users.
type buttonChange struct {
	evtype, source int32
	time, window   uintptr
}

// buttonFilter drops the second report of each mouse button change. X11 reports
// a change for the mouse itself and for the pointer that it moves. SDL listens
// to both and ignores a press of a button that is already down. That fails for
// a short click if a window manager such as Openbox holds back the events of
// the pointer: they then arrive after the release and look like another click.
//
// Where a press moves or resizes the window, the first report is dropped
// instead. The window manager only takes over the mouse after the second one.
// This is not done everywhere, as SDL only handles the first report of a pen.
type buttonFilter struct {
	second    uint32         // bits of the pressed buttons whose first report was dropped
	unmatched []buttonChange // reported for a mouse, but not yet for the pointer
}

// keep reports whether SDL should handle e. A press at the current position
// moves or resizes the window if moves is true.
func (f *buttonFilter) keep(e *x11DeviceEvent, moves bool) bool {
	change := buttonChange{e.evtype, e.source, e.time, e.window}
	if e.device == e.source {
		// SDL ignores the second report of the wheel, which has the buttons 4 to 7.
		if bit := uint32(1) << (e.detail & 31); e.detail < 4 || e.detail > 7 {
			if e.evtype == x11ButtonPressed {
				f.second &^= bit
				if moves {
					f.second |= bit
				}
			}
			if f.second&bit != 0 {
				if e.evtype == x11ButtonReleased {
					f.second &^= bit
				}
				return false
			}
		}
		if len(f.unmatched) == maxUnmatchedClicks { // the window manager kept them
			f.unmatched = slices.Delete(f.unmatched, 0, 1)
		}
		f.unmatched = append(f.unmatched, change)
		return true
	}
	i := slices.Index(f.unmatched, change)
	if i < 0 {
		return true
	}
	f.unmatched = slices.Delete(f.unmatched, 0, i+1) // events arrive in order
	return false
}

// keyFilter keeps the first key after a window switch from skipping the input
// method. libX11 announces text from the input method with a key press that has
// no key code, and sets a flag so that its filter lets this press through. If
// the window has lost the keyboard by then, the filter does not run and the flag
// stays. The next real key would then be let through instead.
type keyFilter struct {
	stale bool // the flag may still be set
}

// keep reports whether SDL should handle the press of a key. takesText tells
// whether the window has the keyboard and a text field. filter passes the press
// to the input method and reports whether it took it.
func (f *keyFilter) keep(keycode uint32, takesText bool, filter func() bool) bool {
	if keycode == 0 {
		f.stale = f.stale || !takesText
		return true
	}
	if !f.stale || !takesText {
		return true
	}
	f.stale = false
	// If the flag was set, this only clears it, and SDL filters the press again.
	return !filter()
}

// takesText reports whether the X11 window has the keyboard and a text field.
func takesText(window uintptr) bool {
	focused := sdl.GetKeyboardFocus()
	if focused == nil || !focused.TextInputActive() {
		return false
	}
	properties, err := focused.Properties()
	return err == nil && uintptr(properties.NumberProperty(sdl.PROP_WINDOW_X11_WINDOW_NUMBER, 0)) == window
}

// x11FilterEvent calls XFilterEvent. SDL has loaded libX11 already if there are
// X11 events.
func x11FilterEvent(e *x11Event) bool {
	handle, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW)
	if err != nil {
		slog.Error("go-pui: load libX11", "error", err)
		return false
	}
	defer purego.Dlclose(handle)
	filter, err := purego.Dlsym(handle, "XFilterEvent")
	if err != nil {
		slog.Error("go-pui: find XFilterEvent", "error", err)
		return false
	}
	taken, _, _ := purego.SyscallN(filter, uintptr(unsafe.Pointer(e)), 0)
	return int32(taken) != 0
}

// useAlpha gives new X11 windows an alpha channel until reset is called. It
// reports false on Wayland and if the X11 server has no visual for it.
//
// The GPU API of SDL refuses windows with WINDOW_TRANSPARENT. On X11 the visual
// is enough, but on Wayland SDL marks all other windows as opaque.
//
// The software renderer of Mesa 23.2 and older cannot draw in these windows.
func useAlpha() (ok bool, reset func(), err error) {
	reset = func() {}
	if sdl.GetCurrentVideoDriver() != "x11" {
		return false, reset, nil
	}
	visual, err := alphaVisual()
	if err != nil || visual == 0 {
		return false, reset, err
	}
	if err := sdl.SetHint(sdl.HINT_VIDEO_X11_WINDOW_VISUALID, strconv.Itoa(int(visual))); err != nil {
		return false, reset, err
	}
	return true, func() { _ = sdl.ResetHint(sdl.HINT_VIDEO_X11_WINDOW_VISUALID) }, nil
}

// alphaVisual returns a visual with 8 bits for each color and for alpha, or
// zero if the X11 server has none.
func alphaVisual() (xproto.Visualid, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	for _, depth := range xproto.Setup(conn).DefaultScreen(conn).AllowedDepths {
		for _, v := range depth.Visuals {
			if depth.Depth == 32 && v.Class == xproto.VisualClassTrueColor &&
				v.RedMask == 0xff0000 && v.GreenMask == 0xff00 && v.BlueMask == 0xff {
				return v.VisualId, nil
			}
		}
	}
	return 0, nil
}

// filterX11Events passes the X11 events of SDL through a buttonFilter and a
// keyFilter. The binding for SDL has no function for this. On Wayland it has no
// effect.
func filterX11Events(library string) error {
	handle, err := purego.Dlopen(library, purego.RTLD_NOW)
	if err != nil {
		return err
	}
	setHook, err := purego.Dlsym(handle, "SDL_SetX11EventHook")
	if err != nil {
		return fmt.Errorf("find the X11 event hook: %w", err)
	}
	filter, keys := &buttonFilter{}, &keyFilter{}
	purego.SyscallN(setHook, purego.NewCallback(func(_ uintptr, e *x11Event) uintptr {
		if e.kind == x11KeyPress {
			key := (*x11KeyEvent)(unsafe.Pointer(e))
			if !keys.keep(key.keycode, takesText(key.window), func() bool { return x11FilterEvent(e) }) {
				return 0
			}
			return 1
		}
		// SDL only uses the XInput extension, and has fetched the data already.
		if e.kind == x11GenericEvent && (e.evtype == x11ButtonPressed || e.evtype == x11ButtonReleased) &&
			e.data != nil && !filter.keep(e.data, lastHit != sdl.HITTEST_NORMAL) {
			return 0
		}
		return 1
	}), 0)
	return nil
}
