//go:build linux || windows

package desktop

import (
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

// Each system adds its own in init.
var scenarios = map[string]func() error{
	"a window shows the scene and closes": func() error {
		draws, closed := 0, 0
		var shown string
		var size [3]float64
		var failed error
		err := Run(func(a *App) error {
			w, err := openWindow(a, "scene", 300, 200)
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
					shown, failed = screenPixel(w)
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
			w, err := openWindow(a, "text", 300, 200)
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
			w, err := openWindow(a, "images", 300, 200)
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
	"events change the state of the window": func() error {
		var failed error
		err := Run(func(a *App) error {
			w, err := openWindow(a, "state", 300, 200)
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

			// Losing the keyboard ends it too, or the next composition would replace the text.
			w.updateInput()
			f.marked = true
			changes := 0
			w.OnActiveChange(func() { changes++ })
			e.Type = sdl.EVENT_WINDOW_FOCUS_LOST
			a.handle(&e)
			if f.marked || w.native.TextInputActive() {
				failed = errors.New("losing the keyboard did not end the composition")
			}

			e.Type = sdl.EVENT_WINDOW_FOCUS_GAINED
			a.handle(&e)
			if changes != 2 {
				failed = fmt.Errorf("losing and getting the keyboard was reported %d times", changes)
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
			w, err := openWindow(a, "files", 300, 200)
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
			drop(sdl.EVENT_DROP_BEGIN, "")
			drop(sdl.EVENT_DROP_POSITION, "") // the files are not known yet
			drop(sdl.EVENT_DROP_COMPLETE, "")

			a.drag = &fileDrag{window: w, paths: []string{"/own"}}
			for range 2 {
				drop(sdl.EVENT_DROP_BEGIN, "")
				drop(sdl.EVENT_DROP_POSITION, "")
				drop(sdl.EVENT_DROP_POSITION, "")
				drop(sdl.EVENT_DROP_COMPLETE, "")
			}
			drop(sdl.EVENT_DROP_BEGIN, "")
			drop(sdl.EVENT_DROP_POSITION, "")
			drop(sdl.EVENT_DROP_FILE, "/own")
			drop(sdl.EVENT_DROP_COMPLETE, "")
			a.Quit()
			return nil
		})
		own := " 0 30 40 [/own] 1 30 40 [] 2 0 0 []"
		if err == nil && fmt.Sprint(got) != "[0 30 40 [/a b /한] 3 30 40 []"+own+own+" 0 30 40 [/own] 3 30 40 []]" {
			return fmt.Errorf("events %q", got)
		}
		return err
	},
	"requested frames follow the display": func() error {
		draws := 0
		var rate float32
		var elapsed time.Duration
		err := Run(func(a *App) error {
			w, err := openWindow(a, "frames", 300, 200)
			if err != nil {
				return err
			}
			if mode, err := sdl.GetDisplayForWindow(w.native).CurrentDisplayMode(); err == nil {
				rate = mode.RefreshRate
			}
			w.OnDraw(func(*scene.Scene, float64, float64, float64) { draws++; w.RequestFrame() })
			start := time.Now()
			time.AfterFunc(time.Second, func() {
				a.Dispatch(func() {
					elapsed = time.Since(start)
					a.Quit()
				})
			})
			return nil
		})
		limit := frameDrawLimit(rate, elapsed)
		if err == nil && (draws < 20 || draws > limit) {
			return fmt.Errorf("%d draws in %v at %g Hz, want 20 to %d", draws, elapsed, rate, limit)
		}
		return err
	},
	"events reach the window": func() error {
		var widths []float64
		closed := false
		var failed error
		err := Run(func(a *App) error {
			w, err := openWindow(a, "events", 300, 200)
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
		main := threadID()
		var got []int
		var app *App
		err := Run(func(a *App) error {
			app = a
			go func() {
				for i := range 1000 {
					a.Dispatch(func() {
						if threadID() == main {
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
				if _, err := openWindow(a, "", width, 100); err == nil {
					return fmt.Errorf("width %v was accepted", width)
				}
			}
			a.Quit()
			return nil
		})
	},
}

// frameDrawLimit allows 50% above the display's refresh rate. Keep the
// 90 draws per second allowed at 60 Hz for slower and unknown displays.
func frameDrawLimit(rate float32, elapsed time.Duration) int {
	return int(1.5 * float64(max(rate, 60)) * elapsed.Seconds())
}

func TestFrameDrawLimit(t *testing.T) {
	for _, tt := range []struct {
		rate    float32
		elapsed time.Duration
		want    int
	}{
		{0, time.Second, 90},
		{60, time.Second, 90},
		{144, time.Second, 216},
		{144, 1100 * time.Millisecond, 237},
	} {
		if got := frameDrawLimit(tt.rate, tt.elapsed); got != tt.want {
			t.Errorf("limit at %g Hz for %v = %d, want %d", tt.rate, tt.elapsed, got, tt.want)
		}
	}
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
			out, err := cmd.CombinedOutput()
			if name == "interrupt" {
				if !interrupted(cmd.ProcessState) {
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
