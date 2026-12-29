// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/tree/layout.rs

package layout

type RunMode uint8

const (
	// PerformLayout computes the size of a node and places its descendants.
	PerformLayout RunMode = iota
	// ComputeSize computes only the size, in the requested axis.
	ComputeSize
	// PerformHiddenLayout zeroes the layout of a node and its descendants.
	PerformHiddenLayout
)

type SizingMode uint8

const (
	// ContentSize ignores the size styles of the node.
	ContentSize SizingMode = iota
	// InherentSize takes the size styles of the node into account.
	InherentSize
)

type RequestedAxis uint8

const (
	RequestHorizontal RequestedAxis = iota
	RequestVertical
	RequestBoth
)

// Input holds the constraints a parent passes to a child.
type Input struct {
	RunMode    RunMode
	SizingMode SizingMode
	Axis       RequestedAxis

	// KnownDimensions are fixed border-box dimensions.
	KnownDimensions Size[Float]
	// KnownDimensionsAreDefinite is false for a known dimension that derives
	// from the content of the node, which percentages of its children must not
	// resolve against. It has no meaning where the dimension is not known.
	KnownDimensionsAreDefinite Size[bool]
	// ParentSize is the basis for percentages.
	ParentSize Size[Float]
	// AvailableSpace is the space for the border box. The parent has already
	// subtracted the margins of the node.
	AvailableSpace Size[AvailableSpace]
	// VerticalMarginsAreCollapsible matters only to block layout.
	VerticalMarginsAreCollapsible Line[bool]
}

// MarginSet is a set of margins that collapse into one.
type MarginSet struct{ positive, negative float32 }

func (m MarginSet) CollapseWithMargin(margin float32) MarginSet {
	if margin >= 0 {
		m.positive = fmax(m.positive, margin)
	} else {
		m.negative = fmin(m.negative, margin)
	}
	return m
}

func (m MarginSet) CollapseWithSet(other MarginSet) MarginSet {
	m.positive = fmax(m.positive, other.positive)
	m.negative = fmin(m.negative, other.negative)
	return m
}

func (m MarginSet) Resolve() float32 { return m.positive + m.negative }

// Baselines are offsets from the top of the border box.
type Baselines struct{ First, Last Float }

// staticEdge is the physical side of the static-position area that the margin
// box of an out-of-flow box aligns to.
type staticEdge uint8

const (
	staticStart staticEdge = iota
	staticCenter
	staticEnd
)

// staticAlign uses fallback instead of edge when safety is Safe and the box
// overflows the area.
type staticAlign struct {
	edge     staticEdge
	safety   Safety
	fallback staticEdge
}

// staticPosition is where an out-of-flow box would go in one axis if it were in
// flow. The alignment is kept because the size of the box is not known yet.
type staticPosition struct {
	// area is relative to the border box of the node that holds the candidate.
	area  Line[float32]
	align staticAlign
}

// oofCandidate is an out-of-flow box on its way up to its containing block,
// which lays it out.
type oofCandidate struct {
	node     NodeID
	order    int
	position Position
	static   Point[staticPosition]
}

func translateCandidates(candidates []oofCandidate, offset Point[float32]) {
	for i := range candidates {
		static := &candidates[i].static
		static.X.area.Start += offset.X
		static.X.area.End += offset.X
		static.Y.area.Start += offset.Y
		static.Y.area.End += offset.Y
	}
}

// oofArea is what the insets of out-of-flow boxes resolve against: the border
// box without its borders and scrollbar gutters.
type oofArea struct {
	size   Size[float32]
	offset Point[float32]
	// grid is set if the containing block is a grid container. The boxes then go
	// into the grid area that their placement selects.
	grid *gridLines
}

// Output is the result of laying out one node.
type Output struct {
	Size      Size[float32]
	Baselines Baselines

	// The margin fields matter only to block layout.
	TopMargin, BottomMargin   MarginSet
	MarginsCanCollapseThrough bool

	// OOFCandidates holds, in document order, the out-of-flow descendants that
	// are not laid out yet. Only PerformLayout produces them.
	OOFCandidates []oofCandidate
	// OOFArea is absent for leaves and for ComputeSize.
	OOFArea Option[oofArea]
}
