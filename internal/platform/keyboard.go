// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/events.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package platform

// KeyKind says what a KeyEvent reports.
type KeyKind int

const (
	KeyDown KeyKind = iota
	KeyUp
	ModifiersChanged // only Modifiers and CapsLock are set
)

// KeyEvent is a keyboard event in a window.
type KeyEvent struct {
	Kind KeyKind
	Modifiers
	Key      string // the key's name, or what it types without modifiers
	Char     string // what the key types, or empty
	Held     bool   // a repeat of a key that is held down
	CapsLock bool
}
