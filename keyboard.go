// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/interactive.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/focus.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window/focus.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs

package gpui

import (
	"slices"

	"github.com/gosuda/go-pui/internal/macos"
)

// KeyDownEvent is a press of a key.
type KeyDownEvent struct {
	// Key is what the key types without modifiers, or a name such as "enter",
	// "space", "backspace", "left" or "f1".
	Key       string
	Char      string // what the key types, or empty
	Modifiers Modifiers
	Held      bool // a repeat of a key that is held down
}

// KeyUpEvent is the release of a key.
type KeyUpEvent struct {
	Key       string
	Modifiers Modifiers
}

// ModifiersChangedEvent is a press or release of a modifier key.
type ModifiersChangedEvent struct {
	Modifiers Modifiers
	CapsLock  bool
}

// FocusHandle identifies an element that can have the keyboard focus. Create
// one with App.FocusHandle, keep it in the view's state, and pass it to
// TrackFocus each time the view renders.
type FocusHandle struct{ id *focusID }

type focusID struct{ _ byte } // not empty, so that each has its own address

// FocusHandle returns a new handle.
func (cx *App) FocusHandle() FocusHandle { return FocusHandle{new(focusID)} }

// IsFocused reports whether the handle has the focus in w.
func (h FocusHandle) IsFocused(w *Window) bool { return h.id != nil && w.keys.focus == h }

// Focus moves the keyboard focus to the element that tracks h.
func (w *Window) Focus(h FocusHandle) {
	if w.keys.focus == h {
		return
	}
	w.keys.focus = h
	w.keys.generation++
	w.native.SetInput(nil) // until the next frame, so that text does not go to the old element
	w.Refresh()
}

// Blur takes the focus away from all elements.
func (w *Window) Blur() { w.Focus(FocusHandle{}) }

// PreventDefault keeps the current event from having its usual effect: a mouse
// press does not move the focus, and a key does not click the focused element.
func (w *Window) PreventDefault() { w.prevented = true }

// TrackFocus lets the element have the focus of h. Pressing a mouse button on
// it moves the focus there. If it has an OnClick function, Enter and Space
// click it while it has the focus.
func (d *DivElement) TrackFocus(h FocusHandle) *DivElement {
	d.interactivity.focus = h
	return d
}

// FocusStyle changes the element's style while it has the focus.
func (d *DivElement) FocusStyle(style func(d *DivElement)) *DivElement {
	d.interactivity.focusStyle = append(d.interactivity.focusStyle, style)
	return d
}

// FocusVisible changes the element's style while it has the focus and the
// last input came from the keyboard. It applies after FocusStyle.
func (d *DivElement) FocusVisible(style func(d *DivElement)) *DivElement {
	d.interactivity.focusVisible = append(d.interactivity.focusVisible, style)
	return d
}

// OnKeyDown calls fn when a key is pressed while the element or one inside it
// has the focus. The focused element handles the event first. Without a focus,
// only the root element gets it.
func (d *DivElement) OnKeyDown(fn func(e KeyDownEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.keyDown = append(d.interactivity.keyDown, fn)
	return d
}

// OnKeyUp is like OnKeyDown for the release of a key.
func (d *DivElement) OnKeyUp(fn func(e KeyUpEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.keyUp = append(d.interactivity.keyUp, fn)
	return d
}

// OnModifiersChanged is like OnKeyDown for modifier keys.
func (d *DivElement) OnModifiersChanged(fn func(e ModifiersChangedEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.modifiersChanged = append(d.interactivity.modifiersChanged, fn)
	return d
}

// keyNode is an element of the last frame.
type keyNode struct {
	*interactivity
	parent int // index of the node around it, or -1
}

// keyState is a window's keyboard input.
type keyState struct {
	focus      FocusHandle
	generation int  // counts changes of focus
	last       bool // the last input came from the keyboard

	nodes  []keyNode
	parent int // while painting, the index of the node around the next one

	pressed   bool // Enter or Space went down on the focused element
	pressedAt int  // generation of that press
}

func (k *keyState) reset() { k.nodes, k.parent = nil, -1 }

// inside calls paint, which draws the content of an element.
func (k *keyState) inside(i *interactivity, paint func()) {
	parent := k.parent
	k.nodes = append(k.nodes, keyNode{i, parent})
	k.parent = len(k.nodes) - 1
	paint()
	k.parent = parent
}

// path returns the elements that get key events, from the focused one to the root.
func (k *keyState) path() []*interactivity {
	if len(k.nodes) == 0 {
		return nil
	}
	at := 0
	for i, n := range slices.Backward(k.nodes) {
		if k.focus.id != nil && n.focus == k.focus {
			at = i
			break
		}
	}
	var path []*interactivity
	for ; at >= 0; at = k.nodes[at].parent {
		path = append(path, k.nodes[at].interactivity)
	}
	return path
}

// handleKey sends an event to the focused element and those around it, and
// reports whether a listener stopped it.
func (w *Window) handleKey(e macos.KeyEvent) bool {
	k := &w.keys
	w.app.stopped, w.prevented = false, false
	path, generation := k.path(), k.generation
	modifiers := Modifiers(e.Modifiers)
	activates := (e.Key == "enter" || e.Key == "space") && modifiers == Modifiers{}

	switch e.Kind {
	case macos.KeyDown:
		if !k.last {
			k.last = true
			w.Refresh()
		}
		event := KeyDownEvent{Key: e.Key, Char: e.Char, Modifiers: modifiers, Held: e.Held}
		sendKey(w, path, func(i *interactivity) []func(KeyDownEvent, *Window, *App) { return i.keyDown }, event)
		// A repeat belongs to the press that started it, which may have been on
		// another element.
		if !activates || !e.Held {
			k.pressed, k.pressedAt = activates && !w.prevented, generation
		}
	case macos.KeyUp:
		pressed := k.pressed && activates
		k.pressed = false
		sendKey(w, path, func(i *interactivity) []func(KeyUpEvent, *Window, *App) { return i.keyUp }, KeyUpEvent{Key: e.Key, Modifiers: modifiers})
		if pressed && !w.prevented && !w.closed && k.pressedAt == k.generation && path != nil && path[0].focus.IsFocused(w) {
			for _, fn := range path[0].click {
				if w.closed {
					break
				}
				fn(ClickEvent{Keyboard: true}, w, w.app)
			}
		}
	case macos.ModifiersChanged:
		event := ModifiersChangedEvent{Modifiers: modifiers, CapsLock: e.CapsLock}
		sendKey(w, path, func(i *interactivity) []func(ModifiersChangedEvent, *Window, *App) { return i.modifiersChanged }, event)
	}
	return w.app.stopped
}

// sendKey calls the listeners along path until one stops the event or closes
// the window.
func sendKey[E any](w *Window, path []*interactivity, listeners func(*interactivity) []func(E, *Window, *App), event E) {
	for _, i := range path {
		for _, fn := range listeners(i) {
			fn(event, w, w.app)
			if w.app.stopped || w.closed {
				return
			}
		}
	}
}
