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
	alertStyleWarning       = 0
	alertStyleInformational = 1
	alertStyleCritical      = 2

	alertFirstButtonReturn = 1000 // the next buttons count up from it
)

// Prompt asks a question in a sheet of the window and reports true, as macOS
// can show it. It calls done from the event loop with the index of the button,
// or -1 if the sheet ends without one.
func (w *Window) Prompt(prompt platform.Prompt, done func(button int)) bool {
	// Showing the sheet draws the window.
	current.Dispatch(func() {
		if w.native == 0 {
			done(-1)
			return
		}
		alert := newAlert(prompt)
		handler := objc.NewBlock(func(_ objc.Block, response int) {
			alert.Send(sel("autorelease"))
			button := response - alertFirstButtonReturn
			if button < 0 || button >= len(prompt.Buttons) {
				button = -1
			}
			// The sheet is still open here.
			current.Dispatch(func() { done(button) })
		})
		defer handler.Release() // AppKit keeps its own reference
		alert.Send(sel("beginSheetModalForWindow:completionHandler:"), w.native, handler)
	})
	return true
}

// newAlert returns an NSAlert that the caller has to release.
func newAlert(prompt platform.Prompt) objc.ID {
	alert := class("NSAlert").Send(sel("alloc")).Send(sel("init"))
	style := alertStyleInformational
	switch prompt.Level {
	case platform.PromptWarning:
		style = alertStyleWarning
	case platform.PromptCritical:
		style = alertStyleCritical
	}
	alert.Send(sel("setAlertStyle:"), style)
	alert.Send(sel("setMessageText:"), nsString(prompt.Message))
	alert.Send(sel("setInformativeText:"), nsString(prompt.Detail))

	// Return presses the first button and Escape the one that cancels. Space
	// presses the one with the focus, so give that to another one if possible.
	var focus objc.ID
	for i, b := range prompt.Buttons {
		button := alert.Send(sel("addButtonWithTitle:"), nsString(b.Label))
		if b.Cancel {
			button.Send(sel("setKeyEquivalent:"), nsString("\x1b"))
		} else if i > 0 {
			focus = button
		}
	}
	if focus != 0 {
		alert.Send(sel("window")).Send(sel("setInitialFirstResponder:"), focus)
	}
	return alert
}
