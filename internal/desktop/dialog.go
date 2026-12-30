//go:build linux || windows

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/ebitengine/purego"

	"github.com/gosuda/go-pui/internal/platform"
)

// dialogPoll is the longest wait for events in milliseconds while a dialog is
// open. SDL only looks for the answer of the desktop portal between waits, and
// would do so every three seconds.
const dialogPoll = 50

var errDialog = errors.New("the system could not show the dialog (Linux needs the desktop portal or zenity)")

// dialogCallback receives the answer of one dialog at a time. Callbacks can
// never be freed, and the binding for SDL passes them nothing that identifies
// the dialog, so each open dialog has its own and they are used again.
type dialogCallback struct {
	native sdl.DialogFileCallback
	done   func(paths []string, err error)
}

// FileDialog asks for files. It calls done from the event loop, without paths
// if the user cancels.
func (w *Window) FileDialog(dialog platform.FileDialog, done func(paths []string, err error)) {
	a := w.app
	if w.native == nil {
		a.Dispatch(func() { done(nil, platform.ErrWindowClosed) })
		return
	}
	kind := sdl.FILEDIALOG_OPENFILE
	switch {
	case dialog.Save:
		kind = sdl.FILEDIALOG_SAVEFILE
	case dialog.Folders:
		kind = sdl.FILEDIALOG_OPENFOLDER
	}
	props, err := dialogProperties(w.native, dialog)
	if err != nil {
		a.Dispatch(func() { done(nil, err) })
		return
	}
	defer props.Destroy() // SDL has copied them
	sdl.ShowFileDialogWithProperties(a.dialogCallback(done), kind, props)
}

func dialogProperties(window *sdl.Window, dialog platform.FileDialog) (sdl.PropertiesID, error) {
	props, err := sdl.CreateProperties()
	if err != nil {
		return 0, err
	}
	err = errors.Join(
		props.SetPointerProperty("SDL.filedialog.window", sdl.Pointer(window)),
		props.SetBooleanProperty("SDL.filedialog.many", dialog.Multiple),
	)
	if location := dialogLocation(dialog); location != "" {
		err = errors.Join(err, props.SetStringProperty("SDL.filedialog.location", location))
	}
	if err != nil {
		props.Destroy()
		return 0, err
	}
	return props, nil
}

// dialogLocation returns where the dialog starts. What follows the last
// separator is the file name, so a folder needs one at its end.
func dialogLocation(dialog platform.FileDialog) string {
	dir := dialog.Directory
	if dir == "" {
		if dialog.Name == "" || runtime.GOOS == "windows" {
			return dialog.Name
		}
		// The portal needs a folder to suggest a name.
		home, err := os.UserHomeDir()
		if err != nil {
			return dialog.Name
		}
		dir = home
	}
	return dir + string(filepath.Separator) + dialog.Name
}

func (a *App) dialogCallback(done func(paths []string, err error)) sdl.DialogFileCallback {
	a.openDialogs++
	if n := len(a.freeDialogs); n > 0 {
		c := a.freeDialogs[n-1]
		a.freeDialogs = a.freeDialogs[:n-1]
		c.done = done
		return c.native
	}
	c := &dialogCallback{done: done}
	// SDL calls this on any thread.
	c.native = sdl.DialogFileCallback(purego.NewCallback(func(_ uintptr, files **byte, _ int32) uintptr {
		paths, err := dialogPaths(files)
		a.Dispatch(func() {
			done := c.done
			c.done = nil
			a.freeDialogs = append(a.freeDialogs, c)
			a.openDialogs--
			done(paths, err)
		})
		return 0
	}))
	return c.native
}

// dialogPaths copies a list that ends with nil. The list itself is nil after an
// error. zenity reports an empty path if the user cancels.
func dialogPaths(files **byte) ([]string, error) {
	if files == nil {
		return nil, errDialog
	}
	var paths []string
	for ; *files != nil; files = (**byte)(unsafe.Add(unsafe.Pointer(files), unsafe.Sizeof(*files))) {
		length := 0
		for *(*byte)(unsafe.Add(unsafe.Pointer(*files), length)) != 0 {
			length++
		}
		if length > 0 {
			paths = append(paths, string(unsafe.Slice(*files, length)))
		}
	}
	return paths, nil
}
