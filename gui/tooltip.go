// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity/tooltip.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import (
	"time"

	"github.com/gosuda/go-pui/internal/layout"
	"github.com/gosuda/go-pui/internal/platform"
)

// tooltipDelay is the time before a tooltip appears, and before a hoverable one
// goes away.
const tooltipDelay = 500 * time.Millisecond

// Tooltip shows the result of build next to the pointer once it has been over
// the element for a moment. The tooltip goes away when the pointer leaves, a
// mouse button is pressed or the user scrolls. It is built again for every
// frame. Only the frontmost element with a tooltip shows one, and elements
// inside a tooltip show none.
func (d *DivElement) Tooltip(build func(w *Window, cx *App) Element) *DivElement {
	d.interactivity.tooltip = &tooltip{build: build}
	return d
}

// HoverableTooltip is a Tooltip that the pointer can move onto, so that it can
// hold buttons or scroll. It stays for a moment after the pointer leaves.
func (d *DivElement) HoverableTooltip(build func(w *Window, cx *App) Element) *DivElement {
	d.interactivity.tooltip = &tooltip{build: build, hoverable: true}
	return d
}

type tooltip struct {
	build     func(w *Window, cx *App) Element
	hoverable bool
}

// tooltipState is the tooltip of a window. While one is shown, another element
// can already wait to show its own.
type tooltipState struct {
	waiting  elementKey // the element whose tooltip is about to appear, or 0
	stopWait func()     // set while waiting

	shown     elementKey // the element whose tooltip is shown, or 0
	position  Point      // of the pointer when it appeared
	hoverable bool
	stopHide  func() // nil unless the tooltip is about to go away
}

// box returns the key of the element around the shown tooltip. No child has it,
// as children have an ID or an index from 0.
func (t *tooltipState) box() elementKey { return t.shown.child("", -1) }

func (t *tooltipState) cancelWait() {
	if t.waiting != 0 {
		t.stopWait()
		t.waiting = 0
	}
}

func (t *tooltipState) cancelHide() {
	if t.stopHide != nil {
		t.stopHide()
		t.stopHide = nil
	}
}

func (t *tooltipState) hide() {
	t.cancelHide()
	t.shown = 0
}

// target returns the frontmost hit element with a tooltip, or 0, and whether
// the pointer is over the shown tooltip instead.
func (t *tooltipState) target(hit []hitbox) (key elementKey, inside bool) {
	for _, h := range hit {
		if t.shown != 0 && h.key == t.box() {
			return 0, true
		}
		if key == 0 && h.tooltip != nil {
			key = h.key
		}
	}
	return key, false
}

// updateTooltip starts, shows or hides tooltips after a mouse event.
func (w *Window) updateTooltip(hit []hitbox, kind platform.MouseKind, pressed MouseButton) {
	t := &w.mouse.tooltip
	target, inside := t.target(hit)
	switch kind {
	case platform.MouseDown, platform.MouseScroll:
		t.cancelWait()
		if t.shown != 0 && !inside {
			t.hide()
			w.Refresh()
		}
	case platform.MouseMove, platform.MouseExit:
		if t.waiting != target {
			t.cancelWait()
			if target != 0 && target != t.shown && pressed == 0 {
				t.waiting = target
				t.stopWait = w.app.after(tooltipDelay, w.showTooltip)
			}
		}
		shown := t.shown
		if w.keepTooltip(target, inside); t.shown != shown {
			w.Refresh()
		}
	}
}

// showTooltip ends the wait. The element may have moved away in the meantime.
func (w *Window) showTooltip() {
	t := &w.mouse.tooltip
	key := t.waiting
	t.waiting = 0
	if target, _ := t.target(w.mouse.hit()); target != key {
		return
	}
	t.hide()
	t.shown, t.position = key, w.mouse.position
	w.Refresh()
}

// keepTooltip hides the shown tooltip, at once or after a delay, unless the
// pointer is over it or its element.
func (w *Window) keepTooltip(target elementKey, inside bool) {
	t := &w.mouse.tooltip
	switch {
	case t.shown == 0:
	case inside || target == t.shown:
		t.cancelHide()
	case !t.hoverable:
		t.hide()
	case t.stopHide == nil:
		t.stopHide = w.app.after(tooltipDelay, func() {
			t.hide()
			w.Refresh()
		})
	}
}

// paintTooltip draws the tooltip over the content, unless its element is gone.
func (w *Window) paintTooltip(c *Canvas) {
	m := &w.mouse
	t := &m.tooltip
	if t.shown == 0 {
		return
	}
	var source hitbox
	for _, h := range m.hitboxes {
		if h.key == t.shown && h.tooltip != nil {
			source = h
		}
	}
	if source.interactivity == nil {
		t.hide()
		return
	}
	t.hoverable = source.tooltip.hoverable
	hitboxes, nodes := m.hitboxes, w.keys.nodes
	if !t.hoverable {
		if target, _ := t.target(m.hit()); target != t.shown || m.drag != nil {
			t.hide()
			return
		}
	}

	w.keys.parent = source.node // key events go on to the elements around it
	content := Div().Occlude().Child(source.tooltip.build(w, w.app))
	tree := layout.NewTree()
	b := Anchored(content).Position(t.position).Offset(Point{1, 1}).
		build(builder{window: w, tree: tree, scale: c.scale, text: c.text, style: defaultTextStyle, key: t.shown, index: -1})
	c.paintRoot(w, tree, b, layout.Point[float64]{})
	if t.hoverable {
		w.keepTooltip(t.target(m.hit()))
	} else { // it must not take input from the elements below it
		m.hitboxes, w.keys.nodes = hitboxes, nodes
	}
}
