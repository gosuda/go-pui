package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

func threadID() int { return syscall.Gettid() }

// interrupted reports whether SIGINT ended the process.
func interrupted(p *os.ProcessState) bool {
	s, ok := p.Sys().(syscall.WaitStatus)
	return ok && s.Signaled() && s.Signal() == syscall.SIGINT
}

// screenPixel returns the color in the middle of the screen, which has a
// centered window.
func screenPixel(*Window) (string, error) {
	out, err := exec.Command("sh", "-c", "import -window root -gravity center -crop 1x1+0+0 -depth 8 rgb:- | od -An -tu1").Output()
	return string(bytes.Join(bytes.Fields(out), []byte(" "))), err
}

// startOpenbox starts a window manager and waits until it is ready. It would
// add a title bar to a window that was there before.
func startOpenbox() (stop func(), err error) {
	manager := exec.Command("openbox")
	if err := manager.Start(); err != nil {
		return nil, err
	}
	stop = func() { _ = manager.Process.Kill(); _ = manager.Wait() }
	for range 100 {
		if exec.Command("xdotool", "get_num_desktops").Run() == nil {
			return stop, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	stop()
	return nil, errors.New("openbox did not start")
}

func init() {
	scenarios["the mouse and the keyboard reach the window"] = func() error {
		var got []string
		var failed error
		var cursor bool
		f := &field{}
		err := Run(func(a *App) error {
			w, err := openWindow(a, "input", 300, 200)
			if err != nil {
				return err
			}
			w.SetCursor(platform.CursorText)
			w.OnMouse(func(e platform.MouseEvent) {
				if e.Kind == platform.MouseExit {
					if len(got) > 0 { // the pointer can start over the new window
						got = append(got, "exit")
					}
				} else if e.Kind != platform.MouseMove {
					got = append(got, fmt.Sprint(e.Kind, e.X, e.Y, e.Button, e.Clicks, e.ScrollY, e.Control))
				}
			})
			w.OnKey(func(e platform.KeyEvent) bool {
				if e.Kind == platform.KeyDown {
					if e.Key == "a" {
						cursor = sdl.GetCursor() == a.cursors[sdl.SYSTEM_CURSOR_TEXT]
					}
					got = append(got, fmt.Sprintf("%s %q %v", e.Key, e.Char, e.Control))
				}
				return e.Key == "x"
			})
			w.OnDraw(func(*scene.Scene, float64, float64, float64) { w.SetInput(f) })
			time.AfterFunc(500*time.Millisecond, func() {
				// The window has no window manager, so it gets the focus from here.
				out, err := exec.Command("sh", "-c", `id=$(xdotool search --name '^input$') && xdotool windowfocus --sync $id \
					mousemove --window $id 40 30 sleep 0.1 click 1 sleep 0.1 click 3 sleep 0.1 click 5 sleep 0.1 \
					key a sleep 0.1 key x sleep 0.1 key shift+b sleep 0.1 key ctrl+c sleep 0.1 key Left sleep 0.1 \
					keydown ctrl sleep 0.1 click 1 sleep 0.1 keyup ctrl sleep 0.1 mousemove 1 1 sleep 0.2`).CombinedOutput()
				if err != nil {
					failed = fmt.Errorf("xdotool: %w: %s", err, out)
				}
				a.Dispatch(a.Quit)
			})
			return nil
		})
		if err = errors.Join(err, failed); err != nil {
			return err
		}
		want := []string{
			"0 40 30 0 1 0 false", "1 40 30 0 1 0 false", "0 40 30 1 1 0 false", "1 40 30 1 1 0 false", "4 40 30 -1 0 3 false",
			`a "a" false`, `x "x" false`, `b "B" false`, `c "" true`, `left "" false`,
			"0 40 30 0 1 0 true", "1 40 30 0 1 0 true", "exit",
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			return fmt.Errorf("events %q, want %q", got, want)
		}
		if typed := fmt.Sprint(f.log); typed != `[replace <nil> "a" replace <nil> "B"]` {
			return fmt.Errorf("typed %s", typed)
		}
		if !cursor {
			return errors.New("the window did not show its cursor")
		}
		return nil
	}
	scenarios["a short click under Openbox is one click"] = func() error {
		stop, err := startOpenbox()
		if err != nil {
			return err
		}
		defer stop()
		var got []string
		var failed error
		err = Run(func(a *App) error {
			w, err := openWindow(a, "click", 300, 200)
			if err != nil {
				return err
			}
			w.OnMouse(func(e platform.MouseEvent) {
				if e.Kind == platform.MouseDown || e.Kind == platform.MouseUp {
					got = append(got, fmt.Sprint(e.Kind, e.Button, e.Clicks))
				}
			})
			time.AfterFunc(time.Second, func() {
				out, err := exec.Command("sh", "-c", `id=$(xdotool search --name '^click$' | tail -n 1) && xdotool mousemove --window $id 40 30 \
					sleep 0.2 click 1 sleep 1 click 1 sleep 0.1 click 1 sleep 0.5`).CombinedOutput()
				if err != nil {
					failed = fmt.Errorf("xdotool: %w: %s", err, out)
				}
				a.Dispatch(a.Quit)
			})
			return nil
		})
		if err = errors.Join(err, failed); err != nil {
			return err
		}
		// One click, then a double click.
		if want := []string{"0 0 1", "1 0 1", "0 0 1", "1 0 1", "0 0 2", "1 0 2"}; fmt.Sprint(got) != fmt.Sprint(want) {
			return fmt.Errorf("events %q, want %q", got, want)
		}
		return nil
	}
	scenarios["the window changes its size and state"] = func() error {
		stop, err := startOpenbox()
		if err != nil {
			return err
		}
		defer stop()
		return stateScenario(nativeStateSteps)
	}
	scenarios["a window behind another one asks for attention"] = func() error {
		stop, err := startOpenbox()
		if err != nil {
			return err
		}
		defer stop()
		conn, err := xgb.NewConn()
		if err != nil {
			return err
		}
		defer conn.Close()
		var failed *error
		err = Run(func(a *App) error {
			w, err := openWindow(a, "attention", 300, 200)
			if err != nil {
				return err
			}
			properties, err := w.native.Properties()
			if err != nil {
				return err
			}
			id := xproto.Window(properties.NumberProperty(sdl.PROP_WINDOW_X11_WINDOW_NUMBER, 0))
			urgent := func(want bool) func() bool {
				return func() bool {
					hints, err := xproto.GetProperty(conn, false, id, xproto.AtomWmHints, xproto.AtomWmHints, 0, 1).Reply()
					return err == nil && len(hints.Value) == 4 && xgb.Get32(hints.Value)&(1<<8) != 0 == want
				}
			}
			var other *Window
			failed = runSteps(a, []step{
				{"open", func() {}, w.IsActive},
				{"ask in the active window", w.RequestAttention, urgent(false)},
				{"other window", func() { other, _ = openWindow(a, "other", 200, 100) }, func() bool { return other != nil && other.IsActive() }},
				{"ask behind the other window", w.RequestAttention, func() bool { return urgent(true)() && other.IsActive() }},
				{"activate", w.Activate, func() bool { return w.IsActive() && urgent(false)() }},
			})
			return nil
		})
		if err != nil {
			return err
		}
		return *failed
	}
	scenarios["a transparent window has an alpha channel"] = func() error {
		conn, err := xgb.NewConn()
		if err != nil {
			return err
		}
		defer conn.Close()
		var failed *error
		err = Run(func(a *App) error {
			w, err := a.Open(platform.WindowOptions{
				Title: "transparent", Placement: platform.Placement{X: 100, Y: 100, Width: 300, Height: 200}, Transparent: true,
			})
			if err != nil {
				return err
			}
			w.OnDraw(func(s *scene.Scene, _, _, _ float64) {
				all := scene.Rect{Width: 300, Height: 200}
				s.AddQuad(scene.Quad{Bounds: scene.Rect{Width: 100, Height: 200}, ContentMask: all, Background: scene.Color{R: 1, A: 1}})
				s.AddQuad(scene.Quad{Bounds: scene.Rect{X: 100, Width: 100, Height: 200}, ContentMask: all, Background: scene.Color{R: 1, A: 0.5}})
			})
			properties, err := w.native.Properties()
			if err != nil {
				return err
			}
			id := xproto.Drawable(properties.NumberProperty(sdl.PROP_WINDOW_X11_WINDOW_NUMBER, 0))
			pixel := func(x int16) uint32 {
				image, err := xproto.GetImage(conn, xproto.ImageFormatZPixmap, id, x, 100, 1, 1, 0xffffffff).Reply()
				if err != nil || image.Depth != 32 {
					return 1
				}
				return xgb.Get32(image.Data)
			}
			var other *Window
			failed = runSteps(a, []step{
				{"draw", func() {}, func() bool {
					half := pixel(150)
					return pixel(50) == 0xffff0000 && (half == 0x80800000 || half == 0x7f7f0000) && pixel(250) == 0
				}},
				{"open an opaque window", func() { other, _ = openWindow(a, "opaque", 200, 100) }, func() bool {
					if other == nil || other.transparent {
						return false
					}
					properties, err := other.native.Properties()
					if err != nil {
						return false
					}
					id := xproto.Drawable(properties.NumberProperty(sdl.PROP_WINDOW_X11_WINDOW_NUMBER, 0))
					geometry, err := xproto.GetGeometry(conn, id).Reply()
					return err == nil && geometry.Depth == 24
				}},
			})
			return nil
		})
		if err != nil {
			return err
		}
		return *failed
	}
	scenarios["interrupt"] = func() error {
		return Run(func(a *App) error {
			time.AfterFunc(200*time.Millisecond, func() { _ = syscall.Kill(os.Getpid(), syscall.SIGINT) })
			return nil
		})
	}
}
