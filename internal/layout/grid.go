// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/mod.rs

package layout

// grid holds the state of the layout of one grid container.
type grid struct {
	tree     *Tree
	style    *Style
	children []NodeID
	items    []gridItem
	lines    gridLines

	padding, border Rect[float32]
	// contentInset is the padding, the border and the scrollbar gutters.
	contentInset     Rect[float32]
	gutter           Point[float32]
	paddingBorder    Size[float32]
	minSize, maxSize Size[Float]
	// fixed is the size that the parent or the style sets, before clamping.
	fixed Size[Float]

	justifyContent, alignContent Align
	// available is the space for the tracks.
	available Size[AvailableSpace]
	// inner is the size of the content box, where it is known.
	inner              Size[Float]
	hasAlignedBaseline bool
}

func computeGrid(tree *Tree, node NodeID, in *Input) Output {
	style := tree.style(node)
	g := &grid{
		tree:           tree,
		style:          style,
		children:       tree.children(node),
		padding:        resolveRect(style.Padding, in.ParentSize.Width),
		border:         resolveRect(style.Border, in.ParentSize.Width),
		gutter:         style.scrollbarGutter(),
		justifyContent: resolveNormal(style.JustifyContent, Stretch),
		alignContent:   resolveNormal(style.AlignContent, Stretch),
	}
	g.lines.rtl = style.Direction == RTL
	g.contentInset = addRect(g.padding, g.border)
	g.paddingBorder = sumAxes(g.contentInset)
	g.contentInset.Bottom += g.gutter.Y
	if g.lines.rtl {
		g.contentInset.Left += g.gutter.X
	} else {
		g.contentInset.Right += g.gutter.X
	}

	var size Size[Float]
	size, g.minSize, g.maxSize = style.borderBoxSizes(in.ParentSize, g.paddingBorder)
	g.fixed = in.KnownDimensions
	if in.SizingMode == InherentSize {
		g.fixed = orSize(g.fixed, size)
	}
	outer := g.clampOuter(g.fixed)
	if in.RunMode == ComputeSize {
		if bothValid(outer) {
			return Output{Size: unwrapSize(outer, Size[float32]{})}
		}
		if in.Axis == RequestHorizontal && outer.Width.Valid {
			return Output{Size: Size[float32]{Width: outer.Width.Value}}
		}
	}

	insets := sumAxes(g.contentInset)
	for _, inline := range [2]bool{true, false} {
		inset := insets.main(inline)
		space := in.AvailableSpace.main(inline)
		if fixed := g.fixed.main(inline); fixed.Valid {
			space = Definite(fixed.Value)
		}
		space = space.maybeClamp(g.minSize.main(inline), g.maxSize.main(inline)).
			maybeMax(Some(g.paddingBorder.main(inline)))
		g.available.setMain(inline, space.mapDefinite(func(v float32) float32 { return v - inset }))
		g.inner.setMain(inline, optSub(outer.main(inline), inset))
	}

	g.createTracks(outer)
	return g.layout(in, outer)
}

func (g *grid) clampOuter(size Size[Float]) Size[Float] {
	size = clampOptSize(size, g.minSize, g.maxSize)
	return Size[Float]{
		Width:  optMax(size.Width, Some(g.paddingBorder.Width)),
		Height: optMax(size.Height, Some(g.paddingBorder.Height)),
	}
}

// createTracks places the items and creates the tracks that hold them. outer is
// the size of the border box, where it is known.
func (g *grid) createTracks(outer Size[Float]) {
	s := g.style
	template := s.Grid
	if template == nil {
		template = &GridTemplate{}
	}
	limit := orSize(outer, g.maxSize)
	basis := g.clampOuter(orSize(limit, g.minSize))
	insets := sumAxes(g.contentInset)
	columnRepetitions, columns := explicitTracks(
		template.Columns, s.Gap.Width, optSub(basis.Width, insets.Width), !limit.Width.Valid)
	rowRepetitions, rows := explicitTracks(
		template.Rows, s.Gap.Height, optSub(basis.Height, insets.Height), !limit.Height.Valid)

	g.items = make([]gridItem, 0, len(g.children))
	placements := make([]itemPlacement, 0, len(g.children))
	for order, child := range g.children {
		style := g.tree.style(child)
		if style.Display == DisplayNone || style.Position.outOfFlow() {
			continue
		}
		g.items = append(g.items, newGridItem(child, order, style, s.AlignItems, s.JustifyItems))
		placements = append(placements, itemPlacement{
			column: resolvePlacement(style.GridColumn, columns),
			row:    resolvePlacement(style.GridRow, rows),
		})
	}
	cells := newGridCells(estimateGridSize(columns, rows, placements))
	placeItems(cells, g.items, placements, template.AutoFlow)

	l := &g.lines
	l.columnCounts, l.rowCounts = cells.columnCounts, cells.rowCounts
	l.columns = initTracks(nil, l.columnCounts, template.Columns, template.AutoColumns, s.Gap.Width,
		columnRepetitions, func(track int) bool { return len(cells.columns[track].occupied) > 0 })
	l.rows = initTracks(nil, l.rowCounts, template.Rows, template.AutoRows, s.Gap.Height,
		rowRepetitions, func(track int) bool { return len(cells.rows[track].occupied) > 0 })

	for i := range g.items {
		it := &g.items[i]
		it.setTrackIndexes(l.columnCounts, l.rowCounts)
		for _, inline := range [2]bool{true, false} {
			spanned := it.spanned(inline, l.tracks(inline))
			it.crossesFlexible.setMain(inline, anyTrack(spanned, (*gridTrack).flexible))
			it.crossesIntrinsic.setMain(inline, anyTrack(spanned, (*gridTrack).intrinsic))
		}
		g.hasAlignedBaseline = g.hasAlignedBaseline || it.baselineAligned()
	}
}

func trackBase(t *gridTrack, _ Float) Float { return Some(t.base) }

func (g *grid) sizeTracks(inline bool, estimate trackEstimate) {
	for i := range g.items {
		g.items[i].area = Option[Size[Float]]{}
	}
	insets := sumAxes(g.contentInset)
	s := trackSizer{
		tree:           g.tree,
		inline:         inline,
		tracks:         g.lines.tracks(inline),
		otherTracks:    g.lines.tracks(!inline),
		items:          g.items,
		minSize:        optSub(g.minSize.main(inline), insets.main(inline)),
		maxSize:        optSub(g.maxSize.main(inline), insets.main(inline)),
		alignment:      g.justifyContent,
		otherAlignment: g.alignContent,
		available:      g.available.main(inline),
		inner:          g.inner,
		estimate:       estimate,
	}
	if !inline {
		s.alignment, s.otherAlignment = s.otherAlignment, s.alignment
	}
	s.run(inline && g.hasAlignedBaseline)
}

// outerSize returns the size of the border box around the current tracks.
func (g *grid) outerSize(inline bool) float32 {
	size := g.fixed.main(inline)
	if !size.Valid {
		size = Some(sumBases(g.lines.tracks(inline)) + sumAxes(g.contentInset).main(inline))
	}
	clamped := maybeClamp(size.Value, g.minSize.main(inline), g.maxSize.main(inline))
	return fmax(clamped, g.paddingBorder.main(inline))
}

func (g *grid) clearContributions(inline bool) {
	for i := range g.items {
		it := &g.items[i]
		it.minContent.setMain(inline, Float{})
		it.maxContent.setMain(inline, Float{})
		it.minimum.setMain(inline, Float{})
	}
}

// contributionsChanged measures the items in intrinsic tracks again, now that
// the sizes of the other tracks are known.
func (g *grid) contributionsChanged(inline bool) bool {
	changed := false
	for i := range g.items {
		it := &g.items[i]
		if !it.crossesIntrinsic.main(inline) {
			continue
		}
		area := it.gridArea(inline, g.lines.tracks(inline), g.lines.tracks(!inline), g.inner, trackBase)
		size := Some(it.contentSize(g.tree, inline, area, area.withMain(inline, Float{}), MinContent))
		changed = changed || size != it.minContent.main(inline)
		it.minContent.setMain(inline, size)
		it.maxContent.setMain(inline, Float{})
		it.minimum.setMain(inline, Float{})
	}
	return changed
}

// layout sizes the tracks and places the children. outer is the size of the
// border box, where it is known before that.
func (g *grid) layout(in *Input, outer Size[Float]) Output {
	g.sizeTracks(true, func(t *gridTrack, basis Float) Float { return t.max.resolve(basis) })
	if in.RunMode == ComputeSize && in.Axis == RequestHorizontal {
		return Output{Size: Size[float32]{Width: g.outerSize(true)}}
	}
	g.inner.Width = g.inner.Width.Or(Some(sumBases(g.lines.columns)))
	g.sizeTracks(false, trackBase)

	size := Size[float32]{g.outerSize(true), g.outerSize(false)}
	if in.RunMode == ComputeSize {
		return Output{Size: size}
	}
	insets := sumAxes(g.contentInset)
	content := maxSizes(subSize(size, insets), Size[float32]{})
	g.inner = someSize(content)

	// Percentages now have a basis, and the items may need another size in the
	// final tracks of the other axis. The tracks are sized again only once.
	percentColumns := anyTrack(g.lines.columns, (*gridTrack).usesPercentage)
	percentRows := anyTrack(g.lines.rows, (*gridTrack).usesPercentage)
	againColumns := !outer.Width.Valid && percentColumns
	againRows := !outer.Height.Valid && percentRows
	columnsChanged, rowsChanged := false, false
	if againColumns {
		g.clearContributions(true)
	} else {
		columnsChanged = g.contributionsChanged(true)
	}
	if againRows {
		g.clearContributions(false)
	}
	if againColumns || columnsChanged {
		g.sizeTracks(true, trackBase)
		if !againRows {
			rowsChanged = g.contributionsChanged(false)
		}
	}
	if againRows || rowsChanged {
		g.sizeTracks(false, trackBase)
	}
	if columnsChanged && !percentColumns {
		size.Width = g.outerSize(true)
	}
	if rowsChanged && !percentRows {
		size.Height = g.outerSize(false)
	}
	content = maxSizes(subSize(size, insets), Size[float32]{})

	left := g.border.Left + g.padding.Left
	if g.lines.rtl {
		left += fmin(g.gutter.X, fmax(size.Width-g.paddingBorder.Width, 0))
	}
	alignTracks(g.lines.columns, content.Width, left, g.justifyContent, g.lines.rtl)
	alignTracks(g.lines.rows, content.Height, g.border.Top+g.padding.Top, g.alignContent, false)

	for i := range g.items {
		it := &g.items[i]
		it.place(g.tree, g.lines.itemArea(it), g.style.Direction)
	}

	paddingBox := g.border
	paddingBox.Bottom += g.gutter.Y
	if g.lines.rtl {
		paddingBox.Left += g.gutter.X
	} else {
		paddingBox.Right += g.gutter.X
	}
	area := oofArea{
		size:   subSize(size, sumAxes(paddingBox)),
		offset: Point[float32]{paddingBox.Left, paddingBox.Top},
	}
	candidates := g.collectCandidates(size, area)
	if len(candidates) > 0 {
		area.grid = &g.lines
	}
	return Output{
		Size:          size,
		Baselines:     Baselines{First: g.firstBaseline()},
		OOFCandidates: candidates,
		OOFArea:       Some(area),
	}
}

// collectCandidates returns, in document order, the out-of-flow children and the
// candidates from the subtrees of the items. It also hides the children without
// a box.
func (g *grid) collectCandidates(size Size[float32], area oofArea) []oofCandidate {
	content := Rect[float32]{
		Left:   g.contentInset.Left,
		Right:  size.Width - g.contentInset.Right,
		Top:    g.contentInset.Top,
		Bottom: size.Height - g.contentInset.Bottom,
	}
	direction := g.style.Direction
	items := g.items
	var candidates []oofCandidate
	for order, child := range g.children {
		style := g.tree.style(child)
		if style.Display == DisplayNone {
			g.tree.layoutHidden(child)
			continue
		}
		if !style.Position.outOfFlow() {
			// The items are the in-flow children in document order.
			candidates = append(candidates, items[0].candidates...)
			items = items[1:]
			continue
		}

		// The placement applies only to boxes that the grid contains.
		// See https://www.w3.org/TR/css-grid-1/#static-position.
		static := content
		if g.style.claims(style.Position) {
			static = g.lines.absoluteArea(style, area)
		}
		justify := style.JustifySelf.UnwrapOr(g.style.JustifyItems).resolveSelf(style.Direction, direction, true)
		align := style.AlignSelf.UnwrapOr(g.style.AlignItems).resolveSelf(style.Direction, direction, false)
		candidates = append(candidates, oofCandidate{
			node:     child,
			order:    order,
			position: style.Position,
			static: Point[staticPosition]{
				X: staticPosition{
					area:  Line[float32]{static.Left, static.Right},
					align: staticAlignFor(justify, g.lines.rtl, g.lines.rtl),
				},
				Y: staticPosition{
					area:  Line[float32]{static.Top, static.Bottom},
					align: staticAlignFor(align, false, false),
				},
			},
		})
	}
	return candidates
}

// firstBaseline returns the baseline of the first row that has items.
// See https://www.w3.org/TR/css-grid-1/#grid-baselines.
func (g *grid) firstBaseline() Float {
	if len(g.items) == 0 || g.style.Contain&ContainLayout != 0 {
		return Float{}
	}
	first := &g.items[0]
	for i := range g.items {
		it := &g.items[i]
		if it.row.Start < first.row.Start ||
			it.row.Start == first.row.Start && it.baselineAligned() && !first.baselineAligned() {
			first = it
		}
	}
	return Some(first.y + first.baseline.UnwrapOr(first.height))
}

// gridLines holds the tracks of a grid. The offsets are relative to the border
// box of the container. In RTL the first column is the rightmost one.
type gridLines struct {
	columns, rows           []gridTrack
	columnCounts, rowCounts trackCounts
	rtl                     bool
}

func (l *gridLines) tracks(inline bool) []gridTrack {
	if inline {
		return l.columns
	}
	return l.rows
}

func (l *gridLines) itemArea(it *gridItem) Rect[float32] {
	c, r := it.columnTracks, it.rowTracks
	area := Rect[float32]{
		Left:   l.columns[c.Start].offset,
		Right:  l.columns[c.End].offset,
		Top:    l.rows[r.Start].offset,
		Bottom: l.rows[r.End].offset,
	}
	if l.rtl {
		area.Left, area.Right = l.columns[c.End-1].offset, l.columns[c.Start-1].offset
	}
	return area
}

// absoluteArea returns the grid area of an out-of-flow box. Its auto lines are
// the edges of the padding box of the container.
// See https://www.w3.org/TR/css-grid-1/#abspos-items.
func (l *gridLines) absoluteArea(style *Style, paddingBox oofArea) Rect[float32] {
	start, size := paddingBox.offset, paddingBox.size
	x := absoluteLinesInAxis(l.columns, l.columnCounts, style.GridColumn,
		Line[float32]{start.X, start.X + size.Width}, l.rtl)
	y := absoluteLinesInAxis(l.rows, l.rowCounts, style.GridRow,
		Line[float32]{start.Y, start.Y + size.Height}, false)
	return Rect[float32]{Left: x.Start, Right: x.End, Top: y.Start, Bottom: y.End}
}

func absoluteLinesInAxis(
	tracks []gridTrack, counts trackCounts, placement Line[GridPlacement], padding Line[float32], reversed bool,
) Line[float32] {
	lines := absoluteLines(resolvePlacement(placement, counts.explicit))
	edge := func(line Option[int], start bool, auto float32) float32 {
		// Lines outside the grid count as auto.
		if !line.Valid || line.Value < counts.startLine() || line.Value > counts.endLine() {
			return auto
		}
		return absoluteEdge(tracks, counts.trackAfter(line.Value), start, reversed)
	}
	if reversed {
		start := edge(lines.Start, true, padding.End)
		return Line[float32]{fmin(start, edge(lines.End, false, padding.Start)), start}
	}
	start := edge(lines.Start, true, padding.Start)
	return Line[float32]{start, fmax(start, edge(lines.End, false, padding.End))}
}

// absoluteEdge returns the position of the line before a track, on the side of
// the gutter where an area starts or ends.
func absoluteEdge(tracks []gridTrack, line int, start, reversed bool) float32 {
	n := len(tracks) / 2
	if n == 0 {
		return tracks[0].offset
	}
	track, step := line, 1
	if !start {
		track, step = line-1, -1
	}
	low := start != reversed
	switch {
	case track < 0:
		track, low = 0, !low
	case track >= n:
		track, low = n-1, !low
	default:
		// The gutters around collapsed tracks overlap. An area starts after the
		// shared gutter and ends before it.
		next := track
		for next >= 0 && next < n && tracks[2*next+1].collapsed {
			next += step
		}
		if next >= 0 && next < n {
			track = next
		}
	}
	t := &tracks[2*track+1]
	if low {
		return t.offset
	}
	return t.offset + t.base
}
