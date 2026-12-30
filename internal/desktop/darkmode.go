//go:build linux || windows

package desktop

import "github.com/Zyko0/go-sdl3/sdl"

// DarkMode reports whether the system asks apps to look dark. It is false if
// the system does not say.
func (a *App) DarkMode() bool { return sdl.GetSystemTheme() == sdl.SYSTEM_THEME_DARK }

// OnDarkModeChange sets the function that is called when DarkMode may have
// changed.
func (a *App) OnDarkModeChange(fn func()) { a.onDarkMode = fn }
