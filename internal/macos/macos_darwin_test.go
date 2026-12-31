package macos

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

const scenarioEnv = "GOPUI_TEST_SCENARIO"

// AppKit needs the main thread and one application per process, so each
// scenario runs from TestMain in its own process.
var scenarios = map[string]func() error{
	"user closes window": func() error {
		closed := 0
		err := Run(func(app *App) error {
			w, err := openWindow(app, "안녕 go-pui", 640, 480)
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
			first, err := openWindow(app, "first", 200, 200)
			if err != nil {
				return err
			}
			second, err := openWindow(app, "second", 200, 200)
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
			w, err := openWindow(app, "draw", 300, 200)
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
	"dragged files reach the window": func() error {
		dir, err := os.MkdirTemp("", "go-pui")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		// macOS gives paths with decomposed letters, whatever the file is called.
		paths := []string{dir + "/\u1112\u1161\u11ab a%20b.txt", dir + "/b.txt"}
		var got []platform.FileEvent
		var results []uint
		err = Run(func(app *App) error {
			w, err := openWindow(app, "files", 300, 200)
			if err != nil {
				return err
			}
			accept := true
			w.OnFiles(func(e platform.FileEvent) bool {
				got = append(got, e)
				return accept
			})
			types := w.view.Send(sel("registeredDraggedTypes"))
			if !objc.Send[bool](types, sel("containsObject:"), nsString(pasteboardFileURL)) {
				return errors.New("the view does not register for files")
			}
			pasteboard := class("NSPasteboard").Send(sel("pasteboardWithUniqueName"))
			defer pasteboard.Send(sel("releaseGlobally"))
			write := func(urls ...objc.ID) error {
				list := class("NSMutableArray").Send(sel("array"))
				for _, url := range urls {
					list.Send(sel("addObject:"), url)
				}
				pasteboard.Send(sel("clearContents"))
				if !objc.Send[bool](pasteboard, sel("writeObjects:"), list) {
					return errors.New("cannot write to the pasteboard")
				}
				return nil
			}
			web := class("NSURL").Send(sel("URLWithString:"), nsString("https://example.com/"))
			urls := []objc.ID{web}
			for _, path := range paths {
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					return err
				}
				urls = append(urls, class("NSURL").Send(sel("fileURLWithPath:"), nsString(path)))
			}

			// A Go callback cannot return the location, which is a struct. A mouse
			// event has a method that does, so a subclass gives it a second name.
			info := class("NSEvent").Send(
				sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
				uint(eventMouseMoved), point{30, 150}, uint(0), float64(0), objc.Send[int](w.native, sel("windowNumber")),
				objc.ID(0), 0, 0, float32(0))
			eventClass := objc.Send[objc.Class](info, sel("class"))
			infoClass, err := objc.RegisterClass("GoPUITestDraggingInfo", eventClass, nil, nil, []objc.MethodDef{
				{Cmd: sel("draggingPasteboard"), Fn: func(objc.ID, objc.SEL) objc.ID { return pasteboard }},
			})
			if err != nil {
				return err
			}
			var implementation func(objc.Class, objc.SEL) uintptr
			var addMethod func(objc.Class, objc.SEL, uintptr, string) bool
			var setClass func(objc.ID, objc.Class) objc.Class
			purego.RegisterLibFunc(&implementation, purego.RTLD_DEFAULT, "class_getMethodImplementation")
			purego.RegisterLibFunc(&addMethod, purego.RTLD_DEFAULT, "class_addMethod")
			purego.RegisterLibFunc(&setClass, purego.RTLD_DEFAULT, "object_setClass")
			if !addMethod(infoClass, sel("draggingLocation"), implementation(eventClass, sel("locationInWindow")), "{CGPoint=dd}@:") {
				return errors.New("cannot add draggingLocation")
			}
			setClass(info, infoClass)

			send := func(method string) { results = append(results, objc.Send[uint](w.view, sel(method), info)) }
			drop := func() {
				var result uint
				if objc.Send[bool](w.view, sel("performDragOperation:"), info) {
					result = 1
				}
				results = append(results, result)
			}
			if err := write(web); err != nil {
				return err
			}
			send("draggingEntered:") // no files, so there is no event
			if err := write(urls...); err != nil {
				return err
			}
			send("draggingEntered:")
			send("draggingUpdated:")
			drop()
			accept = false
			send("draggingUpdated:")
			drop()
			w.view.Send(sel("draggingExited:"), objc.ID(0))
			w.view.Send(sel("draggingEnded:"), info)
			app.Quit()
			return nil
		})
		if err != nil {
			return err
		}
		want := []platform.FileEvent{
			{Kind: platform.FilesEntered, X: 30, Y: 50, Paths: paths},
			{Kind: platform.FilesMoved, X: 30, Y: 50},
			{Kind: platform.FilesDropped, X: 30, Y: 50},
			{Kind: platform.FilesMoved, X: 30, Y: 50},
			{Kind: platform.FilesDropped, X: 30, Y: 50},
			{Kind: platform.FilesLeft},
			{Kind: platform.FilesLeft},
		}
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("got %+v", got)
		}
		if fmt.Sprint(results) != "[0 1 1 1 0 0]" {
			return fmt.Errorf("answers %v", results)
		}
		return nil
	},
	"files can be dragged to other apps": func() error {
		dir, err := os.MkdirTemp("", "go-pui")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		paths := []string{dir, dir + "/a b%20.txt", dir + "/c.\xff", dir + "/d"}
		var got []platform.FileEvent
		return Run(func(app *App) error {
			defer app.Quit()
			w, err := openWindow(app, "drag", 300, 200)
			if err != nil {
				return err
			}
			w.OnFiles(func(e platform.FileEvent) bool { got = append(got, e); return false })
			if w.DragFiles(paths) {
				return errors.New("a drag started without a mouse event")
			}

			// A real drag could drop the files on whatever is under the pointer.
			var items, event, source objc.ID
			session := app.delegate
			viewClass, err := objc.RegisterClass("GoPUITestDragView", objc.Send[objc.Class](w.view, sel("class")), nil, nil, []objc.MethodDef{
				{Cmd: sel("beginDraggingSessionWithItems:event:source:"), Fn: func(_ objc.ID, _ objc.SEL, i, e, s objc.ID) objc.ID {
					items, event, source = i, e, s
					return session
				}},
			})
			if err != nil {
				return err
			}
			var setClass func(objc.ID, objc.Class) objc.Class
			purego.RegisterLibFunc(&setClass, purego.RTLD_DEFAULT, "object_setClass")
			setClass(w.view, viewClass)

			drag := func(paths ...string) (started bool) {
				w.OnMouse(func(platform.MouseEvent) { started = w.DragFiles(paths) })
				w.view.Send(sel("mouseDragged:"), class("NSEvent").Send(
					sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
					uint(eventLeftMouseDragged), point{-30, 150}, uint(0), float64(0), objc.Send[int](w.native, sel("windowNumber")),
					objc.ID(0), 0, 0, float32(1)))
				return started
			}
			if drag() || drag("", "a.txt") || items != 0 {
				return errors.New("a drag started without files")
			}
			if !drag(append([]string{"a.txt"}, paths...)...) || event == 0 {
				return errors.New("the drag did not start")
			}
			if w.event != 0 {
				return errors.New("the event is kept")
			}
			if n := objc.Send[int](items, sel("count")); n != len(paths) {
				return fmt.Errorf("%d items", n)
			}
			for i, path := range paths {
				item := items.Send(sel("objectAtIndex:"), i)
				url := item.Send(sel("item"))
				if s := objc.Send[string](url, sel("fileSystemRepresentation")); s != path {
					return fmt.Errorf("path %q, want %q", s, path)
				}
				if folder := objc.Send[bool](url, sel("hasDirectoryPath")); folder != (i == 0) {
					return fmt.Errorf("%q is a folder: %v", path, folder)
				}
				if f := objc.Send[rect](item, sel("draggingFrame")); f != (rect{point{-46, 134}, size{32, 32}}) {
					return fmt.Errorf("frame %v", f)
				}
				if n := objc.Send[uint](item.Send(sel("imageComponents")), sel("count")); n != 1 {
					return fmt.Errorf("%q has %d icons", path, n)
				}
				if item.Send(sel("imageComponents")).Send(sel("objectAtIndex:"), 0).Send(sel("contents")) == 0 {
					return fmt.Errorf("the icon of %q is empty", path)
				}
			}
			for path, want := range map[string]string{
				dir:       "public.folder",
				"/a.txt":  "public.plain-text",
				"/a":      "public.data",
				"/a.":     "public.data",
				"/a.\xff": "public.data",
			} {
				kind, _ := fileType(path)
				if got := objc.Send[string](kind.Send(sel("identifier")), sel("UTF8String")); got != want {
					return fmt.Errorf("type of %q is %s, want %s", path, got, want)
				}
			}
			for context := range 2 {
				if o := objc.Send[uint](source, sel("draggingSession:sourceOperationMaskForDraggingContext:"), session, context); o != dragOperationCopy {
					return fmt.Errorf("operations %d", o)
				}
			}
			for range 2 {
				source.Send(sel("draggingSession:endedAtPoint:operation:"), session, point{1, 2}, uint(dragOperationCopy))
			}
			if want := []platform.FileEvent{{Kind: platform.FilesEnded}}; !reflect.DeepEqual(got, want) {
				return fmt.Errorf("got %+v", got)
			}
			session = 0
			if drag(paths...) || app.dragSource != nil {
				return errors.New("a refused drag started")
			}
			session = app.delegate
			started := false
			w.OnMouse(func(platform.MouseEvent) { w.Close(); started = w.DragFiles(paths) })
			w.view.Send(sel("mouseDragged:"), event)
			if started || app.dragSource != nil {
				return errors.New("a closed window started a drag")
			}
			return nil
		})
	},
	"mouse events reach the window": func() error {
		var got []platform.MouseEvent
		err := Run(func(app *App) error {
			w, err := openWindow(app, "mouse", 300, 200)
			if err != nil {
				return err
			}
			w.OnMouse(func(e platform.MouseEvent) { got = append(got, e) })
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
		want := []platform.MouseEvent{
			{Kind: platform.MouseMove, X: 30, Y: 50, Button: -1},
			{Kind: platform.MouseDown, X: 30, Y: 50, Clicks: 2, Modifiers: platform.Modifiers{Shift: true, Platform: true}},
			{Kind: platform.MouseMove, X: 30, Y: 50, Modifiers: platform.Modifiers{Alt: true}},
			{Kind: platform.MouseUp, X: 30, Y: 50, Clicks: 2, Modifiers: platform.Modifiers{Function: true}},
			{Kind: platform.MouseDown, X: 30, Y: 50, Button: 1, Clicks: 1},
		}
		if err == nil && !slices.Equal(got, want) {
			return fmt.Errorf("got %+v", got)
		}
		return err
	},
	"trackpad gestures reach the window": func() error {
		var got []platform.MouseEvent
		err := Run(func(app *App) error {
			w, err := openWindow(app, "gestures", 300, 200)
			if err != nil {
				return err
			}
			w.OnMouse(func(e platform.MouseEvent) { got = append(got, e) })
			lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
			if err != nil {
				return err
			}
			var newScroll func(source uintptr, unit, wheels uint32, y, x, z int32) uintptr
			var setField func(event uintptr, field uint32, value int64)
			purego.RegisterLibFunc(&newScroll, lib, "CGEventCreateScrollWheelEvent2")
			purego.RegisterLibFunc(&setField, lib, "CGEventSetIntegerValueField")
			const scrollPhase = 99
			for _, phase := range []int64{phaseBegan, phaseEnded, 1 << 7} { // the last one is NSEventPhaseMayBegin
				event := newScroll(0, 0, 2, 0, 0, 0)
				setField(event, scrollPhase, phase)
				w.view.Send(sel("scrollWheel:"), class("NSEvent").Send(sel("eventWithCGEvent:"), event))
			}

			// No public function makes the other gestures, so change what a mouse
			// event says about itself. Its timestamp is the amount.
			number := objc.Send[int](w.native, sel("windowNumber"))
			newEvent := func(amount float64) objc.ID {
				return class("NSEvent").Send(
					sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
					uint(eventMouseMoved), point{30, 150}, uint(modifierShift), amount, number, objc.ID(0), 0, 0, float32(0))
			}
			var kind, phase uint
			gesture, err := objc.RegisterClass("GoPUITestGesture", objc.Send[objc.Class](newEvent(0), sel("class")), nil, nil, []objc.MethodDef{
				{Cmd: sel("type"), Fn: func(objc.ID, objc.SEL) uint { return kind }},
				{Cmd: sel("phase"), Fn: func(objc.ID, objc.SEL) uint { return phase }},
			})
			if err != nil {
				return err
			}
			var methodOf func(objc.Class, objc.SEL) uintptr
			var implementation func(uintptr) uintptr
			var addMethod func(objc.Class, objc.SEL, uintptr, string) bool
			var setClass func(objc.ID, objc.Class) objc.Class
			purego.RegisterLibFunc(&methodOf, purego.RTLD_DEFAULT, "class_getInstanceMethod")
			purego.RegisterLibFunc(&implementation, purego.RTLD_DEFAULT, "method_getImplementation")
			purego.RegisterLibFunc(&addMethod, purego.RTLD_DEFAULT, "class_addMethod")
			purego.RegisterLibFunc(&setClass, purego.RTLD_DEFAULT, "object_setClass")
			timestamp := implementation(methodOf(gesture, sel("timestamp")))
			for _, name := range []string{"magnification", "deltaX"} {
				if !addMethod(gesture, sel(name), timestamp, "d@:") {
					return errors.New("cannot add " + name)
				}
			}
			send := func(method string, k, p uint, amount float64) {
				event := newEvent(amount)
				setClass(event, gesture)
				kind, phase = k, p
				w.view.Send(sel(method), event)
			}
			const changed = 1 << 2
			send("magnifyWithEvent:", eventMagnify, phaseBegan, 0)
			send("magnifyWithEvent:", eventMagnify, changed, 0.25)
			send("magnifyWithEvent:", eventMagnify, changed, 0)
			send("magnifyWithEvent:", eventMagnify, phaseEnded, 0)
			send("magnifyWithEvent:", eventMagnify, phaseCancelled, 0)
			send("swipeWithEvent:", eventSwipe, phaseBegan, 1)
			send("swipeWithEvent:", eventSwipe, phaseEnded, 0)
			send("swipeWithEvent:", eventSwipe, phaseEnded, 1)
			send("swipeWithEvent:", eventSwipe, phaseEnded, -1)
			app.Quit()
			return nil
		})
		if err != nil {
			return err
		}
		if len(got) < 2 || got[0].Kind != platform.MouseScroll || got[0].Phase != platform.PhaseStarted || got[1].Kind != platform.MouseScroll || got[1].Phase != platform.PhaseEnded {
			return fmt.Errorf("got %+v", got)
		}
		at := func(e platform.MouseEvent) platform.MouseEvent {
			e.X, e.Y, e.Modifiers = 30, 50, platform.Modifiers{Shift: true}
			return e
		}
		want := []platform.MouseEvent{
			at(platform.MouseEvent{Kind: platform.MousePinch, Button: -1, Phase: platform.PhaseStarted}),
			at(platform.MouseEvent{Kind: platform.MousePinch, Button: -1, Zoom: 0.25}),
			at(platform.MouseEvent{Kind: platform.MousePinch, Button: -1, Phase: platform.PhaseEnded}),
			at(platform.MouseEvent{Kind: platform.MousePinch, Button: -1, Phase: platform.PhaseEnded}),
			at(platform.MouseEvent{Kind: platform.MouseDown, Button: 3, Clicks: 1}),
			at(platform.MouseEvent{Kind: platform.MouseUp, Button: 3, Clicks: 1}),
			at(platform.MouseEvent{Kind: platform.MouseDown, Button: 4, Clicks: 1}),
			at(platform.MouseEvent{Kind: platform.MouseUp, Button: 4, Clicks: 1}),
		}
		if !slices.Equal(got[2:], want) {
			return fmt.Errorf("got %+v", got[2:])
		}
		return nil
	},
	"scroll events reach the window": func() error {
		var got []platform.MouseEvent
		err := Run(func(app *App) error {
			w, err := openWindow(app, "scroll", 300, 200)
			if err != nil {
				return err
			}
			w.OnMouse(func(e platform.MouseEvent) { got = append(got, e) })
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
		if len(got) != 2 || got[0].Kind != platform.MouseScroll || got[0].ScrollX != -3 || got[0].ScrollY != 20 || got[0].Lines ||
			got[0].Button != -1 || got[1].ScrollY <= 0 || !got[1].Lines {
			return fmt.Errorf("got %+v", got)
		}
		return nil
	},
	"closing a window releases its display link and view": func() error {
		var weak objc.ID
		draws := 0
		err := Run(func(app *App) error {
			w, err := openWindow(app, "frames", 300, 200)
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
				if _, err := openWindow(app, "", width, 100); err == nil {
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
			// Go prints all stacks on SIGQUIT. Windows has no signals and waits for the kill.
			cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGQUIT) }
			cmd.WaitDelay = 5 * time.Second
			cmd.Env = append(os.Environ(), scenarioEnv+"="+name)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v (%v)\n%s", err, ctx.Err(), out)
			}
		})
	}
}
