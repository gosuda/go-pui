// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window/focus.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window/tab_stop.rs

package gui

import (
	"cmp"
	"slices"
)

// TabIndex lets FocusNext and FocusPrev reach the element, which needs
// TrackFocus too. Lower indexes come first, and elements with the same index
// follow the order in which they were added.
func (d *DivElement) TabIndex(index int) *DivElement {
	d.interactivity.tabIndex = &index
	return d
}

// TabGroup keeps the elements inside this one together in the tab order. The
// group takes the place of an element with the given index, and the indexes
// inside it only count within the group.
func (d *DivElement) TabGroup(index int) *DivElement {
	d.interactivity.tabGroup = &index
	return d
}

// FocusNext moves the focus to the next element with a TabIndex, and from the
// last one to the first. Bind an action to Tab to call it. It only knows the
// elements of the last frame, so it skips list rows that are not visible.
func (w *Window) FocusNext() { w.moveFocus(1) }

// FocusPrev is like FocusNext in the other direction.
func (w *Window) FocusPrev() { w.moveFocus(-1) }

func (w *Window) moveFocus(step int) {
	order := w.keys.tabOrder()
	n := len(order)
	at := slices.IndexFunc(order, func(s tabStop) bool { return s.focus.IsFocused(w) })
	if at < 0 && step < 0 {
		at = n // so that the last element comes first
	}
	for i := 1; i <= n; i++ {
		if s := order[(at+i*step+n)%n]; s.tabIndex != nil {
			w.Focus(s.focus)
			return
		}
	}
}

type tabStop struct {
	*interactivity
	path []tabPosition // of the groups around the element, then its own
}

type tabPosition struct{ index, node int }

// tabOrder sorts the elements that can have the focus. Those without a TabIndex
// are included at index 0, as the focus can move on from them.
func (k *keyState) tabOrder() []tabStop {
	var order []tabStop
	seen := make(map[FocusHandle]bool)
	for i, n := range slices.Backward(k.nodes) { // the last element with a handle has its focus
		if n.focus.id == nil || seen[n.focus] {
			continue
		}
		seen[n.focus] = true
		own := tabPosition{node: i}
		if n.tabIndex != nil {
			own.index = *n.tabIndex
		}
		path := []tabPosition{own}
		for at := i; at >= 0; at = k.nodes[at].parent {
			if group := k.nodes[at].tabGroup; group != nil {
				path = append(path, tabPosition{*group, at})
			}
		}
		slices.Reverse(path)
		order = append(order, tabStop{n.interactivity, path})
	}
	slices.SortFunc(order, func(a, b tabStop) int {
		return slices.CompareFunc(a.path, b.path, func(a, b tabPosition) int {
			return cmp.Or(cmp.Compare(a.index, b.index), cmp.Compare(a.node, b.node))
		})
	})
	return order
}
