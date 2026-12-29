// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/alignment.rs

package layout

// reversed returns the keyword for tracks that run from the end to the start.
// The keywords that distribute space evenly are symmetric.
func (k AlignKeyword) reversed() AlignKeyword {
	switch k {
	case Start, Stretch:
		return End
	case End:
		return Start
	case FlexStart:
		return FlexEnd
	case FlexEnd:
		return FlexStart
	}
	return k
}

// alignTracks sets the offsets of the tracks of one axis. size is the inner
// size of the container and origin the start of its content box. The tracks run
// from the end to the start if reversed is true.
func alignTracks(tracks []gridTrack, size, origin float32, align Align, reversed bool) {
	free := size - sumBases(tracks)
	count := 0
	for i := range tracks {
		if !tracks[i].gutter && !tracks[i].collapsed {
			count++
		}
	}
	keyword := alignmentFallback(free, count, align)
	if reversed {
		keyword = keyword.reversed()
	}

	offset := origin
	if count == 0 {
		// The lines of an empty grid are aligned too.
		offset += alignmentOffset(free, count, 0, keyword, false, true)
	}
	first := true
	for i := range tracks {
		if reversed {
			i = len(tracks) - 1 - i
		}
		track := &tracks[i]
		if !track.gutter && !track.collapsed {
			offset += alignmentOffset(free, count, 0, keyword, false, first)
			first = false
		}
		track.offset = offset
		offset += track.base
	}
}

// place lays out the item in its grid area, which is relative to the border box
// of the container. direction belongs to the container.
func (it *gridItem) place(tree *Tree, area Rect[float32], direction Direction) {
	s := it.style
	areaSize := Size[float32]{area.Right - area.Left, area.Bottom - area.Top}
	basis := someSize(areaSize)
	justify := it.justify.resolveSelf(s.Direction, direction, true)
	align := it.align.resolveSelf(s.Direction, direction, false)

	padding := resolveRect(s.Padding, basis.Width)
	border := resolveRect(s.Border, basis.Width)
	paddingBorder := sumAxes(addRect(padding, border))
	adjustment := s.sizeAdjustment(paddingBorder)
	size := addOptSize(applyAspectRatio(resolveSize(s.Size, basis), s.AspectRatio), adjustment)
	lo := unwrapSize(addOptSize(resolveSize(s.MinSize, basis), adjustment), paddingBorder)
	minSize := someSize(maxSizes(lo, paddingBorder))
	maxSize := addOptSize(applyAspectRatio(resolveSize(s.MaxSize, basis), s.AspectRatio), adjustment)

	if justify.Keyword == Normal {
		justify = Align{Keyword: Stretch}
		if size.Width.Valid || s.Size.Width.sizingKeyword() {
			justify.Keyword = Start
		}
	}
	if align.Keyword == Normal {
		align = Align{Keyword: Stretch}
		if size.Height.Valid || s.Size.Height.sizingKeyword() || s.AspectRatio.Valid {
			align.Keyword = Start
		}
	}

	margin := mapRect(s.Margin, func(l Length) Float { return l.resolve(basis.Width) })
	space := Size[float32]{
		Width:  fmax(areaSize.Width-margin.Left.UnwrapOr(0)-margin.Right.UnwrapOr(0), 0),
		Height: fmax(areaSize.Height-margin.Top.UnwrapOr(0)-margin.Bottom.UnwrapOr(0)-it.shim, 0),
	}

	size, heightIsDefinite := it.sizeInArea(tree, size, basis, space, Size[bool]{
		Width:  justify.Keyword == Stretch && margin.Left.Valid && margin.Right.Valid,
		Height: align.Keyword == Stretch && margin.Top.Valid && margin.Bottom.Valid,
	})
	size = clampOptSize(size, minSize, maxSize)
	out := tree.layoutChild(it.node, &Input{
		RunMode:                    PerformLayout,
		SizingMode:                 InherentSize,
		Axis:                       RequestBoth,
		KnownDimensions:            size,
		KnownDimensionsAreDefinite: Size[bool]{Width: true, Height: heightIsDefinite},
		ParentSize:                 basis,
		AvailableSpace:             mapSize(space, Definite),
	})
	final := clampSize(unwrapSize(size, out.Size), minSize, maxSize)

	x, marginX := alignInArea(Line[float32]{area.Left, area.Right}, final.Width, justify,
		Line[Float]{margin.Left, margin.Right}, 0, direction == RTL)
	y, marginY := alignInArea(Line[float32]{area.Top, area.Bottom}, final.Height, align,
		Line[Float]{margin.Top, margin.Bottom}, it.shim, false)

	// A relative offset does not affect the baseline of the container.
	it.y, it.height = y, final.Height
	it.baseline = childFirstBaseline(out.Baselines.First, final.Height, s.Overflow.Y)
	if s.Position == Relative {
		negate := func(v float32) float32 { return -v }
		left := s.Inset.Left.resolve(basis.Width)
		right := mapFloat(s.Inset.Right.resolve(basis.Width), negate)
		if direction == RTL {
			left, right = right, left
		}
		x += left.Or(right).UnwrapOr(0)
		top := s.Inset.Top.resolve(basis.Height)
		y += top.Or(mapFloat(s.Inset.Bottom.resolve(basis.Height), negate)).UnwrapOr(0)
	}

	location := Point[float32]{x, y}
	it.candidates = out.OOFCandidates
	translateCandidates(it.candidates, location)
	gutter := s.scrollbarGutter()
	tree.setLayout(it.node, Layout{
		Order:         it.order,
		Location:      location,
		Size:          final,
		ScrollbarSize: Size[float32]{gutter.X, gutter.Y},
		Margin:        Rect[float32]{marginX.Start, marginX.End, marginY.Start, marginY.End},
		Padding:       padding,
		Border:        border,
	})
}

// sizeInArea fills in the missing dimensions of size that do not have to wait
// for the layout of the item. space is the grid area without the margins. It
// also reports whether the height does not depend on the content.
func (it *gridItem) sizeInArea(
	tree *Tree, size, area Size[Float], space Size[float32], stretch Size[bool],
) (_ Size[Float], heightIsDefinite bool) {
	s := it.style
	var exact Size[Float]
	var measure Size[Option[AvailableSpace]]
	if !size.Width.Valid {
		exact.Width, measure.Width = resolveSizingKeyword(s.Size.Width, Some(space.Width), area.Width)
	}
	if !size.Height.Valid {
		exact.Height, measure.Height = resolveSizingKeyword(s.Size.Height, Some(space.Height), area.Height)
	}
	request := func(axis RequestedAxis, known Size[Float], available Size[AvailableSpace]) Size[float32] {
		return tree.measureChild(it.node, &Input{
			SizingMode:      InherentSize,
			Axis:            axis,
			KnownDimensions: known,
			ParentSize:      area,
			AvailableSpace:  available,
		})
	}
	var measured Size[Float]
	if measure.Width.Valid && measure.Height.Valid {
		measured = someSize(request(RequestBoth, Size[Float]{},
			Size[AvailableSpace]{measure.Width.Value, measure.Height.Value}))
	}

	if !size.Width.Valid {
		switch {
		case exact.Width.Valid:
			size.Width = exact.Width
		case measured.Width.Valid:
			size.Width = measured.Width
		case measure.Width.Valid:
			size.Width = Some(request(RequestHorizontal, Size[Float]{},
				Size[AvailableSpace]{measure.Width.Value, Definite(space.Height)}).Width)
		case stretch.Width:
			size.Width = Some(space.Width)
		}
	}
	size = applyAspectRatio(size, s.AspectRatio)
	heightIsDefinite = true
	if !size.Height.Valid {
		switch {
		case exact.Height.Valid:
			size.Height = exact.Height
		case measure.Height.Valid:
			heightIsDefinite = false
			size.Height = measured.Height
			if !size.Height.Valid {
				size.Height = Some(request(RequestVertical, Size[Float]{Width: size.Width},
					Size[AvailableSpace]{Definite(size.Width.UnwrapOr(space.Width)), measure.Height.Value}).Height)
			}
		case stretch.Height:
			size.Height = Some(space.Height)
		}
	}
	return applyAspectRatio(size, s.AspectRatio), heightIsDefinite
}

// alignInArea returns the start of a box in one axis of its grid area, and its
// margins with auto margins resolved and the shim added.
func alignInArea(
	area Line[float32], size float32, align Align, margin Line[Float], shim float32, reversed bool,
) (float32, Line[float32]) {
	areaSize := fmax(area.End-area.Start, 0)
	outer := size + (margin.Start.UnwrapOr(0) + shim + margin.End.UnwrapOr(0))
	auto := fmax(areaSize-outer, 0)
	if !margin.Start.Valid && !margin.End.Valid {
		auto /= 2
	}
	resolved := Line[float32]{margin.Start.UnwrapOr(auto) + shim, margin.End.UnwrapOr(auto)}

	atStart, atEnd := resolved.Start, areaSize-size-resolved.End
	if reversed {
		atStart, atEnd = atEnd, atStart
	}
	offset := atStart
	switch resolveSelfSafety(align, outer > areaSize) {
	case End, FlexEnd:
		offset = atEnd
	case Center:
		offset = (areaSize - size + resolved.Start - resolved.End) / 2
	}
	return area.Start + offset, resolved
}
