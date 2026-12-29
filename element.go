// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/taffy.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/geometry.rs

package gpui

import "github.com/gosuda/go-pui/internal/layout"

// Element is a part of the UI. Elements describe one frame: build new ones each
// time the window renders.
type Element interface {
	// build adds the element and its children to the layout tree.
	build(b builder) box
}

type builder struct {
	window *Window
	tree   *layout.Tree // lengths are in device pixels
	scale  float32
	text   textSystem
	style  textStyle  // inherited from the parents
	key    elementKey // of the parent
	index  int        // among the parent's children
}

// box is an element that has been added to a layout tree.
type box struct {
	node     layout.NodeID
	children []box
	// paint draws the element. Width is the unrounded width from layout.
	// Paint calls children with the canvas to draw them on.
	paint func(c *Canvas, bounds Bounds, width Pixels, children func(*Canvas))
}

// paintElement lays out root in the whole canvas and draws it in w.
func (c *Canvas) paintElement(w *Window, root Element) {
	tree := layout.NewTree()
	b := root.build(builder{window: w, tree: tree, scale: c.scale, text: c.text, style: defaultTextStyle})
	tree.Compute(b.node, layout.Size[layout.AvailableSpace]{
		Width:  layout.Definite(float32(c.size.Width) * c.scale),
		Height: layout.Definite(float32(c.size.Height) * c.scale),
	})
	c.paintBox(tree, b, layout.Point[float32]{})
}

// paintBox draws b. Origin is the unrounded position of its parent, which is
// also its containing block because every element is positioned. Rounding only
// the final edges keeps adjacent elements free of gaps.
func (c *Canvas) paintBox(tree *layout.Tree, b box, origin layout.Point[float32]) {
	l := tree.Layout(b.node)
	origin.X += l.Location.X
	origin.Y += l.Location.Y
	left, top := round(origin.X), round(origin.Y)
	bounds := Bounds{
		Origin: Point{Pixels(left / c.scale), Pixels(top / c.scale)},
		Size: Size{
			Pixels((round(origin.X+l.Size.Width) - left) / c.scale),
			Pixels((round(origin.Y+l.Size.Height) - top) / c.scale),
		},
	}
	b.paint(c, bounds, Pixels(l.Size.Width/c.scale), func(c *Canvas) {
		for _, child := range b.children {
			c.paintBox(tree, child, origin)
		}
	})
}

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
