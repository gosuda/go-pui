package desktop

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// The start of some structs of SDL 3.4.0, which has no functions for what a
// drag needs: the device that gets the drops of a seat, and the number of the
// last button press. A second device for the same seat is no way out, as some
// compositors send drops to only one of them. The structs must be checked when
// SDL is updated.
type (
	sdlWaylandWindow struct {
		window  uintptr
		video   *sdlWaylandVideo
		surface uintptr
	}
	sdlWaylandVideo struct {
		display, registry, compositor, shm uintptr
		cursorThemes                       uintptr
		cursorThemeCount                   int32
		shell                              [2]uintptr
		_                                  [4]uintptr // from relative_pointer_manager
		dataDevices                        uintptr
		_                                  [20]uintptr // from primary_selection_device_manager to xkb_context
		seats                              [2]uintptr
		lastSeat                           *sdlWaylandSeat
	}
	sdlWaylandSeat struct {
		video            *sdlWaylandVideo
		seat             uintptr
		device           *sdlWaylandDevice
		primarySelection uintptr
		name             uintptr
		link             [2]uintptr
		serial           uint32
	}
	sdlWaylandDevice struct {
		device uintptr
		seat   *sdlWaylandSeat
	}
)

// waylandOrigin is what a drag starts from.
type waylandOrigin struct {
	display, manager, device, surface uintptr
	serial                            uint32
}

// waylandOrigin returns the origin for a drag with the last pressed button.
func (w *Window) waylandOrigin(lib *waylandLibrary) (waylandOrigin, error) {
	properties, err := w.native.Properties()
	if err != nil {
		return waylandOrigin{}, err
	}
	display := uintptr(properties.PointerProperty(sdl.PROP_WINDOW_WAYLAND_DISPLAY_POINTER))
	surface := uintptr(properties.PointerProperty(sdl.PROP_WINDOW_WAYLAND_SURFACE_POINTER))
	if display == 0 || surface == 0 {
		return waylandOrigin{}, errors.New("the window has no Wayland surface")
	}
	// Each step is checked, so that another version of SDL gives an error.
	window := (*sdlWaylandWindow)(pointer(call(lib.userData, surface)))
	if window == nil || window.surface != surface || window.video == nil || window.video.display != display {
		return waylandOrigin{}, errors.New("unknown version of SDL")
	}
	video := window.video
	seat := video.lastSeat
	if seat == nil {
		return waylandOrigin{}, errors.New("no button was pressed")
	}
	if seat.video != video {
		return waylandOrigin{}, errors.New("unknown version of SDL")
	}
	if video.dataDevices == 0 || seat.device == nil {
		return waylandOrigin{}, errors.New("the compositor does not support drags")
	}
	if seat.device.seat != seat {
		return waylandOrigin{}, errors.New("unknown version of SDL")
	}
	return waylandOrigin{display, video.dataDevices, seat.device.device, surface, seat.serial}, nil
}

// Requests and events of the Wayland protocol, by their position in it.
const (
	managerCreateSource = 0
	deviceStartDrag     = 0
	sourceOffer         = 0
	sourceDestroy       = 1
	sourceSetActions    = 2

	sourceTarget    = 0
	sourceSend      = 1
	sourceCancelled = 2
	sourceDropped   = 3
	sourceFinished  = 4
	sourceAction    = 5

	waylandCopy        = 1
	waylandDragVersion = 3 // the first one that reports the end of a drag
	waylandTimeout     = 3 * time.Second
)

// waylandLibrary has functions of libwayland-client, which SDL uses as well.
type waylandLibrary struct {
	createQueue, destroyQueue, prepareRead, readEvents, cancelRead, dispatch, flush, fd,
	createWrapper, destroyWrapper, setQueue, marshal, construct, addDispatcher, destroy, userData, version,
	sourceInterface uintptr

	dispatcher uintptr // calls waylandDrag.handle
}

var loadWayland = sync.OnceValues(func() (*waylandLibrary, error) {
	handle, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	l := &waylandLibrary{}
	for name, symbol := range map[string]*uintptr{
		"wl_display_create_queue": &l.createQueue, "wl_event_queue_destroy": &l.destroyQueue,
		"wl_display_prepare_read_queue": &l.prepareRead, "wl_display_read_events": &l.readEvents,
		"wl_display_cancel_read": &l.cancelRead, "wl_display_dispatch_queue_pending": &l.dispatch,
		"wl_display_flush": &l.flush, "wl_display_get_fd": &l.fd,
		"wl_proxy_create_wrapper": &l.createWrapper, "wl_proxy_wrapper_destroy": &l.destroyWrapper,
		"wl_proxy_set_queue": &l.setQueue, "wl_proxy_marshal_array": &l.marshal,
		"wl_proxy_marshal_array_constructor": &l.construct, "wl_proxy_add_dispatcher": &l.addDispatcher,
		"wl_proxy_destroy": &l.destroy, "wl_proxy_get_user_data": &l.userData, "wl_proxy_get_version": &l.version,
		"wl_data_source_interface": &l.sourceInterface,
	} {
		if *symbol, err = purego.Dlsym(handle, name); err != nil {
			return nil, err
		}
	}
	l.dispatcher = purego.NewCallback(func(_, _ uintptr, opcode uint32, _ uintptr, args *[2]uint64) uintptr {
		currentWaylandDrag.handle(opcode, args)
		return 0
	})
	return l, nil
})

// call calls a C function. Memory of Go in args stays in place until it returns.
//
//go:uintptrescapes
func call(fn uintptr, args ...uintptr) uintptr {
	result, _, _ := purego.SyscallN(fn, args...)
	return result
}

// pointer converts the address of memory that C owns.
func pointer(address uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&address)) }

// uriListType is a variable of the package, as those do not move.
var uriListType = []byte("text/uri-list\x00")

// request sends a request of an object to the compositor.
func (l *waylandLibrary) request(proxy uintptr, opcode uintptr, args ...uint64) {
	args = append(args, 0) // never empty
	call(l.marshal, proxy, opcode, uintptr(unsafe.Pointer(&args[0])))
	runtime.KeepAlive(args)
}

// lastPress is where the left button was pressed last. SDL forgets the number
// of the press when a key is pressed.
var lastPress struct {
	window *Window
	origin waylandOrigin
	err    error
}

// leftButton is called when the left button has changed.
func (w *Window) leftButton(down bool) {
	if sdl.GetCurrentVideoDriver() != "wayland" {
		return
	}
	if !down {
		// SDL also reports a release when a drag takes the mouse from the window.
		// If the window still has it, the compositor has ignored the drag.
		if drag := w.app.drag; drag != nil && sdl.GetMouseFocus() == w.native {
			drag.cancel()
		}
		return
	}
	lastPress.window = w
	lib, err := loadWayland()
	if err == nil {
		lastPress.origin, err = w.waylandOrigin(lib)
	}
	lastPress.err = err
}

// waylandDrag is the source of a drag on Wayland. It shares the connection of
// SDL, but has its own event queue and goroutine, as SDL waits for the files on
// the main thread if they are dropped on a window of this app.
type waylandDrag struct {
	lib            *waylandLibrary
	display, queue uintptr
	source         uintptr
	list           []byte
	wake           int // an event that cancels the drag
	done           chan struct{}
	mu             sync.Mutex // held to use or close wake
	released       bool

	onAccepted              func(bool)
	hasType, copies         bool // what the target takes
	accepted, dropped, over bool
}

// currentWaylandDrag is set before its goroutine starts. The one before has
// ended by then.
var currentWaylandDrag *waylandDrag

func (w *Window) newWaylandSource(paths []string) (*waylandDrag, error) {
	if lastPress.window != w {
		return nil, errors.New("the button was not pressed in this window")
	}
	if lastPress.err != nil {
		return nil, lastPress.err
	}
	lib, err := loadWayland()
	if err != nil {
		return nil, err
	}
	origin := lastPress.origin
	if uint32(call(lib.version, origin.manager)) < waylandDragVersion {
		return nil, errors.New("the compositor only supports an old version of drags")
	}
	wake, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("create an event: %w", err)
	}
	d := &waylandDrag{lib: lib, display: origin.display, list: fileList(paths), wake: wake, done: make(chan struct{})}
	d.queue = call(lib.createQueue, d.display)
	// The source gets the queue of the object that creates it.
	manager := call(lib.createWrapper, origin.manager)
	if d.queue != 0 && manager != 0 {
		call(lib.setQueue, manager, d.queue)
		var id [1]uint64
		d.source = call(lib.construct, manager, managerCreateSource, uintptr(unsafe.Pointer(&id)), lib.sourceInterface)
	}
	if manager != 0 {
		call(lib.destroyWrapper, manager)
	}
	if d.source == 0 {
		d.release()
		return nil, errors.New("create the source of a drag")
	}
	currentWaylandDrag = d
	call(lib.addDispatcher, d.source, lib.dispatcher, 0, 0)
	lib.request(d.source, sourceOffer, uint64(uintptr(unsafe.Pointer(&uriListType[0]))))
	lib.request(d.source, sourceSetActions, waylandCopy)
	lib.request(origin.device, deviceStartDrag, uint64(d.source), uint64(origin.surface), 0, uint64(origin.serial))
	call(lib.flush, d.display)
	return d, nil
}

func (d *waylandDrag) release() {
	if d.source != 0 {
		d.lib.request(d.source, sourceDestroy) // also ends a drag in progress
		call(d.lib.destroy, d.source)
		call(d.lib.flush, d.display)
	}
	if d.queue != 0 {
		call(d.lib.destroyQueue, d.queue)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.released = true
	unix.Close(d.wake)
}

// cancel waits for the end, as SDL may close the connection afterwards.
func (d *waylandDrag) cancel() {
	d.mu.Lock()
	if !d.released {
		if _, err := unix.Write(d.wake, []byte{1, 0, 0, 0, 0, 0, 0, 1}); err != nil {
			slog.Error("go-pui: cancel a drag", "error", err)
		}
	}
	d.mu.Unlock()
	<-d.done
}

func (d *waylandDrag) run(onAccepted func(bool)) {
	defer close(d.done)
	defer d.release()
	d.onAccepted = onAccepted
	fds := []unix.PollFd{{Fd: int32(call(d.lib.fd, d.display)), Events: unix.POLLIN}, {Fd: int32(d.wake), Events: unix.POLLIN}}
	var end time.Time
	for !d.over {
		if int32(call(d.lib.prepareRead, d.display, d.queue)) != 0 {
			if int32(call(d.lib.dispatch, d.display, d.queue)) < 0 {
				return
			}
			continue
		}
		call(d.lib.flush, d.display)
		timeout := -1
		if d.dropped {
			if end.IsZero() {
				end = time.Now().Add(waylandTimeout)
			}
			timeout = int(max(time.Until(end), 0)/time.Millisecond) + 1
		}
		n, err := unix.Poll(fds, timeout)
		if err != nil || fds[0].Revents == 0 {
			call(d.lib.cancelRead, d.display)
			if err != nil && err != unix.EINTR {
				slog.Error("go-pui: drag files", "error", err)
				return
			}
			if err == nil && (n == 0 || fds[1].Revents != 0) {
				return
			}
			continue
		}
		if int32(call(d.lib.readEvents, d.display)) < 0 || int32(call(d.lib.dispatch, d.display, d.queue)) < 0 {
			return // SDL reports that the connection is lost
		}
		if fds[1].Revents != 0 {
			return
		}
	}
}

// handle handles an event of the source.
func (d *waylandDrag) handle(opcode uint32, args *[2]uint64) {
	switch opcode {
	case sourceTarget:
		d.hasType = args[0] != 0
	case sourceAction:
		d.copies = uint32(args[0]) == waylandCopy
	case sourceSend:
		d.send(int(int32(args[1])))
	case sourceDropped:
		d.dropped = true
	case sourceCancelled, sourceFinished:
		d.over = true
	}
	if accepted := d.hasType && d.copies; accepted != d.accepted {
		d.accepted = accepted
		d.onAccepted(accepted)
	}
}

// send writes the files in the background, as the target may be slow.
func (d *waylandDrag) send(fd int) {
	_ = unix.SetNonblock(fd, true) // for the deadline
	file := os.NewFile(uintptr(fd), "drag")
	go func() {
		defer file.Close()
		_ = file.SetWriteDeadline(time.Now().Add(waylandTimeout))
		if _, err := file.Write(d.list); err != nil {
			slog.Debug("go-pui: the target did not read the files", "error", err)
		}
	}()
}
