package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestReachable(t *testing.T) {
	screens := []Display{
		{WorkArea: Bounds{Point{0, 25}, Size{1000, 700}}, Scale: 1},
		{WorkArea: Bounds{Point{-800, 0}, Size{800, 600}}, Scale: 2},
	}
	size := Size{300, 200}
	for _, tt := range []struct {
		name     string
		p        Point
		displays []Display
		want     bool
	}{
		{"inside", Point{100, 100}, screens, true},
		{"other screen", Point{-500, 100}, screens, true},
		{"partly right", Point{950, 100}, screens, true},
		{"mostly right", Point{951, 100}, screens, false},
		{"partly left of the only screen", Point{-250, 100}, screens[:1], true},
		{"mostly left of the only screen", Point{-251, 100}, screens[:1], false},
		{"scaled width", Point{-1350, 100}, screens, true},
		{"above", Point{100, 24}, screens, false},
		{"bottom", Point{100, 675}, screens, true},
		{"below", Point{100, 676}, screens, false},
		{"no screens", Point{100, 100}, nil, false},
	} {
		if got := reachable(tt.p, size, tt.displays); got != tt.want {
			t.Errorf("%s: reachable = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func near(a, b WindowState) bool {
	close := func(a, b Pixels) bool { return math.Abs(float64(a-b)) <= 1 }
	return close(a.Position.X, b.Position.X) && close(a.Position.Y, b.Position.Y) &&
		close(a.Size.Width, b.Size.Width) && close(a.Size.Height, b.Size.Height) &&
		a.Maximized == b.Maximized && a.Fullscreen == b.Fullscreen
}

// restoreScenario saves the state of windows and opens them again.
func restoreScenario() error {
	if runtime.GOOS == "linux" { // X11 needs a window manager to maximize windows
		manager := exec.Command("openbox")
		if err := manager.Start(); err != nil {
			return err
		}
		defer func() { _ = manager.Process.Kill(); _ = manager.Wait() }()
		// A window that opens while the manager starts may never be shown.
		ready := false
		for range 100 {
			if ready = exec.Command("xdotool", "get_num_desktops").Run() == nil; ready {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !ready {
			return errors.New("openbox did not start")
		}
	}
	var failed error
	fail := func(format string, args ...any) { failed = errors.Join(failed, fmt.Errorf(format, args...)) }
	err := Run(func(cx *App) error {
		var sizes []Size
		open := func(options WindowOptions) *Window {
			w, err := OpenWindow(cx, options, func(*Context[plainView]) *plainView { return &plainView{sizes: &sizes} })
			if err != nil {
				fail("open: %w", err)
				return nil
			}
			return w
		}
		displays := cx.Displays()
		primary := 0
		for _, d := range displays {
			if d.Primary {
				primary++
			}
			if d.WorkArea.Size.Width <= 0 || d.WorkArea.Size.Height > d.Bounds.Size.Height || d.Scale < 1 {
				fail("display %+v", d)
			}
		}
		if primary != 1 {
			fail("%d primary displays of %d", primary, len(displays))
			return failed
		}
		origin := displays[0].WorkArea.Origin
		want := WindowState{Position: Point{origin.X + 60, origin.Y + 70}, Size: Size{240, 160}}
		plain := open(WindowOptions{Restore: &want})
		lost := want
		lost.Position = Point{90000, 90000}
		centered := open(WindowOptions{Restore: &lost})
		small := open(WindowOptions{Restore: &want, MinSize: Size{300, 100}})
		empty := open(WindowOptions{Restore: &WindowState{}, Size: Size{220, 110}})
		large := want
		large.Maximized = true
		maximized := open(WindowOptions{Restore: &large})
		if failed != nil {
			return failed
		}
		time.AfterFunc(1500*time.Millisecond, func() {
			cx.Dispatch(func() {
				if got := plain.State(); !near(got, want) {
					fail("restored %+v, want %+v", got, want)
				}
				got := centered.State()
				if got.Size != want.Size || !slices.ContainsFunc(displays, func(d Display) bool {
					middle := d.WorkArea.Origin.X + d.WorkArea.Size.Width/2
					return math.Abs(float64(got.Position.X+got.Size.Width/2-middle)) <= 20
				}) {
					fail("a window of a lost screen is at %+v", got)
				}
				if got := small.State().Size; got != (Size{300, 160}) {
					fail("size %v with a minimum", got)
				}
				if got := empty.State().Size; got != (Size{220, 110}) {
					fail("size %v from an empty state", got)
				}
				if got := maximized.State(); !near(got, large) {
					fail("maximized %+v, want %+v", got, large)
				}
				maximized.SetMaximized(false)
				plain.SetSize(Size{260, 170})
			})
		})
		time.AfterFunc(2500*time.Millisecond, func() { cx.Dispatch(func() { plain.SetMaximized(true) }) })
		time.AfterFunc(4*time.Second, func() {
			cx.Dispatch(func() {
				if got := maximized.State(); !near(got, want) {
					fail("no longer maximized %+v, want %+v", got, want)
				}
				if got := plain.State(); !got.Maximized || got.Size != (Size{260, 170}) {
					fail("maximized after a new size: %+v", got)
				}
				before := maximized.State()
				maximized.Close()
				data, err := json.Marshal(maximized.State())
				var after WindowState
				if err = errors.Join(err, json.Unmarshal(data, &after)); err != nil || after != before {
					fail("closed %+v, want %+v (%v)", after, before, err)
				}
				cx.Quit()
			})
		})
		return nil
	})
	return errors.Join(err, failed)
}

func TestWindowsAreRestored(t *testing.T) { runScenario(t, "restore") }
