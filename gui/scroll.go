// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/interactive.rs

package gui

import "github.com/gosuda/go-pui/internal/layout"

// ScrollHandle reads and changes the scroll position of an element. Keep one in
// the view's state and pass its address to TrackScroll each time the view
// renders. The zero value is ready to use.
//
// Changes show in the next frame, so call Context.Notify after making them.
type ScrollHandle struct {
	// In float64, because a long list is taller than float32 can count exactly.
	offset, max layout.Point[float64]
	item        int // one more than the index of the child to reveal, or 0
	bottom      bool

	// From the last frame.
	x, y bool // the axes that scroll
	line Pixels

	barX, barY scrollbar
}

// Offset returns how far the content is scrolled to the right and down.
func (h *ScrollHandle) Offset() Point { return Point{Pixels(h.offset.X), Pixels(h.offset.Y)} }

// MaxOffset returns the largest offset in the last frame.
func (h *ScrollHandle) MaxOffset() Point { return Point{Pixels(h.max.X), Pixels(h.max.Y)} }

// ScrollTo changes the offset. The next frame limits it to the content.
func (h *ScrollHandle) ScrollTo(offset Point) {
	h.offset = layout.Point[float64]{X: float64(offset.X), Y: float64(offset.Y)}
	h.item, h.bottom = 0, false
}

// ScrollToItem scrolls as little as needed to show the child, or the row of a
// UniformList, with the given index. One that does not fit is shown from its
// start.
func (h *ScrollHandle) ScrollToItem(index int) { h.item, h.bottom = index+1, false }

// ScrollToBottom scrolls to the end of the content of the next frame.
func (h *ScrollHandle) ScrollToBottom() { h.item, h.bottom = 0, true }

// OverflowScroll clips the children to the element and lets the user scroll
// them in both directions. The window keeps the position while the element is
// shown; use TrackScroll to control it or to keep it longer.
func (d *DivElement) OverflowScroll() *DivElement {
	d.layout.Overflow = layout.Point[layout.Overflow]{X: layout.Scroll, Y: layout.Scroll}
	return d
}

// OverflowXScroll is like OverflowScroll, but only scrolls horizontally. It
// clips the children in both directions.
func (d *DivElement) OverflowXScroll() *DivElement {
	d.layout.Overflow.X = layout.Scroll
	if d.layout.Overflow.Y == layout.Visible {
		d.layout.Overflow.Y = layout.Hidden
	}
	return d
}

// OverflowYScroll is like OverflowScroll, but only scrolls vertically. It clips
// the children in both directions.
func (d *DivElement) OverflowYScroll() *DivElement {
	d.layout.Overflow.Y = layout.Scroll
	if d.layout.Overflow.X == layout.Visible {
		d.layout.Overflow.X = layout.Hidden
	}
	return d
}

// TrackScroll keeps the scroll position of the element in h. The element also
// needs one of the scrolling Overflow methods. Use a handle for one element.
func (d *DivElement) TrackScroll(h *ScrollHandle) *DivElement {
	d.interactivity.scroll = h
	return d
}

// ScrollWheelEvent is a turn of the mouse wheel or a scroll on a trackpad. The
// events that start and end a scroll on a trackpad can have no Delta.
type ScrollWheelEvent struct {
	Position  Point // in the window
	Delta     Point // positive to scroll right and down
	Lines     bool  // Delta counts lines instead of pixels
	Phase     GesturePhase
	Modifiers Modifiers
}

// OnScrollWheel calls fn when the user scrolls over the element, before the
// element itself scrolls. Window.PreventDefault stops the scrolling.
func (d *DivElement) OnScrollWheel(fn func(e ScrollWheelEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.scrollWheel = append(d.interactivity.scrollWheel, fn)
	return d
}

// scrollHandle returns the element's handle for this frame, or nil if the
// element does not scroll.
func (d *DivElement) scrollHandle(w *Window, key elementKey, style *textStyle) *ScrollHandle {
	x, y := d.layout.Overflow.X == layout.Scroll, d.layout.Overflow.Y == layout.Scroll
	if !x && !y {
		return nil
	}
	h := d.interactivity.scroll
	if h == nil && w != nil {
		h = w.mouse.scrolled[key]
	}
	if h == nil {
		h = new(ScrollHandle)
		if w != nil {
			if w.mouse.scrolled == nil {
				w.mouse.scrolled = make(map[elementKey]*ScrollHandle)
			}
			w.mouse.scrolled[key] = h
		}
	}
	h.x, h.y, h.line = x, y, Pixels(style.rowHeight())
	return h
}

// place applies the pending changes, limits the offset to the content of b and
// returns it in whole device pixels, so that scrolled content stays sharp.
func (h *ScrollHandle) place(tree *layout.Tree, b box, scale float64) layout.Point[float64] {
	l, content := tree.Layout(b.node), tree.ContentSize(b.node)
	width, height := float64(content.Width), float64(content.Height)
	left, right := l.Border.Left+l.Padding.Left, l.Border.Right+l.Padding.Right
	top, bottom := l.Border.Top+l.Padding.Top, l.Border.Bottom+l.Padding.Bottom
	i := h.item - 1
	if len(b.children) > 0 && b.children[0].rows != nil {
		rows, width := b.children[0].rows, tree.Layout(b.children[0].node).Size.Width
		if rows.state != nil {
			height = float64(top) + rows.place(width, scale, float64(top), float64(bottom), float64(l.Size.Height)) + float64(bottom)
		} else {
			row := float64(rows.measure(layout.Definite(width)).Height)
			height = float64(top) + float64(rows.count)*row + float64(bottom)
			if i >= 0 && i < rows.count {
				h.offset.Y = reveal(h.offset.Y, scale, float64(top)+float64(i)*row, row, top, l.Size.Height-bottom)
			}
		}
	} else if i >= 0 && i < len(b.children) {
		item := tree.Layout(b.children[i].node)
		h.offset.X = reveal(h.offset.X, scale, float64(item.Location.X), float64(item.Size.Width), left, l.Size.Width-right)
		h.offset.Y = reveal(h.offset.Y, scale, float64(item.Location.Y), float64(item.Size.Height), top, l.Size.Height-bottom)
	}
	h.max = layout.Point[float64]{}
	if h.x {
		h.max.X = max(0, round(width-float64(l.Size.Width))) / scale
	}
	if h.y {
		h.max.Y = max(0, round(height-float64(l.Size.Height))) / scale
	}
	if h.bottom {
		h.offset.Y = h.max.Y
	}
	h.item, h.bottom = 0, false
	h.offset = h.limit(h.offset)
	return layout.Point[float64]{X: round(h.offset.X * scale), Y: round(h.offset.Y * scale)}
}

// reveal returns the offset closest to the current one that shows an item
// between top and bottom. Lengths other than offsets are in device pixels.
func reveal(offset, scale, start, length float64, top, bottom float32) float64 {
	current, near, far := offset*scale, float64(top), float64(bottom)
	switch {
	case length > far-near || start-current < near:
		return (start - near) / scale
	case start+length-current > far:
		return (start + length - far) / scale
	}
	return offset
}

func (h *ScrollHandle) limit(p layout.Point[float64]) layout.Point[float64] {
	return layout.Point[float64]{X: min(max(0, p.X), h.max.X), Y: min(max(0, p.Y), h.max.Y)}
}

// scrollBy scrolls in response to e and reports whether the offset changed.
func (h *ScrollHandle) scrollBy(e ScrollWheelEvent) bool {
	delta := e.Delta
	if e.Lines {
		delta.X *= h.line
		delta.Y *= h.line
	}
	// An element that scrolls in one direction follows a wheel that only turns
	// in the other.
	if h.x && !h.y && delta.X == 0 {
		delta.X = delta.Y
	}
	if h.y && !h.x && delta.Y == 0 {
		delta.Y = delta.X
	}
	// Fingers do not move in a straight line, so follow the larger movement.
	if h.x && h.y {
		if abs(delta.X) > abs(delta.Y) {
			delta.Y = 0
		} else {
			delta.X = 0
		}
	}
	offset := h.limit(layout.Point[float64]{X: h.offset.X + float64(delta.X), Y: h.offset.Y + float64(delta.Y)})
	changed := offset != h.offset
	h.offset = offset
	return changed
}

func abs(v Pixels) Pixels { return max(v, -v) }
