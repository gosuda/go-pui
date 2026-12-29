// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/events.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import "github.com/ebitengine/purego/objc"

// MouseKind says what a MouseEvent reports.
type MouseKind int

const (
	MouseDown MouseKind = iota
	MouseUp
	MouseMove
	MouseExit // the pointer left the window
	MouseScroll
)

// MouseEvent is a mouse event in a window.
type MouseEvent struct {
	Kind   MouseKind
	X, Y   float64 // in points from the top left of the content area
	Button int     // AppKit's number, or -1 if a move has no button pressed
	Clicks int     // 2 for a double click; only set for MouseDown and MouseUp

	// Only set for MouseScroll. Positive values scroll right and down.
	ScrollX, ScrollY float64
	Lines            bool // they count lines instead of points

	Modifiers
}

// Modifiers are the modifier keys that are held down. Platform is Command.
type Modifiers struct{ Control, Alt, Shift, Platform, Function bool }

func newModifiers(flags uint) Modifiers {
	return Modifiers{
		Control:  flags&modifierControl != 0,
		Alt:      flags&modifierOption != 0,
		Shift:    flags&modifierShift != 0,
		Platform: flags&modifierCommand != 0,
		Function: flags&modifierFunction != 0,
	}
}

const (
	eventLeftMouseDown     = 1
	eventLeftMouseUp       = 2
	eventRightMouseDown    = 3
	eventRightMouseUp      = 4
	eventMouseMoved        = 5
	eventLeftMouseDragged  = 6
	eventRightMouseDragged = 7
	eventMouseExited       = 9
	eventScrollWheel       = 22
	eventOtherMouseDown    = 25
	eventOtherMouseUp      = 26
	eventOtherMouseDragged = 27

	modifierShift    = 1 << 17
	modifierControl  = 1 << 18
	modifierOption   = 1 << 19
	modifierCommand  = 1 << 20
	modifierFunction = 1 << 23

	trackingMouseEnteredAndExited = 1 << 0
	trackingMouseMoved            = 1 << 1
	// Visible windows respond to hover without being focused.
	trackingActiveAlways  = 1 << 7
	trackingInVisibleRect = 1 << 9
)

// mouseSelectors are the NSView methods that mouseEvent implements.
var mouseSelectors = []string{
	"mouseDown:", "mouseUp:", "mouseMoved:", "mouseDragged:", "mouseExited:",
	"rightMouseDown:", "rightMouseUp:", "rightMouseDragged:",
	"otherMouseDown:", "otherMouseUp:", "otherMouseDragged:",
	"scrollWheel:",
}

func addTrackingArea(view objc.ID) {
	area := class("NSTrackingArea").Send(sel("alloc")).Send(
		sel("initWithRect:options:owner:userInfo:"),
		rect{},
		uint(trackingMouseEnteredAndExited|trackingMouseMoved|trackingActiveAlways|trackingInVisibleRect),
		view,
		objc.ID(0),
	)
	view.Send(sel("addTrackingArea:"), area)
	area.Send(sel("release")) // the view retains it
}

// OnMouse sets the function that receives the window's mouse events.
func (w *Window) OnMouse(fn func(MouseEvent)) { w.onMouse = fn }

// acceptsFirstMouse makes the click that activates the window also reach it.
func acceptsFirstMouse(_ objc.ID, _ objc.SEL, _ objc.ID) bool { return true }

func mouseEvent(view objc.ID, _ objc.SEL, native objc.ID) {
	w := current.views[view]
	if w == nil {
		return
	}
	height := objc.Send[rect](view, sel("bounds")).Size.Height
	e, ok := newMouseEvent(native, height)
	if !ok {
		return
	}
	if e.Kind == MouseDown {
		w.endComposition(native)
	}
	if w.onMouse != nil {
		w.onMouse(e)
	}
}

// endComposition ends a composition when a click is not meant for the input
// method. Otherwise the next key would insert its text again somewhere else.
func (w *Window) endComposition(click objc.ID) {
	if w.interpret(click) || w.input == nil {
		return
	}
	if _, composing := w.input.MarkedRange(); !composing {
		return
	}
	// The input method can still commit text, which replaces the marked text.
	w.view.Send(sel("inputContext")).Send(sel("discardMarkedText"))
	if w.input != nil {
		w.input.Unmark()
	}
}

func newMouseEvent(native objc.ID, height float64) (MouseEvent, bool) {
	position := objc.Send[point](native, sel("locationInWindow"))
	flags := objc.Send[uint](native, sel("modifierFlags"))
	e := MouseEvent{
		X:         position.X,
		Y:         height - position.Y, // AppKit measures from the bottom
		Button:    -1,
		Modifiers: newModifiers(flags),
	}
	switch objc.Send[uint](native, sel("type")) {
	case eventLeftMouseDown, eventRightMouseDown, eventOtherMouseDown:
		e.Kind = MouseDown
	case eventLeftMouseUp, eventRightMouseUp, eventOtherMouseUp:
		e.Kind = MouseUp
	case eventLeftMouseDragged, eventRightMouseDragged, eventOtherMouseDragged:
		e.Kind = MouseMove
		e.Button = objc.Send[int](native, sel("buttonNumber"))
		return e, true
	case eventMouseMoved:
		e.Kind = MouseMove
		return e, true
	case eventMouseExited:
		e.Kind = MouseExit
		return e, true
	case eventScrollWheel:
		e.Kind = MouseScroll
		// AppKit reports how the content moves, which is the other way.
		e.ScrollX = -objc.Send[float64](native, sel("scrollingDeltaX"))
		e.ScrollY = -objc.Send[float64](native, sel("scrollingDeltaY"))
		e.Lines = !objc.Send[bool](native, sel("hasPreciseScrollingDeltas"))
		// A trackpad also reports when fingers touch or leave it.
		return e, e.ScrollX != 0 || e.ScrollY != 0
	default:
		return MouseEvent{}, false
	}
	e.Button = objc.Send[int](native, sel("buttonNumber"))
	e.Clicks = objc.Send[int](native, sel("clickCount"))
	// A control-click is a right click on macOS.
	if e.Button == 0 && e.Control {
		e.Button, e.Control, e.Clicks = 1, false, 1
	}
	return e, true
}
