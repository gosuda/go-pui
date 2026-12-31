package gui

// The system can take a moment to change a window, and may refuse to, so the
// methods that report its state can return the old one until then. The window
// is drawn again once the state has changed.

// SetTitle changes the title of the window.
func (w *Window) SetTitle(title string) { w.native.SetTitle(title) }

// SetEdited marks the window as having unsaved changes, or removes the mark.
// macOS shows a dot in the close button. It has no effect on Linux and Windows.
func (w *Window) SetEdited(edited bool) { w.native.SetEdited(edited) }

// SetDocumentPath tells the system which file the window shows. An empty path
// means none. macOS shows the icon of the file next to the title, which the user
// can drag. It has no effect on Linux and Windows.
func (w *Window) SetDocumentPath(path string) { w.native.SetDocumentPath(path) }

// SetSize changes the size of the content area, but not below
// WindowOptions.MinSize. It does nothing while the window is maximized or in
// full screen.
func (w *Window) SetSize(size Size) {
	size = size.atLeast(w.minSize)
	if size.Width > 0 && size.Height > 0 && !w.IsMaximized() && !w.IsFullscreen() {
		w.native.SetSize(float64(size.Width), float64(size.Height))
	}
}

// Minimize hides the window in the Dock or taskbar. Activate shows it again.
func (w *Window) Minimize() { w.native.Minimize() }

// SetMaximized makes the window fill the screen next to the Dock or taskbar, or
// restores its size. It does nothing while the window is in full screen.
func (w *Window) SetMaximized(maximized bool) {
	if !w.IsFullscreen() {
		w.native.SetMaximized(maximized)
	}
}

// IsMaximized reports whether the window is maximized and not in full screen.
func (w *Window) IsMaximized() bool { return w.native.IsMaximized() && !w.IsFullscreen() }

// SetFullscreen makes the window cover the whole screen, or ends that.
func (w *Window) SetFullscreen(fullscreen bool) { w.native.SetFullscreen(fullscreen) }

// IsFullscreen reports whether the window covers the whole screen.
func (w *Window) IsFullscreen() bool { return w.native.IsFullscreen() }

// Activate brings the window to the front and gives it the keyboard.
func (w *Window) Activate() { w.native.Activate() }

// RequestAttention asks the user to look at the window, without activating it.
// The system decides how: Windows flashes the taskbar button, and macOS bounces
// the Dock icon once if another app is active. It does nothing if the window is
// active.
func (w *Window) RequestAttention() { w.native.RequestAttention() }

// IsActive reports whether the window has the keyboard. The window is drawn
// again after a change, so views can use it for their style.
func (w *Window) IsActive() bool { return w.native.IsActive() }

// OnActiveChange sets the function called after the window has got or lost the
// keyboard, also when it gets it for the first time. Closing the window does not
// call fn.
func (w *Window) OnActiveChange(fn func(active bool)) { w.onActive = fn }

func (w *Window) setActive(active bool) {
	if active == w.active {
		return
	}
	w.active = active
	if w.onActive != nil {
		w.onActive(active)
	}
}

// movesWindow reports whether a press of the left button at p moves the window.
func (w *Window) movesWindow(p Point) bool {
	if w.IsFullscreen() {
		return false
	}
	for _, h := range w.mouse.hitboxes {
		if len(h.mouseDownOut) > 0 { // the press closes a menu first
			return false
		}
	}
	for _, h := range w.mouse.hitAt(p) {
		if h.moveWindow {
			return true
		}
		if len(h.click)+len(h.mouseDown) > 0 || h.interactivity.drag != nil || h.focus.id != nil {
			return false
		}
	}
	return false
}

// atLeast returns s with each side at least as long as that of min.
func (s Size) atLeast(min Size) Size {
	return Size{Width: max(s.Width, min.Width), Height: max(s.Height, min.Height)}
}
