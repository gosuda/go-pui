// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import (
	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

// cursorSelectors are the NSCursor class methods for the cursors that have one.
var cursorSelectors = [...]string{
	platform.CursorArrow:           "arrowCursor",
	platform.CursorText:            "IBeamCursor",
	platform.CursorVerticalText:    "IBeamCursorForVerticalLayout",
	platform.CursorCrosshair:       "crosshairCursor",
	platform.CursorPointingHand:    "pointingHandCursor",
	platform.CursorOpenHand:        "openHandCursor",
	platform.CursorClosedHand:      "closedHandCursor",
	platform.CursorResizeLeft:      "resizeLeftCursor",
	platform.CursorResizeRight:     "resizeRightCursor",
	platform.CursorResizeLeftRight: "resizeLeftRightCursor",
	platform.CursorResizeUp:        "resizeUpCursor",
	platform.CursorResizeDown:      "resizeDownCursor",
	platform.CursorResizeUpDown:    "resizeUpDownCursor",
	platform.CursorNotAllowed:      "operationNotAllowedCursor",
	platform.CursorDragLink:        "dragLinkCursor",
	platform.CursorDragCopy:        "dragCopyCursor",
	platform.CursorContextMenu:     "contextualMenuCursor",
}

func nativeCursor(c platform.Cursor) objc.ID {
	cursors := class("NSCursor")
	if name := cursorSelectors[c]; name != "" {
		return cursors.Send(sel(name))
	}
	const topLeft, topRight, allDirections = 1 | 2, 1 | 8, 3
	corner := uint(topLeft)
	if c == platform.CursorResizeUpRightDownLeft {
		corner = topRight
	}
	resize := sel("frameResizeCursorFromPosition:inDirections:") // since macOS 15
	if !objc.Send[bool](cursors, sel("respondsToSelector:"), resize) {
		return nativeCursor(platform.CursorArrow)
	}
	return cursors.Send(resize, corner, uint(allDirections))
}

// Cursor returns the shape set by SetCursor.
func (w *Window) Cursor() platform.Cursor { return w.cursor }

// SetCursor sets the shape of the pointer while it is over the content area.
func (w *Window) SetCursor(c platform.Cursor) {
	if w.cursor == c {
		return
	}
	w.cursor = c
	w.native.Send(sel("invalidateCursorRectsForView:"), w.view)
}

func resetCursorRects(view objc.ID, _ objc.SEL) {
	if w := current.views[view]; w != nil {
		view.Send(sel("addCursorRect:cursor:"), objc.Send[rect](view, sel("bounds")), nativeCursor(w.cursor))
	}
}

// hidePointer hides the pointer until the mouse moves if the user typed s, as
// it often covers the text.
func hidePointer(s string) {
	if s != "" {
		class("NSCursor").Send(sel("setHiddenUntilMouseMoves:"), true)
	}
}
