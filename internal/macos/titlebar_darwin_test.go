package macos

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

func init() {
	scenarios["only a transparent window is not opaque"] = func() error {
		return Run(func(a *App) error {
			defer a.Dispatch(a.Quit)
			for _, transparent := range []bool{false, true} {
				w, err := a.Open(platform.WindowOptions{
					Title: "transparent", Placement: platform.Placement{Width: 300, Height: 200}, Center: true, Transparent: transparent,
				})
				if err != nil {
					return err
				}
				for _, object := range []objc.ID{w.native, w.layer} {
					if opaque := objc.Send[bool](object, sel("isOpaque")); opaque == transparent {
						return fmt.Errorf("transparent %v: opaque is %v", transparent, opaque)
					}
				}
			}
			return nil
		})
	}
	scenarios["the content fills a window without a title bar"] = func() error {
		var failed *error
		var got []platform.MouseEvent
		err := Run(func(a *App) error {
			w, err := a.Open(platform.WindowOptions{
				Title: "bar", Placement: platform.Placement{Width: 300, Height: 200}, Center: true, HideTitleBar: true,
			})
			if err != nil {
				return err
			}
			if frame := objc.Send[rect](w.native, sel("frame")).Size; frame != (size{300, 200}) {
				return fmt.Errorf("the window has size %v", frame)
			}
			own := func(w *Window) rect { return objc.Send[rect](w.view, sel("_opaqueRectForWindowMoveWhenInTitlebar")) }
			if r := own(w); r.Size != (size{300, 200}) {
				return fmt.Errorf("the app owns %v of the title bar", r)
			}
			other, err := openWindow(a, "other", 200, 100)
			if err != nil {
				return err
			}
			if r := own(other); r != (rect{}) {
				return fmt.Errorf("the app owns %v of the title bar of the system", r)
			}
			other.Close()
			w.OnMoveArea(func(_, y float64) bool { return y < 30 })
			w.OnMouse(func(e platform.MouseEvent) {
				if e.Kind == platform.MouseDown { // the real mouse may move
					got = append(got, e)
				}
			})
			if w.pressTitleBar(platform.MouseEvent{Kind: platform.MouseDown, Button: 1, X: 150, Y: 10, Clicks: 1}, 0) {
				return errors.New("the right button moves the window")
			}
			press := func(y float64) {
				number := objc.Send[int](w.native, sel("windowNumber"))
				w.view.Send(sel("mouseDown:"), class("NSEvent").Send(
					sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
					uint(eventLeftMouseDown), point{150, 200 - y}, uint(0), float64(0), number, objc.ID(0), 0, 2, float32(1)))
			}
			failed = runSteps(a, []step{
				{"press the content", func() { press(100) }, func() bool { return len(got) == 1 }},
				// What it does is a setting of the user.
				{"double click", func() { press(10) }, func() bool {
					return w.IsMaximized() || objc.Send[bool](w.native, sel("isMiniaturized"))
				}},
			})
			return nil
		})
		if err != nil {
			return err
		}
		if len(got) != 1 {
			return errors.Join(*failed, fmt.Errorf("the app got %+v", got))
		}
		return *failed
	}
}
