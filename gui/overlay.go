// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/anchored.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/deferred.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/geometry.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import "github.com/gosuda/go-pui/internal/layout"

// DeferredElement is an element that Deferred returns.
type DeferredElement struct {
	child    Element
	priority int
}

// Deferred draws child over the rest of the window, without the clipping of the
// elements around it. Its place in the layout stays the same, and it still gets
// their text style, opacity and key events. The mouse reaches the elements
// behind it unless it uses Occlude.
func Deferred(child Element) *DeferredElement { return &DeferredElement{child: child} }

// Priority draws the element over deferred elements with a lower priority. The
// default is 0, and later ones are on top if it is equal. An element is always
// drawn over the deferred one that contains it.
func (e *DeferredElement) Priority(priority int) *DeferredElement {
	e.priority = priority
	return e
}

func (e *DeferredElement) build(b builder) box {
	child := e.child.build(b)
	return box{node: child.node, overlay: func(c *Canvas, origin layout.Point[float64]) {
		d := deferredDraw{canvas: *c, tree: b.tree, box: child, origin: origin, priority: e.priority}
		d.canvas.mask = c.scaleBounds(Bounds{Size: c.size}, floor)
		if b.window != nil {
			d.node = b.window.keys.parent
		}
		*c.deferred = append(*c.deferred, d)
	}}
}

// deferredDraw is an element to draw after the others.
type deferredDraw struct {
	canvas   Canvas
	tree     *layout.Tree
	box      box
	origin   layout.Point[float64] // of the parent
	priority int
	node     int // index of the key node around it
}

// paintRoot draws b and then the deferred elements in it.
func (c *Canvas) paintRoot(w *Window, tree *layout.Tree, b box, origin layout.Point[float64]) {
	c.deferred = new([]deferredDraw)
	c.paintBox(tree, b, origin)
	for len(*c.deferred) > 0 { // drawing one can add others
		next := 0
		for i, d := range *c.deferred {
			if d.priority < (*c.deferred)[next].priority {
				next = i
			}
		}
		d := (*c.deferred)[next]
		*c.deferred = append((*c.deferred)[:next], (*c.deferred)[next+1:]...)
		if w != nil {
			w.keys.parent = d.node
		}
		d.canvas.paintBox(d.tree, d.box, d.origin)
	}
}

// Anchor is a point of a rectangle.
type Anchor int

const (
	TopLeft Anchor = iota
	TopCenter
	TopRight
	LeftCenter
	Center
	RightCenter
	BottomLeft
	BottomCenter
	BottomRight
)

// sides returns 0, 1 or 2 for the start, center or end of each axis.
func (a Anchor) sides() (x, y int) { return int(a) % 3, int(a) / 3 }

// AnchoredElement is an element that Anchored returns.
type AnchoredElement struct {
	child    Element
	anchor   Anchor
	position *Point
	corner   *Anchor // of the parent
	offset   Point
	snap     bool
	margin   Pixels
}

// Anchored places child at a point and keeps it inside the window. The point is
// where the element would be in its parent, unless Position or Attach sets it.
// The child takes no space in the parent, and its size is limited by the window
// instead. Put the element in Deferred to draw it over the others.
//
// If the child does not fit, it moves to the other side of the point.
func Anchored(child Element) *AnchoredElement { return &AnchoredElement{child: child} }

// Anchor sets which point of the child is placed. The default is TopLeft.
func (e *AnchoredElement) Anchor(anchor Anchor) *AnchoredElement {
	e.anchor = anchor
	return e
}

// Position places the child at p in the window, such as at the pointer.
func (e *AnchoredElement) Position(p Point) *AnchoredElement {
	e.position = &p
	return e
}

// Attach places the child at a corner of the parent. A dropdown uses BottomLeft,
// and a submenu uses TopRight. If the child is next to the parent and does not
// fit there, it moves to the opposite side of the parent.
func (e *AnchoredElement) Attach(corner Anchor) *AnchoredElement {
	e.position, e.corner = nil, &corner
	return e
}

// Offset moves the child, and is mirrored when the child changes sides.
func (e *AnchoredElement) Offset(offset Point) *AnchoredElement {
	e.offset = offset
	return e
}

// SnapToWindow only moves the child as far as needed to fit, instead of to the
// other side.
func (e *AnchoredElement) SnapToWindow() *AnchoredElement {
	e.snap = true
	return e
}

// WindowMargin keeps the child this far from the edges of the window.
func (e *AnchoredElement) WindowMargin(margin Pixels) *AnchoredElement {
	e.margin = margin
	return e
}

func (e *AnchoredElement) build(b builder) box {
	style := layout.DefaultStyle()
	style.Position = layout.Absolute
	parent := b.tree
	node := parent.NewLeaf(style, nil)
	b.tree = layout.NewTree()
	child := e.child.build(b)
	return box{node: node, overlay: func(c *Canvas, origin layout.Point[float64]) {
		// Lay the child out like the only item of a row as large as the window.
		room := layout.DefaultStyle()
		room.Display = layout.DisplayFlex
		room.AlignItems = layout.Align{Keyword: layout.FlexStart}
		room.Size = layout.Size[layout.Length]{
			Width:  layout.Px(max(0, float32(c.size.Width-2*e.margin)*c.scale)),
			Height: layout.Px(max(0, float32(c.size.Height-2*e.margin)*c.scale)),
		}
		b.tree.Compute(b.tree.NewNode(room, child.node), layout.Size[layout.AvailableSpace]{Width: layout.MaxContent, Height: layout.MaxContent})
		size := b.tree.Layout(child.node).Size

		scale := float64(c.scale)
		at := parent.Layout(node).Location
		target := Bounds{Origin: Point{
			Pixels((origin.X + float64(at.X)) / scale),
			Pixels((origin.Y + float64(at.Y)) / scale),
		}}
		// Around a point, every side of the child can change to the other.
		corner := BottomRight - e.anchor
		if e.position != nil {
			target.Origin = *e.position
		} else if e.corner != nil {
			target, corner = c.parent, *e.corner
		}
		p := e.place(target, corner, Size{Pixels(size.Width / c.scale), Pixels(size.Height / c.scale)}, c.size)
		c.paintBox(b.tree, child, layout.Point[float64]{X: round(float64(p.X) * scale), Y: round(float64(p.Y) * scale)})
	}}
}

// place returns the origin of a child with the given size.
func (e *AnchoredElement) place(target Bounds, corner Anchor, size, window Size) Point {
	cornerX, cornerY := corner.sides()
	anchorX, anchorY := e.anchor.sides()
	return Point{
		X: e.placeAxis(target.Origin.X, target.Size.Width, cornerX, anchorX, e.offset.X, size.Width, window.Width),
		Y: e.placeAxis(target.Origin.Y, target.Size.Height, cornerY, anchorY, e.offset.Y, size.Height, window.Height),
	}
}

func (e *AnchoredElement) placeAxis(start, length Pixels, corner, anchor int, offset, size, window Pixels) Pixels {
	at := func(corner, anchor int, offset Pixels) Pixels {
		return start + length*Pixels(corner)/2 + offset - size*Pixels(anchor)/2
	}
	overflow := func(p Pixels) Pixels {
		return max(0, e.margin-p) + max(0, p+size-(window-e.margin))
	}
	p := at(corner, anchor, offset)
	beside := corner != 1 && corner+anchor == 2 // rather than over the target
	if beside && !e.snap {
		if other := at(2-corner, 2-anchor, -offset); overflow(other) < overflow(p) {
			p = other
		}
	}
	// The start stays visible if the child is too large.
	return max(e.margin, min(p, window-e.margin-size))
}

// OnMouseDownOut calls fn when a mouse button is pressed anywhere but on the
// element, such as to close a menu. Elements inside it count as part of it, even
// if they are drawn elsewhere, as long as they respond to the mouse or use
// Occlude. It runs before the press reaches other elements, and
// App.StopPropagation keeps it from them.
func (d *DivElement) OnMouseDownOut(fn func(e MouseDownEvent, w *Window, cx *App)) *DivElement {
	d.interactivity.mouseDownOut = append(d.interactivity.mouseDownOut, fn)
	return d
}

// pressedOutside reports whether none of the hit elements is h or inside it.
func (w *Window) pressedOutside(h hitbox, hit []hitbox) bool {
	for _, other := range hit {
		for at := other.node; at >= h.node; at = w.keys.nodes[at].parent {
			if at == h.node {
				return false
			}
		}
	}
	return true
}
