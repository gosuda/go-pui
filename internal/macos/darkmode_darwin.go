package macos

import "github.com/ebitengine/purego/objc"

// DarkMode reports whether the app looks dark.
func (a *App) DarkMode() bool {
	appearance := a.native.Send(sel("effectiveAppearance"))
	if appearance == 0 {
		return false
	}
	// There are more, such as those with high contrast. AppKit says which of
	// the two they are like.
	names := class("NSMutableArray").Send(sel("array"))
	names.Send(sel("addObject:"), nsString("NSAppearanceNameAqua"))
	names.Send(sel("addObject:"), nsString("NSAppearanceNameDarkAqua"))
	best := appearance.Send(sel("bestMatchFromAppearancesWithNames:"), names)
	return best != 0 && goString(best) == "NSAppearanceNameDarkAqua"
}

// OnDarkModeChange sets the function that is called when DarkMode may have
// changed.
func (a *App) OnDarkModeChange(fn func()) {
	if a.onDarkMode == nil {
		a.native.Send(sel("addObserver:forKeyPath:options:context:"), a.delegate, nsString("effectiveAppearance"), uint(0), uintptr(0))
	}
	a.onDarkMode = fn
}

// observeValue gets the changes of effectiveAppearance, the only value observed.
func observeValue(_ objc.ID, _ objc.SEL, _, _, _ objc.ID, _ uintptr) { current.onDarkMode() }
