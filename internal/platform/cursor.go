// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package platform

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
