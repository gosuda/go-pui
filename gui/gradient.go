// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/color.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_renderer_metal/src/shaders.metal

package gui

import (
	"math"

	"github.com/gosuda/go-pui/internal/scene"
)

// ColorStop is a color at a position on the line of a gradient, from 0 at its
// start to 1 at its end.
type ColorStop struct {
	Color    Color
	Position float32
}

// LinearGradient changes from one color to another along a line through the
// middle of a rectangle. The line is as long as in CSS: its ends have the colors
// of the corners they point to.
type LinearGradient struct {
	Angle    float32 // direction in degrees, clockwise from up: 90 points to the right
	From, To ColorStop
	Oklab    bool // mix the colors in Oklab instead of sRGB, which looks more even
}

// PaintGradient fills a rectangle with g, aligned to device pixels.
func (c *Canvas) PaintGradient(bounds Bounds, radii Corners, g LinearGradient) {
	shape := c.scaleBounds(bounds, round)
	from, to := c.color(g.From.Color), c.color(g.To.Color)
	if empty(shape) || empty(intersect(shape, c.mask)) || (from.A <= 0 && to.A <= 0) {
		return
	}
	if g.Oklab {
		from, to = oklab(from), oklab(to)
	}
	sin, cos := math.Sincos(float64(g.Angle) * math.Pi / 180)
	width, height := float64(shape.Width), float64(shape.Height)
	length := math.Abs(sin)*width + math.Abs(cos)*height
	// Stops at the same position make a sharp edge.
	span := max(float64(g.To.Position-g.From.Position), 1e-4)
	x, y := sin/(length*span), -cos/(length*span)
	gradient := scene.Gradient{
		Bounds:      shape,
		CornerRadii: c.scaleRadii(radii, shape),
		From:        premultiplied(from),
		To:          premultiplied(to),
		ContentMask: c.mask,
		AxisX:       float32(x),
		AxisY:       float32(y),
		Offset:      float32((0.5-float64(g.From.Position))/span - (x*width+y*height)/2),
	}
	if g.Oklab {
		gradient.Oklab = 1
	}
	c.scene.AddGradient(gradient)
}

// premultiplied prepares a color for mixing, so that a transparent one does not
// tint the other.
func premultiplied(c scene.Color) scene.Color {
	return scene.Color{R: c.R * c.A, G: c.G * c.A, B: c.B * c.A, A: c.A}
}

// oklab returns the lightness and the two color axes of c in place of red, green
// and blue. See https://bottosson.github.io/posts/oklab/.
func oklab(c scene.Color) scene.Color {
	linear := func(v float32) float64 { return math.Pow(float64(max(0, v)), 2.2) }
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return scene.Color{
		R: float32(0.2104542553*l + 0.7936177850*m - 0.0040720468*s),
		G: float32(1.9779984951*l - 2.4285922050*m + 0.4505937099*s),
		B: float32(0.0259040371*l + 0.7827717662*m - 0.8086757660*s),
		A: c.A,
	}
}
