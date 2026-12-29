// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/focus.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window/focus.rs

package gui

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
	w.keys.clearPending()
	w.native.SetInput(nil) // until the next frame, so that text does not go to the old element
	w.Refresh()
}

// Blur takes the focus away from all elements.
func (w *Window) Blur() { w.Focus(FocusHandle{}) }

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
