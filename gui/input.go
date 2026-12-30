// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/input.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import "github.com/gosuda/go-pui/internal/platform"

// UTF16Range is a range of text in UTF-16 code units, which input methods
// count in.
type UTF16Range struct{ Start, End int }

// InputHandler is a *T that holds text the user can edit. The system calls it
// for typed text, also while an input method composes characters, for example
// Korean or Japanese ones. Pass it to HandleInput. Methods that return a bool
// report whether there is a result.
type InputHandler[T any] interface {
	*T
	// TextForRange returns the text in r, and the range it really covers.
	TextForRange(r UTF16Range, w *Window, cx *Context[T]) (string, UTF16Range, bool)
	SelectedTextRange(w *Window, cx *Context[T]) (UTF16Range, bool)
	// MarkedTextRange returns the text that is still being composed.
	MarkedTextRange(w *Window, cx *Context[T]) (UTF16Range, bool)
	// UnmarkText ends the composition and keeps its text.
	UnmarkText(w *Window, cx *Context[T])
	// ReplaceTextInRange replaces r and ends the composition. A nil range is
	// the marked text, or the selection if there is none.
	ReplaceTextInRange(r *UTF16Range, text string, w *Window, cx *Context[T])
	// ReplaceAndMarkTextInRange is like ReplaceTextInRange, but text is still
	// being composed. Selected is relative to text, and can be nil.
	ReplaceAndMarkTextInRange(r *UTF16Range, text string, selected *UTF16Range, w *Window, cx *Context[T])
	// BoundsForRange returns where r is in the window, so that the input method
	// can show its candidates there. Element is the area given to HandleInput.
	BoundsForRange(r UTF16Range, element Bounds, w *Window, cx *Context[T]) (Bounds, bool)
	// CharacterIndexForPoint returns the UTF-16 index of the character at p.
	CharacterIndexForPoint(p Point, w *Window, cx *Context[T]) (int, bool)
}

// HandleInput sends typed text to e until the next frame if focus has the
// focus. Call it from the PaintFunc that draws the text. Bounds is the area of
// the text.
func HandleInput[T any, V InputHandler[T]](w *Window, focus FocusHandle, bounds Bounds, e Entity[T]) {
	if focus.IsFocused(w) {
		w.native.SetInput(&inputHandler[T, V]{w, bounds, e})
	}
	if w.accessible && focus.id != nil {
		w.keys.addInput(focus, &inputHandler[T, V]{w, bounds, e})
	}
}

// inputHandler connects an entity to the window's input method.
type inputHandler[T any, V InputHandler[T]] struct {
	w      *Window
	bounds Bounds
	entity Entity[T]
}

func (h *inputHandler[T, V]) update(fn func(v V, cx *Context[T])) {
	h.w.app.update(func() {
		h.entity.Update(h.w.app, func(t *T, cx *Context[T]) { fn(V(t), cx) })
	})
}

// AcceptsText is false for keys that are bound or can complete a longer binding,
// so that they reach the binding before the input method.
func (h *inputHandler[T, V]) AcceptsText(e platform.KeyEvent) bool {
	if h.w.keys.pending.keys != nil {
		return false
	}
	actions, _ := h.w.matchKeys([]keystroke{{key: e.Key, char: e.Char, modifiers: Modifiers(e.Modifiers)}})
	return len(actions) == 0
}

func (h *inputHandler[T, V]) SelectedRange() (r platform.Range, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		var selected UTF16Range
		selected, ok = v.SelectedTextRange(h.w, cx)
		r = platform.Range(selected)
	})
	return r, ok
}

func (h *inputHandler[T, V]) MarkedRange() (r platform.Range, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		var marked UTF16Range
		marked, ok = v.MarkedTextRange(h.w, cx)
		r = platform.Range(marked)
	})
	return r, ok
}

func (h *inputHandler[T, V]) Text(r platform.Range) (s string, adjusted platform.Range, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		var actual UTF16Range
		s, actual, ok = v.TextForRange(UTF16Range(r), h.w, cx)
		adjusted = platform.Range(actual)
	})
	return s, adjusted, ok
}

func (h *inputHandler[T, V]) Replace(r *platform.Range, s string) {
	h.update(func(v V, cx *Context[T]) { v.ReplaceTextInRange((*UTF16Range)(r), s, h.w, cx) })
}

func (h *inputHandler[T, V]) Mark(r *platform.Range, s string, selected *platform.Range) {
	h.update(func(v V, cx *Context[T]) {
		v.ReplaceAndMarkTextInRange((*UTF16Range)(r), s, (*UTF16Range)(selected), h.w, cx)
	})
}

func (h *inputHandler[T, V]) Unmark() {
	h.update(func(v V, cx *Context[T]) { v.UnmarkText(h.w, cx) })
}

func (h *inputHandler[T, V]) Bounds(r platform.Range) (x, y, width, height float64, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		var b Bounds
		b, ok = v.BoundsForRange(UTF16Range(r), h.bounds, h.w, cx)
		x, y = float64(b.Origin.X), float64(b.Origin.Y)
		width, height = float64(b.Size.Width), float64(b.Size.Height)
	})
	return x, y, width, height, ok
}

func (h *inputHandler[T, V]) IndexAt(x, y float64) (index int, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		index, ok = v.CharacterIndexForPoint(Point{Pixels(x), Pixels(y)}, h.w, cx)
	})
	return index, ok
}
