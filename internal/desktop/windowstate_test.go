//go:build linux || windows

package desktop

import (
	"fmt"
	"log"
	"time"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

// step changes a window and waits until done reports true.
type step struct {
	name string
	do   func()
	done func() bool
}

// openWindow opens a centered window.
func openWindow(a *App, title string, width, height float64) (*Window, error) {
	return a.Open(platform.WindowOptions{Title: title, Placement: platform.Placement{Width: width, Height: height}, Center: true})
}

// runSteps runs the steps one after the other and then quits. It logs them, which
// shows where a test hangs. The error it returns is set once Run has returned.
func runSteps(a *App, steps []step) *error {
	failed := new(error)
	var next func(i int)
	next = func(i int) {
		if i == len(steps) {
			log.Print("quit")
			a.Quit()
			return
		}
		log.Printf("step %q", steps[i].name)
		steps[i].do()
		start := time.Now()
		var poll func()
		poll = func() {
			switch {
			case steps[i].done():
				next(i + 1)
			case time.Since(start) > 4*time.Second:
				*failed = fmt.Errorf("%s: the window did not change", steps[i].name)
				log.Printf("quit: %v", *failed)
				a.Quit()
			default:
				time.AfterFunc(20*time.Millisecond, func() { a.Dispatch(poll) })
			}
		}
		time.AfterFunc(100*time.Millisecond, func() { a.Dispatch(poll) })
	}
	time.AfterFunc(300*time.Millisecond, func() { a.Dispatch(func() { next(0) }) })
	return failed
}

// stateSteps are the changes that work the same on all systems.
func stateSteps(w *Window, drawn *[2]float64) []step {
	is := func(width, height float64) func() bool {
		return func() bool { return *drawn == [2]float64{width, height} }
	}
	bigger := func() bool { return drawn[0] > 500 && drawn[1] > 350 }
	nothing := func() {}
	return []step{
		{"open", nothing, is(300, 200)},
		{"resize", func() { w.SetSize(400, 250) }, is(400, 250)},
		{"maximize", func() { w.SetMaximized(true) }, func() bool { return w.IsMaximized() && bigger() }},
		{"maximize again", func() { w.SetMaximized(true) }, w.IsMaximized},
		{"restore", func() { w.SetMaximized(false) }, func() bool { return !w.IsMaximized() && is(400, 250)() }},
		{"restore again", func() { w.SetMaximized(false) }, func() bool { return !w.IsMaximized() }},
		{"full screen", func() { w.SetFullscreen(true) }, func() bool { return w.IsFullscreen() && bigger() }},
		{"end full screen", func() { w.SetFullscreen(false) }, func() bool { return !w.IsFullscreen() && is(400, 250)() }},
	}
}

func stateScenario(more func(w *Window) []step) error {
	var failed *error
	err := Run(func(a *App) error {
		w, err := openWindow(a, "state", 300, 200)
		if err != nil {
			return err
		}
		var drawn [2]float64
		w.OnDraw(func(_ *scene.Scene, width, height, _ float64) { drawn = [2]float64{width, height} })
		failed = runSteps(a, append(stateSteps(w, &drawn), more(w)...))
		return nil
	})
	if err != nil {
		return err
	}
	return *failed
}

func nativeStateSteps(w *Window) []step {
	var other *Window
	return []step{
		{"other window", func() { other, _ = openWindow(w.app, "other", 200, 100) }, func() bool {
			return other != nil && other.IsActive() && !w.IsActive()
		}},
		{"ask for attention", w.RequestAttention, func() bool { return other.IsActive() && !w.IsActive() }},
		{"activate behind the other window", w.Activate, func() bool { return w.IsActive() && !other.IsActive() }},
		{"minimize", w.Minimize, func() bool { return w.has(sdl.WINDOW_MINIMIZED) }},
		{"restore the size of a minimized window", func() { w.SetMaximized(false) }, func() bool { return w.has(sdl.WINDOW_MINIMIZED) }},
		{"activate", w.Activate, func() bool { return !w.has(sdl.WINDOW_MINIMIZED) && w.has(sdl.WINDOW_INPUT_FOCUS) }},
		{"title", func() { w.SetTitle("제목") }, func() bool { return w.native.Title() == "제목" }},
		{"smallest size", func() { w.SetMinSize(320, 220) }, func() bool {
			x, y, err := w.native.MinimumSize()
			return err == nil && x == 320 && y == 220
		}},
		{"another scale", func() {
			_ = w.native.SetMinimumSize(1, 1) // what the smallest size was worth before
			var e sdl.Event
			*(*sdl.WindowEvent)(unsafe.Pointer(&e)) = sdl.WindowEvent{Type: sdl.EVENT_WINDOW_DISPLAY_SCALE_CHANGED, WindowID: w.id}
			w.app.handle(&e)
		}, func() bool {
			x, y, err := w.native.MinimumSize()
			return err == nil && x == 320 && y == 220
		}},
		{"close", w.Close, func() bool {
			// None of these may use the window that is gone.
			w.SetTitle("")
			w.SetSize(1, 1)
			w.SetMinSize(1, 1)
			w.Minimize()
			w.SetMaximized(true)
			w.SetFullscreen(true)
			w.RequestAttention()
			w.Activate()
			return !w.IsMaximized() && !w.IsFullscreen() && !w.IsActive()
		}},
	}
}
