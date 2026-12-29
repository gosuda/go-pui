// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego/objc"
)

const (
	styleTitled         = 1 << 0
	styleClosable       = 1 << 1
	styleMiniaturizable = 1 << 2
	styleResizable      = 1 << 3

	backingStoreBuffered = 2
)

type point struct{ X, Y float64 }

type size struct{ Width, Height float64 }

type rect struct {
	Origin point
	Size   size
}

// Window is a native window.
type Window struct {
	native  objc.ID // zero once closed
	onClose func()
}

// OpenWindow shows a centered window whose content area has the given size in points.
func (a *App) OpenWindow(title string, width, height float64) (*Window, error) {
	if !(width > 0 && height > 0) {
		return nil, fmt.Errorf("window size must be positive, got %vx%v", width, height)
	}
	native := class("NSWindow").Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		rect{Size: size{width, height}},
		uint(styleTitled|styleClosable|styleMiniaturizable|styleResizable),
		uint(backingStoreBuffered),
		false,
	)
	if native == 0 {
		return nil, errors.New("AppKit could not create a window")
	}
	// windowWillClose releases the window instead.
	native.Send(sel("setReleasedWhenClosed:"), false)
	native.Send(sel("setTitle:"), nsString(title))
	native.Send(sel("setDelegate:"), a.delegate)
	native.Send(sel("center"))

	w := &Window{native: native}
	a.windows[native] = w
	native.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	return w, nil
}

// OnClose sets the function called when the window closes.
func (w *Window) OnClose(fn func()) { w.onClose = fn }

// Close closes the window. Closing a closed window does nothing.
func (w *Window) Close() {
	if w.native != 0 {
		w.native.Send(sel("close"))
	}
}

func windowWillClose(_ objc.ID, _ objc.SEL, notification objc.ID) {
	native := notification.Send(sel("object"))
	w := current.windows[native]
	if w == nil {
		return
	}
	delete(current.windows, native)
	w.native = 0
	native.Send(sel("setDelegate:"), objc.ID(0))
	// AppKit still uses the window during this callback.
	native.Send(sel("autorelease"))
	if w.onClose != nil {
		w.onClose()
	}
}
