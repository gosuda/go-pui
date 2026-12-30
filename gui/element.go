// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/taffy.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/view.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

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
	scroll   *ScrollHandle // nil unless the element scrolls
	// paint draws the element. Width is the unrounded width from layout.
	// Paint calls children with the canvas to draw them on.
	paint func(c *Canvas, bounds Bounds, width Pixels, children func(*Canvas))
	// overlay replaces paint for elements that are drawn elsewhere. Origin is the
	// unrounded position of the parent.
	overlay func(c *Canvas, origin layout.Point[float64])
	rows    *rows // replaces paint for the content of a UniformList or List
}

// paintElement lays out root in the whole canvas and draws it in w.
func (c *Canvas) paintElement(w *Window, root Element) {
	tree := layout.NewTree()
	b := root.build(builder{window: w, tree: tree, scale: c.scale, text: c.text, style: defaultTextStyle})
	tree.Compute(b.node, layout.Size[layout.AvailableSpace]{
		Width:  layout.Definite(float32(c.size.Width) * c.scale),
		Height: layout.Definite(float32(c.size.Height) * c.scale),
	})
	c.paintRoot(w, tree, b, layout.Point[float64]{})
}

// paintBox draws b. Origin is the unrounded position of its parent, which is
// also its containing block because every element is positioned. Rounding only
// the final edges keeps adjacent elements free of gaps.
func (c *Canvas) paintBox(tree *layout.Tree, b box, origin layout.Point[float64]) {
	if b.overlay != nil {
		b.overlay(c, origin)
		return
	}
	l := tree.Layout(b.node)
	origin.X += float64(l.Location.X)
	origin.Y += float64(l.Location.Y)
	if b.rows != nil {
		b.rows.paint(c, origin, l.Size.Width)
		return
	}
	scale := float64(c.scale)
	left, top := round(origin.X), round(origin.Y)
	bounds := Bounds{
		Origin: Point{Pixels(left / scale), Pixels(top / scale)},
		Size: Size{
			Pixels((round(origin.X+float64(l.Size.Width)) - left) / scale),
			Pixels((round(origin.Y+float64(l.Size.Height)) - top) / scale),
		},
	}
	b.paint(c, bounds, Pixels(l.Size.Width/c.scale), func(c *Canvas) {
		c.parent = bounds // the element has made this canvas for its children
		content := origin // changing origin here would move it to the heap
		if b.scroll != nil {
			offset := b.scroll.place(tree, b, scale)
			content.X -= offset.X
			content.Y -= offset.Y
		}
		for _, child := range b.children {
			c.paintBox(tree, child, content)
		}
	})
}

// Renderer is a *T that can be shown in a window. Render turns its state into
// elements, and runs for every frame.
type Renderer[T any] interface {
	*T
	Render(w *Window, cx *Context[T]) Element
}

// View returns an element that shows an entity inside another view.
func View[T any, V Renderer[T]](e Entity[T]) Element {
	return view(func(w *Window, cx *App) Element {
		return V(e.Read(cx)).Render(w, e.context(cx))
	})
}

type view func(w *Window, cx *App) Element

func (v view) build(b builder) box { return v(b.window, b.window.app).build(b) }

// PaintFunc is an element that fills its parent and draws itself. Bounds is
// its position on the canvas.
type PaintFunc func(c *Canvas, bounds Bounds)

func (fn PaintFunc) build(b builder) box {
	style := layout.DefaultStyle()
	style.Size = layout.Size[layout.Length]{Width: layout.Percent(1), Height: layout.Percent(1)}
	return box{
		node: b.tree.NewLeaf(style, nil),
		paint: func(c *Canvas, bounds Bounds, _ Pixels, _ func(*Canvas)) {
			styled := *c
			styled.style = b.style
			fn(&styled, bounds)
		},
	}
}
