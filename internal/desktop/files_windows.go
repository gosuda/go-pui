package desktop

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
	"golang.org/x/sys/windows"

	"github.com/gosuda/go-pui/internal/platform"
)

var (
	setTimer    = user32.NewProc("SetTimer")
	killTimer   = user32.NewProc("KillTimer")
	getCapture  = user32.NewProc("GetCapture")
	postMessage = user32.NewProc("PostMessageW")

	shell32          = windows.NewLazySystemDLL("shell32.dll")
	parseDisplayName = shell32.NewProc("SHParseDisplayName")
	freeItem         = shell32.NewProc("ILFree")
	createDataObject = shell32.NewProc("SHCreateDataObject")
	doDragDrop       = shell32.NewProc("SHDoDragDrop")

	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	globalAlloc  = kernel32.NewProc("GlobalAlloc")
	globalLock   = kernel32.NewProc("GlobalLock")
	globalUnlock = kernel32.NewProc("GlobalUnlock")
	globalFree   = kernel32.NewProc("GlobalFree")

	dataObjectID = windows.GUID{Data1: 0x10e, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	dropSourceID = windows.GUID{Data1: 0x121, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	dropEffectCopy = 1

	dragDrop           = 0x40100
	dragCancel         = 0x40101
	dragDefaultCursors = 0x40102

	keyLeftButton = 1
	wmMouseMove   = 0x200

	dragStepTime = 10 // milliseconds, the shortest that SetTimer allows
)

// dataObject is an IDataObject.
type dataObject struct{ methods *[8]uintptr }

func (o *dataObject) release() { syscall.SyscallN(o.methods[2], uintptr(unsafe.Pointer(o))) }

// dataFormat is a FORMATETC.
type dataFormat struct {
	format uint16
	device uintptr
	aspect uint32
	index  int32
	medium uint32
}

// dataMedium is an STGMEDIUM.
type dataMedium struct {
	kind          uint32
	handle, owner uintptr
}

// fileFormat is CF_HDROP in global memory.
var fileFormat = dataFormat{format: 15, aspect: 1, index: -1, medium: 1}

// setFiles adds the paths in the format that most apps read. The shell only
// adds its own format.
func (o *dataObject) setFiles(paths []string) error {
	header := [...]uint32{20, 0, 0, 0, 1} // DROPFILES: its size, no position, and UTF-16
	var names []uint16
	for _, path := range paths {
		name, err := windows.UTF16FromString(path)
		if err != nil {
			return err
		}
		names = append(names, name...)
	}
	names = append(names, 0)
	const movable = 2
	memory, _, err := globalAlloc.Call(movable, unsafe.Sizeof(header)+uintptr(len(names))*2)
	if memory == 0 {
		return fmt.Errorf("allocate the paths: %w", err)
	}
	data, _, err := globalLock.Call(memory)
	if data == 0 {
		globalFree.Call(memory)
		return fmt.Errorf("lock the paths: %w", err)
	}
	p := *(*unsafe.Pointer)(unsafe.Pointer(&data))
	*(*[5]uint32)(p) = header
	copy(unsafe.Slice((*uint16)(unsafe.Add(p, unsafe.Sizeof(header))), len(names)), names)
	globalUnlock.Call(memory)
	medium := &dataMedium{kind: fileFormat.medium, handle: memory}
	const giveAway = 1 // the object frees the memory
	result, _, _ := syscall.SyscallN(o.methods[7], uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(&fileFormat)), uintptr(unsafe.Pointer(medium)), giveAway)
	if int32(result) < 0 {
		globalFree.Call(memory)
		return fmt.Errorf("add the paths: %#x", uint32(result))
	}
	return nil
}

// newDataObject returns an object that holds files for other apps. Paths that
// are not absolute or do not exist are left out; it is nil if none are left.
func newDataObject(paths []string) (*dataObject, []string, error) {
	var items []uintptr
	defer func() {
		for _, item := range items {
			freeItem.Call(item)
		}
	}()
	var found, names []string
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		clean := filepath.Clean(path) // the shell does not take slashes
		name, err := windows.UTF16PtrFromString(clean)
		if err != nil {
			continue
		}
		var item uintptr
		result, _, _ := parseDisplayName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&item)), 0, 0)
		if int32(result) < 0 || item == 0 {
			continue
		}
		items, found, names = append(items, item), append(found, path), append(names, clean)
	}
	if len(items) == 0 {
		return nil, nil, nil
	}
	var object *dataObject
	// Without a folder, the items are relative to the desktop, so they can be
	// from several folders.
	result, _, _ := createDataObject.Call(0, uintptr(len(items)), uintptr(unsafe.Pointer(&items[0])), 0,
		uintptr(unsafe.Pointer(&dataObjectID)), uintptr(unsafe.Pointer(&object)))
	if int32(result) < 0 || object == nil {
		return nil, nil, fmt.Errorf("describe the files: %#x", uint32(result))
	}
	if err := object.setFiles(names); err != nil {
		object.release()
		return nil, nil, err
	}
	return object, found, nil
}

// DragFiles lets the user drop files on other apps while the left button is
// pressed, and reports whether Windows takes over the drag. That happens after
// the current events. FilesEnded reports the end of the drag.
func (w *Window) DragFiles(paths []string) bool {
	a := w.app
	if w.native == nil || a.drag != nil {
		return false
	}
	if buttons, _, _ := sdl.GetMouseState(); pressedButton(buttons) != 0 {
		return false
	}
	hwnd, err := w.handle()
	if err != nil {
		slog.Error("go-pui: drag files", "error", err)
		return false
	}
	object, found, err := newDataObject(paths)
	if err != nil {
		slog.Error("go-pui: drag files", "error", err)
	}
	if object == nil {
		return false
	}
	a.drag = &fileDrag{window: w, paths: found}
	a.modal = func() {
		defer object.release()
		if w.native == nil { // closed by a later event
			a.drag = nil
			return
		}
		a.runDrag(hwnd, object)
	}
	return true
}

// dropSource is the IDropSource of all drags. It is only used on the main thread.
var dropSource struct {
	methods *[5]uintptr
	app     *App // that runs a drag, or nil
	inStep  bool
	timer   uintptr // the callback
}

// runDrag returns at the end of the drag. Windows handles the messages of the
// app until then, and a timer does the rest of the work of the event loop.
func (a *App) runDrag(hwnd uintptr, object *dataObject) {
	s := &dropSource
	if s.methods == nil {
		one := windows.NewCallback(func(uintptr) uintptr { return 1 }) // it is never freed
		s.methods = &[5]uintptr{
			windows.NewCallback(queryDropSource), one, one,
			windows.NewCallback(continueDrag),
			windows.NewCallback(func(uintptr, uint32) uintptr { return dragDefaultCursors }),
		}
		s.timer = windows.NewCallback(dragStep)
	}
	s.app = a
	timer, _, err := setTimer.Call(0, 0, dragStepTime, s.timer)
	if timer == 0 {
		slog.Error("go-pui: draw during a drag", "error", err)
	}
	diagThread.Store(uint32(windows.GetCurrentThreadId()))
	setTimer.Call(hwnd, 0x7177, dragStepTime, windows.NewCallback(func(uintptr, uint32, uintptr, uint32) uintptr { diagWindow.Add(1); return 0 }))
	defer killTimer.Call(hwnd, 0x7177)
	var effect uint32
	result, _, _ := doDragDrop.Call(hwnd, uintptr(unsafe.Pointer(object)), uintptr(unsafe.Pointer(s)), dropEffectCopy, uintptr(unsafe.Pointer(&effect)))
	if timer != 0 {
		killTimer.Call(0, timer)
	}
	s.app = nil
	if int32(result) < 0 {
		slog.Error("go-pui: drag files", "error", fmt.Sprintf("%#x", uint32(result)))
	}
	a.handleQueued() // a drop on a window of this app
	w := a.drag.window
	a.drag = nil
	if !a.quit && w.native != nil && w.onFiles != nil {
		w.onFiles(platform.FileEvent{Kind: platform.FilesEnded})
	}
}

var (
	diagStep, diagWindow, diagContinue, diagQuery, diagThread atomic.Uint32
	diagKeys                                                  atomic.Uint32
	diagMessages                                              sync.Map
)

func queryDropSource(this uintptr, id *windows.GUID, out *uintptr) uintptr {
	diagQuery.Add(1)
	if *id != unknownID && *id != dropSourceID {
		*out = 0
		return resultNoInterface
	}
	*out = this
	return resultOK
}

// continueDrag decides what happens after a change of the mouse or keyboard.
func continueDrag(_ uintptr, escape int32, keys uint32) uintptr {
	diagContinue.Add(1)
	diagKeys.Store(keys)
	switch {
	case escape != 0 || dropSource.app == nil || dropSource.app.quit:
		return dragCancel
	case keys&keyLeftButton == 0:
		return dragDrop
	}
	return resultOK
}

// dragStep does what the event loop does between two waits.
func dragStep(_ uintptr, _ uint32, _ uintptr, _ uint32) uintptr {
	diagStep.Add(1)
	s := &dropSource
	a := s.app
	if a == nil || s.inStep { // a function called below can handle messages too
		return 0
	}
	s.inStep = true
	defer func() { s.inStep = false }()
	if !a.quit {
		a.runPending()
	}
	if !a.quit {
		a.drawWindows()
	}
	a.handleQueued()
	if a.quit {
		// Windows only asks continueDrag after input.
		if capture, _, _ := getCapture.Call(); capture != 0 {
			postMessage.Call(capture, wmMouseMove, keyLeftButton, 0)
		}
	}
	return 0
}

// handleQueued handles the events that SDL has already. Asking SDL for new ones
// would take the messages that Windows needs for the drag.
func (a *App) handleQueued() {
	events, err := sdl.AppendEvents(nil)
	if err != nil {
		slog.Error("go-pui: read events", "error", err)
	}
	for i := range events {
		if a.quit {
			return
		}
		a.handle(&events[i])
	}
	for _, w := range a.windows {
		w.keepNormal()
	}
}
