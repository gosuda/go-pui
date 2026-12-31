// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/div.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/interactivity.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/style.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/taffy.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window/style.rs

package gui

import "github.com/gosuda/go-pui/internal/layout"

// DivElement is a box that holds other elements. Create one with Div. Its
// methods set styles or add children, and return the same element so that calls
// can be chained.
type DivElement struct {
	// layout holds the styles that do not depend on the display scale.
	layout layout.Style

	// A nil length is the default: zero for margin, padding and gap, and auto
	// for the others.
	inset, margin, padding layout.Rect[Length]
	size, minSize, maxSize layout.Size[Length]
	gap                    layout.Size[Length]
	basis                  Length
	border                 Edges

	background  Color
	gradient    *LinearGradient // replaces background unless nil
	borderColor Color
	dashed      bool
	radii       Corners
	shadows     []BoxShadow
	opacity     float32
	invisible   bool
	text        []func(*textStyle) // changes to the inherited text style

	image *Image // nil unless the element is an Img
	fit   ObjectFit
	icon  *SVG // nil unless the element is an Icon
	// natural is the size of the image or icon, and zero for other elements.
	natural Size

	scrollbar Color // of the thumb; none if transparent

	children []Element

	interactivity interactivity
}

// Div returns an empty box.
func Div() *DivElement {
	d := &DivElement{layout: layout.DefaultStyle(), opacity: 1}
	d.layout.Display = layout.DisplayBlock
	d.layout.Position = layout.Relative
	return d
}

// Child adds a child. Later children are drawn over earlier ones.
func (d *DivElement) Child(child Element) *DivElement { return d.Children(child) }

// Children adds children in order.
func (d *DivElement) Children(children ...Element) *DivElement {
	d.children = append(d.children, children...)
	return d
}

func (d *DivElement) build(parent builder) box {
	key := parent.key.child(d.interactivity.id, parent.index)
	w := parent.window
	if w != nil {
		d = w.styled(d, key)
	}
	parent.key = key
	for _, set := range d.text {
		set(&parent.style)
	}
	scroll := d.scrollHandle(w, key, &parent.style)
	color := parent.style.color
	b := box{scroll: scroll, paint: func(c *Canvas, bounds Bounds, _ Pixels, children func(*Canvas)) {
		if d.invisible || d.layout.Display == layout.DisplayNone {
			return
		}
		if w == nil {
			d.paint(c, bounds, color, children)
			return
		}
		d := d
		if d.image != nil && d.image.playback != nil {
			copied := *d
			copied.image = w.currentFrame(d.image, key, !empty(intersect(c.mask, c.scaleBounds(bounds, round))))
			d = &copied
		}
		if scroll != nil || d.interactivity.needsHitbox() {
			area := intersect(c.mask, c.scaleBounds(bounds, round))
			w.mouse.hitboxes = append(w.mouse.hitboxes, hitbox{&d.interactivity, key, bounds, area, scroll, len(w.keys.nodes)})
		}
		w.keys.inside(&d.interactivity, key, bounds, c.mask, func() {
			d.paint(c, bounds, color, children)
			if scroll != nil && d.scrollbar.A > 0 {
				w.paintScrollbars(c.faded(d.opacity), scroll, key, d.overflowBounds(bounds), d.scrollbar)
			}
		})
	}}
	nodes := make([]layout.NodeID, len(d.children))
	for i, child := range d.children {
		parent.index = i
		built := child.build(parent)
		b.children = append(b.children, built)
		nodes[i] = built.node
	}
	b.node = parent.tree.NewNode(d.layoutStyle(parent.scale), nodes...)
	return b
}

func (d *DivElement) layoutStyle(scale float32) layout.Style {
	length := func(v Length, unset layout.Length) layout.Length {
		if v == nil {
			return unset
		}
		return v.toLayout(scale)
	}
	size := func(s layout.Size[Length], unset layout.Length) layout.Size[layout.Length] {
		return layout.Size[layout.Length]{Width: length(s.Width, unset), Height: length(s.Height, unset)}
	}
	rect := func(r layout.Rect[Length], unset layout.Length) layout.Rect[layout.Length] {
		return layout.Rect[layout.Length]{
			Left:   length(r.Left, unset),
			Right:  length(r.Right, unset),
			Top:    length(r.Top, unset),
			Bottom: length(r.Bottom, unset),
		}
	}
	zero := layout.Px(0)
	style := d.layout
	style.Inset = rect(d.inset, layout.Auto)
	style.Margin = rect(d.margin, zero)
	style.Padding = rect(d.padding, zero)
	style.Border = layout.Rect[layout.Length]{
		Left:   layout.Px(strokeWidth(d.border.Left, scale)),
		Right:  layout.Px(strokeWidth(d.border.Right, scale)),
		Top:    layout.Px(strokeWidth(d.border.Top, scale)),
		Bottom: layout.Px(strokeWidth(d.border.Bottom, scale)),
	}
	style.Size = size(d.size, layout.Auto)
	style.MinSize = size(d.minSize, layout.Auto)
	style.MaxSize = size(d.maxSize, layout.Auto)
	style.Gap = size(d.gap, zero)
	style.FlexBasis = length(d.basis, layout.Auto)
	if d.natural != (Size{}) {
		d.sizeToImage(&style, scale)
	}
	return style
}

func (d *DivElement) paint(c *Canvas, bounds Bounds, textColor Color, children func(*Canvas)) {
	c = c.faded(d.opacity)
	limit := max(0, min(bounds.Size.Width, bounds.Size.Height)/2)
	radii := Corners{
		TopLeft:     min(d.radii.TopLeft, limit),
		TopRight:    min(d.radii.TopRight, limit),
		BottomRight: min(d.radii.BottomRight, limit),
		BottomLeft:  min(d.radii.BottomLeft, limit),
	}
	for _, shadow := range d.shadows {
		if !shadow.Inset {
			c.PaintShadow(bounds, radii, shadow)
		}
	}
	if d.gradient != nil {
		c.PaintGradient(bounds, radii, *d.gradient)
	} else {
		c.PaintQuad(Quad{Bounds: bounds, Background: d.background, CornerRadii: radii})
	}
	for _, shadow := range d.shadows {
		if shadow.Inset {
			c.PaintShadow(bounds, radii, shadow)
		}
	}
	if d.image != nil {
		c.PaintImage(d.image, bounds, d.fit, radii)
	}
	if d.icon != nil {
		c.PaintIcon(d.icon, bounds, textColor)
	}
	if d.layout.Overflow.X == layout.Visible {
		children(c)
	} else {
		children(c.clipped(d.overflowBounds(bounds)))
	}
	// The border covers children that overlap it.
	c.PaintQuad(Quad{Bounds: bounds, CornerRadii: radii, BorderWidths: d.border, BorderColor: d.borderColor, BorderDashed: d.dashed})
}

// overflowBounds returns the area children are clipped to, which leaves out
// visible borders.
func (d *DivElement) overflowBounds(bounds Bounds) Bounds {
	if d.borderColor.A <= 0 {
		return bounds
	}
	bounds.Origin.X += d.border.Left
	bounds.Origin.Y += d.border.Top
	bounds.Size.Width -= d.border.Left + d.border.Right
	bounds.Size.Height -= d.border.Top + d.border.Bottom
	return bounds
}
