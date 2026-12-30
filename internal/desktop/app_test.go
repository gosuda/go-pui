//go:build linux

package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// screenPixel returns the color in the middle of the screen, which has a
// centered window.
func screenPixel() (string, error) {
	out, err := exec.Command("sh", "-c", "import -window root -gravity center -crop 1x1+0+0 -depth 8 rgb:- | od -An -tu1").Output()
	return string(bytes.Join(bytes.Fields(out), []byte(" "))), err
}

var scenarios = map[string]func() error{
	"a window shows the scene and closes": func() error {
		draws, closed := 0, 0
		var shown string
		var size [3]float64
		var failed error
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("scene", 300, 200)
			if err != nil {
				return err
			}
			w.OnClose(func() {
				closed++
				// The app goes on without the window for a while.
				time.AfterFunc(200*time.Millisecond, func() { a.Dispatch(a.Quit) })
			})
			w.OnDraw(func(s *scene.Scene, width, height, scale float64) {
				if draws++; draws == 1 {
					w.RequestFrame()
				}
				size = [3]float64{width, height, scale}
				all := scene.Rect{Width: float32(width * scale), Height: float32(height * scale)}
				s.AddQuad(scene.Quad{Bounds: all, Background: scene.Color{R: 1, A: 1}, ContentMask: all})
			})
			time.AfterFunc(time.Second, func() {
				a.Dispatch(func() {
					shown, failed = screenPixel()
					w.Close()
					w.Close()
					w.Refresh()
					if len(a.windows) != 0 {
						failed = errors.Join(failed, errors.New("the closed window is kept"))
					}
				})
			})
			return nil
		})
		if err != nil {
			return err
		}
		if failed != nil {
			return failed
		}
		if shown != "255 0 0" || size != [3]float64{300, 200, 1} || closed != 1 {
			return fmt.Errorf("shown %q, size %v, closed %d", shown, size, closed)
		}
		if draws < 1 || draws > 10 {
			return fmt.Errorf("%d draws of a window that does not change", draws)
		}
		return nil
	},
	"windows share an atlas that is emptied between frames": func() error {
		var pages []int
		var failed error
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("text", 300, 200)
			if err != nil {
				return err
			}
			w.OnDraw(func(*scene.Scene, float64, float64, float64) {
				atlas := a.renderer.atlas
				pages = append(pages, len(atlas.pages[false]))
				if len(pages) == 2 {
					a.Quit()
					return
				}
				run := a.Text().Shape("g", text.Font{Weight: 400}, 16).Runs[0]
				_, failed = a.Text().Glyph(text.Raster{Font: run.Font, Glyph: run.Glyphs[0].ID, Scale: 1})
				big := text.Bitmap{Width: pageSize, Height: pageSize, Pixels: make([]byte, pageSize*pageSize)}
				for range maxPages {
					_, err := atlas.add(big, false)
					failed = errors.Join(failed, err)
				}
				w.RequestFrame()
			})
			return nil
		})
		if err = errors.Join(err, failed); err == nil && fmt.Sprint(pages) != "[0 0]" {
			return fmt.Errorf("pages at the start of the frames: %v", pages)
		}
		return err
	},
	"images that are gone are released between frames": func() error {
		used, left := 0, -1
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("images", 300, 200)
			if err != nil {
				return err
			}
			picture := &scene.Texture{Width: 1, Height: 1, Pixels: []byte{255, 0, 0, 255}}
			w.OnDraw(func(s *scene.Scene, _, _, _ float64) {
				if picture == nil {
					left = len(a.renderer.textures)
					a.Quit()
					return
				}
				all := scene.Rect{Width: 300, Height: 200}
				s.AddImage(picture, scene.Image{Bounds: all, ContentMask: all, Source: scene.Rect{Width: 1, Height: 1}, Opacity: 1})
			})
			time.AfterFunc(500*time.Millisecond, func() {
				a.Dispatch(func() {
					used = len(a.renderer.textures)
					picture = nil
					runtime.GC()
					w.Refresh()
				})
			})
			return nil
		})
		if err == nil && (used != 1 || left != 0) {
			return fmt.Errorf("%d textures with the image and %d without it", used, left)
		}
		return err
	},
	"the mouse and the keyboard reach the window": func() error {
		var got []string
		var failed error
		var cursor bool
		f := &field{}
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("input", 300, 200)
			if err != nil {
				return err
			}
			w.SetCursor(platform.CursorText)
			w.OnMouse(func(e platform.MouseEvent) {
				if e.Kind == platform.MouseExit {
					got = append(got, "exit")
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
	},
	"events change the state of the window": func() error {
		var failed error
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("state", 300, 200)
			if err != nil {
				return err
			}
			f := &field{}
			w.SetInput(f)
			w.updateInput()
			if !w.native.TextInputActive() {
				return errors.New("a text field did not start text input")
			}

			// A click ends the composition, also for the input method.
			f.marked = true
			w.mouseButton(&sdl.MouseButtonEvent{Button: 1, Down: true})
			if f.marked || w.native.TextInputActive() {
				failed = errors.New("a click did not end the composition")
			}

			// A key that was used up does not affect later text.
			w.skipText = true
			var e sdl.Event
			e.Type = sdl.EVENT_MOUSE_MOTION
			*(*sdl.WindowID)(unsafe.Add(unsafe.Pointer(&e), unsafe.Offsetof(sdl.WindowEvent{}.WindowID))) = w.id
			a.handle(&e)
			if w.skipText {
				failed = errors.New("the mouse did not end the last key")
			}

			// SDL has one cursor for all windows, so each sets its own on entry.
			w.cursor = platform.CursorCrosshair
			e.Type = sdl.EVENT_WINDOW_MOUSE_ENTER
			a.handle(&e)
			if c := a.cursors[sdl.SYSTEM_CURSOR_CROSSHAIR]; c == nil || sdl.GetCursor() != c {
				failed = errors.New("the window did not show its cursor on entry")
			}

			var zoom float64
			w.OnMouse(func(e platform.MouseEvent) { zoom += e.Zoom })
			for _, step := range []sdl.PinchFingerEvent{
				{Type: sdl.EVENT_PINCH_BEGIN, WindowID: w.id}, {Type: sdl.EVENT_PINCH_UPDATE, WindowID: w.id, Scale: 1.5},
			} {
				var e sdl.Event
				*pinchEvent(&e) = step
				a.handle(&e)
			}
			if zoom != 0.5 {
				failed = fmt.Errorf("pinch zoomed by %v, want 0.5", zoom)
			}
			a.Quit()
			return nil
		})
		return errors.Join(err, failed)
	},
	"dropped files reach the window": func() error {
		var got []string
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("files", 300, 200)
			if err != nil {
				return err
			}
			w.OnFiles(func(e platform.FileEvent) bool {
				got = append(got, fmt.Sprint(e.Kind, e.X, e.Y, e.Paths))
				return true
			})
			drop := func(kind sdl.EventType, path string) {
				w.fileDrop(&sdl.DropEvent{Type: kind, X: 30, Y: 40, Data: path})
			}
			w.fileDrop(&sdl.DropEvent{Type: sdl.EVENT_DROP_COMPLETE}) // left the window
			drop(sdl.EVENT_DROP_FILE, "/old")                         // a drop that never ended
			drop(sdl.EVENT_DROP_BEGIN, "")
			drop(sdl.EVENT_DROP_FILE, "/a b")
			drop(sdl.EVENT_DROP_FILE, "/한")
			drop(sdl.EVENT_DROP_COMPLETE, "")
			a.Quit()
			return nil
		})
		if err == nil && fmt.Sprint(got) != "[0 30 40 [/a b /한] 3 30 40 []]" {
			return fmt.Errorf("events %q", got)
		}
		return err
	},
	"requested frames follow the display": func() error {
		draws := 0
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("frames", 300, 200)
			if err != nil {
				return err
			}
			w.OnDraw(func(*scene.Scene, float64, float64, float64) { draws++; w.RequestFrame() })
			time.AfterFunc(time.Second, func() { a.Dispatch(a.Quit) })
			return nil
		})
		if err == nil && (draws < 20 || draws > 90) {
			return fmt.Errorf("%d draws in a second", draws)
		}
		return err
	},
	"events reach the window": func() error {
		var widths []float64
		closed := false
		var failed error
		err := Run(func(a *App) error {
			w, err := a.OpenWindow("events", 300, 200)
			if err != nil {
				return err
			}
			w.OnClose(func() { closed = true; a.Quit() })
			w.OnDraw(func(_ *scene.Scene, width, _, _ float64) {
				if n := len(widths); n == 0 || widths[n-1] != width {
					widths = append(widths, width)
				}
			})
			time.AfterFunc(300*time.Millisecond, func() {
				a.Dispatch(func() { failed = w.native.SetSize(400, 200) })
			})
			time.AfterFunc(900*time.Millisecond, func() {
				a.Dispatch(func() {
					var e sdl.Event
					*(*sdl.WindowEvent)(unsafe.Pointer(&e)) = sdl.WindowEvent{Type: sdl.EVENT_WINDOW_CLOSE_REQUESTED, WindowID: w.id}
					failed = errors.Join(failed, sdl.PushEvent(&e))
				})
			})
			return nil
		})
		if err = errors.Join(err, failed); err == nil && (!closed || fmt.Sprint(widths) != "[300 400]") {
			return fmt.Errorf("closed %v, widths %v", closed, widths)
		}
		return err
	},
	"functions run on the main thread in order": func() error {
		main := syscall.Gettid()
		var got []int
		var app *App
		err := Run(func(a *App) error {
			app = a
			go func() {
				for i := range 1000 {
					a.Dispatch(func() {
						if syscall.Gettid() == main {
							got = append(got, i)
						}
					})
				}
				a.Dispatch(a.Quit)
			}()
			return nil
		})
		app.Dispatch(func() { panic("ran after the end") })
		if err == nil && (len(got) != 1000 || got[0] != 0 || got[999] != 999) {
			return fmt.Errorf("%d functions ran on the main thread", len(got))
		}
		return err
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
		return Run(func(a *App) error {
			for _, width := range []float64{0, -1, math.NaN()} {
				if _, err := a.OpenWindow("", width, 100); err == nil {
					return fmt.Errorf("width %v was accepted", width)
				}
			}
			a.Quit()
			return nil
		})
	},
	"interrupt": func() error {
		return Run(func(a *App) error {
			time.AfterFunc(200*time.Millisecond, func() { _ = syscall.Kill(os.Getpid(), syscall.SIGINT) })
			return nil
		})
	},
}

func TestScenarios(t *testing.T) {
	for name := range scenarios {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0])
			cmd.Env = append(os.Environ(), scenarioEnv+"="+name)
			out, err := cmd.CombinedOutput()
			if name == "interrupt" {
				if s, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !s.Signaled() || s.Signal() != syscall.SIGINT {
					t.Fatalf("SIGINT did not end the app: %v (%v)\n%s", err, ctx.Err(), out)
				}
				return
			}
			if err != nil {
				t.Fatalf("%v (%v)\n%s", err, ctx.Err(), out)
			}
		})
	}
}
