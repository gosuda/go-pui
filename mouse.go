// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/interactive.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs

package gpui

import (
	"hash/maphash"
	"maps"
	"slices"

	"github.com/gosuda/go-pui/internal/macos"
	"github.com/gosuda/go-pui/internal/scene"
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

// Listener returns a callback for an element that updates the entity of cx.
func (cx *Context[T]) Listener[E any](fn func(this *T, event E, w *Window, cx *Context[T])) func(E, *Window, *App) {
	this := cx.entity
	return func(event E, w *Window, cx *App) {
		this.Update(cx, func(t *T, cx *Context[T]) { fn(t, event, w, cx) })
	}
}

// StopPropagation keeps the current event from the elements behind and around
// the one that handles it.
func (cx *App) StopPropagation() { cx.stopped = true }

// interactivity is the part of an element that responds to input.
type interactivity struct {
	id        string
	hover     []func(*DivElement)
	active    []func(*DivElement)
	mouseDown []func(MouseDownEvent, *Window, *App)
	mouseUp   []func(MouseUpEvent, *Window, *App)
	mouseMove []func(MouseMoveEvent, *Window, *App)
	click     []func(ClickEvent, *Window, *App)
	occlude   bool

	focus            FocusHandle
	focusStyle       []func(*DivElement)
	focusVisible     []func(*DivElement)
	keyDown          []func(KeyDownEvent, *Window, *App)
	keyUp            []func(KeyUpEvent, *Window, *App)
	modifiersChanged []func(ModifiersChangedEvent, *Window, *App)
}

func (i *interactivity) needsHitbox() bool {
	return i.occlude || i.focus.id != nil || len(i.hover)+len(i.active)+len(i.mouseDown)+len(i.mouseUp)+len(i.mouseMove)+len(i.click) > 0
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

// Occlude hides the elements behind this one from the mouse.
func (d *DivElement) Occlude() *DivElement {
	d.interactivity.occlude = true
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
	key  elementKey
	area scene.Rect // in device pixels
}

// mouseState is a window's mouse input. The maps hold elements of the last frame.
type mouseState struct {
	position Point
	inside   bool
	scale    float32
	hitboxes []hitbox // from back to front
	hovered  map[elementKey]bool
	active   map[elementKey]bool
	pressed  map[elementKey]MouseDownEvent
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
	for _, style := range styles {
		style(&changed)
	}
	return &changed
}

// hit returns the hitboxes under the pointer, from front to back.
func (m *mouseState) hit() []hitbox {
	if !m.inside {
		return nil
	}
	x, y := float32(m.position.X)*m.scale, float32(m.position.Y)*m.scale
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

// updateHover records which elements with a hover style are under the pointer,
// and reports whether that changed.
func (m *mouseState) updateHover() bool {
	hovered := make(map[elementKey]bool)
	for _, h := range m.hit() {
		if len(h.hover) > 0 {
			hovered[h.key] = true
		}
	}
	changed := !maps.Equal(hovered, m.hovered)
	m.hovered = hovered
	return changed
}

// drawFrame draws content and collects its hitboxes.
func (w *Window) drawFrame(c *Canvas, content Element) {
	m := &w.mouse
	m.scale = c.scale
	w.lines.nextFrame(c.text)
	c.text = &w.lines
	// Layout can move elements under a still pointer. Draw again with the new
	// hover styles, but only once, as they can move the elements back.
	for range 2 {
		*c.scene = scene.Scene{}
		m.hitboxes = nil
		w.keys.reset()
		w.native.SetInput(nil) // HandleInput sets it again
		c.paintElement(w, content)
		if !m.updateHover() {
			break
		}
	}
	shown := make(map[elementKey]bool, len(m.hitboxes))
	for _, h := range m.hitboxes {
		shown[h.key] = true
	}
	maps.DeleteFunc(m.active, func(key elementKey, _ bool) bool { return !shown[key] })
	maps.DeleteFunc(m.pressed, func(key elementKey, _ MouseDownEvent) bool { return !shown[key] })
}

// handleMouse sends an event to the elements of the last frame.
func (w *Window) handleMouse(e macos.MouseEvent) {
	m := &w.mouse
	m.inside = e.Kind != macos.MouseExit
	m.position = Point{Pixels(e.X), Pixels(e.Y)}
	modifiers := Modifiers(e.Modifiers)
	button := MouseButton(e.Button + 1)
	if button > ForwardButton {
		return
	}
	if w.keys.last && e.Kind != macos.MouseExit {
		w.keys.last = false
		w.Refresh()
	}
	hit := m.hit()
	w.app.stopped, w.prevented = false, false

	switch e.Kind {
	case macos.MouseDown:
		event := MouseDownEvent{Button: button, Position: m.position, Modifiers: modifiers, ClickCount: e.Clicks}
		w.bubble(hit, func(h hitbox) {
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
	case macos.MouseUp:
		event := MouseUpEvent{Button: button, Position: m.position, Modifiers: modifiers, ClickCount: e.Clicks}
		// End the press even if a listener stops the event.
		pressed := m.pressed
		m.pressed = nil
		if len(m.active) > 0 {
			m.active = nil
			w.Refresh()
		}
		w.bubble(hit, func(h hitbox) {
			if down, ok := pressed[h.key]; ok {
				send(w, h.click, ClickEvent{Down: down, Up: event})
			}
			send(w, h.mouseUp, event)
		})
	case macos.MouseMove:
		event := MouseMoveEvent{Pressed: button, Position: m.position, Modifiers: modifiers}
		w.bubble(hit, func(h hitbox) { send(w, h.mouseMove, event) })
	}
	if m.updateHover() {
		w.Refresh()
	}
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
