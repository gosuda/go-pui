package macos

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/scene"
)

const scenarioEnv = "GOPUI_TEST_SCENARIO"

// AppKit needs the main thread and one application per process, so each
// scenario runs from TestMain in its own process.
var scenarios = map[string]func() error{
	"user closes window": func() error {
		closed := 0
		err := Run(func(app *App) error {
			w, err := app.OpenWindow("안녕 go-pui", 640, 480)
			if err != nil {
				return err
			}
			title := objc.Send[string](w.native.Send(sel("title")), sel("UTF8String"))
			if title != "안녕 go-pui" {
				return fmt.Errorf("title = %q", title)
			}
			content := objc.Send[rect](w.native.Send(sel("contentView")), sel("frame"))
			if content.Size != (size{640, 480}) {
				return fmt.Errorf("content size = %v", content.Size)
			}
			if !objc.Send[bool](w.native, sel("isVisible")) {
				return errors.New("window is not visible")
			}
			w.OnClose(func() {
				closed++
				w.Close()
				app.Quit()
			})
			// Queue the close button's action so that the event loop delivers it.
			w.native.Send(sel("performSelector:withObject:afterDelay:"), sel("performClose:"), objc.ID(0), 0.05)
			return nil
		})
		if err == nil && closed != 1 {
			return fmt.Errorf("OnClose ran %d times", closed)
		}
		return err
	},
	"closing one window keeps the other": func() error {
		return Run(func(app *App) error {
			first, err := app.OpenWindow("first", 200, 200)
			if err != nil {
				return err
			}
			second, err := app.OpenWindow("second", 200, 200)
			if err != nil {
				return err
			}
			first.Close()
			if first.native != 0 || !objc.Send[bool](second.native, sel("isVisible")) {
				return errors.New("wrong window closed")
			}
			app.Quit()
			return nil
		})
	},
	"window redraws on resize and refresh": func() error {
		var widths []float64
		err := Run(func(app *App) error {
			w, err := app.OpenWindow("draw", 300, 200)
			if err != nil {
				return err
			}
			w.OnDraw(func(s *scene.Scene, width, height, scale float64) {
				widths = append(widths, width)
				bounds := scene.Rect{Width: 50, Height: 50}
				s.AddQuad(scene.Quad{Bounds: bounds, Background: scene.Color{R: 1, A: 1}, ContentMask: bounds})
				got := objc.Send[size](w.layer, sel("drawableSize"))
				if got != (size{width * scale, height * scale}) {
					app.startErr = fmt.Errorf("drawable size = %v", got)
				}
				switch len(widths) {
				case 1:
					w.native.Send(sel("setContentSize:"), size{400, 250})
				case 2:
					w.Refresh()
				case 3:
					w.Close()
					app.Quit()
				}
			})
			return nil
		})
		if err == nil && fmt.Sprint(widths) != "[300 400 400]" {
			return fmt.Errorf("drew widths %v", widths)
		}
		return err
	},
	"mouse events reach the window": func() error {
		var got []MouseEvent
		err := Run(func(app *App) error {
			w, err := app.OpenWindow("mouse", 300, 200)
			if err != nil {
				return err
			}
			w.OnMouse(func(e MouseEvent) { got = append(got, e) })
			if !objc.Send[bool](w.view, sel("acceptsFirstMouse:"), objc.ID(0)) {
				return errors.New("the first click is ignored")
			}
			if n := objc.Send[uint](w.view.Send(sel("trackingAreas")), sel("count")); n != 1 {
				return fmt.Errorf("%d tracking areas", n)
			}
			number := objc.Send[int](w.native, sel("windowNumber"))
			send := func(method string, kind, flags uint, clicks int) {
				w.view.Send(sel(method), class("NSEvent").Send(
					sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
					kind, point{30, 150}, flags, float64(0), number, objc.ID(0), 0, clicks, float32(1)))
			}
			send("mouseMoved:", eventMouseMoved, 0, 0)
			send("mouseDown:", eventLeftMouseDown, modifierShift|modifierCommand, 2)
			send("mouseDragged:", eventLeftMouseDragged, modifierOption, 0)
			send("mouseUp:", eventLeftMouseUp, modifierFunction, 2)
			send("mouseDown:", eventLeftMouseDown, modifierControl, 2)
			app.Quit()
			return nil
		})
		want := []MouseEvent{
			{Kind: MouseMove, X: 30, Y: 50, Button: -1},
			{Kind: MouseDown, X: 30, Y: 50, Clicks: 2, Modifiers: Modifiers{Shift: true, Platform: true}},
			{Kind: MouseMove, X: 30, Y: 50, Modifiers: Modifiers{Alt: true}},
			{Kind: MouseUp, X: 30, Y: 50, Clicks: 2, Modifiers: Modifiers{Function: true}},
			{Kind: MouseDown, X: 30, Y: 50, Button: 1, Clicks: 1},
		}
		if err == nil && !slices.Equal(got, want) {
			return fmt.Errorf("got %+v", got)
		}
		return err
	},
	"scroll events reach the window": func() error {
		var got []MouseEvent
		err := Run(func(app *App) error {
			w, err := app.OpenWindow("scroll", 300, 200)
			if err != nil {
				return err
			}
			w.OnMouse(func(e MouseEvent) { got = append(got, e) })
			lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
			if err != nil {
				return err
			}
			var newScroll func(source uintptr, unit, wheels uint32, y, x, z int32) uintptr
			purego.RegisterLibFunc(&newScroll, lib, "CGEventCreateScrollWheelEvent2")
			const pixels, lines = 0, 1
			send := func(unit uint32, x, y int32) {
				w.view.Send(sel("scrollWheel:"), class("NSEvent").Send(sel("eventWithCGEvent:"), newScroll(0, unit, 2, y, x, 0)))
			}
			send(pixels, 3, -20)
			send(lines, 0, -1)
			send(pixels, 0, 0)
			app.Quit()
			return nil
		})
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].Kind != MouseScroll || got[0].ScrollX != -3 || got[0].ScrollY != 20 || got[0].Lines ||
			got[0].Button != -1 || got[1].ScrollY <= 0 || !got[1].Lines {
			return fmt.Errorf("got %+v", got)
		}
		return nil
	},
	"closing a window releases its display link and view": func() error {
		var weak objc.ID
		draws := 0
		err := Run(func(app *App) error {
			w, err := app.OpenWindow("frames", 300, 200)
			if err != nil {
				return err
			}
			weak = class("NSHashTable").Send(sel("weakObjectsHashTable")).Send(sel("retain"))
			weak.Send(sel("addObject:"), w.view)
			w.OnDraw(func(*scene.Scene, float64, float64, float64) {
				if draws++; draws < 3 {
					w.RequestFrame()
					return
				}
				if draws > 3 {
					return
				}
				supported := objc.Send[bool](w.view, sel("respondsToSelector:"), sel("displayLinkWithTarget:selector:"))
				if supported != (w.displayLink != 0) {
					app.startErr = fmt.Errorf("display link supported: %v, used: %v", supported, w.displayLink != 0)
				}
				app.Dispatch(w.Close)
				time.AfterFunc(500*time.Millisecond, func() { app.Dispatch(app.Quit) })
			})
			return nil
		})
		if err != nil {
			return err
		}
		pool := class("NSAutoreleasePool").Send(sel("new"))
		defer pool.Send(sel("drain"))
		if n := objc.Send[uint](weak.Send(sel("allObjects")), sel("count")); n != 0 {
			return errors.New("the view of the closed window is still alive")
		}
		return nil
	},
	"start error stops the app": func() error {
		want := errors.New("start failed")
		if err := Run(func(*App) error { return want }); err != want {
			return fmt.Errorf("Run returned %v", err)
		}
		if err := Run(func(*App) error { return nil }); err == nil {
			return errors.New("second Run succeeded")
		}
		return nil
	},
	"invalid size": func() error {
		return Run(func(app *App) error {
			for _, width := range []float64{0, -1, math.NaN()} {
				if _, err := app.OpenWindow("", width, 100); err == nil {
					return fmt.Errorf("width %v was accepted", width)
				}
			}
			app.Quit()
			return nil
		})
	},
	"other thread is rejected": func() error {
		result := make(chan error)
		go func() { result <- Run(func(*App) error { return nil }) }()
		if err := <-result; err == nil {
			return errors.New("Run succeeded off the main thread")
		}
		return nil
	},
}

func TestMain(m *testing.M) {
	if name := os.Getenv(scenarioEnv); name != "" {
		if err := scenarios[name](); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestScenarios(t *testing.T) {
	for name := range scenarios {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0])
			cmd.Env = append(os.Environ(), scenarioEnv+"="+name)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v (%v)\n%s", err, ctx.Err(), out)
			}
		})
	}
}
