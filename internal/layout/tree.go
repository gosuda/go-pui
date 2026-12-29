// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/tree/taffy_tree.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/tree/traits.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/mod.rs

// Package layout computes CSS flexbox, grid and block layouts.
package layout

import "slices"

// NodeID identifies a node of a Tree. The zero value is no node, and the ID of
// a removed node is never used again.
type NodeID uint64

// Layout is the computed box of a node.
type Layout struct {
	// Order is the paint order of the node among its siblings.
	Order int
	// Location is the position of the border box relative to the border box of
	// Tree.ContainingBlock.
	Location Point[float32]
	// Size is the size of the border box.
	Size                    Size[float32]
	ScrollbarSize           Size[float32]
	Margin, Padding, Border Rect[float32]
}

type nodeData struct {
	style    Style
	measure  MeasureFunc
	parent   NodeID
	children []NodeID
	cache    cache
	layout   Layout
	// holder is the containing block of an out-of-flow node.
	holder NodeID
}

// Tree holds nodes with their styles and layouts. Its methods panic when given
// a node that is not in the tree.
type Tree struct {
	nodes map[NodeID]*nodeData
	last  NodeID
}

func NewTree() *Tree { return &Tree{nodes: map[NodeID]*nodeData{}} }

// NewLeaf adds a node without children. A nil measure means no content.
func (t *Tree) NewLeaf(style Style, measure MeasureFunc) NodeID {
	t.last++
	t.nodes[t.last] = &nodeData{style: style, measure: measure, cache: newCache()}
	return t.last
}

// NewNode adds a node and moves the given children to it.
func (t *Tree) NewNode(style Style, children ...NodeID) NodeID {
	node := t.NewLeaf(style, nil)
	t.SetChildren(node, children)
	return node
}

// Remove deletes a node. Its children stay in the tree without a parent.
func (t *Tree) Remove(node NodeID) {
	n := t.nodes[node]
	t.detach(node)
	for _, child := range n.children {
		t.nodes[child].parent = 0
	}
	delete(t.nodes, node)
}

func (t *Tree) detach(node NodeID) {
	n := t.nodes[node]
	if n.parent == 0 {
		return
	}
	parent := t.nodes[n.parent]
	parent.children = slices.DeleteFunc(parent.children, func(id NodeID) bool { return id == node })
	t.MarkDirty(n.parent)
	n.parent = 0
}

// SetChildren replaces the children of node, taking the new ones from their
// previous parents. The old children stay in the tree.
func (t *Tree) SetChildren(node NodeID, children []NodeID) {
	n := t.nodes[node]
	for _, child := range n.children {
		t.nodes[child].parent = 0
	}
	n.children = nil
	for _, child := range children {
		t.detach(child)
		t.nodes[child].parent = node
	}
	n.children = slices.Clone(children)
	t.MarkDirty(node)
}

func (t *Tree) SetStyle(node NodeID, style Style) {
	t.nodes[node].style = style
	t.MarkDirty(node)
}

// MarkDirty discards the cached results of node and its ancestors. Call it when
// the content that a MeasureFunc measures has changed.
func (t *Tree) MarkDirty(node NodeID) {
	// The ancestors of a node with an empty cache are dirty already.
	for node != 0 && t.nodes[node].cache.clear() {
		node = t.nodes[node].parent
	}
}

// Dirty reports whether the layout of node has to be computed again.
func (t *Tree) Dirty(node NodeID) bool { return t.nodes[node].cache.empty }

// Layout returns the result of the last Compute. Lengths are not rounded.
func (t *Tree) Layout(node NodeID) Layout { return t.nodes[node].layout }

// ContentSize returns the size that the border box of node needs to hold all of
// its children, with its padding and border after them. Fixed children do not
// count.
func (t *Tree) ContentSize(node NodeID) Size[float32] {
	n := t.nodes[node]
	l := &n.layout
	var size Size[float32]
	for _, id := range n.children {
		child := t.nodes[id]
		if child.style.Display == DisplayNone || child.style.Position == Fixed {
			continue
		}
		c := &child.layout
		right := c.Location.X + c.Size.Width + c.Margin.Right + l.Border.Right
		bottom := c.Location.Y + c.Size.Height + c.Margin.Bottom + l.Border.Bottom
		if !child.style.Position.outOfFlow() {
			right += l.Padding.Right
			bottom += l.Padding.Bottom
		}
		size.Width = max(size.Width, right)
		size.Height = max(size.Height, bottom)
	}
	return size
}

// Parent returns 0 for a node without a parent.
func (t *Tree) Parent(node NodeID) NodeID { return t.nodes[node].parent }

// ContainingBlock returns the node that Layout.Location is relative to: the
// parent, or for an out-of-flow node the ancestor that positioned it. It is 0
// for the root.
func (t *Tree) ContainingBlock(node NodeID) NodeID {
	n := t.nodes[node]
	if n.style.Position.outOfFlow() {
		return n.holder
	}
	return n.parent
}

func (t *Tree) style(node NodeID) *Style { return &t.nodes[node].style }

func (t *Tree) children(node NodeID) []NodeID { return t.nodes[node].children }

func (t *Tree) setLayout(node NodeID, layout Layout) { t.nodes[node].layout = layout }

// measureChild returns the size of a node without placing its descendants. It
// treats all known dimensions as definite.
func (t *Tree) measureChild(node NodeID, in *Input) Size[float32] {
	in.RunMode = ComputeSize
	in.KnownDimensionsAreDefinite = Size[bool]{true, true}
	return t.layoutChild(node, in).Size
}

func (t *Tree) layoutChild(node NodeID, in *Input) Output {
	if in.RunMode == PerformHiddenLayout {
		t.layoutHidden(node)
		return Output{}
	}
	n := t.nodes[node]
	if out, ok := n.cache.get(in); ok {
		return out
	}

	var out Output
	switch {
	case n.style.Display == DisplayNone:
		t.layoutHidden(node)
	case len(n.children) > 0 && n.style.Display == DisplayBlock:
		out = computeBlock(t, node, in)
	case len(n.children) > 0 && n.style.Display == DisplayGrid:
		out = computeGrid(t, node, in)
	case len(n.children) > 0:
		out = computeFlexbox(t, node, in)
	default:
		out = computeLeaf(in, &n.style, n.measure)
	}
	if in.RunMode == PerformLayout {
		t.layoutOOF(node, &out)
	}
	n.cache.store(in, out)
	return out
}

// layoutHidden zeroes the layouts of node and its descendants.
func (t *Tree) layoutHidden(node NodeID) {
	n := t.nodes[node]
	n.cache.clear()
	n.layout = Layout{}
	n.holder = n.parent
	for _, child := range n.children {
		t.layoutHidden(child)
	}
}

// Compute lays out root and its descendants. The available space is the initial
// containing block, whose origin is the origin of the layout of root.
func (t *Tree) Compute(root NodeID, available Size[AvailableSpace]) {
	style := t.style(root)
	icb := mapSize(available, AvailableSpace.Definite)

	var layout Layout
	var candidates []oofCandidate
	if style.Position.outOfFlow() && bothValid(icb) {
		layout, candidates = t.layoutOOFRoot(root, unwrapSize(icb, Size[float32]{}))
	} else {
		layout, candidates = t.layoutInFlowRoot(root, available)
	}
	if len(candidates) == 0 {
		return
	}

	// The initial containing block positions the boxes that no node claimed. In
	// an axis without a definite size, the padding box of the root replaces it.
	padded := sumAxes(layout.Border)
	area := oofArea{
		size:   subSize(subSize(layout.Size, padded), layout.ScrollbarSize),
		offset: Point[float32]{layout.Border.Left, layout.Border.Top},
	}
	if icb.Width.Valid {
		area.size.Width = fmax(icb.Width.Value-layout.ScrollbarSize.Width, 0)
		area.offset.X = -layout.Location.X
	}
	if icb.Height.Valid {
		area.size.Height = fmax(icb.Height.Value-layout.ScrollbarSize.Height, 0)
		area.offset.Y = -layout.Location.Y
	}
	t.positionOOF(root, candidates, area, style.Direction, style.Overflow, claimAll)
}

func (t *Tree) layoutOOFRoot(root NodeID, icb Size[float32]) (Layout, []oofCandidate) {
	style := t.style(root)
	t.nodes[root].holder = 0
	candidate := oofCandidate{node: root, position: style.Position}
	if style.Direction == RTL {
		candidate.static.X = staticPosition{
			area:  Line[float32]{icb.Width, icb.Width},
			align: staticAlign{edge: staticEnd},
		}
	}
	return t.layoutOOFBox(candidate, oofArea{size: icb}, style.Direction, Point[Overflow]{})
}

func (t *Tree) layoutInFlowRoot(root NodeID, available Size[AvailableSpace]) (Layout, []oofCandidate) {
	style := t.style(root)
	t.nodes[root].holder = 0
	icb := mapSize(available, AvailableSpace.Definite)
	margin := resolveRect(style.Margin, icb.Width)
	margins := sumAxes(margin)

	space := Size[AvailableSpace]{
		Width:  available.Width.sub(margins.Width).maybeMax(Some[float32](0)),
		Height: available.Height.sub(margins.Height).maybeMax(Some[float32](0)),
	}

	var known Size[Float]
	if style.Display == DisplayBlock {
		paddingBorder := sumAxes(addRect(resolveRect(style.Padding, icb.Width), resolveRect(style.Border, icb.Width)))
		known = fixedSize(style.borderBoxSizes(icb, paddingBorder))
		known.Width = optMax(known.Width.Or(space.Width.Definite()), Some(paddingBorder.Width))
		known.Height = optMax(known.Height, Some(paddingBorder.Height))
	}

	out := t.layoutChild(root, &Input{
		RunMode:                    PerformLayout,
		KnownDimensions:            known,
		SizingMode:                 InherentSize,
		Axis:                       RequestBoth,
		KnownDimensionsAreDefinite: Size[bool]{true, true},
		ParentSize:                 icb,
		AvailableSpace:             space,
	})

	location := Point[float32]{margin.Left, margin.Top}
	if style.Direction == RTL && icb.Width.Valid {
		location.X = icb.Width.Value - out.Size.Width - margin.Right
	}
	if style.Position == Relative {
		negate := func(v float32) float32 { return -v }
		left := style.Inset.Left.resolve(icb.Width)
		right := mapFloat(style.Inset.Right.resolve(icb.Width), negate)
		top := style.Inset.Top.resolve(icb.Height)
		bottom := mapFloat(style.Inset.Bottom.resolve(icb.Height), negate)
		if style.Direction == RTL {
			left, right = right, left
		}
		location.X += left.Or(right).UnwrapOr(0)
		location.Y += top.Or(bottom).UnwrapOr(0)
	}

	gutter := style.scrollbarGutter()
	layout := Layout{
		Location:      location,
		Size:          out.Size,
		ScrollbarSize: Size[float32]{gutter.X, gutter.Y},
		Margin:        margin,
		Padding:       resolveRect(style.Padding, icb.Width),
		Border:        resolveRect(style.Border, icb.Width),
	}
	t.setLayout(root, layout)
	return layout, out.OOFCandidates
}
