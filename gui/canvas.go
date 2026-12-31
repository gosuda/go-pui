// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/geometry.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/util.rs

package gui

import (
	"log/slog"
	"math"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// Quad is a rectangle with optional rounded corners and borders. Borders are
// drawn inside Bounds.
type Quad struct {
	Bounds       Bounds
	Background   Color
	CornerRadii  Corners
	BorderWidths Edges
	BorderColor  Color
	BorderDashed bool // see DivElement.BorderDashed
}

// BoxShadow describes a shadow behind a rectangle.
type BoxShadow struct {
	Color        Color
	Offset       Point
	BlurRadius   Pixels
	SpreadRadius Pixels // grows the shadow, or shrinks it when negative
	Inset        bool   // draws it inside the edge instead, over the background and under the border
}

// Canvas draws one frame of a window. Later calls paint over earlier ones. It
// is only valid during the PaintFunc call that receives it.
type Canvas struct {
	scene   *scene.Scene
	size    Size
	scale   float32
	mask    scene.Rect // clips everything painted
	opacity float32    // multiplies the alpha of everything painted
	text    textSystem
	style   textStyle // of the elements around a PaintFunc

	parent   Bounds          // of the element whose children are painted
	deferred *[]deferredDraw // elements to paint later
}

type textSystem interface {
	Shape(s string, font text.Font, size float32, changes ...text.FontChange) *text.Line
	Dilation(r, g, b float32) uint8
	Glyph(text.Raster) (scene.Tile, error)
	Icon(v *scene.Vector, width, height int) (scene.Tile, error)
	Mask(scene.MaskKey) (scene.Tile, bool)
	AddMask(scene.MaskKey, text.Bitmap) (scene.Tile, error)
}

func newCanvas(s *scene.Scene, size Size, scale float32, text textSystem) *Canvas {
	c := &Canvas{scene: s, size: size, scale: scale, opacity: 1, text: text, style: defaultTextStyle}
	c.mask = c.scaleBounds(Bounds{Size: size}, floor)
	return c
}

// Size returns the size of the window's content area.
func (c *Canvas) Size() Size { return c.size }

// clipped returns a canvas that paints only inside b and the current mask.
func (c Canvas) clipped(b Bounds) *Canvas {
	c.mask = intersect(c.mask, c.scaleBounds(b, floor))
	return &c
}

// faded returns a canvas that multiplies the alpha of all colors by opacity.
func (c Canvas) faded(opacity float32) *Canvas {
	c.opacity *= min(max(0, opacity), 1)
	return &c
}

func (c *Canvas) color(v Color) scene.Color {
	v.A *= c.opacity
	return scene.Color(v)
}

func intersect(a, b scene.Rect) scene.Rect {
	left, top := max(a.X, b.X), max(a.Y, b.Y)
	return scene.Rect{
		X:      left,
		Y:      top,
		Width:  max(0, min(a.X+a.Width, b.X+b.Width)-left),
		Height: max(0, min(a.Y+a.Height, b.Y+b.Height)-top),
	}
}

func empty(r scene.Rect) bool { return r.Width <= 0 || r.Height <= 0 }

// PaintQuad draws q, aligned to device pixels.
func (c *Canvas) PaintQuad(q Quad) {
	bounds := c.scaleBounds(q.Bounds, round)
	widths := scene.Edges{
		Top:    strokeWidth(q.BorderWidths.Top, c.scale),
		Right:  strokeWidth(q.BorderWidths.Right, c.scale),
		Bottom: strokeWidth(q.BorderWidths.Bottom, c.scale),
		Left:   strokeWidth(q.BorderWidths.Left, c.scale),
	}
	if widths == (scene.Edges{}) {
		q.BorderColor = Color{}
	}
	background, borderColor := c.color(q.Background), c.color(q.BorderColor)
	if empty(bounds) || empty(intersect(bounds, c.mask)) || (background.A <= 0 && borderColor.A <= 0) {
		return
	}
	add := c.scene.AddQuad
	if q.BorderDashed && borderColor.A > 0 {
		add = c.scene.AddDashedQuad
	}
	add(scene.Quad{
		Bounds:       bounds,
		CornerRadii:  c.scaleRadii(q.CornerRadii, bounds),
		BorderWidths: widths,
		Background:   background,
		BorderColor:  borderColor,
		ContentMask:  c.mask,
	})
}

// PaintShadow draws the shadow of a rectangle. Paint it before the rectangle, or
// after it if the shadow is inset.
func (c *Canvas) PaintShadow(bounds Bounds, radii Corners, shadow BoxShadow) {
	if shadow.Inset {
		c.paintInsetShadow(bounds, radii, shadow)
		return
	}
	spread := shadow.SpreadRadius
	bounds.Origin.X += shadow.Offset.X - spread
	bounds.Origin.Y += shadow.Offset.Y - spread
	bounds.Size.Width += 2 * spread
	bounds.Size.Height += 2 * spread
	color := c.color(shadow.Color)
	if bounds.Size.Width <= 0 || bounds.Size.Height <= 0 || color.A <= 0 {
		return
	}
	shape := c.scaleBounds(bounds, floor)
	blur := max(0, float32(shadow.BlurRadius)*c.scale)
	blurred := scene.Rect{X: shape.X - 3*blur, Y: shape.Y - 3*blur, Width: shape.Width + 6*blur, Height: shape.Height + 6*blur}
	if empty(intersect(blurred, c.mask)) {
		return
	}
	c.scene.AddShadow(scene.Shadow{
		Bounds: shape,
		CornerRadii: c.scaleRadii(Corners{
			TopLeft:     spreadRadius(radii.TopLeft, spread),
			TopRight:    spreadRadius(radii.TopRight, spread),
			BottomRight: spreadRadius(radii.BottomRight, spread),
			BottomLeft:  spreadRadius(radii.BottomLeft, spread),
		}, shape),
		Color:       color,
		ContentMask: c.mask,
		BlurRadius:  blur,
	})
}

func (c *Canvas) paintInsetShadow(bounds Bounds, radii Corners, shadow BoxShadow) {
	shape, color := c.scaleBounds(bounds, round), c.color(shadow.Color)
	if empty(shape) || empty(intersect(shape, c.mask)) || color.A <= 0 {
		return
	}
	corners, spread := c.scaleRadii(radii, shape), shadow.SpreadRadius
	bounds.Origin.X += shadow.Offset.X + spread
	bounds.Origin.Y += shadow.Offset.Y + spread
	bounds.Size.Width -= 2 * spread
	bounds.Size.Height -= 2 * spread
	hole := c.scaleBounds(bounds, round)
	if empty(hole) {
		c.scene.AddQuad(scene.Quad{Bounds: shape, CornerRadii: corners, Background: color, ContentMask: c.mask})
		return
	}
	c.scene.AddInsetShadow(scene.InsetShadow{
		Bounds:      shape,
		CornerRadii: corners,
		Hole:        hole,
		HoleRadii: c.scaleRadii(Corners{
			TopLeft:     spreadRadius(radii.TopLeft, -spread),
			TopRight:    spreadRadius(radii.TopRight, -spread),
			BottomRight: spreadRadius(radii.BottomRight, -spread),
			BottomLeft:  spreadRadius(radii.BottomLeft, -spread),
		}, hole),
		Color:       color,
		ContentMask: c.mask,
		BlurRadius:  max(0, float32(shadow.BlurRadius)*c.scale),
	})
}

// paintStroke draws a horizontal line, one pixel thick, to the right of origin.
func (c *Canvas) paintStroke(origin Point, width Pixels, color Color) {
	bounds := c.scaleBounds(Bounds{Origin: origin, Size: Size{Width: width}}, round)
	bounds.Height = strokeWidth(1, c.scale)
	painted := c.color(color)
	if painted.A <= 0 || empty(intersect(bounds, c.mask)) {
		return
	}
	c.scene.AddQuad(scene.Quad{Bounds: bounds, Background: painted, ContentMask: c.mask})
}

// paintWave draws a wavy line like paintStroke. It is three pixels high.
func (c *Canvas) paintWave(origin Point, width Pixels, color Color) {
	bounds := c.scaleBounds(Bounds{Origin: origin, Size: Size{Width: width}}, round)
	bounds.Height = 3 * c.scale // not rounded, so the wave looks the same at every scale
	painted := c.color(color)
	if painted.A <= 0 || empty(intersect(bounds, c.mask)) {
		return
	}
	c.scene.AddWave(scene.Wave{Bounds: bounds, Color: painted, ContentMask: c.mask, Thickness: strokeWidth(1, c.scale)})
}

// paintRow draws glyphs with the start of their baseline at origin.
func (c *Canvas) paintRow(origin Point, row text.Row, color Color) {
	dilation := c.text.Dilation(color.R, color.G, color.B)
	painted := c.color(color)
	for _, run := range row.Runs {
		for _, g := range run.Glyphs {
			x := (float32(origin.X) + g.X - row.X) * c.scale
			y := round((float32(origin.Y) + g.Y) * c.scale)
			image := text.Raster{Font: run.Font, Glyph: g.ID, Color: run.Color, Scale: c.scale}
			kind, tint := scene.ColorGlyphs, scene.Color{A: c.opacity}
			if run.Color {
				x = round(x)
			} else {
				kind, tint = scene.Glyphs, painted
				image.Dilation = dilation
				// Place glyphs to a quarter of a pixel, which keeps spacing even.
				quarters := round(x * 4)
				x = floor(quarters / 4)
				image.Shift = uint8(quarters - x*4)
			}
			if tint.A <= 0 {
				continue
			}
			tile, err := c.text.Glyph(image)
			if err != nil {
				slog.Error("go-pui: draw glyph", "error", err)
				continue
			}
			bounds := scene.Rect{
				X:      x + float32(tile.Left),
				Y:      y + float32(tile.Top),
				Width:  float32(tile.Width),
				Height: float32(tile.Height),
			}
			if empty(intersect(bounds, c.mask)) {
				continue
			}
			c.scene.AddGlyph(kind, tile.Page, scene.Glyph{
				Bounds:      bounds,
				ContentMask: c.mask,
				Tile:        scene.Rect{X: float32(tile.X), Y: float32(tile.Y), Width: bounds.Width, Height: bounds.Height},
				Color:       tint,
			})
		}
	}
}

// round returns the nearest integer, and the one closer to zero for ties.
func round[T float32 | float64](v T) T {
	return T(math.Copysign(math.Ceil(math.Abs(float64(v))-0.5), float64(v)))
}

func floor(v float32) float32 { return float32(math.Floor(float64(v))) }

// scaleBounds converts b to device pixels. snap aligns the near edges, and its
// mirror image aligns the far ones, so floor covers every pixel b touches.
func (c *Canvas) scaleBounds(b Bounds, snap func(float32) float32) scene.Rect {
	left, top := snap(float32(b.Origin.X)*c.scale), snap(float32(b.Origin.Y)*c.scale)
	right := -snap(-float32(b.Origin.X+b.Size.Width) * c.scale)
	bottom := -snap(-float32(b.Origin.Y+b.Size.Height) * c.scale)
	return scene.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// strokeWidth converts w to whole device pixels, keeping thin borders visible.
func strokeWidth(w Pixels, scale float32) float32 {
	if w <= 0 {
		return 0
	}
	return max(1, round(float32(w)*scale))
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
