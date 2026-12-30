package gui

// DarkMode reports whether the system asks apps to look dark. All windows are
// drawn again when it changes.
func (cx *App) DarkMode() bool { return cx.dark }

// OnDarkModeChange calls fn when DarkMode changes, before the windows are drawn
// again.
func (cx *App) OnDarkModeChange(fn func(dark bool, cx *App)) {
	cx.onDark = append(cx.onDark, fn)
}

func (cx *App) setDarkMode(dark bool) {
	if dark == cx.dark {
		return
	}
	cx.dark = dark
	for _, w := range cx.windows {
		w.Refresh()
	}
	for _, fn := range cx.onDark {
		fn(dark, cx)
	}
}
