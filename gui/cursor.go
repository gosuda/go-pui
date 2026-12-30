// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/platform.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import "github.com/gosuda/go-pui/internal/platform"

// CursorStyle is the shape of the mouse pointer.
type CursorStyle int

const (
	CursorArrow                 = CursorStyle(platform.CursorArrow)
	CursorText                  = CursorStyle(platform.CursorText)
	CursorVerticalText          = CursorStyle(platform.CursorVerticalText)
	CursorCrosshair             = CursorStyle(platform.CursorCrosshair)
	CursorPointingHand          = CursorStyle(platform.CursorPointingHand) // for links and buttons
	CursorOpenHand              = CursorStyle(platform.CursorOpenHand)     // for something that can be dragged
	CursorClosedHand            = CursorStyle(platform.CursorClosedHand)   // while dragging it
	CursorResizeLeft            = CursorStyle(platform.CursorResizeLeft)
	CursorResizeRight           = CursorStyle(platform.CursorResizeRight)
	CursorResizeLeftRight       = CursorStyle(platform.CursorResizeLeftRight)
	CursorResizeUp              = CursorStyle(platform.CursorResizeUp)
	CursorResizeDown            = CursorStyle(platform.CursorResizeDown)
	CursorResizeUpDown          = CursorStyle(platform.CursorResizeUpDown)
	CursorResizeUpLeftDownRight = CursorStyle(platform.CursorResizeUpLeftDownRight) // an arrow before macOS 15
	CursorResizeUpRightDownLeft = CursorStyle(platform.CursorResizeUpRightDownLeft) // an arrow before macOS 15
	CursorNotAllowed            = CursorStyle(platform.CursorNotAllowed)
	CursorDragLink              = CursorStyle(platform.CursorDragLink)
	CursorDragCopy              = CursorStyle(platform.CursorDragCopy)
	CursorContextMenu           = CursorStyle(platform.CursorContextMenu)
)

// Cursor sets the shape of the pointer while it is over the element. A child
// that sets its own comes first.
func (d *DivElement) Cursor(style CursorStyle) *DivElement {
	d.interactivity.cursor = &style
	return d
}
