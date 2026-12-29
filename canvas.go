// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/geometry.rs

package gpui

import (
	"math"

	"github.com/gosuda/go-pui/internal/scene"
)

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

// Quad is a rectangle with optional rounded corners and borders. Borders are
// drawn inside Bounds.
type Quad struct {
	Bounds       Bounds
	Background   Color
	CornerRadii  Corners
	BorderWidths Edges
	BorderColor  Color
}

// BoxShadow describes a shadow behind a rectangle.
type BoxShadow struct {
	Color        Color
	Offset       Point
	BlurRadius   Pixels
	SpreadRadius Pixels // grows the shadow, or shrinks it when negative
}

// Canvas draws one frame of a window. Later calls paint over earlier ones. It
// is only valid during the OnDraw callback that receives it.
type Canvas struct {
	scene *scene.Scene
	size  Size
	scale float32
}

// Size returns the size of the window's content area.
func (c *Canvas) Size() Size { return c.size }

// PaintQuad draws q, aligned to device pixels.
func (c *Canvas) PaintQuad(q Quad) {
	bounds := c.scaleBounds(q.Bounds, round)
	widths := scene.Edges{
		Top:    c.borderWidth(q.BorderWidths.Top),
		Right:  c.borderWidth(q.BorderWidths.Right),
		Bottom: c.borderWidth(q.BorderWidths.Bottom),
		Left:   c.borderWidth(q.BorderWidths.Left),
	}
	if widths == (scene.Edges{}) {
		q.BorderColor = Color{}
	}
	if bounds.Width <= 0 || bounds.Height <= 0 || (q.Background.A <= 0 && q.BorderColor.A <= 0) {
		return
	}
	c.scene.AddQuad(scene.Quad{
		Bounds:       bounds,
		CornerRadii:  c.scaleRadii(q.CornerRadii, bounds),
		BorderWidths: widths,
		Background:   scene.Color(q.Background),
		BorderColor:  scene.Color(q.BorderColor),
	})
}

// PaintShadow draws the shadow of a rectangle. Paint it before the rectangle.
func (c *Canvas) PaintShadow(bounds Bounds, radii Corners, shadow BoxShadow) {
	spread := shadow.SpreadRadius
	bounds.Origin.X += shadow.Offset.X - spread
	bounds.Origin.Y += shadow.Offset.Y - spread
	bounds.Size.Width += 2 * spread
	bounds.Size.Height += 2 * spread
	if bounds.Size.Width <= 0 || bounds.Size.Height <= 0 || shadow.Color.A <= 0 {
		return
	}
	shape := c.scaleBounds(bounds, floor)
	c.scene.AddShadow(scene.Shadow{
		Bounds: shape,
		CornerRadii: c.scaleRadii(Corners{
			TopLeft:     spreadRadius(radii.TopLeft, spread),
			TopRight:    spreadRadius(radii.TopRight, spread),
			BottomRight: spreadRadius(radii.BottomRight, spread),
			BottomLeft:  spreadRadius(radii.BottomLeft, spread),
		}, shape),
		Color:      scene.Color(shadow.Color),
		BlurRadius: max(0, float32(shadow.BlurRadius)*c.scale),
	})
}

func round(v float32) float32 { return float32(math.Round(float64(v))) }

func floor(v float32) float32 { return float32(math.Floor(float64(v))) }

// scaleBounds converts b to device pixels. snap aligns the near edges, and its
// mirror image aligns the far ones, so floor covers every pixel b touches.
func (c *Canvas) scaleBounds(b Bounds, snap func(float32) float32) scene.Rect {
	left, top := snap(float32(b.Origin.X)*c.scale), snap(float32(b.Origin.Y)*c.scale)
	right := -snap(-float32(b.Origin.X+b.Size.Width) * c.scale)
	bottom := -snap(-float32(b.Origin.Y+b.Size.Height) * c.scale)
	return scene.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// borderWidth converts w to whole device pixels, keeping thin borders visible.
func (c *Canvas) borderWidth(w Pixels) float32 {
	if w <= 0 {
		return 0
	}
	return max(1, round(float32(w)*c.scale))
}

// scaleRadii converts r to device pixels and limits it to half the shorter side.
func (c *Canvas) scaleRadii(r Corners, bounds scene.Rect) scene.Corners {
	limit := min(bounds.Width, bounds.Height) / 2
	scale := func(v Pixels) float32 { return min(max(0, float32(v)*c.scale), limit) }
	return scene.Corners{
		TopLeft:     scale(r.TopLeft),
		TopRight:    scale(r.TopRight),
		BottomRight: scale(r.BottomRight),
		BottomLeft:  scale(r.BottomLeft),
	}
}

// spreadRadius returns the corner radius of a shadow grown by spread. Small
// radii grow by less, so that sharp corners stay sharp.
func spreadRadius(radius, spread Pixels) Pixels {
	growth := Pixels(1)
	if radius < spread {
		d := radius/spread - 1
		growth = 1 + d*d*d
	}
	return max(0, radius+spread*growth)
}
