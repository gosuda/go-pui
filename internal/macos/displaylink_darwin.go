package macos

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// commonModes returns NSRunLoopCommonModes. A run loop does not treat another
// string with the same text as the common modes, so the link would never fire.
var commonModes = sync.OnceValues(func() (objc.ID, error) {
	address, err := purego.Dlsym(purego.RTLD_DEFAULT, "NSRunLoopCommonModes")
	if err != nil {
		return 0, fmt.Errorf("find the run loop modes: %w", err)
	}
	return **(**objc.ID)(unsafe.Pointer(&address)), nil
})

// RequestFrame requests a new frame at the next refresh of the display. Unlike
// Refresh, it can be called while the window is drawn. Requests are combined.
func (w *Window) RequestFrame() {
	if w.native == 0 || w.frameRequested {
		return
	}
	w.frameRequested = true
	if w.displayLink == 0 {
		w.startDisplayLink()
		return
	}
	w.displayLink.Send(sel("setPaused:"), false)
}

func (w *Window) startDisplayLink() {
	create := sel("displayLinkWithTarget:selector:")
	modes, err := commonModes()
	if err != nil || !objc.Send[bool](w.view, sel("respondsToSelector:"), create) {
		// Before macOS 14, run at a fixed rate.
		w.view.Send(sel("performSelector:withObject:afterDelay:"), sel("displayLinkFired:"), objc.ID(0), 1.0/60)
		return
	}
	// The link follows the window to other displays and rests while it is hidden.
	w.displayLink = w.view.Send(create, w.view, sel("displayLinkFired:")).Send(sel("retain"))
	loop := class("NSRunLoop").Send(sel("mainRunLoop"))
	// The common modes include resizing the window.
	w.displayLink.Send(sel("addToRunLoop:forMode:"), loop, modes)
}

// stopDisplayLink also releases the view, which the link retains.
func (w *Window) stopDisplayLink() {
	if w.displayLink != 0 {
		w.displayLink.Send(sel("invalidate"))
		w.displayLink.Send(sel("release"))
		w.displayLink = 0
	}
}

func displayLinkFired(view objc.ID, _ objc.SEL, _ objc.ID) {
	w := current.views[view]
	if w == nil {
		return
	}
	if w.frameRequested {
		w.frameRequested = false
		w.Refresh()
	} else {
		w.displayLink.Send(sel("setPaused:"), true)
	}
}

// ReduceMotion reports whether the user has asked the system for less motion.
func (a *App) ReduceMotion() bool {
	return objc.Send[bool](class("NSWorkspace").Send(sel("sharedWorkspace")), sel("accessibilityDisplayShouldReduceMotion"))
}
