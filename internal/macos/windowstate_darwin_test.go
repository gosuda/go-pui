package macos

import (
	"fmt"
	"log"
	"time"

	"github.com/ebitengine/purego/objc"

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

func init() {
	scenarios["the window reports when it gets or loses the keyboard"] = func() error {
		var failed *error
		err := Run(func(a *App) error {
			w, err := openWindow(a, "active", 300, 200)
			if err != nil {
				return err
			}
			// No window gets the keyboard while the screen is locked.
			var key objc.ID
			nativeKeyWindow = func(*App) objc.ID { return key }
			var got []bool
			w.OnActiveChange(func() { got = append(got, w.IsActive()) })
			notify := func(method string, window objc.ID) func() {
				return func() {
					key, got = window, nil
					n := class("NSNotification").Send(sel("notificationWithName:object:"), nsString("test"), w.native)
					a.delegate.Send(sel(method), n)
					if len(got) > 0 {
						got = []bool{window == 0} // too early
					}
				}
			}
			last := func(want bool) func() bool {
				return func() bool { return len(got) > 0 && got[len(got)-1] == want }
			}
			failed = runSteps(a, []step{
				{"get the keyboard", notify("windowDidBecomeKey:", w.native), last(true)},
				{"lose the keyboard", notify("windowDidResignKey:", 0), last(false)},
				{"ask for attention", w.RequestAttention, func() bool { return !w.IsActive() }},
			})
			return nil
		})
		if err != nil {
			return err
		}
		return *failed
	}
	scenarios["the window changes its size and state"] = func() error {
		return stateScenario(func(w *Window) []step {
			interrupted := false
			minimized := func() bool { return objc.Send[bool](w.native, sel("isMiniaturized")) }
			return []step{
				{"full screen on and off at once", func() { w.SetFullscreen(true); w.SetFullscreen(false) }, func() bool {
					return !w.full.changing && !w.IsFullscreen()
				}},
				{"full screen off during the animation", func() {
					interrupted = false
					w.SetFullscreen(true)
					time.AfterFunc(200*time.Millisecond, func() {
						current.Dispatch(func() { interrupted = w.full.changing; w.SetFullscreen(false) })
					})
				}, func() bool { return interrupted && !w.full.changing && !w.IsFullscreen() }},
				{"minimize", w.Minimize, minimized},
				{"activate", w.Activate, func() bool { return !minimized() && objc.Send[bool](w.native, sel("isVisible")) }},
				{"title", func() { w.SetTitle("제목") }, func() bool {
					return objc.Send[string](w.native.Send(sel("title")), sel("UTF8String")) == "제목"
				}},
				{"smallest size", func() { w.SetMinSize(320, 220) }, func() bool {
					return objc.Send[size](w.native, sel("contentMinSize")) == size{320, 220}
				}},
				{"close", func() { w.SetSize(1, 1); w.Close() }, func() bool {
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
		})
	}
}

func init() {
	scenarios["the window shows its document"] = func() error {
		var failed *error
		err := Run(func(a *App) error {
			w, err := openWindow(a, "document", 300, 200)
			if err != nil {
				return err
			}
			edited := func() bool { return objc.Send[bool](w.native, sel("isDocumentEdited")) }
			url := func() objc.ID { return w.native.Send(sel("representedURL")) }
			failed = runSteps(a, []step{
				{"edit", func() { w.SetEdited(true) }, edited},
				{"save", func() { w.SetEdited(false) }, func() bool { return !edited() }},
				{"set the file", func() { w.SetDocumentPath("/tmp/a #%.txt") }, func() bool {
					return url() != 0 && goString(url().Send(sel("path"))) == "/tmp/a #%.txt"
				}},
				{"remove the file", func() { w.SetDocumentPath("") }, func() bool { return url() == 0 }},
				{"after closing", func() { w.Close(); w.SetEdited(true); w.SetDocumentPath("/tmp") }, func() bool { return w.native == 0 }},
			})
			return nil
		})
		if err != nil {
			return err
		}
		return *failed
	}
}
