//go:build linux || windows

package desktop

import (
	"errors"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

func init() {
	scenarios["a change of the system's theme is reported"] = func() error {
		called := false
		err := Run(func(a *App) error {
			a.OnDarkModeChange(func() {
				called = true
				a.Quit()
			})
			time.AfterFunc(5*time.Second, func() { a.Dispatch(a.Quit) })
			return sdl.PushEvent(&sdl.Event{Type: sdl.EVENT_SYSTEM_THEME_CHANGED})
		})
		if err == nil && !called {
			return errors.New("the function was not called")
		}
		return err
	}
}
