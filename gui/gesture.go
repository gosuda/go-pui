// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/interactive.rs

package gui

// GesturePhase says where in a trackpad gesture an event belongs.
//
// It follows GPUI's TouchPhase, which is based on the winit enum of the same
// name (https://github.com/rust-windowing/winit), licensed under Apache-2.0.
type GesturePhase int

const (
	// GestureMoved is also the phase of a mouse wheel, and of the scrolling that
	// goes on after the fingers have left the trackpad.
	GestureMoved GesturePhase = iota
	GestureStarted
	GestureEnded // also if the system cancels the gesture
)

// PinchEvent is a step of a pinch with two fingers on a trackpad.
type PinchEvent struct {
	Position  Point   // of the pointer in the window
	Delta     float32 // the change in size since the last event: 0.1 is 10% larger
	Phase     GesturePhase
	Modifiers Modifiers
}

// OnPinch calls fn when the user pinches over the element. Elements in front,
// such as its children, handle the event first.
func (d *DivElement) OnPinch(fn func(e PinchEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.pinch = append(d.interactivity.pinch, fn)
	return d
}
