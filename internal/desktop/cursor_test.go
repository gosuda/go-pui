//go:build linux || windows

package desktop

import (
	"fmt"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
)

func init() {
	scenarios["typing hides the pointer until the mouse is used"] = func() error {
		return Run(func(a *App) error {
			defer a.Quit()
			w, err := openWindow(a, "pointer", 300, 200)
			if err != nil {
				return err
			}
			w.text("a")
			w.composing("가", 0, 1)
			if !sdl.CursorVisible() {
				return fmt.Errorf("typing without a text field hid the pointer")
			}
			w.SetInput(&field{})
			w.composing("", 0, 0)
			if !sdl.CursorVisible() {
				return fmt.Errorf("the end of a composition hid the pointer")
			}
			send := func(kind sdl.EventType) {
				var e sdl.Event
				e.Type = kind
				*(*sdl.WindowID)(unsafe.Add(unsafe.Pointer(&e), unsafe.Offsetof(sdl.WindowEvent{}.WindowID))) = w.id
				a.handle(&e)
			}
			for _, kind := range []sdl.EventType{
				sdl.EVENT_MOUSE_MOTION, sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_WINDOW_MOUSE_LEAVE, sdl.EVENT_WINDOW_FOCUS_LOST,
			} {
				for name, enter := range map[string]func(){
					"text": func() { w.text("a") }, "a composition": func() { w.composing("가", 0, 1) },
				} {
					enter()
					if sdl.CursorVisible() == hidesPointer() {
						return fmt.Errorf("after %s: visible is %v", name, sdl.CursorVisible())
					}
					send(kind)
					if !sdl.CursorVisible() {
						return fmt.Errorf("event %#x did not show the pointer", kind)
					}
				}
			}
			w.text("a")
			w.Close()
			if !sdl.CursorVisible() {
				return fmt.Errorf("closing the window did not show the pointer")
			}
			return nil
		})
	}
}
