package macos

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

func init() {
	scenarios["cursors"] = func() error {
		return Run(func(app *App) error {
			w, err := openWindow(app, "cursors", 300, 200)
			if err != nil {
				return err
			}
			// Record what the view and the window are told instead of showing it.
			var shown objc.ID
			var area rect
			addRect := objc.NewIMP(func(_ objc.ID, _ objc.SEL, r rect, cursor objc.ID) { area, shown = r, cursor })
			if !objc.Class(app.viewClass).AddMethod(sel("addCursorRect:cursor:"), addRect, "v@:{CGRect={CGPoint=dd}{CGSize=dd}}@") {
				return errors.New("could not replace addCursorRect:cursor:")
			}
			invalidated := 0
			windowClass, err := objc.RegisterClass("GoPUICursorTestWindow", w.native.Class(), nil, nil, []objc.MethodDef{{
				Cmd: sel("invalidateCursorRectsForView:"),
				Fn: func(_ objc.ID, _ objc.SEL, view objc.ID) {
					if view == w.view {
						invalidated++
					}
				},
			}})
			if err != nil {
				return err
			}
			var setClass func(objc.ID, objc.Class) objc.Class
			purego.RegisterLibFunc(&setClass, purego.RTLD_DEFAULT, "object_setClass")
			original := setClass(w.native, windowClass)

			hasDiagonal := objc.Send[bool](class("NSCursor"), sel("respondsToSelector:"), sel("frameResizeCursorFromPosition:inDirections:"))
			seen := map[objc.ID]platform.Cursor{}
			for c := platform.CursorArrow; c <= platform.CursorContextMenu; c++ {
				native := nativeCursor(c)
				if native == 0 {
					return fmt.Errorf("cursor %d does not exist", c)
				}
				diagonal := c == platform.CursorResizeUpLeftDownRight || c == platform.CursorResizeUpRightDownLeft
				if other, ok := seen[native]; ok && (hasDiagonal || !diagonal) {
					return fmt.Errorf("cursors %d and %d are the same", other, c)
				}
				seen[native] = c
				invalidated = 0
				w.SetCursor(c)
				w.SetCursor(c)
				want := 1
				if c == platform.CursorArrow { // the shape a window starts with
					want = 0
				}
				if invalidated != want {
					return fmt.Errorf("cursor %d: invalidated %d times, want %d", c, invalidated, want)
				}
				w.view.Send(sel("resetCursorRects"))
				if shown != native {
					return fmt.Errorf("cursor %d: the view shows another cursor", c)
				}
				if want := (rect{Size: size{300, 200}}); area != want {
					return fmt.Errorf("cursor %d: area = %v, want %v", c, area, want)
				}
			}
			setClass(w.native, original) // AppKit observes the window through its own class
			w.Close()
			w.SetCursor(platform.CursorArrow)
			app.Quit()
			return nil
		})
	}
}
