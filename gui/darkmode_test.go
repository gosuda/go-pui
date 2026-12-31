package gui

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestDarkModeChanges(t *testing.T) {
	cx := &App{}
	var log []string
	for _, name := range []string{"a", "b"} {
		cx.OnDarkModeChange(func(dark bool, got *App) {
			if got != cx || got.DarkMode() != dark {
				t.Error("the function does not get the app with the new setting")
			}
			log = append(log, fmt.Sprint(name, " ", dark))
		})
	}
	for _, dark := range []bool{false, true, true, false} {
		cx.setDarkMode(dark)
	}
	expectLog(t, log, "a true", "b true", "a false", "b false")
}

func TestPromptFollowsDarkMode(t *testing.T) {
	m, _ := promptTest()
	m.ask("ask", saveButtons...)
	for _, dark := range []bool{false, true} {
		m.w.app.dark = dark
		m.draw()
		_, light := m.hasQuad(lightPrompt.panel)
		_, night := m.hasQuad(darkPrompt.panel)
		if light == dark || night != dark {
			t.Errorf("dark %v: light panel %v, dark panel %v", dark, light, night)
		}
	}
}

// darkModeScenario checks that the app starts with the system's setting, and
// draws its windows again after a change.
func darkModeScenario() error {
	var sizes []Size // one for each frame
	before, after := 0, 0
	err := Run(func(cx *App) error {
		if cx.DarkMode() != cx.native.DarkMode() {
			return errors.New("the app does not start with the system's setting")
		}
		_, err := OpenWindow(cx, WindowOptions{Size: Size{200, 100}}, func(*Context[plainView]) *plainView {
			return &plainView{sizes: &sizes}
		})
		if err != nil {
			return err
		}
		// Slow machines may need long for a frame.
		deadline := time.Now().Add(10 * time.Second)
		var wait func()
		wait = func() {
			after = len(sizes)
			if before == 0 && after > 0 {
				before = after
				cx.setDarkMode(!cx.dark)
			} else if before > 0 && after > before || time.Now().After(deadline) {
				cx.Quit()
				return
			}
			time.AfterFunc(20*time.Millisecond, func() { cx.Dispatch(wait) })
		}
		time.AfterFunc(700*time.Millisecond, func() { cx.Dispatch(wait) })
		return nil
	})
	if err == nil && (before == 0 || after == before) {
		return fmt.Errorf("%d frames before the change, %d after", before, after)
	}
	return err
}

func TestDarkModeInAWindow(t *testing.T) { runScenario(t, "dark mode") }
