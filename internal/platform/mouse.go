// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/events.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package platform

// MouseKind says what a MouseEvent reports.
type MouseKind int

const (
	MouseDown MouseKind = iota
	MouseUp
	MouseMove
	MouseExit // the pointer left the window
	MouseScroll
	MousePinch
)

// Phase says where in a trackpad gesture an event belongs.
//
// It follows GPUI's TouchPhase, which is based on the winit enum of the same
// name (https://github.com/rust-windowing/winit), licensed under Apache-2.0.
type Phase int

const (
	PhaseMoved Phase = iota // also for devices without gestures
	PhaseStarted
	PhaseEnded
)

// MouseEvent is a mouse event in a window.
type MouseEvent struct {
	Kind   MouseKind
	X, Y   float64 // in points from the top left of the content area
	Button int     // AppKit's number, or -1 if a move has no button pressed
	Clicks int     // 2 for a double click; only set for MouseDown and MouseUp

	// Only set for MouseScroll. Positive values scroll right and down.
	ScrollX, ScrollY float64
	Lines            bool // they count lines instead of points

	Zoom  float64 // only set for MousePinch; 0.1 is 10% larger
	Phase Phase   // only set for MouseScroll and MousePinch

	Modifiers
}

// Modifiers are the modifier keys that are held down. Platform is Command.
type Modifiers struct{ Control, Alt, Shift, Platform, Function bool }
