package desktop

import (
	"fmt"
	"slices"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/ebitengine/purego"
)

const (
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

// filterX11Events passes the X11 events of SDL through a buttonFilter. The
// binding for SDL has no function for this. On Wayland it has no effect.
func filterX11Events(library string) error {
	handle, err := purego.Dlopen(library, purego.RTLD_NOW)
	if err != nil {
		return err
	}
	setHook, err := purego.Dlsym(handle, "SDL_SetX11EventHook")
	if err != nil {
		return fmt.Errorf("find the X11 event hook: %w", err)
	}
	filter := &buttonFilter{}
	purego.SyscallN(setHook, purego.NewCallback(func(_ uintptr, e *x11Event) uintptr {
		// SDL only uses the XInput extension, and has fetched the data already.
		if e.kind == x11GenericEvent && (e.evtype == x11ButtonPressed || e.evtype == x11ButtonReleased) &&
			e.data != nil && !filter.keep(e.data, lastHit != sdl.HITTEST_NORMAL) {
			return 0
		}
		return 1
	}), 0)
	return nil
}
