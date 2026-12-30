// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/interactive.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import "github.com/gosuda/go-pui/internal/macos"

// FilePaths are the absolute paths of files and folders that the user drags from
// another app. They work like a value dragged with OnDrag: use OnDrop, CanDrop,
// DragOver and OnDragMove with this type.
//
// macOS may give accented letters and Hangul in decomposed form (NFD). Such a path
// opens the file, but normalize it before comparing it with other text.
type FilePaths []string

// handleFiles handles files dragged from another app or with DragFiles, and
// reports whether an element takes them.
func (w *Window) handleFiles(e macos.FileEvent) bool {
	m := &w.mouse
	w.app.stopped, w.prevented = false, false
	if e.Kind == macos.FilesEntered {
		m.dragPress, m.pressed, m.active = nil, nil, nil
		m.drag = m.systemDrag // back from outside the window
		if m.drag == nil {
			m.drag = &activeDrag{dragSource: &dragSource{value: FilePaths(e.Paths)}}
		}
		w.Refresh()
	}
	if e.Kind == macos.FilesEnded {
		w.StopDrag()
	}
	if m.drag == nil { // dropped already, or a listener stopped the drag
		return false
	}
	position := Point{Pixels(e.X), Pixels(e.Y)}
	// AppKit repeats the last move while the pointer rests.
	moved := e.Kind == macos.FilesEntered || e.Kind == macos.FilesMoved && position != m.position
	m.inside = e.Kind != macos.FilesLeft
	if m.inside {
		m.position = position
	}
	accepted := false
	switch {
	case e.Kind == macos.FilesLeft:
		m.drag = nil
		w.Refresh()
	case e.Kind == macos.FilesDropped:
		value := m.drag.value
		hit := m.hit()
		w.StopDrag()
		w.bubble(hit, func(h hitbox) {
			if h.acceptsDrop(value) {
				accepted = true
				w.drop(h, value)
			}
		})
	case moved:
		w.moveDrag(MouseMoveEvent{Pressed: LeftButton, Position: position})
	}
	if m.updateHover() {
		w.Refresh()
	}
	return accepted || m.dropTarget != 0
}
