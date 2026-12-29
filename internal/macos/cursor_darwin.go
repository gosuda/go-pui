// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import "github.com/ebitengine/purego/objc"

// Cursor is a shape of the mouse pointer.
type Cursor int

const (
	CursorArrow Cursor = iota
	CursorText
	CursorVerticalText
	CursorCrosshair
	CursorPointingHand
	CursorOpenHand
	CursorClosedHand
	CursorResizeLeft
	CursorResizeRight
	CursorResizeLeftRight
	CursorResizeUp
	CursorResizeDown
	CursorResizeUpDown
	CursorResizeUpLeftDownRight
	CursorResizeUpRightDownLeft
	CursorNotAllowed
	CursorDragLink
	CursorDragCopy
	CursorContextMenu
)

// cursorSelectors are the NSCursor class methods for the cursors that have one.
var cursorSelectors = [...]string{
	CursorArrow:           "arrowCursor",
	CursorText:            "IBeamCursor",
	CursorVerticalText:    "IBeamCursorForVerticalLayout",
	CursorCrosshair:       "crosshairCursor",
	CursorPointingHand:    "pointingHandCursor",
	CursorOpenHand:        "openHandCursor",
	CursorClosedHand:      "closedHandCursor",
	CursorResizeLeft:      "resizeLeftCursor",
	CursorResizeRight:     "resizeRightCursor",
	CursorResizeLeftRight: "resizeLeftRightCursor",
	CursorResizeUp:        "resizeUpCursor",
	CursorResizeDown:      "resizeDownCursor",
	CursorResizeUpDown:    "resizeUpDownCursor",
	CursorNotAllowed:      "operationNotAllowedCursor",
	CursorDragLink:        "dragLinkCursor",
	CursorDragCopy:        "dragCopyCursor",
	CursorContextMenu:     "contextualMenuCursor",
}

func (c Cursor) native() objc.ID {
	cursors := class("NSCursor")
	if name := cursorSelectors[c]; name != "" {
		return cursors.Send(sel(name))
	}
	const topLeft, topRight, allDirections = 1 | 2, 1 | 8, 3
	corner := uint(topLeft)
	if c == CursorResizeUpRightDownLeft {
		corner = topRight
	}
	resize := sel("frameResizeCursorFromPosition:inDirections:") // since macOS 15
	if !objc.Send[bool](cursors, sel("respondsToSelector:"), resize) {
		return CursorArrow.native()
	}
	return cursors.Send(resize, corner, uint(allDirections))
}

// Cursor returns the shape set by SetCursor.
func (w *Window) Cursor() Cursor { return w.cursor }

// SetCursor sets the shape of the pointer while it is over the content area.
func (w *Window) SetCursor(c Cursor) {
	if w.cursor == c {
		return
	}
	w.cursor = c
	w.native.Send(sel("invalidateCursorRectsForView:"), w.view)
}

func resetCursorRects(view objc.ID, _ objc.SEL) {
	if w := current.views[view]; w != nil {
		view.Send(sel("addCursorRect:cursor:"), objc.Send[rect](view, sel("bounds")), w.cursor.native())
	}
}
