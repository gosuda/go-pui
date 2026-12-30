//go:build linux || windows

package desktop

import "github.com/gosuda/go-pui/internal/platform"

// SetMenus does nothing, as there is no menu bar for the whole system.
func (a *App) SetMenus([]platform.Menu, func(w *Window, id int) platform.MenuState, func(w *Window, id int)) {
}
