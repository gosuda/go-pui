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

const (
	styleFullSizeContentView = 1 << 15
	titleHidden              = 1
)

// OnMoveArea sets the function that reports whether a press of the left button
// at a position, in points, moves the window.
func (w *Window) OnMoveArea(fn func(x, y float64) bool) { w.onMoveArea = fn }

// opaqueTitleBarRect tells AppKit which part of the title bar belongs to the
// app. Otherwise AppKit moves the window from there and delays clicks.
func opaqueTitleBarRect(view objc.ID, _ objc.SEL) rect {
	w := current.views[view]
	if w == nil || objc.Send[uint](w.native, sel("styleMask"))&styleFullSizeContentView == 0 {
		return rect{}
	}
	return objc.Send[rect](view, sel("bounds"))
}

// pressTitleBar moves the window with the mouse, or does what the user chose
// for a double click on a title bar. It reports false if the press is not on
// an area that moves the window.
func (w *Window) pressTitleBar(e platform.MouseEvent, native objc.ID) bool {
	if e.Kind != platform.MouseDown || e.Button != 0 || w.onMoveArea == nil || !w.onMoveArea(e.X, e.Y) {
		return false
	}
	if e.Clicks != 2 {
		w.native.Send(sel("performWindowDragWithEvent:"), native)
		return true
	}
	action := class("NSUserDefaults").Send(sel("standardUserDefaults")).Send(sel("stringForKey:"), nsString("AppleActionOnDoubleClick"))
	name := ""
	if action != 0 {
		name = objc.Send[string](action, sel("UTF8String"))
	}
	switch name {
	case "None":
	case "Minimize":
		w.Minimize()
	default:
		w.SetMaximized(!w.IsMaximized())
	}
	return true
}
