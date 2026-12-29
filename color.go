// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/color.rs

package gpui

// Color is an sRGB color with straight alpha. Components range from 0 to 1,
// and the zero value is transparent.
type Color struct{ R, G, B, A float32 }

// RGB returns the opaque color 0xRRGGBB.
func RGB(hex uint32) Color { return RGBA(hex<<8 | 0xff) }

// RGBA returns the color 0xRRGGBBAA.
func RGBA(hex uint32) Color {
	component := func(shift int) float32 { return float32(hex>>shift&0xff) / 255 }
	return Color{component(24), component(16), component(8), component(0)}
}
