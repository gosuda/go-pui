// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/types/grid_item.rs

package layout

// trackEstimate returns the size of a track in the axis that is not being
// sized. basis is the inner size of the container in that axis.
type trackEstimate func(track *gridTrack, basis Float) Float

// gridItem is an in-flow child of a grid container. Functions that work on one
// axis take whether it is the inline axis.
type gridItem struct {
	node  NodeID
	order int
	style *Style
	// align and justify include the defaults of the container.
	align, justify Align

	// column and row are the lines around the item.
	column, row Line[int]
	// columnTracks and rowTracks are the indexes of the tracks between these
	// lines, including the gutters between the tracks. End is exclusive.
	columnTracks, rowTracks Line[int]

	crossesFlexible, crossesIntrinsic Size[bool]

	baseline Float
	// shim is extra top margin that aligns the baselines of a row.
	shim float32

	// The caches hold results for the current track sizes. knownArea is the
	// area that known was computed for.
	area                            Option[Size[Float]]
	knownArea                       Option[Size[Float]]
	known                           Size[Float]
	minContent, maxContent, minimum Size[Float]

	y, height  float32
	candidates []oofCandidate
}

func newGridItem(node NodeID, order int, style *Style, alignItems, justifyItems Align) gridItem {
	return gridItem{
		node:    node,
		order:   order,
		style:   style,
		align:   style.AlignSelf.UnwrapOr(alignItems),
		justify: style.JustifySelf.UnwrapOr(justifyItems),
	}
}

func (it *gridItem) lines(inline bool) Line[int] {
	if inline {
		return it.column
	}
	return it.row
}

func (it *gridItem) span(inline bool) int {
	lines := it.lines(inline)
	return lines.End - lines.Start
}

func (it *gridItem) setTrackIndexes(columns, rows trackCounts) {
	between := func(lines Line[int], counts trackCounts) Line[int] {
		return Line[int]{counts.trackAfter(lines.Start)*2 + 1, counts.trackAfter(lines.End) * 2}
	}
	it.columnTracks = between(it.column, columns)
	it.rowTracks = between(it.row, rows)
}

func (it *gridItem) trackIndexes(inline bool) Line[int] {
	if inline {
		return it.columnTracks
	}
	return it.rowTracks
}

// spanned returns the tracks that the item covers, given all tracks of an axis.
func (it *gridItem) spanned(inline bool, tracks []gridTrack) []gridTrack {
	r := it.trackIndexes(inline)
	return tracks[r.Start:r.End]
}

func (it *gridItem) scrolls(inline bool) bool {
	return it.style.Overflow.main(inline).scrollContainer()
}

func (it *gridItem) baselineAligned() bool {
	if it.align.Keyword != Baseline || it.style.Margin.Top == Auto || it.style.Margin.Bottom == Auto {
		return false
	}
	// The height of such an item depends on the row that it would affect.
	cyclic := it.style.Size.Height.usesPercentage() &&
		(it.crossesIntrinsic.Height || it.crossesFlexible.Height)
	return !cyclic
}

func (it *gridItem) paddingBorder(area Size[Float]) Size[float32] {
	return sumAxes(addRect(
		resolveRect(it.style.Padding, area.Width),
		resolveRect(it.style.Border, area.Width),
	))
}

// margins returns the sum of the margins in each axis, with the shim. Horizontal
// percentages count as zero.
func (it *gridItem) margins(width Float) Size[float32] {
	m := &it.style.Margin
	zero := Some[float32](0)
	return Size[float32]{
		Width:  m.Left.resolveOrZero(zero) + m.Right.resolveOrZero(zero),
		Height: m.Top.resolveOrZero(width) + it.shim + m.Bottom.resolveOrZero(width),
	}
}

// trackLimit returns the sum of the limits of the spanned tracks. It is absent
// if a track has none.
func (it *gridItem) trackLimit(inline bool, tracks []gridTrack, limit func(*gridTrack) Float) Float {
	var sum float32
	spanned := it.spanned(inline, tracks)
	for i := range spanned {
		size := limit(&spanned[i])
		if !size.Valid {
			return Float{}
		}
		sum += size.Value
	}
	return Some(sum)
}

// gridArea returns the size of the grid area as far as it is known while the
// tracks of one axis are being sized.
func (it *gridItem) gridArea(
	inline bool, tracks, otherTracks []gridTrack, inner Size[Float], estimate trackEstimate,
) Size[Float] {
	var area Size[Float]
	basis, otherBasis := inner.main(inline), inner.cross(inline)
	area.setMain(inline, it.trackLimit(inline, tracks, func(t *gridTrack) Float {
		lo, hi := t.min.resolve(basis), t.max.resolve(basis)
		if !lo.Valid || !hi.Valid || lo.Value != hi.Value {
			return Float{}
		}
		return Some(t.base)
	}))
	area.setCross(inline, it.trackLimit(!inline, otherTracks, func(t *gridTrack) Float {
		return optAdd(estimate(t, otherBasis), t.alignment)
	}))
	return area
}

func (it *gridItem) knownDimensions(area Size[Float]) Size[Float] {
	if !it.knownArea.Valid || it.knownArea.Value != area {
		it.known = it.computeKnownDimensions(area)
		it.knownArea = Some(area)
	}
	return it.known
}

// computeKnownDimensions returns the dimensions of the item that do not depend
// on its content.
func (it *gridItem) computeKnownDimensions(area Size[Float]) Size[Float] {
	s := it.style
	paddingBorder := it.paddingBorder(area)
	size, lo, hi := s.borderBoxSizes(area, paddingBorder)
	lo = orSize(lo, someSize(paddingBorder))
	lo.Width = optMax(lo.Width, Some(paddingBorder.Width))
	lo.Height = optMax(lo.Height, Some(paddingBorder.Height))

	margins := it.margins(area.Width)
	fill := func(style Length, area Float, margin float32, align Align, start, end Length) Float {
		stretch := optMax(optSub(area, margin), Some[float32](0))
		if style.sizingKeyword() {
			exact, _ := resolveSizingKeyword(style, stretch, area)
			return exact
		}
		if start != Auto && end != Auto && (align.Keyword == Stretch || align.Keyword == Normal) {
			return stretch
		}
		return Float{}
	}
	if !size.Width.Valid {
		size.Width = fill(s.Size.Width, area.Width, margins.Width, it.justify, s.Margin.Left, s.Margin.Right)
	}
	size = applyAspectRatio(size, s.AspectRatio)
	if !size.Height.Valid {
		size.Height = fill(s.Size.Height, area.Height, margins.Height, it.align, s.Margin.Top, s.Margin.Bottom)
	}
	size = applyAspectRatio(size, s.AspectRatio)
	return clampOptSize(size, lo, hi)
}

// contentSize measures the item. content is the available space in an axis
// where available is absent: MinContent or MaxContent.
func (it *gridItem) contentSize(
	tree *Tree, inline bool, area, available Size[Float], content AvailableSpace,
) float32 {
	known := it.knownDimensions(area)
	if size := known.main(inline); size.Valid {
		return size.Value
	}

	space := Size[AvailableSpace]{content, content}
	margin := sumAxes(resolveRect(it.style.Margin, area.Width))
	if available.Width.Valid {
		space.Width = Definite(fmax(available.Width.Value-margin.Width, 0))
	}
	if available.Height.Valid {
		space.Height = Definite(fmax(available.Height.Value-margin.Height-it.shim, 0))
	}
	margins := it.margins(area.Width)
	for _, axis := range [2]bool{true, false} {
		basis := area.main(axis)
		stretch := optMax(optSub(basis, margins.main(axis)), Some[float32](0))
		if _, measure := resolveSizingKeyword(it.style.Size.main(axis), stretch, basis); measure.Valid {
			space.setMain(axis, measure.Value)
		}
	}

	request := RequestVertical
	if inline {
		request = RequestHorizontal
	}
	return tree.measureChild(it.node, &Input{
		SizingMode:      InherentSize,
		Axis:            request,
		KnownDimensions: known,
		ParentSize:      area,
		AvailableSpace:  space,
	}).main(inline)
}

func (it *gridItem) minContentSize(tree *Tree, inline bool, area, available Size[Float]) float32 {
	size := it.minContent.main(inline)
	if !size.Valid {
		size = Some(it.contentSize(tree, inline, area, available, MinContent))
		it.minContent.setMain(inline, size)
	}
	return size.Value
}

func (it *gridItem) maxContentSize(tree *Tree, inline bool, area, available Size[Float]) float32 {
	size := it.maxContent.main(inline)
	if !size.Valid {
		size = Some(it.contentSize(tree, inline, area, available, MaxContent))
		it.maxContent.setMain(inline, size)
	}
	return size.Value
}

// minimumSize returns the smallest size that the item may get, without margins.
func (it *gridItem) minimumSize(
	tree *Tree, inline bool, tracks []gridTrack, area, inner Size[Float],
) float32 {
	size := it.minimum.main(inline)
	if !size.Valid {
		size = Some(it.computeMinimumSize(tree, inline, tracks, area, inner))
		it.minimum.setMain(inline, size)
	}
	return size.Value
}

func (it *gridItem) computeMinimumSize(
	tree *Tree, inline bool, tracks []gridTrack, area, inner Size[Float],
) float32 {
	s := it.style
	paddingBorder := it.paddingBorder(area)
	adjustment := s.sizeAdjustment(paddingBorder)

	preferred := addOptSize(applyAspectRatio(resolveSize(s.Size, area), s.AspectRatio), adjustment)
	if size := preferred.main(inline); size.Valid {
		basis, extra := area.main(inline), adjustment.main(inline)
		lo := optAdd(s.MinSize.main(inline).resolve(basis), extra)
		hi := optAdd(s.MaxSize.main(inline).resolve(basis), extra)
		return maybeClamp(size.Value, lo, hi)
	}
	if style := s.Size.main(inline); style.sizingKeyword() && style != StretchLength {
		return it.minContentSize(tree, inline, area, area)
	}
	basis := someSize(unwrapSize(area, Size[float32]{}))
	lo := addOptSize(applyAspectRatio(resolveSize(s.MinSize, basis), s.AspectRatio), adjustment)
	if size := lo.main(inline); size.Valid {
		return size.Value
	}
	if it.scrolls(inline) {
		return 0
	}

	// The automatic minimum size depends on the content only for some tracks.
	// See https://www.w3.org/TR/css-grid-1/#min-size-auto.
	auto, flexible := false, false
	spanned := it.spanned(inline, tracks)
	for i := range spanned {
		auto = auto || spanned[i].min.behavesAsAuto(inner.main(inline))
		flexible = flexible || spanned[i].flexible()
	}
	if !auto || flexible && len(spanned) > 1 {
		return 0
	}
	limit := it.trackLimit(inline, tracks, func(t *gridTrack) Float { return t.max.resolve(inner.main(inline)) })
	margin := it.margins(area.Width).main(inline)
	limit = optMax(optSub(limit, margin), Some(paddingBorder.main(inline)))
	return maybeMin(it.minContentSize(tree, inline, area, area), limit)
}
