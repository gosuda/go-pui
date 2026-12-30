// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import (
	"hash/maphash"
	"slices"

	"github.com/gosuda/go-pui/internal/scene"
)

// Listener returns a callback for an element that updates the entity of cx.
func (cx *Context[T]) Listener[E any](fn func(this *T, event E, w *Window, cx *Context[T])) func(E, *Window, *App) {
	this := cx.entity
	return func(event E, w *Window, cx *App) {
		this.Update(cx, func(t *T, cx *Context[T]) { fn(t, event, w, cx) })
	}
}

// interactivity is the part of an element that responds to input.
type interactivity struct {
	id           string
	hover        []func(*DivElement)
	active       []func(*DivElement)
	mouseDown    []func(MouseDownEvent, *Window, *App)
	mouseDownOut []func(MouseDownEvent, *Window, *App)
	mouseUp      []func(MouseUpEvent, *Window, *App)
	mouseMove    []func(MouseMoveEvent, *Window, *App)
	click        []func(ClickEvent, *Window, *App)
	occlude      bool
	moveWindow   bool
	cursor       *CursorStyle // nil if not set
	tooltip      *tooltip     // nil if there is none

	drag      *dragSource               // nil if the element cannot be dragged
	dragFiles func(value any) FilePaths // nil if the value stays in the window
	dragMove  []func(DragMoveEvent[any], *Window, *App)
	drop      []dropListener
	canDrop   []func(value any) bool
	dragOver  []func(d *DivElement, value any)

	scroll      *ScrollHandle // set by TrackScroll
	scrollWheel []func(ScrollWheelEvent, *Window, *App)
	pinch       []func(PinchEvent, *Window, *App)

	focus            FocusHandle
	focusStyle       []func(*DivElement)
	focusVisible     []func(*DivElement)
	tabIndex         *int // nil if Tab skips the element
	tabGroup         *int // nil if not a group
	keyDown          []func(KeyDownEvent, *Window, *App)
	keyUp            []func(KeyUpEvent, *Window, *App)
	modifiersChanged []func(ModifiersChangedEvent, *Window, *App)

	keyContext string
	action     []actionListener

	accessible *Accessibility // nil if not set
}

func (i *interactivity) needsHitbox() bool {
	return i.occlude || i.moveWindow || i.cursor != nil || i.tooltip != nil || i.drag != nil || i.focus.id != nil || len(i.hover)+len(i.active)+len(i.mouseDown)+len(i.mouseDownOut)+len(i.mouseUp)+len(i.mouseMove)+len(i.click)+len(i.scrollWheel)+len(i.pinch)+len(i.dragMove)+len(i.drop) > 0
}

// ID names the element among its siblings. Its pressed state then stays with it
// when the number or order of the siblings changes.
func (d *DivElement) ID(id string) *DivElement {
	d.interactivity.id = id
	return d
}

// Hover changes the element's style while the pointer is over it.
func (d *DivElement) Hover(style func(d *DivElement)) *DivElement {
	d.interactivity.hover = append(d.interactivity.hover, style)
	return d
}

// Active changes the element's style while a mouse button that was pressed on
// it is held. It applies after Hover.
func (d *DivElement) Active(style func(d *DivElement)) *DivElement {
	d.interactivity.active = append(d.interactivity.active, style)
	return d
}

// Occlude hides the elements behind this one from the mouse.
func (d *DivElement) Occlude() *DivElement {
	d.interactivity.occlude = true
	return d
}

// MoveWindow lets the user move the window by dragging this element, and
// maximize or restore it with a double click, like a title bar. Elements on top
// that respond to a press, such as buttons, still work. The press that moves
// the window is not reported to listeners. On Wayland, a double click does
// nothing. See WindowOptions.HideTitleBar.
func (d *DivElement) MoveWindow() *DivElement {
	d.interactivity.moveWindow = true
	return d
}

// elementKey identifies an element across frames by its path from the root.
type elementKey uint64

var keySeed = maphash.MakeSeed()

func (parent elementKey) child(id string, index int) elementKey {
	if id != "" {
		index = -1
	}
	return elementKey(maphash.Comparable(keySeed, struct {
		parent elementKey
		id     string
		index  int
	}{parent, id, index}))
}

// hitbox is the visible area of an element that responds to the mouse.
type hitbox struct {
	*interactivity
	key    elementKey
	bounds Bounds        // of the whole element, in the window
	area   scene.Rect    // in device pixels
	scroll *ScrollHandle // nil unless the element scrolls
	node   int           // index of its key node, or of the one around it
}

// styled returns d with the styles for its focus, hover and active state.
func (w *Window) styled(d *DivElement, key elementKey) *DivElement {
	m := &w.mouse
	var styles []func(*DivElement)
	if d.interactivity.focus.IsFocused(w) {
		styles = append(styles, d.interactivity.focusStyle...)
		if w.keys.last {
			styles = append(styles, d.interactivity.focusVisible...)
		}
	}
	// Typing hides hover styles until the mouse is used again.
	if len(d.interactivity.hover) > 0 && m.hovered[key] && !w.keys.last {
		styles = append(styles, d.interactivity.hover...)
	}
	if m.drag != nil && m.dropTarget == key {
		value := m.drag.value
		for _, style := range d.interactivity.dragOver {
			styles = append(styles, func(d *DivElement) { style(d, value) })
		}
	}
	if len(d.interactivity.active) > 0 && m.active[key] {
		styles = append(styles, d.interactivity.active...)
	}
	if styles == nil {
		return d
	}
	changed := *d
	changed.shadows = slices.Clip(d.shadows)
	changed.text = slices.Clip(d.text)
	changed.children = slices.Clip(d.children)
	if d.layout.Grid != nil {
		grid := *d.layout.Grid
		changed.layout.Grid = &grid
	}
	for _, style := range styles {
		style(&changed)
	}
	return &changed
}
