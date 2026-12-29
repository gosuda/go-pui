// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/geometry.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/taffy.rs

package gpui

import "github.com/gosuda/go-pui/internal/layout"

// Pixels is a length in logical pixels, independent of display scale.
type Pixels float32

// Px returns v as Pixels.
func Px(v float32) Pixels { return Pixels(v) }

// Size is a width and height.
type Size struct{ Width, Height Pixels }

// Point is a position. X grows to the right and Y grows down.
type Point struct{ X, Y Pixels }

// Bounds is a rectangle.
type Bounds struct {
	Origin Point
	Size   Size
}

// Corners holds a value for each corner of a rectangle.
type Corners struct{ TopLeft, TopRight, BottomRight, BottomLeft Pixels }

// AllCorners returns Corners with the same radius everywhere.
func AllCorners(r Pixels) Corners { return Corners{r, r, r, r} }

// Edges holds a value for each side of a rectangle.
type Edges struct{ Top, Right, Bottom, Left Pixels }

// AllEdges returns Edges with the same width everywhere.
func AllEdges(w Pixels) Edges { return Edges{w, w, w, w} }

// Length is a size, margin or position: Pixels, Relative or Auto.
type Length interface {
	toLayout(scale float32) layout.Length
}

// DefiniteLength is a Length other than Auto.
type DefiniteLength interface {
	Length
	// pixels resolves the length against the size that fractions refer to.
	pixels(whole Pixels) Pixels
}

// toLayout rounds to device pixels before layout, so that equal lengths stay
// equal wherever they end up.
func (p Pixels) toLayout(scale float32) layout.Length {
	return layout.Px(round(float32(p) * scale))
}

func (p Pixels) pixels(Pixels) Pixels { return p }

type fraction float32

func (f fraction) toLayout(float32) layout.Length { return layout.Percent(float32(f)) }

func (f fraction) pixels(whole Pixels) Pixels { return Pixels(f) * whole }

// Relative returns a fraction of the parent's size: Relative(0.5) is half.
func Relative(v float32) DefiniteLength { return fraction(v) }

type auto struct{}

func (auto) toLayout(float32) layout.Length { return layout.Auto }

// Auto returns the length that layout chooses.
func Auto() Length { return auto{} }
