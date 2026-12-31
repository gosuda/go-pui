// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/app/drag.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import (
	"math"
	"slices"

	"github.com/gosuda/go-pui/internal/layout"
)

// dragThreshold is how far the pointer moves before a press becomes a drag.
const dragThreshold = 2

// DragMoveEvent is a move of the pointer while a T is dragged.
type DragMoveEvent[T any] struct {
	MouseMoveEvent
	Value  T
	Bounds Bounds // of the element with the listener, in the window
}

// OnDrag lets the user drag value from the element with the left button. The
// result of preview follows the pointer, and is built again for every frame. A
// nil preview shows nothing, which suits sliders and resize handles. A drag is
// not a click, and turns off hover styles. If the element has a cursor, it
// stays until the drag ends.
func (d *DivElement) OnDrag[T any](value T, preview func(value T) Element) *DivElement {
	source := &dragSource{value: value}
	if preview != nil {
		source.preview = func() Element { return preview(value) }
	}
	d.interactivity.drag = source
	return d
}

// DragFiles lets the user drop a T dragged from the element on other apps, as
// copies of the files that paths returns. Paths that are not absolute are left out.
//
// When the pointer leaves the window, paths is called once and the system takes
// over the drag, unless there are no paths. The preview then disappears, and
// macOS shows icons of the files instead. Over this window the drag still has
// its value, and over other windows of the app it has FilePaths. On Wayland,
// the drag stays in the window.
func (d *DivElement) DragFiles[T any](paths func(value T) FilePaths) *DivElement {
	d.interactivity.dragFiles = func(value any) FilePaths {
		if value, ok := value.(T); ok {
			return paths(value)
		}
		return nil
	}
	return d
}

// OnDragMove calls fn when the pointer moves while a T is dragged, even outside
// the element.
func (d *DivElement) OnDragMove[T any](fn func(e DragMoveEvent[T], w *Window, cx *App)) *DivElement {
	d.interactivity.dragMove = append(d.interactivity.dragMove, func(e DragMoveEvent[any], w *Window, cx *App) {
		if value, ok := e.Value.(T); ok {
			fn(DragMoveEvent[T]{e.MouseMoveEvent, value, e.Bounds}, w, cx)
		}
	})
	return d
}

// OnDrop calls fn when a T is dropped on the element. Only the frontmost
// element that accepts the value gets it.
func (d *DivElement) OnDrop[T any](fn func(value T, w *Window, cx *App)) *DivElement {
	d.interactivity.drop = append(d.interactivity.drop, dropListener{
		accepts: func(value any) bool { _, ok := value.(T); return ok },
		drop: func(value any, w *Window, cx *App) {
			if value, ok := value.(T); ok {
				fn(value, w, cx)
			}
		},
	})
	return d
}

// CanDrop makes the element refuse a T for which fn returns false. An element
// behind it can then get the value.
func (d *DivElement) CanDrop[T any](fn func(value T) bool) *DivElement {
	d.interactivity.canDrop = append(d.interactivity.canDrop, func(value any) bool {
		v, ok := value.(T)
		return !ok || fn(v)
	})
	return d
}

// DragOver changes the element's style while releasing the button would drop a
// T on it.
func (d *DivElement) DragOver[T any](style func(d *DivElement, value T)) *DivElement {
	d.interactivity.dragOver = append(d.interactivity.dragOver, func(d *DivElement, value any) {
		if value, ok := value.(T); ok {
			style(d, value)
		}
	})
	return d
}

// Dragged returns the value being dragged, or nil.
func (w *Window) Dragged() any {
	if w.mouse.drag == nil {
		return nil
	}
	return w.mouse.drag.value
}

// StopDrag ends a drag without dropping the value.
func (w *Window) StopDrag() {
	w.mouse.systemDrag = nil
	if w.mouse.drag != nil {
		w.mouse.drag = nil
		w.Refresh()
	}
}

type dragSource struct {
	value   any
	preview func() Element // nil if there is none
}

type dropListener struct {
	accepts func(value any) bool
	drop    func(value any, w *Window, cx *App)
}

// dragPress is a press on an element that can be dragged.
type dragPress struct {
	key      elementKey
	position Point
}

// activeDrag is a drag in progress.
type activeDrag struct {
	*dragSource
	offset Point                     // from the preview to the pointer
	cursor *CursorStyle              // nil if not set
	files  func(value any) FilePaths // nil unless other apps can still get the value
}

func (i *interactivity) acceptsDrop(value any) bool {
	return slices.ContainsFunc(i.drop, func(l dropListener) bool { return l.accepts(value) }) &&
		!slices.ContainsFunc(i.canDrop, func(can func(any) bool) bool { return !can(value) })
}

// moveDrag starts a drag if the pointer is far enough from the press, and tells
// the listeners about the move.
func (w *Window) moveDrag(e MouseMoveEvent) {
	m := &w.mouse
	if p := m.dragPress; p != nil && math.Hypot(float64(e.Position.X-p.position.X), float64(e.Position.Y-p.position.Y)) > dragThreshold {
		m.dragPress = nil
		for _, h := range m.hitboxes {
			if h.key == p.key && h.drag != nil {
				offset := Point{p.position.X - h.bounds.Origin.X, p.position.Y - h.bounds.Origin.Y}
				m.drag = &activeDrag{h.drag, offset, h.cursor, h.dragFiles}
				m.pressed, m.active = nil, nil
			}
		}
	}
	if m.drag == nil {
		return
	}
	w.Refresh()
	for _, h := range slices.Backward(m.hitboxes) {
		if m.drag == nil { // a listener stopped it
			return
		}
		send(w, h.dragMove, DragMoveEvent[any]{e, m.drag.value, h.bounds})
	}
}

// leaveWindow hands the drag to the system if the pointer is outside the window.
func (w *Window) leaveWindow() {
	m := &w.mouse
	p := m.position
	if m.drag == nil || m.drag.files == nil || w.closed ||
		p.X >= 0 && p.Y >= 0 && p.X < m.size.Width && p.Y < m.size.Height {
		return
	}
	drag := m.drag
	files := drag.files(drag.value)
	drag.files = nil
	if len(files) > 0 && m.drag == drag && w.dragFiles(files) {
		m.drag, m.systemDrag = nil, drag
		w.Refresh()
	}
}

// drop gives the value to the listeners of h, and to no other element.
func (w *Window) drop(h hitbox, value any) {
	for _, l := range slices.Backward(h.drop) {
		if !w.app.stopped && !w.closed {
			l.drop(value, w, w.app)
		}
	}
	w.app.stopped = true
}

// paintDrag draws the preview of the dragged value over the content.
func (w *Window) paintDrag(c *Canvas) {
	drag := w.mouse.drag
	if drag == nil || drag.preview == nil || drag == w.mouse.systemDrag {
		return
	}
	// The preview must not take input from the elements below it.
	hitboxes, nodes := w.mouse.hitboxes, w.keys.nodes
	tree := layout.NewTree()
	key := elementKey(0).child("drag preview", 0) // not that of the content
	b := drag.preview().build(builder{window: w, tree: tree, scale: c.scale, text: c.text, style: defaultTextStyle, key: key})
	tree.Compute(b.node, layout.Size[layout.AvailableSpace]{Width: layout.MaxContent, Height: layout.MaxContent})
	c.paintRoot(w, tree, b, layout.Point[float64]{
		X: float64(w.mouse.position.X-drag.offset.X) * float64(c.scale),
		Y: float64(w.mouse.position.Y-drag.offset.Y) * float64(c.scale),
	})
	w.mouse.hitboxes, w.keys.nodes = hitboxes, nodes
}
