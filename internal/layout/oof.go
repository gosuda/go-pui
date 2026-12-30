// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/oof.rs

package layout

import "math"

// alignInLine returns the start of a box of the given size that is aligned to
// one side of the container.
func alignInLine(container Line[float32], size float32, edge staticEdge) float32 {
	switch edge {
	case staticEnd:
		return container.End - size
	case staticCenter:
		return (container.Start + container.End - size) / 2
	}
	return container.Start
}

// oofAxis holds the inputs for positioning an out-of-flow box in one axis.
// Coordinates are physical and relative to the start of the oofArea.
// See https://www.w3.org/TR/css-position-3/#abspos-layout.
type oofAxis struct {
	areaSize float32
	// Absent insets and margins are auto.
	inset, margin Line[Float]
	static        staticPosition
	// align is Normal, Stretch, Start, Center or End.
	align  AlignKeyword
	safety Safety
	inline bool
	// reversed is true for the inline axis of an RTL containing block.
	reversed bool
	scrolls  bool
}

func oofAlignKeyword(keyword AlignKeyword) AlignKeyword {
	switch keyword {
	case Normal, Stretch, Center, End:
		return keyword
	case FlexEnd:
		return End
	}
	return Start
}

func (a *oofAxis) startEdge() staticEdge {
	if a.reversed {
		return staticEnd
	}
	return staticStart
}

func (a *oofAxis) alignEdge() staticEdge {
	switch {
	case a.align == Center:
		return staticCenter
	case (a.align == End) != a.reversed:
		return staticEnd
	}
	return staticStart
}

func (a *oofAxis) bothInsets() bool { return a.inset.Start.Valid && a.inset.End.Valid }

// containingBlock returns the inset-modified containing block.
// See https://www.w3.org/TR/css-position-3/#resolving-insets.
func (a *oofAxis) containingBlock() Line[float32] {
	start, end := a.inset.Start, a.inset.End
	block := Line[float32]{Start: start.UnwrapOr(0), End: a.areaSize - end.UnwrapOr(0)}
	startIsWeaker := a.reversed
	switch {
	case start.Valid && !end.Valid:
		startIsWeaker = false
	case !start.Valid && end.Valid:
		startIsWeaker = true
	case !start.Valid && !end.Valid:
		area := a.static.area
		switch a.static.align.edge {
		case staticStart:
			block = Line[float32]{Start: area.Start, End: a.areaSize}
		case staticEnd:
			block = Line[float32]{Start: 0, End: area.End}
		case staticCenter:
			// The block has the same center as the static area, and reaches to the
			// nearer edge of the containing block.
			toStart := (area.Start + area.End) / 2
			toEnd := a.areaSize - toStart
			if math.Abs(float64(toStart)) <= math.Abs(float64(toEnd)) {
				block = Line[float32]{Start: 0, End: 2 * toStart}
			} else {
				block = Line[float32]{Start: a.areaSize - 2*toEnd, End: a.areaSize}
			}
		}
	}

	if block.End < block.Start {
		if startIsWeaker {
			block.Start = block.End
		} else {
			block.End = block.Start
		}
	}
	return block
}

// stretchFit returns the border-box size that fills the containing block.
func (a *oofAxis) stretchFit() float32 {
	block := a.containingBlock()
	return fmax(block.End-block.Start-(a.margin.Start.UnwrapOr(0)+a.margin.End.UnwrapOr(0)), 0)
}

// stretches reports whether an auto size is the stretch-fit size instead of the
// fit-content size. See https://www.w3.org/TR/css-position-3/#abspos-auto-size.
func (a *oofAxis) stretches() bool {
	return a.bothInsets() && (a.align == Stretch || a.align == Normal)
}

// resolveMargins resolves auto margins for a box of the given size.
// See https://www.w3.org/TR/css-position-3/#abspos-margins.
func (a *oofAxis) resolveMargins(size float32) Line[float32] {
	start, end := a.margin.Start, a.margin.End
	margin := Line[float32]{Start: start.UnwrapOr(0), End: end.UnwrapOr(0)}
	if start.Valid && end.Valid || !a.bothInsets() {
		return margin
	}
	block := a.containingBlock()
	free := block.End - block.Start - size
	switch {
	case start.Valid:
		margin.End = free - margin.Start
	case end.Valid:
		margin.Start = free - margin.End
	case free < 0 && a.inline && a.reversed:
		margin.Start = free
	case free < 0 && a.inline:
		margin.End = free
	default:
		margin = Line[float32]{Start: free / 2, End: free / 2}
	}
	return margin
}

// position returns the start of the border box.
// See https://www.w3.org/TR/css-position-3/#abspos-alignment.
func (a *oofAxis) position(size float32, margin Line[float32]) float32 {
	block := a.containingBlock()
	outer := size + margin.Start + margin.End
	overflows := outer > block.End-block.Start

	switch {
	case !a.inset.Start.Valid && !a.inset.End.Valid:
		if a.static.align.safety == Safe && overflows {
			return alignInLine(block, outer, a.startEdge()) + margin.Start
		}
		return alignInLine(a.static.area, outer, a.static.align.edge) + margin.Start
	case !a.inset.End.Valid:
		return block.Start + margin.Start
	case !a.inset.Start.Valid:
		return block.End - size - margin.End
	case !a.margin.Start.Valid || !a.margin.End.Valid:
		// The auto margins have absorbed the free space.
		return block.Start + margin.Start
	}

	edge := a.alignEdge()
	if overflows && a.safety == Safe {
		edge = a.startEdge()
	}
	start := alignInLine(block, outer, edge)
	if overflows && a.safety == DefaultSafety && a.align != Normal {
		// The box may overflow its inset-modified containing block, but not the
		// containing block, except in the direction that scrolls.
		// See https://www.w3.org/TR/css-align-3/#auto-safety-position.
		limit := Line[float32]{Start: fmin(block.Start, 0), End: fmax(block.End, a.areaSize)}
		if a.scrolls && a.reversed {
			limit.Start = float32(math.Inf(-1))
		} else if a.scrolls {
			limit.End = float32(math.Inf(1))
		}
		if outer <= limit.End-limit.Start {
			start = fmax(fmin(start, limit.End-outer), limit.Start)
		} else {
			start = alignInLine(limit, outer, a.startEdge())
		}
	}
	return start + margin.Start
}

// claims reports whether a node is the containing block for out-of-flow boxes
// with position p. Only the root contains fixed boxes.
func (s *Style) claims(p Position) bool { return p == Absolute && s.Position != Static }

func claimAll(Position) bool { return true }

// layoutOOF lays out the candidates that node is the containing block for, and
// leaves the others in out.
func (t *Tree) layoutOOF(node NodeID, out *Output) {
	if !out.OOFArea.Valid {
		return
	}
	style := t.style(node)
	out.OOFCandidates = t.positionOOF(
		node, out.OOFCandidates, out.OOFArea.Value, style.Direction, style.Overflow, style.claims)
}

// positionOOF lays out the claimed candidates with holder as their containing
// block and returns the others. The layout of a box may surface more candidates
// from its subtree, which are claimed in the same way.
func (t *Tree) positionOOF(
	holder NodeID, candidates []oofCandidate, area oofArea,
	direction Direction, overflow Point[Overflow], claims func(Position) bool,
) (unclaimed []oofCandidate) {
	var work []oofCandidate
	sweep := func(candidates []oofCandidate) {
		for _, c := range candidates {
			if claims(c.position) {
				work = append(work, c)
			} else {
				unclaimed = append(unclaimed, c)
			}
		}
	}
	sweep(candidates)
	for i := 0; i < len(work); i++ {
		t.nodes[work[i].node].holder = holder
		layout, surfaced := t.layoutOOFBox(work[i], area, direction, overflow)
		translateCandidates(surfaced, layout.Location)
		sweep(surfaced)
	}
	return unclaimed
}

// layoutOOFBox sizes and places one box. direction and overflow belong to its
// containing block. The returned candidates are relative to the box.
func (t *Tree) layoutOOFBox(
	c oofCandidate, area oofArea, direction Direction, overflow Point[Overflow],
) (Layout, []oofCandidate) {
	style := t.style(c.node)
	if area.grid != nil {
		r := area.grid.absoluteArea(style, area)
		area.size = Size[float32]{r.Right - r.Left, r.Bottom - r.Top}
		area.offset = Point[float32]{r.Left, r.Top}
	}
	basis := someSize(area.size)
	ratio := style.AspectRatio
	margin := mapRect(style.Margin, func(l Length) Float { return l.resolve(basis.Width) })
	padding := resolveRect(style.Padding, basis.Width)
	border := resolveRect(style.Border, basis.Width)
	paddingBorder := sumAxes(addRect(padding, border))
	adjustment := style.sizeAdjustment(paddingBorder)
	inset := Rect[Float]{
		Left:   style.Inset.Left.resolve(basis.Width),
		Right:  style.Inset.Right.resolve(basis.Width),
		Top:    style.Inset.Top.resolve(basis.Height),
		Bottom: style.Inset.Bottom.resolve(basis.Height),
	}

	resolve := func(s Size[Length]) Size[Float] {
		return addOptSize(applyAspectRatio(resolveSize(s, basis), ratio), adjustment)
	}
	minSize := someSize(maxSizes(unwrapSize(resolve(style.MinSize), paddingBorder), paddingBorder))
	maxSize := resolve(style.MaxSize)
	known := clampOptSize(resolve(style.Size), minSize, maxSize)

	// Auto behaves as normal here instead of using AlignItems of the parent.
	justifySelf := style.JustifySelf.UnwrapOr(Align{}).resolveSelf(style.Direction, direction, true)
	alignSelf := style.AlignSelf.UnwrapOr(Align{}).resolveSelf(style.Direction, direction, false)

	// The static position is relative to the border box of the containing block.
	static := c.static
	static.X.area.Start -= area.offset.X
	static.X.area.End -= area.offset.X
	static.Y.area.Start -= area.offset.Y
	static.Y.area.End -= area.offset.Y

	horizontal := oofAxis{
		areaSize: area.size.Width,
		inset:    Line[Float]{inset.Left, inset.Right},
		margin:   Line[Float]{margin.Left, margin.Right},
		static:   static.X,
		align:    oofAlignKeyword(justifySelf.Keyword),
		safety:   justifySelf.Safety,
		inline:   true,
		reversed: direction == RTL,
		scrolls:  overflow.X.scrollContainer(),
	}
	vertical := oofAxis{
		areaSize: area.size.Height,
		inset:    Line[Float]{inset.Top, inset.Bottom},
		margin:   Line[Float]{margin.Top, margin.Bottom},
		static:   static.Y,
		align:    oofAlignKeyword(alignSelf.Keyword),
		safety:   alignSelf.Safety,
		scrolls:  overflow.Y.scrollContainer(),
	}
	stretchFit := Size[float32]{horizontal.stretchFit(), vertical.stretchFit()}
	available := mapSize(clampSize(stretchFit, minSize, maxSize), Definite)

	heightIsMeasured := t.resolveOOFKeywords(c.node, &known, area.size, inset, margin)
	known = clampOptSize(applyAspectRatio(known, ratio), minSize, maxSize)

	// A stretched width determines the height through the aspect ratio, unless
	// both axes stretch explicitly.
	stretchWidth := !known.Width.Valid && horizontal.stretches()
	stretchHeight := !known.Height.Valid && vertical.stretches()
	stretchRatio := ratio
	if stretchWidth && stretchHeight && horizontal.align == Stretch && vertical.align == Stretch {
		stretchRatio = Float{}
	}
	if stretchWidth {
		known.Width = Some(stretchFit.Width)
		known = clampOptSize(applyAspectRatio(known, stretchRatio), minSize, maxSize)
	}
	if !known.Height.Valid && stretchHeight {
		known.Height = Some(stretchFit.Height)
		known = clampOptSize(applyAspectRatio(known, stretchRatio), minSize, maxSize)
	}

	heightIsDefinite := known.Height.Valid && !heightIsMeasured
	size := unwrapSize(known, Size[float32]{})
	if !bothValid(known) {
		size = unwrapSize(known, t.measureChild(c.node, &Input{
			SizingMode:      ContentSize,
			Axis:            RequestBoth,
			KnownDimensions: known,
			ParentSize:      basis,
			AvailableSpace:  available,
		}))
	}
	size = clampSize(size, minSize, maxSize)

	out := t.layoutChild(c.node, &Input{
		RunMode:                    PerformLayout,
		SizingMode:                 ContentSize,
		Axis:                       RequestBoth,
		KnownDimensions:            someSize(size),
		KnownDimensionsAreDefinite: Size[bool]{Width: true, Height: heightIsDefinite},
		ParentSize:                 basis,
		AvailableSpace:             available,
	})

	marginX, marginY := horizontal.resolveMargins(size.Width), vertical.resolveMargins(size.Height)
	gutter := style.scrollbarGutter()
	layout := Layout{
		Order: c.order,
		Location: Point[float32]{
			X: horizontal.position(size.Width, marginX) + area.offset.X,
			Y: vertical.position(size.Height, marginY) + area.offset.Y,
		},
		Size:          size,
		ScrollbarSize: Size[float32]{gutter.X, gutter.Y},
		Margin:        Rect[float32]{marginX.Start, marginX.End, marginY.Start, marginY.End},
		Padding:       padding,
		Border:        border,
	}
	t.setLayout(c.node, layout)
	return layout, out.OOFCandidates
}
