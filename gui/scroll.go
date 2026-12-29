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
	offset, max Point
	item        int // one more than the index of the child to reveal, or 0
	bottom      bool

	// From the last frame.
	x, y bool // the axes that scroll
	line Pixels
}

// Offset returns how far the content is scrolled to the right and down.
func (h *ScrollHandle) Offset() Point { return h.offset }

// MaxOffset returns the largest offset in the last frame.
func (h *ScrollHandle) MaxOffset() Point { return h.max }

// ScrollTo changes the offset. The next frame limits it to the content.
func (h *ScrollHandle) ScrollTo(offset Point) {
	h.offset, h.item, h.bottom = offset, 0, false
}

// ScrollToItem scrolls as little as needed to show the child with the given
// index. A child that does not fit is shown from its start.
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

// ScrollWheelEvent is a turn of the mouse wheel or a scroll on a trackpad.
type ScrollWheelEvent struct {
	Position  Point // in the window
	Delta     Point // positive to scroll right and down
	Lines     bool  // Delta counts lines instead of pixels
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
func (h *ScrollHandle) place(tree *layout.Tree, b box, scale float32) layout.Point[float32] {
	l, content := tree.Layout(b.node), tree.ContentSize(b.node)
	if i := h.item - 1; i >= 0 && i < len(b.children) {
		item := tree.Layout(b.children[i].node)
		h.offset.X = reveal(h.offset.X, scale, item.Location.X, item.Size.Width,
			l.Border.Left+l.Padding.Left, l.Size.Width-l.Border.Right-l.Padding.Right)
		h.offset.Y = reveal(h.offset.Y, scale, item.Location.Y, item.Size.Height,
			l.Border.Top+l.Padding.Top, l.Size.Height-l.Border.Bottom-l.Padding.Bottom)
	}
	h.max = Point{}
	if h.x {
		h.max.X = Pixels(max(0, round(content.Width-l.Size.Width)) / scale)
	}
	if h.y {
		h.max.Y = Pixels(max(0, round(content.Height-l.Size.Height)) / scale)
	}
	if h.bottom {
		h.offset.Y = h.max.Y
	}
	h.item, h.bottom = 0, false
	h.offset = h.limit(h.offset)
	return layout.Point[float32]{X: round(float32(h.offset.X) * scale), Y: round(float32(h.offset.Y) * scale)}
}

// reveal returns the offset closest to the current one that shows an item
// between top and bottom. Lengths other than offsets are in device pixels.
func reveal(offset Pixels, scale, start, length, top, bottom float32) Pixels {
	current := float32(offset) * scale
	switch {
	case length > bottom-top || start-current < top:
		return Pixels((start - top) / scale)
	case start+length-current > bottom:
		return Pixels((start + length - bottom) / scale)
	}
	return offset
}

func (h *ScrollHandle) limit(p Point) Point {
	return Point{min(max(0, p.X), h.max.X), min(max(0, p.Y), h.max.Y)}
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
	offset := h.limit(Point{h.offset.X + delta.X, h.offset.Y + delta.Y})
	changed := offset != h.offset
	h.offset = offset
	return changed
}

func abs(v Pixels) Pixels { return max(v, -v) }
