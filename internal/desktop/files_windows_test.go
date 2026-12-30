package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

var (
	setCursorPos  = user32.NewProc("SetCursorPos")
	mouseEvent    = user32.NewProc("mouse_event")
	keyboardEvent = user32.NewProc("keybd_event")
	dragQueryFile = shell32.NewProc("DragQueryFileW")
	freeMedium    = windows.NewLazySystemDLL("ole32.dll").NewProc("ReleaseStgMedium")
)

const (
	mouseMoves    = 1
	mouseLeftDown = 2
	mouseLeftUp   = 4
	keyUp         = 2
	escapeKey     = 0x1b
)

func init() {
	scenarios["files are described to other apps"] = func() error {
		return Run(func(a *App) error {
			defer a.Quit()
			paths, err := testFiles()
			if err != nil {
				return err
			}
			defer os.RemoveAll(filepath.Dir(paths[0]))
			object, found, err := newDataObject([]string{"relative", paths[0], paths[0] + " missing", filepath.ToSlash(paths[1])})
			if err != nil {
				return err
			}
			if object == nil {
				return errors.New("no object for files that exist")
			}
			defer object.release()
			if len(found) != 2 {
				return fmt.Errorf("found %q", found)
			}
			got, err := objectPaths(object)
			if err == nil && !slices.Equal(got, paths) {
				err = fmt.Errorf("the object has %q, want %q", got, paths)
			}
			if none, _, noneErr := newDataObject([]string{"relative"}); none != nil || noneErr != nil {
				err = errors.Join(err, fmt.Errorf("a relative path gave %v (%v)", none, noneErr))
			}
			return err
		})
	}
	scenarios["files are dragged between windows"] = func() error { return dragScenario(false) }
	scenarios["the app quits during a drag of files"] = func() error { return dragScenario(true) }
}

// testFiles creates two files in a new folder.
func testFiles() ([]string, error) {
	dir, err := os.MkdirTemp("", "go-pui")
	if err != nil {
		return nil, err
	}
	// The temporary folder can have a short name, which the shell expands.
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	long := make([]uint16, windows.MAX_LONG_PATH)
	if _, err := windows.GetLongPathName(name, &long[0], uint32(len(long))); err != nil {
		return nil, err
	}
	dir = windows.UTF16ToString(long)
	paths := []string{filepath.Join(dir, "a b.txt"), filepath.Join(dir, "한.txt")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			return nil, err
		}
	}
	return paths, nil
}

// objectPaths reads the files of an object as other apps do.
func objectPaths(object *dataObject) ([]string, error) {
	medium := new(dataMedium)
	err := (*comObject)(unsafe.Pointer(object)).call(0, uintptr(unsafe.Pointer(&fileFormat)), uintptr(unsafe.Pointer(medium)))
	if err != nil {
		return nil, err
	}
	defer freeMedium.Call(uintptr(unsafe.Pointer(medium)))
	var paths []string
	count, _, _ := dragQueryFile.Call(medium.handle, 0xffffffff, 0, 0)
	for i := range count {
		var path [1024]uint16
		dragQueryFile.Call(medium.handle, i, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
		paths = append(paths, windows.UTF16ToString(path[:]))
	}
	return paths, nil
}

// dragScenario drags files with the mouse from one window to another.
func dragScenario(quit bool) error {
	paths, err := testFiles()
	if err != nil {
		return err
	}
	defer os.RemoveAll(filepath.Dir(paths[0]))
	var failed error
	err = Run(func(a *App) error {
		var windows [2]*Window
		var got [2][]string // the kinds of events, without repeated moves
		draws := 0
		for i := range windows {
			w, err := a.Open(platform.WindowOptions{Title: "drag", Placement: platform.Placement{X: float64(100 + 400*i), Y: 150, Width: 200, Height: 200}})
			if err != nil {
				return err
			}
			if err := w.native.SetAlwaysOnTop(true); err != nil {
				return err
			}
			windows[i] = w
			w.OnFiles(func(e platform.FileEvent) bool {
				kind := fmt.Sprint(e.Kind)
				if e.Kind == platform.FilesEntered && !slices.Equal(e.Paths, paths) {
					kind += fmt.Sprintf(" with %q", e.Paths)
				}
				if n := len(got[i]); e.Kind != platform.FilesMoved || n == 0 || got[i][n-1] != kind {
					got[i] = append(got[i], kind)
				}
				return true
			})
		}
		source := windows[0]
		windows[1].OnDraw(func(*scene.Scene, float64, float64, float64) { draws++ })
		source.OnMouse(func(e platform.MouseEvent) {
			if e.Kind == platform.MouseMove && e.Button == 0 && e.X > 200 && a.drag == nil {
				source.DragFiles(paths)
			}
		})
		steps := func() error {
			debug.SetTraceback("all")
			step := "open"
			// do runs fn on the main thread, also during a drag.
			do := func(fn func()) {
				done := make(chan struct{})
				a.Dispatch(func() { fn(); close(done) })
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					report := func(what string) {
						var info struct {
							size, flags                               uint32
							active, focus, capture, menu, move, caret uintptr
							rect                                      [4]int32
						}
						info.size = uint32(unsafe.Sizeof(info))
						ok, _, _ := user32.NewProc("GetGUIThreadInfo").Call(uintptr(diagThread.Load()), uintptr(unsafe.Pointer(&info)))
						var p [2]int32
						user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
						button, _, _ := user32.NewProc("GetAsyncKeyState").Call(1)
						text := ""
						diagMessages.Range(func(k, v any) bool { text += fmt.Sprintf(" %#x:%d", k, v.(*atomic.Uint32).Load()); return true })
						fmt.Printf("DIAG %s: thread timer %d, window timer %d, continue %d (keys %#x), query %d, cursor %v, button %#x, info %v %+v, messages%s\n", what,
							diagStep.Load(), diagWindow.Load(), diagContinue.Load(), diagKeys.Load(), diagQuery.Load(), p, button&0xffff, ok, info, text)
					}
					report("stuck")
					time.Sleep(time.Second)
					report("a second later")
					for i := range 5 {
						mouseEvent.Call(mouseMoves, uintptr(i+1), 0, 0, 0)
						time.Sleep(100 * time.Millisecond)
					}
					report("after moves")
					user32.NewProc("PostThreadMessageW").Call(uintptr(diagThread.Load()), 0, 0, 0)
					time.Sleep(200 * time.Millisecond)
					report("after a thread message")
					mouseEvent.Call(mouseLeftUp, 0, 0, 0, 0)
					time.Sleep(500 * time.Millisecond)
					report("after the release")
					panic(fmt.Sprintf("the main thread is stuck after %q, in a step: %v", step, dropSource.inStep))
				}
			}
			wait := func(what string, ok func() bool) error {
				step = what
				for range 150 {
					var reached bool
					do(func() { reached = ok() })
					if reached {
						return nil
					}
					time.Sleep(20 * time.Millisecond)
				}
				var state string
				do(func() { state = fmt.Sprintf("events %q, drag %v", got, a.drag != nil) })
				return fmt.Errorf("%s: %s", what, state)
			}
			move := func(i, x int) {
				step = fmt.Sprintf("move to %d in window %d", x, i)
				do(func() {
					left, top, err := windows[i].native.Position()
					failed = errors.Join(failed, err)
					setCursorPos.Call(uintptr(int(left)+x), uintptr(top+100))
				})
				mouseEvent.Call(mouseMoves, 0, 0, 0, 0)
				time.Sleep(50 * time.Millisecond)
			}
			start := func() error {
				do(func() { got = [2][]string{} })
				move(0, 100)
				mouseEvent.Call(mouseLeftDown, 0, 0, 0, 0)
				time.Sleep(100 * time.Millisecond)
				move(0, 150)
				move(0, 250)
				if err := wait("start", func() bool { return a.drag != nil && dropSource.app != nil }); err != nil {
					return err
				}
				move(1, 90)
				move(1, 100)
				return wait("enter the other window", func() bool { return len(got[1]) >= 2 })
			}
			end := func(what, first, second string) error {
				err := wait(what, func() bool { return a.drag == nil })
				do(func() {
					if events := fmt.Sprint(got[0], got[1]); err == nil && events != first+" "+second {
						err = fmt.Errorf("%s: events %s, want %s %s", what, events, first, second)
					}
				})
				return err
			}
			defer mouseEvent.Call(mouseLeftUp, 0, 0, 0, 0)
			if err := start(); err != nil {
				return err
			}
			if quit {
				do(a.Quit) // Run must return although the button is still pressed
				return nil
			}
			before := 0
			do(func() { before = draws; windows[1].Refresh() })
			if err := wait("draw during the drag", func() bool { return draws > before }); err != nil {
				return err
			}
			mouseEvent.Call(mouseLeftUp, 0, 0, 0, 0)
			if err := end("drop", "[4]", "[0 1 3]"); err != nil {
				return err
			}
			time.Sleep(100 * time.Millisecond)

			if err := start(); err != nil {
				return err
			}
			move(0, 90)
			move(0, 100)
			if err := wait("come back", func() bool { return len(got[0]) >= 2 }); err != nil {
				return err
			}
			keyboardEvent.Call(escapeKey, 0, 0, 0)
			keyboardEvent.Call(escapeKey, 0, keyUp, 0)
			return end("cancel", "[0 1 2 4]", "[0 1 2]")
		}
		go func() {
			time.Sleep(500 * time.Millisecond) // until the windows are on the screen
			if err := steps(); err != nil || !quit {
				a.Dispatch(func() { failed = errors.Join(failed, err); a.Quit() })
			}
		}()
		return nil
	})
	return errors.Join(err, failed)
}
