// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/interactive.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs

package gui

import (
	"maps"
	"slices"

	"github.com/gosuda/go-pui/internal/platform"
)

// MouseButton is a button of the mouse.
type MouseButton int

const (
	NoButton MouseButton = iota
	LeftButton
	RightButton // also a left click with Control held
	MiddleButton
	BackButton
	ForwardButton
)

// Modifiers are the modifier keys held during an event.
type Modifiers struct {
	Control, Alt, Shift bool
	Platform            bool // Command on macOS
	Function            bool
}

// MouseDownEvent is a press of a mouse button.
type MouseDownEvent struct {
	Button     MouseButton
	Position   Point // in the window
	Modifiers  Modifiers
	ClickCount int // 2 for a double click
}

// MouseUpEvent is the release of a mouse button.
type MouseUpEvent struct {
	Button     MouseButton
	Position   Point // in the window
	Modifiers  Modifiers
	ClickCount int // 2 for a double click
}

// MouseMoveEvent is a move of the pointer.
type MouseMoveEvent struct {
	Pressed   MouseButton // NoButton unless the mouse is dragged
	Position  Point       // in the window
	Modifiers Modifiers
}

// ClickEvent is a press and release of the left button on the same element, or
// of Enter or Space while it has the focus.
type ClickEvent struct {
	Keyboard bool // Down and Up are not set
	Down     MouseDownEvent
	Up       MouseUpEvent
}

// OnMouseDown calls fn when button is pressed over the element. Elements in
// front, such as its children, handle the event first.
func (d *DivElement) OnMouseDown(button MouseButton, fn func(e MouseDownEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.mouseDown = append(d.interactivity.mouseDown, func(e MouseDownEvent, w *Window, cx *App) {
		if e.Button == button {
			fn(e, w, cx)
		}
	})
	return d
}

// OnMouseUp calls fn when button is released over the element.
func (d *DivElement) OnMouseUp(button MouseButton, fn func(e MouseUpEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.mouseUp = append(d.interactivity.mouseUp, func(e MouseUpEvent, w *Window, cx *App) {
		if e.Button == button {
			fn(e, w, cx)
		}
	})
	return d
}

// OnMouseMove calls fn when the pointer moves over the element.
func (d *DivElement) OnMouseMove(fn func(e MouseMoveEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.mouseMove = append(d.interactivity.mouseMove, fn)
	return d
}

// OnClick calls fn when the left button is pressed and released over the element.
func (d *DivElement) OnClick(fn func(e ClickEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.click = append(d.interactivity.click, fn)
	return d
}

// mouseState is a window's mouse input. The maps hold elements of the last frame.
type mouseState struct {
	position Point
	inside   bool
	size     Size // of the window
	scale    float32
	hitboxes []hitbox // from back to front
	hovered  map[elementKey]bool
	cursor   CursorStyle
	active   map[elementKey]bool
	pressed  map[elementKey]MouseDownEvent
	scrolled map[elementKey]*ScrollHandle // of elements without TrackScroll

	dragPress  *dragPress  // nil unless a press can become a drag
	drag       *activeDrag // nil if nothing is dragged
	systemDrag *activeDrag // the drag that other apps can take, or nil
	dropTarget elementKey  // the element that would get the dragged value, or 0

	scrollbar *scrollbarDrag // nil unless the user drags a scrollbar

	tooltip tooltipState
}

// hit returns the hitboxes under the pointer, from front to back.
func (m *mouseState) hit() []hitbox {
	if !m.inside {
		return nil
	}
	return m.hitAt(m.position)
}

func (m *mouseState) hitAt(p Point) []hitbox {
	x, y := float32(p.X)*m.scale, float32(p.Y)*m.scale
	var hit []hitbox
	for _, h := range slices.Backward(m.hitboxes) {
		if x >= h.area.X && x < h.area.X+h.area.Width && y >= h.area.Y && y < h.area.Y+h.area.Height {
			hit = append(hit, h)
			if h.occlude {
				break
			}
		}
	}
	return hit
}

// updateHover records the cursor, which elements with a hover style are under
// the pointer and which one a dragged value would be dropped on. It reports
// whether those elements changed.
func (m *mouseState) updateHover() bool {
	hovered := make(map[elementKey]bool)
	var cursor *CursorStyle
	var target elementKey
	if m.drag != nil {
		cursor = m.drag.cursor
	}
	hit := m.hit()
	if m.scrollbar != nil {
		hit = nil
	}
	for _, h := range hit {
		if cursor == nil {
			cursor = h.cursor
		}
		if m.drag != nil {
			if target == 0 && h.acceptsDrop(m.drag.value) {
				target = h.key
			}
		} else if len(h.hover) > 0 {
			hovered[h.key] = true
		}
	}
	changed := !maps.Equal(hovered, m.hovered) || target != m.dropTarget
	m.hovered, m.dropTarget = hovered, target
	m.cursor = CursorArrow
	if cursor != nil {
		m.cursor = *cursor
	}
	return changed
}

// handleMouse sends an event to the elements of the last frame.
func (w *Window) handleMouse(e platform.MouseEvent) {
	m := &w.mouse
	m.inside = e.Kind != platform.MouseExit
	m.position = Point{Pixels(e.X), Pixels(e.Y)}
	modifiers := Modifiers(e.Modifiers)
	button := MouseButton(e.Button + 1)
	if button > ForwardButton {
		return
	}
	if w.keys.last && e.Kind != platform.MouseExit {
		w.keys.last = false
		w.Refresh()
	}
	hit := m.hit()
	w.app.stopped, w.prevented = false, false
	w.updateTooltip(hit, e.Kind, button)

	switch e.Kind {
	case platform.MouseDown:
		event := MouseDownEvent{Button: button, Position: m.position, Modifiers: modifiers, ClickCount: e.Clicks}
		if button == LeftButton { // the release of an earlier press can be lost
			m.dragPress, m.scrollbar = nil, nil
			w.StopDrag()
		}
		for _, h := range slices.Backward(m.hitboxes) {
			if len(h.mouseDownOut) > 0 && w.pressedOutside(h, hit) {
				send(w, h.mouseDownOut, event)
			}
		}
		w.bubble(hit, func(h hitbox) {
			if h.drag != nil && button == LeftButton && m.dragPress == nil {
				m.dragPress = &dragPress{h.key, m.position}
			}
			if len(h.interactivity.active) > 0 {
				if m.active == nil {
					m.active = make(map[elementKey]bool)
				}
				m.active[h.key] = true
				w.Refresh()
			}
			if len(h.click) > 0 && button == LeftButton {
				if m.pressed == nil {
					m.pressed = make(map[elementKey]MouseDownEvent)
				}
				m.pressed[h.key] = event
			}
			send(w, h.mouseDown, event)
			if h.focus.id != nil && !w.app.stopped && !w.prevented && !w.closed {
				w.Focus(h.focus)
				w.prevented = true // for the elements around this one
			}
		})
	case platform.MouseUp:
		event := MouseUpEvent{Button: button, Position: m.position, Modifiers: modifiers, ClickCount: e.Clicks}
		// End the press even if a listener stops the event.
		pressed := m.pressed
		m.pressed = nil
		if len(m.active) > 0 {
			m.active = nil
			w.Refresh()
		}
		var drag *activeDrag
		if button == LeftButton {
			drag = m.drag
			m.dragPress = nil
			w.StopDrag()
			if m.scrollbar != nil {
				m.scrollbar = nil
				break
			}
		}
		w.bubble(hit, func(h hitbox) {
			if drag != nil && h.acceptsDrop(drag.value) {
				w.drop(h, drag.value)
				return
			}
			if down, ok := pressed[h.key]; ok {
				send(w, h.click, ClickEvent{Down: down, Up: event})
			}
			send(w, h.mouseUp, event)
		})
	case platform.MouseMove:
		event := MouseMoveEvent{Pressed: button, Position: m.position, Modifiers: modifiers}
		if button == LeftButton {
			if m.scrollbar != nil {
				m.scrollbar.moveTo(m.position)
				w.Refresh()
				break
			}
			w.moveDrag(event)
			w.leaveWindow()
		}
		w.bubble(hit, func(h hitbox) { send(w, h.mouseMove, event) })
	case platform.MouseScroll:
		event := ScrollWheelEvent{
			Position:  m.position,
			Delta:     Point{Pixels(e.ScrollX), Pixels(e.ScrollY)},
			Lines:     e.Lines,
			Phase:     GesturePhase(e.Phase),
			Modifiers: modifiers,
		}
		w.bubble(hit, func(h hitbox) {
			send(w, h.scrollWheel, event)
			if h.scroll != nil && !w.app.stopped && !w.prevented && !w.closed && h.scroll.scrollBy(event) {
				w.prevented = true // for the elements around this one
				w.Refresh()
			}
		})
	case platform.MousePinch:
		event := PinchEvent{Position: m.position, Delta: float32(e.Zoom), Phase: GesturePhase(e.Phase), Modifiers: modifiers}
		w.bubble(hit, func(h hitbox) { send(w, h.pinch, event) })
	}
	if m.updateHover() {
		w.Refresh()
	}
	w.native.SetCursor(platform.Cursor(m.cursor))
}

// bubble calls fn for each hitbox until a listener stops the event or closes
// the window.
func (w *Window) bubble(hit []hitbox, fn func(hitbox)) {
	for _, h := range hit {
		if w.app.stopped || w.closed {
			return
		}
		fn(h)
	}
}

// send calls the listeners of one element, the last one added first.
func send[E any](w *Window, listeners []func(E, *Window, *App), event E) {
	for _, fn := range slices.Backward(listeners) {
		if w.app.stopped || w.closed {
			return
		}
		fn(event, w, w.app)
	}
}
