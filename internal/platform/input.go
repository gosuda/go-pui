// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package platform

// Range is a range of UTF-16 code units, which AppKit counts text in.
type Range struct{ Start, End int }

// InputHandler is the text field that an input method edits. Methods that
// return a bool report whether there is a result.
type InputHandler interface {
	// AcceptsText reports whether an input method can take a key that types a
	// character before OnKey gets it.
	AcceptsText(KeyEvent) bool
	SelectedRange() (Range, bool)
	// MarkedRange returns the text that is still being composed.
	MarkedRange() (Range, bool)
	// Text returns the text in a range, and the range adjusted to the text.
	Text(Range) (string, Range, bool)
	// Replace replaces a range and ends the composition. A nil range is the
	// marked text, or the selection if there is none.
	Replace(r *Range, text string)
	// Mark is like Replace, but the new text is still being composed. Selected
	// is relative to the new text.
	Mark(r *Range, text string, selected *Range)
	// Unmark ends the composition and keeps its text.
	Unmark()
	// Bounds returns where a range is, in points from the top left of the
	// content area.
	Bounds(Range) (x, y, width, height float64, ok bool)
	// IndexAt returns the index of the character at a position.
	IndexAt(x, y float64) (int, bool)
}
