package macos

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"testing"
	"time"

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
