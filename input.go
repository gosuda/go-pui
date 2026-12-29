// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/input.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/text_system/line.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gpui

import (
	"github.com/gosuda/go-pui/internal/macos"
	"github.com/gosuda/go-pui/internal/text"
)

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

func (h *inputHandler[T, V]) AcceptsText() bool { return true }

func (h *inputHandler[T, V]) SelectedRange() (r macos.Range, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		var selected UTF16Range
		selected, ok = v.SelectedTextRange(h.w, cx)
		r = macos.Range(selected)
	})
	return r, ok
}

func (h *inputHandler[T, V]) MarkedRange() (r macos.Range, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		var marked UTF16Range
		marked, ok = v.MarkedTextRange(h.w, cx)
		r = macos.Range(marked)
	})
	return r, ok
}

func (h *inputHandler[T, V]) Text(r macos.Range) (s string, adjusted macos.Range, ok bool) {
	h.update(func(v V, cx *Context[T]) {
		var actual UTF16Range
		s, actual, ok = v.TextForRange(UTF16Range(r), h.w, cx)
		adjusted = macos.Range(actual)
	})
	return s, adjusted, ok
}

func (h *inputHandler[T, V]) Replace(r *macos.Range, s string) {
	h.update(func(v V, cx *Context[T]) { v.ReplaceTextInRange((*UTF16Range)(r), s, h.w, cx) })
}

func (h *inputHandler[T, V]) Mark(r *macos.Range, s string, selected *macos.Range) {
	h.update(func(v V, cx *Context[T]) {
		v.ReplaceAndMarkTextInRange((*UTF16Range)(r), s, (*UTF16Range)(selected), h.w, cx)
	})
}

func (h *inputHandler[T, V]) Unmark() {
	h.update(func(v V, cx *Context[T]) { v.UnmarkText(h.w, cx) })
}

func (h *inputHandler[T, V]) Bounds(r macos.Range) (x, y, width, height float64, ok bool) {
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

// ShapedLine is a line of text that is ready to draw. Indexes are byte offsets.
type ShapedLine struct {
	text   string
	line   *text.Line
	system textSystem
	font   text.Font
	size   float32
}

// ShapeLine prepares s, which has no line breaks, in the text style of the
// elements around the canvas.
func (c *Canvas) ShapeLine(s string) *ShapedLine {
	return (&ShapedLine{system: c.text, font: c.style.font, size: float32(c.style.size)}).WithText(s)
}

// WithText returns a line that shows s in the style of l. Unlike ShapeLine, it
// also works between frames, when an input method asks for BoundsForRange.
func (l *ShapedLine) WithText(s string) *ShapedLine {
	changed := *l
	changed.text, changed.line = s, l.system.Shape(s, l.font, l.size)
	return &changed
}

// Text returns the text of the line.
func (l *ShapedLine) Text() string { return l.text }

// LineHeight returns the height of a row of text in the current style.
func (c *Canvas) LineHeight() Pixels { return Pixels(c.style.rowHeight()) }

// TextColor returns the color of text in the current style.
func (c *Canvas) TextColor() Color { return c.style.color }

// PaintLine draws l in a row of LineHeight whose top left corner is origin.
func (c *Canvas) PaintLine(l *ShapedLine, origin Point, color Color) {
	origin.Y += Pixels(l.line.Baseline(c.style.rowHeight()))
	c.paintRow(origin, text.Row{Runs: l.line.Runs, Width: l.line.Width}, color)
}

// Width returns the width of the line.
func (l *ShapedLine) Width() Pixels { return Pixels(l.line.Width) }

// XForIndex returns where the character at index starts, or the end of the
// line if there is none.
func (l *ShapedLine) XForIndex(index int) Pixels { return Pixels(l.line.XForIndex(index)) }

// IndexForX returns the index of the character at x. There is none past the end
// of the line.
func (l *ShapedLine) IndexForX(x Pixels) (int, bool) { return l.line.IndexForX(float32(x)) }

// ClosestIndexForX returns the character boundary closest to x.
func (l *ShapedLine) ClosestIndexForX(x Pixels) int {
	return l.line.ClosestIndexForX(l.text, float32(x))
}
