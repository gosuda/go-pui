package desktop

import (
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

func init() {
	scenarios["the mouse moves and resizes a window without a title bar"] = func() error {
		stop, err := startOpenbox()
		if err != nil {
			return err
		}
		defer stop()
		var failed error
		presses := 0
		err = Run(func(a *App) error {
			w, err := a.Open(platform.WindowOptions{
				Title: "bar", Placement: platform.Placement{X: 100, Y: 100, Width: 300, Height: 200}, HideTitleBar: true,
			})
			if err != nil {
				return err
			}
			w.OnMoveArea(func(_, y float64) bool { return y < 30 })
			w.OnMouse(func(e platform.MouseEvent) {
				if e.Kind == platform.MouseDown {
					presses++
				}
			})
			// do runs xdotool with the pointer in the window, and then check.
			do := func(name, args string, check func() bool) {
				if failed != nil {
					return
				}
				out, err := exec.Command("sh", "-c", `id=$(xdotool search --name '^bar$' | tail -n 1) && xdotool mousemove --window $id `+args+" sleep 0.7").CombinedOutput()
				if err != nil {
					failed = fmt.Errorf("%s: xdotool: %w: %s", name, err, out)
					return
				}
				done := make(chan struct{})
				a.Dispatch(func() {
					defer close(done)
					if !check() {
						failed = fmt.Errorf("%s: window at %+v, %d presses", name, w.Placement(), presses)
					}
				})
				<-done
			}
			time.AfterFunc(time.Second, func() {
				var before platform.Placement
				do("open", "150 100", func() bool {
					before = w.Placement()
					return before.X == 100 && before.Y == 100
				})
				do("press the content", "150 100 sleep 0.1 click 1", func() bool { return presses == 1 })
				drag := " sleep 0.1 mousedown 1 sleep 0.2 mousemove_relative 20 10 sleep 0.1 mousemove_relative 20 20 sleep 0.2 mouseup 1"
				do("move", "150 15"+drag, func() bool {
					p := w.Placement()
					moved := p.X > before.X+20 && p.Y > before.Y+10 && p.Width == 300 && p.Height == 200
					before = p
					return moved && presses == 1
				})
				do("resize", "299 199"+drag, func() bool {
					p := w.Placement()
					return p.X == before.X && p.Y == before.Y && p.Width > 320 && p.Height > 210 && presses == 1
				})
				// Openbox starts to move the window only after a while, and would
				// take the second click of a faster double click as the end of that.
				click := " sleep 0.1 mousedown 1 sleep 0.08 mouseup 1"
				doubleClick := click + click
				at := func(w *Window, x, y int32) sdl.HitTestResult { return a.hitAt(w.native, &sdl.Point{X: x, Y: y}) }
				do("maximize", "150 15 sleep 0.7"+doubleClick, func() bool {
					return w.IsMaximized() && presses == 1 && at(w, 1, 1) == sdl.HITTEST_DRAGGABLE
				})
				do("restore", "150 15 sleep 0.7"+doubleClick, func() bool { return !w.IsMaximized() && presses == 1 })
				// The mouse stays at the same place of the window, but not of the screen.
				do("press after a move", "150 15 sleep 0.7 mousedown 1 sleep 0.12 mousemove_relative 20 10 sleep 0.05 mousemove_relative 20 20 sleep 0.12 mouseup 1 sleep 0.05 mousedown 1 sleep 0.08 mouseup 1", func() bool {
					p := w.Placement()
					return p.X != before.X && !w.IsMaximized() && presses == 1
				})
				do("window with a title bar", "150 100", func() bool {
					other, err := openWindow(a, "other", 200, 100)
					if err != nil {
						return false
					}
					defer other.Close()
					return at(other, 1, 1) == sdl.HITTEST_NORMAL && at(w, 1, 1) == sdl.HITTEST_RESIZE_TOPLEFT
				})
				do("enter full screen", "150 100", func() bool { w.SetFullscreen(true); return true })
				do("full screen", "150 100", func() bool {
					return w.IsFullscreen() && at(w, 1, 1) == sdl.HITTEST_NORMAL && at(w, 150, 15) == sdl.HITTEST_NORMAL
				})
				a.Dispatch(a.Quit)
			})
			return nil
		})
		return errors.Join(err, failed)
	}
}
