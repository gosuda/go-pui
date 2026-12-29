// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/block.rs

package layout

type blockItem struct {
	node  NodeID
	order int
	style *Style
	// sameContext is false for an item that keeps the margins of its children
	// inside, such as a flex container or a scroll container.
	sameContext bool

	size, minSize, maxSize Size[Float]
	padding, border        Rect[float32]

	// staticY is where an out-of-flow item would go if it were in flow.
	staticY          float32
	collapsedThrough bool
	// layout is set only for in-flow items.
	layout     Layout
	candidates []oofCandidate
}

func (it *blockItem) marginsCollapsible() Line[bool] {
	return Line[bool]{it.sameContext, it.sameContext}
}

// block holds the state of the layout of one block container.
type block struct {
	tree  *Tree
	style *Style
	rtl   bool
	items []blockItem

	// contentInset is the padding, border and scrollbar gutter.
	contentInset Rect[float32]
	outerWidth   float32
	innerWidth   float32
	// percentHeight is the basis for percentage heights of the items.
	percentHeight Float

	// adjoins reports whether nothing separates the margins of the children
	// from the top and bottom edges of the container, and collapses whether
	// they also collapse with its own margins.
	adjoins, collapses Line[bool]
}

// blockFlow is the result of placing the in-flow items.
type blockFlow struct {
	outerHeight             float32
	topMargin, bottomMargin MarginSet
	baseline                Float
}

// newFormattingContext reports whether the margins of the children of a block
// container never collapse with its own.
func (s *Style) newFormattingContext() bool {
	return s.Overflow.X.scrollContainer() || s.Overflow.Y.scrollContainer() ||
		s.AlignContent.Keyword != Normal || s.Contain != 0
}

// borderBoxSizes resolves the size styles to border-box sizes.
func (s *Style) borderBoxSizes(basis Size[Float], paddingBorder Size[float32]) (size, lo, hi Size[Float]) {
	resolve := func(l Size[Length]) Size[Float] {
		return addOptSize(applyAspectRatio(resolveSize(l, basis), s.AspectRatio), s.sizeAdjustment(paddingBorder))
	}
	return resolve(s.Size), resolve(s.MinSize), resolve(s.MaxSize)
}

// fixedSize returns the dimensions that the styles determine: the clamped size,
// or the minimum if the maximum does not exceed it.
func fixedSize(size, lo, hi Size[Float]) Size[Float] {
	fix := func(size, lo, hi Float) Float {
		if lo.Valid && hi.Valid && hi.Value <= lo.Value {
			return lo
		}
		return optClamp(size, lo, hi)
	}
	return Size[Float]{fix(size.Width, lo.Width, hi.Width), fix(size.Height, lo.Height, hi.Height)}
}

func computeBlock(tree *Tree, node NodeID, in *Input) Output {
	style := tree.style(node)
	padding := resolveRect(style.Padding, in.ParentSize.Width)
	border := resolveRect(style.Border, in.ParentSize.Width)
	paddingBorder := sumAxes(addRect(padding, border))
	size, minSize, maxSize := style.borderBoxSizes(in.ParentSize, paddingBorder)

	var styleSize Size[Float]
	if in.SizingMode == InherentSize {
		styleSize = size
	}
	known := orSize(in.KnownDimensions, fixedSize(styleSize, minSize, maxSize))
	known.Width = optMax(known.Width, Some(paddingBorder.Width))
	known.Height = optMax(known.Height, Some(paddingBorder.Height))
	if in.RunMode == ComputeSize {
		if bothValid(known) {
			return Output{Size: unwrapSize(known, Size[float32]{})}
		}
		if in.Axis == RequestHorizontal && known.Width.Valid {
			return Output{Size: Size[float32]{Width: known.Width.Value}}
		}
	}
	known = orSize(known, clampOptSize(applyAspectRatio(known, style.AspectRatio), minSize, maxSize))

	gutter := Rect[float32]{Bottom: style.scrollbarGutter().Y}
	if style.Direction == RTL {
		gutter.Left = style.scrollbarGutter().X
	} else {
		gutter.Right = style.scrollbarGutter().X
	}
	inset := addRect(addRect(padding, border), gutter)
	insets := sumAxes(inset)

	percentBasis := known
	if !in.KnownDimensionsAreDefinite.Height {
		percentBasis.Height = Float{}
	}

	isolated := style.newFormattingContext()
	separate := isolated || style.Position.outOfFlow()
	collapsible := in.VerticalMarginsAreCollapsible
	b := &block{
		tree:  tree,
		style: style,
		rtl:   style.Direction == RTL,
		adjoins: Line[bool]{
			Start: collapsible.Start && !separate && padding.Top == 0 && border.Top == 0,
			End:   collapsible.End && !separate && padding.Bottom == 0 && border.Bottom == 0,
		},
	}
	b.collapses = Line[bool]{b.adjoins.Start, b.adjoins.End && !size.Height.Valid}
	b.collectItems(node, Size[Float]{
		optSub(percentBasis.Width, insets.Width), optSub(percentBasis.Height, insets.Height),
	})

	if known.Width.Valid {
		b.outerWidth = known.Width.Value
	} else {
		width := b.contentWidth(in.AvailableSpace.Width.sub(insets.Width)) + insets.Width
		b.outerWidth = fmax(maybeClamp(width, minSize.Width, maxSize.Width), paddingBorder.Width)
	}
	if in.RunMode == ComputeSize {
		if known.Height.Valid {
			return Output{Size: Size[float32]{b.outerWidth, known.Height.Value}}
		}
		if in.Axis == RequestHorizontal {
			return Output{Size: Size[float32]{Width: b.outerWidth}}
		}
	}

	// Percentages resolve against the width of the parent, or the own width if
	// that is not known.
	percentWidth := Some(in.ParentSize.Width.UnwrapOr(b.outerWidth))
	border = resolveRect(style.Border, percentWidth)
	b.contentInset = addRect(addRect(resolveRect(style.Padding, percentWidth), border), gutter)
	b.innerWidth = fmax(b.outerWidth-sumAxes(b.contentInset).Width, 0)
	b.percentHeight = percentBasis.Height
	if in.SizingMode == InherentSize {
		b.percentHeight = b.percentHeight.Or(optMax(size.Height, minSize.Height))
	}
	b.percentHeight = optSub(b.percentHeight, sumAxes(b.contentInset).Height)

	flow := b.placeItems(in.RunMode)
	height := known.Height.UnwrapOr(maybeClamp(flow.outerHeight, minSize.Height, maxSize.Height))
	outer := Size[float32]{b.outerWidth, fmax(height, paddingBorder.Height)}

	if style.AlignContent.Keyword != Normal {
		// The in-flow items move as one unit.
		free := outer.Height - flow.outerHeight
		offset := alignmentOffset(free, 1, 0, alignmentFallback(free, 1, style.AlignContent), false, true)
		flow.baseline = optAdd(flow.baseline, offset)
		for i := range b.items {
			b.items[i].layout.Location.Y += offset
			b.items[i].staticY += offset
		}
	}

	out := Output{
		Size:         outer,
		Baselines:    Baselines{First: flow.baseline},
		TopMargin:    MarginSet{}.CollapseWithMargin(style.Margin.Top.resolveOrZero(in.ParentSize.Width)),
		BottomMargin: MarginSet{}.CollapseWithMargin(style.Margin.Bottom.resolveOrZero(in.ParentSize.Width)),
		// Only a parent in the same formatting context makes margins collapsible.
		MarginsCanCollapseThrough: collapsible.Start && !separate && paddingBorder.Height == 0 && outer.Height == 0,
	}
	for i := range b.items {
		it := &b.items[i]
		if !it.style.Position.outOfFlow() && !it.collapsedThrough {
			out.MarginsCanCollapseThrough = false
		}
	}
	if b.collapses.Start {
		out.TopMargin = flow.topMargin
	}
	// A minimum height that determines the height separates the bottom margins.
	// See https://www.w3.org/TR/CSS22/box.html#collapsing-margins.
	fixedByMin := minSize.Height.Valid && minSize.Height.Value > 0 && minSize.Height.Value >= outer.Height
	if b.collapses.End && !fixedByMin {
		out.BottomMargin = flow.bottomMargin
	}
	if style.Contain&ContainLayout != 0 {
		out.Baselines = Baselines{}
	}
	if in.RunMode == ComputeSize {
		return out
	}

	for _, child := range tree.children(node) {
		if tree.style(child).Display == DisplayNone {
			tree.layoutHidden(child)
		}
	}
	out.OOFCandidates = b.commit()
	paddingBoxInset := addRect(border, gutter)
	out.OOFArea = Some(oofArea{
		size:   subSize(outer, sumAxes(paddingBoxInset)),
		offset: Point[float32]{paddingBoxInset.Left, paddingBoxInset.Top},
	})
	return out
}

func (b *block) collectItems(node NodeID, innerSize Size[Float]) {
	for _, child := range b.tree.children(node) {
		style := b.tree.style(child)
		if style.Display == DisplayNone {
			continue
		}
		it := blockItem{
			node:    child,
			order:   len(b.items),
			style:   style,
			padding: resolveRect(style.Padding, innerSize.Width),
			border:  resolveRect(style.Border, innerSize.Width),
			sameContext: style.Display == DisplayBlock && !style.Position.outOfFlow() &&
				!style.newFormattingContext(),
		}
		it.size, it.minSize, it.maxSize = style.borderBoxSizes(innerSize, sumAxes(addRect(it.padding, it.border)))
		b.items = append(b.items, it)
	}
}

// contentWidth returns the width of the widest item.
func (b *block) contentWidth(available AvailableSpace) float32 {
	var widest float32
	for i := range b.items {
		it := &b.items[i]
		if it.style.Position.outOfFlow() {
			continue
		}
		margins := sumAxes(resolveRect(it.style.Margin, available.Definite())).Width
		known := clampOptSize(it.size, it.minSize, it.maxSize)
		width := known.Width.Value
		if !known.Width.Valid {
			_, space := resolveSizingKeyword(it.style.Size.Width, Float{}, Float{})
			width = b.tree.measureChild(it.node, &Input{
				SizingMode:      InherentSize,
				Axis:            RequestHorizontal,
				KnownDimensions: known,
				AvailableSpace: Size[AvailableSpace]{
					Width:  space.UnwrapOr(available.sub(margins)),
					Height: MinContent,
				},
				VerticalMarginsAreCollapsible: it.marginsCollapsible(),
			}).Width
		}
		width = fmax(width, sumAxes(addRect(it.padding, it.border)).Width)
		widest = fmax(widest, width+margins)
	}
	return widest
}

// knownDimensions stretches the item to the given width, unless its styles or
// alignment prevent that.
func (b *block) knownDimensions(it *blockItem, stretch float32, margin Rect[float32], aligned bool) Size[Float] {
	widthStyle := it.style.Size.Width
	if aligned && widthStyle == Auto {
		widthStyle = FitContent
	}
	width, space := resolveSizingKeyword(widthStyle, Some(stretch), Some(b.innerWidth))
	if space.Valid {
		width = Some(b.tree.measureChild(it.node, &Input{
			SizingMode:                    InherentSize,
			Axis:                          RequestHorizontal,
			ParentSize:                    Size[Float]{Some(b.innerWidth), b.percentHeight},
			AvailableSpace:                Size[AvailableSpace]{space.Value, MaxContent},
			VerticalMarginsAreCollapsible: it.marginsCollapsible(),
		}).Width)
	}

	var height Float
	if it.style.Size.Height == StretchLength {
		height = b.percentHeight
		// Margins that may collapse through an edge count as zero.
		if !b.adjoins.Start {
			height = optSub(height, margin.Top)
		}
		if !b.adjoins.End {
			height = optSub(height, margin.Bottom)
		}
	}

	known := Size[Float]{Some(it.size.Width.Or(width).UnwrapOr(stretch)), it.size.Height.Or(height)}
	return clampOptSize(known, it.minSize, it.maxSize)
}

func (b *block) relativeOffset(it *blockItem) Point[float32] {
	if it.style.Position != Relative {
		return Point[float32]{}
	}
	negate := func(v float32) float32 { return -v }
	inset := it.style.Inset
	left := inset.Left.resolve(Some(b.innerWidth))
	right := mapFloat(inset.Right.resolve(Some(b.innerWidth)), negate)
	top := inset.Top.resolve(b.percentHeight)
	bottom := mapFloat(inset.Bottom.resolve(b.percentHeight), negate)
	if b.rtl {
		left, right = right, left
	}
	return Point[float32]{left.Or(right).UnwrapOr(0), top.Or(bottom).UnwrapOr(0)}
}

// placeItems lays out the in-flow items from top to bottom.
func (b *block) placeItems(mode RunMode) blockFlow {
	var flow blockFlow
	// y is the bottom of the last item that margins do not collapse through, and
	// pending holds the margins below it.
	y := b.contentInset.Top
	var pending MarginSet
	staticY := y
	atTop := true

	for i := range b.items {
		it := &b.items[i]
		if it.style.Position.outOfFlow() {
			it.staticY = staticY
			continue
		}

		optMargin := mapRect(it.style.Margin, func(l Length) Float { return l.resolve(Some(b.innerWidth)) })
		margin := mapRect(optMargin, func(v Float) float32 { return v.UnwrapOr(0) })
		stretch := fmax(b.innerWidth-margin.Left-margin.Right, 0)
		justify := it.style.JustifySelf.UnwrapOr(b.style.JustifyItems).
			resolveSelf(it.style.Direction, b.style.Direction, true)
		aligned := justify.Keyword != Normal && justify.Keyword != Stretch

		out := b.tree.layoutChild(it.node, &Input{
			RunMode:                       mode,
			SizingMode:                    InherentSize,
			Axis:                          RequestBoth,
			KnownDimensions:               b.knownDimensions(it, stretch, margin, aligned),
			KnownDimensionsAreDefinite:    Size[bool]{true, true},
			ParentSize:                    Size[Float]{Some(b.innerWidth), b.percentHeight},
			AvailableSpace:                Size[AvailableSpace]{Definite(stretch), MaxContent},
			VerticalMarginsAreCollapsible: it.marginsCollapsible(),
		})
		it.candidates = out.OOFCandidates
		it.collapsedThrough = out.MarginsCanCollapseThrough
		top := out.TopMargin.CollapseWithMargin(margin.Top)
		bottom := out.BottomMargin.CollapseWithMargin(margin.Bottom)

		autoLeft, autoRight := !optMargin.Left.Valid, !optMargin.Right.Valid
		free := fmax(stretch-out.Size.Width, 0)
		if autoLeft && autoRight {
			free /= 2
		}
		if autoLeft {
			margin.Left = free
		}
		if autoRight {
			margin.Right = free
		}

		// The first margins move the container instead if they collapse with its
		// own top margin.
		var marginY float32
		if !atTop || !b.collapses.Start {
			marginY = pending.CollapseWithSet(top).Resolve()
		}

		x := b.contentInset.Left + margin.Left
		if b.rtl {
			x = b.outerWidth - b.contentInset.Right - out.Size.Width - margin.Right
		}
		if aligned && !autoLeft && !autoRight {
			x = b.contentInset.Left + margin.Left
			free := b.innerWidth - out.Size.Width - margin.Left - margin.Right
			switch staticEdgeFor(resolveSelfSafety(justify, free < 0), b.rtl, b.rtl) {
			case staticCenter:
				x += free / 2
			case staticEnd:
				x += free
			}
		}

		itemY := y + marginY
		if !flow.baseline.Valid {
			baseline := childFirstBaseline(out.Baselines.First, out.Size.Height, it.style.Overflow.Y)
			flow.baseline = optAdd(baseline, itemY)
		}
		offset := b.relativeOffset(it)
		gutter := it.style.scrollbarGutter()
		it.layout = Layout{
			Order:         it.order,
			Location:      Point[float32]{x + offset.X, itemY + offset.Y},
			Size:          out.Size,
			ScrollbarSize: Size[float32]{gutter.X, gutter.Y},
			Margin:        margin,
			Padding:       it.padding,
			Border:        it.border,
		}

		if atTop {
			flow.topMargin = flow.topMargin.CollapseWithSet(top)
			if it.collapsedThrough {
				flow.topMargin = flow.topMargin.CollapseWithSet(bottom)
			}
			atTop = it.collapsedThrough
		}
		if it.collapsedThrough {
			pending = pending.CollapseWithSet(top).CollapseWithSet(bottom)
			staticY = itemY + out.Size.Height
		} else {
			y = itemY + out.Size.Height
			pending = bottom
			staticY = y + pending.Resolve()
		}
	}

	flow.bottomMargin = pending
	if !b.collapses.End && !(atTop && b.collapses.Start) {
		y += pending.Resolve()
	}
	flow.outerHeight = fmax(y+b.contentInset.Bottom, 0)
	return flow
}

// commit stores the layouts of the in-flow items. It returns, in document order,
// the out-of-flow children and the candidates from the subtrees of the items.
func (b *block) commit() []oofCandidate {
	var candidates []oofCandidate
	for i := range b.items {
		it := &b.items[i]
		if !it.style.Position.outOfFlow() {
			b.tree.setLayout(it.node, it.layout)
			translateCandidates(it.candidates, it.layout.Location)
			candidates = append(candidates, it.candidates...)
			continue
		}
		justify := it.style.JustifySelf.UnwrapOr(b.style.JustifyItems).
			resolveSelf(it.style.Direction, b.style.Direction, true)
		align := it.style.AlignSelf.UnwrapOr(Align{}).resolveSelf(it.style.Direction, b.style.Direction, false)
		candidates = append(candidates, oofCandidate{
			node:     it.node,
			order:    it.order,
			position: it.style.Position,
			static: Point[staticPosition]{
				X: staticPosition{
					area:  Line[float32]{b.contentInset.Left, b.outerWidth - b.contentInset.Right},
					align: staticAlignFor(justify, b.rtl, b.rtl),
				},
				Y: staticPosition{
					area:  Line[float32]{it.staticY, it.staticY},
					align: staticAlignFor(align, false, false),
				},
			},
		})
	}
	return candidates
}
