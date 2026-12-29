// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/platform.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import "github.com/gosuda/go-pui/internal/macos"

// CursorStyle is the shape of the mouse pointer.
type CursorStyle int

const (
	CursorArrow                 = CursorStyle(macos.CursorArrow)
	CursorText                  = CursorStyle(macos.CursorText)
	CursorVerticalText          = CursorStyle(macos.CursorVerticalText)
	CursorCrosshair             = CursorStyle(macos.CursorCrosshair)
	CursorPointingHand          = CursorStyle(macos.CursorPointingHand) // for links and buttons
	CursorOpenHand              = CursorStyle(macos.CursorOpenHand)     // for something that can be dragged
	CursorClosedHand            = CursorStyle(macos.CursorClosedHand)   // while dragging it
	CursorResizeLeft            = CursorStyle(macos.CursorResizeLeft)
	CursorResizeRight           = CursorStyle(macos.CursorResizeRight)
	CursorResizeLeftRight       = CursorStyle(macos.CursorResizeLeftRight)
	CursorResizeUp              = CursorStyle(macos.CursorResizeUp)
	CursorResizeDown            = CursorStyle(macos.CursorResizeDown)
	CursorResizeUpDown          = CursorStyle(macos.CursorResizeUpDown)
	CursorResizeUpLeftDownRight = CursorStyle(macos.CursorResizeUpLeftDownRight) // an arrow before macOS 15
	CursorResizeUpRightDownLeft = CursorStyle(macos.CursorResizeUpRightDownLeft) // an arrow before macOS 15
	CursorNotAllowed            = CursorStyle(macos.CursorNotAllowed)
	CursorDragLink              = CursorStyle(macos.CursorDragLink)
	CursorDragCopy              = CursorStyle(macos.CursorDragCopy)
	CursorContextMenu           = CursorStyle(macos.CursorContextMenu)
)

// Cursor sets the shape of the pointer while it is over the element. A child
// that sets its own comes first.
func (d *DivElement) Cursor(style CursorStyle) *DivElement {
	d.interactivity.cursor = &style
	return d
}
