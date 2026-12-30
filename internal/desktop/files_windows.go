package desktop

import (
	"fmt"
	"log/slog"
	"path/filepath"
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
type dataObject struct{ methods *[3]uintptr }

func (o *dataObject) release() { syscall.SyscallN(o.methods[2], uintptr(unsafe.Pointer(o))) }

// newDataObject returns an object that holds files for other apps. Paths that
// are not absolute or do not exist are left out; it is nil if none are left.
func newDataObject(paths []string) (*dataObject, []string, error) {
	var items []uintptr
	defer func() {
		for _, item := range items {
			freeItem.Call(item)
		}
	}()
	var found []string
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		name, err := windows.UTF16PtrFromString(filepath.Clean(path)) // the shell does not take slashes
		if err != nil {
			continue
		}
		var item uintptr
		result, _, _ := parseDisplayName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&item)), 0, 0)
		if int32(result) < 0 || item == 0 {
			continue
		}
		items, found = append(items, item), append(found, path)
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

func queryDropSource(this uintptr, id *windows.GUID, out *uintptr) uintptr {
	if *id != unknownID && *id != dropSourceID {
		*out = 0
		return resultNoInterface
	}
	*out = this
	return resultOK
}

// continueDrag decides what happens after a change of the mouse or keyboard.
func continueDrag(_ uintptr, escape int32, keys uint32) uintptr {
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
