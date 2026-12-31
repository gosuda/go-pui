package macos

import "github.com/ebitengine/purego/objc"

const (
	styleFullScreen = 1 << 14

	informationalRequest = 10 // bounces the Dock icon once
)

// fullscreen is what a window's full screen state should be. AppKit animates
// the change and ignores requests until that ends.
type fullscreen struct {
	want     bool
	changing bool
}

func windowStateMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("windowDidBecomeKey:"), Fn: activeChanged},
		{Cmd: sel("windowDidResignKey:"), Fn: activeChanged},
		{Cmd: sel("windowShouldZoom:toFrame:"), Fn: windowShouldZoom},
		{Cmd: sel("windowWillEnterFullScreen:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) { fullscreenStarts(n, true) }},
		{Cmd: sel("windowWillExitFullScreen:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) { fullscreenStarts(n, false) }},
		{Cmd: sel("windowDidEnterFullScreen:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) { fullscreenEnds(n.Send(sel("object")), false) }},
		{Cmd: sel("windowDidExitFullScreen:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) { fullscreenEnds(n.Send(sel("object")), false) }},
		{Cmd: sel("windowDidFailToEnterFullScreen:"), Fn: func(_ objc.ID, _ objc.SEL, window objc.ID) { fullscreenEnds(window, true) }},
		{Cmd: sel("windowDidFailToExitFullScreen:"), Fn: func(_ objc.ID, _ objc.SEL, window objc.ID) { fullscreenEnds(window, true) }},
	}
}

func fullscreenStarts(notification objc.ID, enter bool) {
	if w := current.windows[notification.Send(sel("object"))]; w != nil {
		if !w.full.changing { // the user asked for it
			w.full.want = enter
		}
		w.full.changing = true
		if enter {
			w.keepNormal()
		}
	}
}

func fullscreenEnds(window objc.ID, failed bool) {
	w := current.windows[window]
	if w == nil {
		return
	}
	w.full.changing = false
	if failed {
		w.full.want = w.IsFullscreen()
	}
	w.Refresh()
	w.later(w.updateFullscreen)
}

// later calls fn from the event loop if the window is still open. Some changes
// draw the window or handle events before they return, which must not happen
// inside a callback of the app.
func (w *Window) later(fn func()) {
	current.Dispatch(func() {
		if w.native != 0 {
			fn()
		}
	})
}

// SetTitle changes the title.
func (w *Window) SetTitle(title string) {
	if w.native != 0 {
		w.native.Send(sel("setTitle:"), nsString(title))
	}
}

// SetEdited shows or hides the dot for unsaved changes in the close button.
func (w *Window) SetEdited(edited bool) {
	if w.native != 0 {
		w.native.Send(sel("setDocumentEdited:"), edited)
	}
}

// SetDocumentPath sets the file whose icon the title bar shows, or none if the
// path is empty.
func (w *Window) SetDocumentPath(path string) {
	if w.native == 0 {
		return
	}
	var url objc.ID
	if path != "" {
		url = fileURL(path)
	}
	w.native.Send(sel("setRepresentedURL:"), url)
}

// SetSize changes the size of the content area, in points.
func (w *Window) SetSize(width, height float64) {
	w.later(func() { w.native.Send(sel("setContentSize:"), size{width, height}) })
}

// SetMinSize sets the smallest size of the content area, in points.
func (w *Window) SetMinSize(width, height float64) {
	if w.native != 0 {
		w.native.Send(sel("setContentMinSize:"), size{width, height})
	}
}

// Minimize hides the window in the Dock.
func (w *Window) Minimize() {
	w.later(func() { w.native.Send(sel("miniaturize:"), objc.ID(0)) })
}

// SetMaximized maximizes the window or restores its size.
func (w *Window) SetMaximized(maximized bool) {
	w.later(func() {
		if w.IsMaximized() != maximized {
			w.native.Send(sel("zoom:"), objc.ID(0))
		}
	})
}

// IsMaximized reports whether the window is maximized.
func (w *Window) IsMaximized() bool {
	return w.native != 0 && objc.Send[bool](w.native, sel("isZoomed"))
}

// SetFullscreen starts or ends full screen.
func (w *Window) SetFullscreen(fullscreen bool) {
	w.later(func() {
		w.full.want = fullscreen
		w.updateFullscreen()
	})
}

func (w *Window) updateFullscreen() {
	if !w.full.changing && w.full.want != w.IsFullscreen() {
		w.full.changing = true
		w.native.Send(sel("toggleFullScreen:"), objc.ID(0))
	}
}

// IsFullscreen reports whether the window covers the whole screen.
func (w *Window) IsFullscreen() bool {
	return w.native != 0 && objc.Send[uint](w.native, sel("styleMask"))&styleFullScreen != 0
}

// IsActive reports whether the window has the keyboard.
func (w *Window) IsActive() bool { return w.native != 0 && current.keyWindow() == w }

// OnActiveChange sets the function called when the window may have got or lost
// the keyboard.
func (w *Window) OnActiveChange(fn func()) { w.onActive = fn }

// activeChanged reports the change later, as AppKit also calls it while the app
// opens or closes a window.
func activeChanged(_ objc.ID, _ objc.SEL, notification objc.ID) {
	if w := current.windows[notification.Send(sel("object"))]; w != nil {
		w.later(func() {
			if w.onActive != nil {
				w.onActive()
			}
		})
	}
}

// RequestAttention bounces the Dock icon once if another app is active.
func (w *Window) RequestAttention() {
	w.later(func() {
		if !w.IsActive() {
			current.native.Send(sel("requestUserAttention:"), uint(informationalRequest))
		}
	})
}

// Activate shows the window if it is minimized and brings it to the front.
func (w *Window) Activate() {
	w.later(func() {
		current.native.Send(sel("activateIgnoringOtherApps:"), true)
		w.native.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	})
}
