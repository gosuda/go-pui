// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package platform

// FileKind says what a FileEvent reports.
type FileKind int

const (
	FilesEntered FileKind = iota
	FilesMoved
	FilesLeft // also when the user cancels the drag
	FilesDropped
	FilesEnded // a drag that DragFiles started is over, wherever it was dropped
)

// FileEvent is a step of dragging files over a window, or of a drag that it started.
type FileEvent struct {
	Kind  FileKind
	X, Y  float64  // in points from the top left of the content area; not set for FilesLeft and FilesEnded
	Paths []string // only set for FilesEntered
}
