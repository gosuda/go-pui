// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/img.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/style.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import (
	"image"
	"image/draw"

	"github.com/gosuda/go-pui/internal/layout"
	"github.com/gosuda/go-pui/internal/scene"
)

// Image is a picture that can be drawn. Keep it in the state of a view and use
// it for every frame: its copy on the GPU lives as long as the Image.
type Image struct {
	texture  *scene.Texture
	playback *playback // nil if the image does not move
}

// NewImage copies m, which can come from image.Decode. It can be called from
// any goroutine, so that decoding a large file does not block the UI.
func NewImage(m image.Image) *Image {
	size := m.Bounds().Size()
	pixels := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(pixels, pixels.Rect, m, m.Bounds().Min, draw.Src)
	return &Image{texture: &scene.Texture{Width: size.X, Height: size.Y, Pixels: pixels.Pix}}
}

// Size returns the size in pixels of the image.
func (i *Image) Size() (width, height int) { return i.texture.Width, i.texture.Height }

// ObjectFit is how an image fits into a box with other proportions.
type ObjectFit int

const (
	FitContain   ObjectFit = iota // as large as possible without cutting anything off
	FitCover                      // covers the box, and cuts off the rest
	FitFill                       // stretched to the box
	FitScaleDown                  // like FitContain, but never enlarged
	FitNone                       // in its own size
)

// place returns the bounds of an image with the given size, centered in b.
func (f ObjectFit) place(b Bounds, width, height Pixels) Bounds {
	x, y := b.Size.Width/width, b.Size.Height/height
	scale := Pixels(1)
	switch f {
	case FitFill:
		return b
	case FitContain:
		scale = min(x, y)
	case FitCover:
		scale = max(x, y)
	case FitScaleDown:
		scale = min(x, y, 1)
	}
	size := Size{width * scale, height * scale}
	return Bounds{
		Origin: Point{b.Origin.X + (b.Size.Width-size.Width)/2, b.Origin.Y + (b.Size.Height-size.Height)/2},
		Size:   size,
	}
}

// Img returns a box that shows an image between its background and its
// children. Without a size, it takes one pixel of the layout for each pixel of
// the image. With only a width or a height, it keeps the proportions.
func Img(i *Image) *DivElement {
	d := Div()
	d.image = i
	width, height := i.Size()
	d.natural = Size{Pixels(width), Pixels(height)}
	return d
}

// ObjectFit sets how the image of an Img fits into the box. The default is
// FitContain.
func (d *DivElement) ObjectFit(fit ObjectFit) *DivElement {
	d.fit = fit
	return d
}

// sizeToImage sets the parts of the size that depend on the image or icon.
func (d *DivElement) sizeToImage(style *layout.Style, scale float32) {
	width, height := float32(d.natural.Width), float32(d.natural.Height)
	if width == 0 || height == 0 {
		return
	}
	auto := func(v Length) bool { return v == nil || v.toLayout(scale) == layout.Auto }
	autoWidth, autoHeight := auto(d.size.Width), auto(d.size.Height)
	if !autoWidth && !autoHeight {
		return // with a ratio, layout could make the box higher
	}
	if autoWidth && autoHeight {
		style.Size = layout.Size[layout.Length]{Width: Pixels(width).toLayout(scale), Height: Pixels(height).toLayout(scale)}
	}
	if style.AspectRatio.Valid {
		return
	}
	style.AspectRatio = layout.Some(width / height)
	// Set the other side of a fixed length, or the parent could stretch it.
	if v, ok := d.size.Width.(Pixels); ok && autoHeight {
		style.Size.Height = (v * Pixels(height/width)).toLayout(scale)
	}
	if v, ok := d.size.Height.(Pixels); ok && autoWidth {
		style.Size.Width = (v * Pixels(width/height)).toLayout(scale)
	}
}

// PaintImage draws the part of an image that is inside bounds. The radii apply
// to the corners of that part.
func (c *Canvas) PaintImage(i *Image, bounds Bounds, fit ObjectFit, radii Corners) {
	w, h := i.Size()
	if w == 0 || h == 0 || c.opacity <= 0 {
		return
	}
	whole := fit.place(bounds, Pixels(w), Pixels(h))
	left, top := max(bounds.Origin.X, whole.Origin.X), max(bounds.Origin.Y, whole.Origin.Y)
	visible := Bounds{Point{left, top}, Size{
		min(bounds.Origin.X+bounds.Size.Width, whole.Origin.X+whole.Size.Width) - left,
		min(bounds.Origin.Y+bounds.Size.Height, whole.Origin.Y+whole.Size.Height) - top,
	}}
	area := c.scaleBounds(visible, round)
	if empty(intersect(area, c.mask)) {
		return
	}
	c.scene.AddImage(i.texture, scene.Image{
		Bounds:      area,
		CornerRadii: c.scaleRadii(radii, area),
		ContentMask: c.mask,
		Source: scene.Rect{
			X:      float32((left - whole.Origin.X) / whole.Size.Width),
			Y:      float32((top - whole.Origin.Y) / whole.Size.Height),
			Width:  float32(visible.Size.Width / whole.Size.Width),
			Height: float32(visible.Size.Height / whole.Size.Height),
		},
		Opacity: c.opacity,
	})
}
