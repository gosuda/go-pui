// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/flexbox.rs

package layout

import "math"

var alignStretch = Align{Keyword: Stretch}

type flexItem struct {
	node  NodeID
	order int
	style *Style

	// size has the aspect ratio applied. minSize and maxSize do not.
	size, minSize, maxSize  Size[Float]
	relativeInset           Size[float32]
	margin, padding, border Rect[float32]
	marginIsAuto            Rect[bool]
	alignSelf               Align

	basis           float32
	innerBasis      float32
	basisIsDefinite bool
	// minMain is the used minimum main size.
	minMain         float32
	contentFraction float32
	violation       float32
	frozen          bool

	hypotheticalInner, hypotheticalOuter Size[float32]
	target, outerTarget                  Size[float32]

	// baseline is relative to the margin box until the final layout, and to the
	// container after it.
	baseline                float32
	offsetMain, offsetCross float32

	candidates []oofCandidate
}

func (it *flexItem) paddingBorder() Size[float32] { return sumAxes(addRect(it.padding, it.border)) }

func (it *flexItem) scrollContainer() bool {
	return it.style.Overflow.X.scrollContainer() || it.style.Overflow.Y.scrollContainer()
}

func (it *flexItem) crossMarginAuto(row bool) bool {
	return it.marginIsAuto.crossStart(row) || it.marginIsAuto.crossEnd(row)
}

// stretched reports whether the item takes the cross size of its line.
func (it *flexItem) stretched(row bool) bool {
	kind := it.style.Size.cross(row).kind
	return !it.crossMarginAuto(row) &&
		(kind == kindStretch || it.alignSelf == alignStretch && kind == kindAuto)
}

func (it *flexItem) baselineAligned(row bool) bool {
	return it.alignSelf == Align{Keyword: Baseline} && !it.crossMarginAuto(row)
}

// transferredLimits returns the minimum and maximum sizes with the aspect ratio
// applied. They clamp hypothetical sizes, but not flexible lengths.
// See https://github.com/w3c/csswg-drafts/issues/10997.
func (it *flexItem) transferredLimits() (lo, hi Size[Float]) {
	ratio := it.style.AspectRatio
	return applyAspectRatio(it.minSize, ratio), applyAspectRatio(it.maxSize, ratio)
}

type flexLine struct {
	items       []flexItem
	crossSize   float32
	offsetCross float32
}

func (l *flexLine) maxBaseline() float32 {
	var baseline float32
	for i := range l.items {
		baseline = fmax(baseline, l.items[i].baseline)
	}
	return baseline
}

// flexbox holds the state of the layout of one flex container.
type flexbox struct {
	tree     *Tree
	style    *Style
	children []NodeID

	row, reverse      bool
	wrap, wrapReverse bool
	rtl               bool

	// known holds the dimensions that the parent or the style fixes.
	known            Size[Float]
	minSize, maxSize Size[Float]
	// contentInset is the padding, border and scrollbar gutter.
	contentInset Rect[float32]
	// paddingBoxInset is the border and scrollbar gutter.
	paddingBoxInset Rect[float32]
	gutter          Point[float32]
	gap             Size[float32]

	alignItems, alignContent, justifyContent Align

	// innerSize is the content-box size, as far as it is known.
	innerSize Size[Float]
	// knownIsDefinite is false for a dimension that the parent derived from the
	// content of the container.
	knownIsDefinite Size[bool]
	definiteMain    bool
	definiteCross   bool

	containerSize, innerContainerSize Size[float32]
}

func requestAxis(horizontal bool) RequestedAxis {
	if horizontal {
		return RequestHorizontal
	}
	return RequestVertical
}

func sumGaps(gap float32, items int) float32 {
	if items <= 1 {
		return 0
	}
	return gap * float32(items-1)
}

// resolveNormal applies the meaning of normal in a flex container.
func resolveNormal(a Align, keyword AlignKeyword) Align {
	if a.Keyword == Normal {
		return Align{Keyword: keyword}
	}
	return a
}

func computeFlexbox(tree *Tree, node NodeID, in *Input) Output {
	style := tree.style(node)
	padding := resolveRect(style.Padding, in.ParentSize.Width)
	border := resolveRect(style.Border, in.ParentSize.Width)
	paddingBorder := sumAxes(addRect(padding, border))
	adjustment := style.sizeAdjustment(paddingBorder)

	resolve := func(s Size[Length]) Size[Float] {
		return addOptSize(applyAspectRatio(resolveSize(s, in.ParentSize), style.AspectRatio), adjustment)
	}
	minSize, maxSize := resolve(style.MinSize), resolve(style.MaxSize)
	var styleSize Size[Float]
	if in.SizingMode == InherentSize {
		styleSize = clampOptSize(resolve(style.Size), minSize, maxSize)
	}
	fix := func(known, lo, hi, size Float, floor float32) Float {
		if lo.Valid && hi.Valid && hi.Value <= lo.Value {
			size = lo
		}
		return known.Or(optMax(size, Some(floor)))
	}
	known := Size[Float]{
		Width:  fix(in.KnownDimensions.Width, minSize.Width, maxSize.Width, styleSize.Width, paddingBorder.Width),
		Height: fix(in.KnownDimensions.Height, minSize.Height, maxSize.Height, styleSize.Height, paddingBorder.Height),
	}

	if in.RunMode == ComputeSize {
		if bothValid(known) {
			return Output{Size: unwrapSize(known, Size[float32]{})}
		}
		if in.Axis == RequestHorizontal && known.Width.Valid {
			return Output{Size: Size[float32]{Width: known.Width.Value}}
		}
	}

	row := style.FlexDirection.row()
	f := &flexbox{
		tree:            tree,
		style:           style,
		children:        tree.children(node),
		row:             row,
		reverse:         style.FlexDirection.reverse(),
		wrap:            style.FlexWrap != NoWrap,
		wrapReverse:     style.FlexWrap == WrapReverse,
		rtl:             style.Direction == RTL,
		known:           known,
		minSize:         minSize,
		maxSize:         maxSize,
		contentInset:    addRect(padding, border),
		paddingBoxInset: border,
		gutter:          style.scrollbarGutter(),
		alignItems:      resolveNormal(style.AlignItems, Stretch),
		alignContent:    resolveNormal(style.AlignContent, Stretch),
		justifyContent:  resolveNormal(style.JustifyContent, FlexStart),
		knownIsDefinite: Size[bool]{
			Width:  in.KnownDimensionsAreDefinite.Width || !in.KnownDimensions.Width.Valid,
			Height: in.KnownDimensionsAreDefinite.Height || !in.KnownDimensions.Height.Valid,
		},
	}
	f.contentInset.Bottom += f.gutter.Y
	f.paddingBoxInset.Bottom += f.gutter.Y
	if f.rtl {
		f.contentInset.Left += f.gutter.X
		f.paddingBoxInset.Left += f.gutter.X
	} else {
		f.contentInset.Right += f.gutter.X
		f.paddingBoxInset.Right += f.gutter.X
	}
	insets := sumAxes(f.contentInset)
	f.innerSize = Size[Float]{optSub(known.Width, insets.Width), optSub(known.Height, insets.Height)}
	f.definiteMain = f.knownIsDefinite.main(row) && known.main(row).Valid
	f.definiteCross = f.knownIsDefinite.cross(row) && known.cross(row).Valid
	f.gap = Size[float32]{
		Width:  style.Gap.Width.resolveOrZero(f.innerSize.Width.Or(Some[float32](0))),
		Height: style.Gap.Height.resolveOrZero(f.innerSize.Height.Or(Some[float32](0))),
	}

	out := f.layout(in)
	if style.Contain&ContainLayout != 0 {
		out.Baselines = Baselines{}
	}
	return out
}

// layout follows https://www.w3.org/TR/css-flexbox-1/#layout-algorithm.
// The step numbers in the comments of this file refer to it.
func (f *flexbox) layout(in *Input) Output {
	row := f.row
	available := f.availableSpace(in.AvailableSpace)
	items := f.generateItems()

	// 3, 5.
	var lines []flexLine
	if len(f.children) > 0 {
		f.determineBaseSizes(items, available)
		lines = f.collectLines(items, available)
	}

	// 4.
	if inner := f.innerSize.main(row); inner.Valid {
		f.innerContainerSize.setMain(row, inner.Value)
		f.containerSize.setMain(row, inner.Value+sumAxes(f.contentInset).main(row))
	} else {
		f.determineMainSize(lines, available)
		inner := Some(f.innerContainerSize.main(row))
		f.innerSize.setMain(row, inner)
		f.gap.setMain(row, f.style.Gap.main(row).resolveOrZero(inner))
	}
	if in.RunMode == ComputeSize && (in.Axis == RequestBoth || in.Axis == requestAxis(row)) {
		if in.Axis != RequestBoth {
			return Output{Size: Size[float32]{}.withMain(row, f.containerSize.main(row))}
		}
	}

	if len(f.children) == 0 {
		f.determineCrossSize(nil)
		return Output{Size: f.containerSize}
	}

	// 6.
	for i := range lines {
		f.resolveFlexibleLengths(&lines[i])
	}

	// 7.
	for i := range lines {
		f.determineHypotheticalCross(&lines[i], available)
	}
	f.determineBaselines(lines, available)

	// 8, 9, 11.
	f.determineLineCross(lines)
	f.stretchLines(lines)
	f.determineUsedCross(lines)

	// 12, 13, 14.
	f.justify(lines)
	f.alignItemsInLines(lines)

	// 15.
	linesCross := f.determineCrossSize(lines)
	if in.RunMode == ComputeSize {
		return Output{Size: f.containerSize}
	}

	// 16.
	f.alignLines(lines, linesCross)

	f.placeLines(lines)
	candidates := f.collectCandidates(items)
	for _, child := range f.children {
		if f.tree.style(child).Display == DisplayNone {
			f.tree.layoutHidden(child)
		}
	}

	return Output{
		Size:          f.containerSize,
		Baselines:     Baselines{First: f.firstBaseline(lines)},
		OOFCandidates: candidates,
		OOFArea: Some(oofArea{
			size:   subSize(f.containerSize, sumAxes(f.paddingBoxInset)),
			offset: Point[float32]{f.paddingBoxInset.Left, f.paddingBoxInset.Top},
		}),
	}
}

func (f *flexbox) generateItems() []flexItem {
	basis := f.innerSize
	if !f.knownIsDefinite.Width {
		basis.Width = Float{}
	}
	if !f.knownIsDefinite.Height {
		basis.Height = Float{}
	}

	items := make([]flexItem, 0, len(f.children))
	for order, child := range f.children {
		style := f.tree.style(child)
		if style.Display == DisplayNone || style.Position.outOfFlow() {
			continue
		}
		it := flexItem{
			node:         child,
			order:        order,
			style:        style,
			margin:       resolveRect(style.Margin, f.innerSize.Width),
			padding:      resolveRect(style.Padding, f.innerSize.Width),
			border:       resolveRect(style.Border, f.innerSize.Width),
			marginIsAuto: mapRect(style.Margin, func(l Length) bool { return l.kind == kindAuto }),
			alignSelf:    f.alignSelf(style),
		}
		adjustment := style.sizeAdjustment(it.paddingBorder())
		it.size = addOptSize(applyAspectRatio(resolveSize(style.Size, basis), style.AspectRatio), adjustment)
		it.minSize = addOptSize(resolveSize(style.MinSize, basis), adjustment)
		it.maxSize = addOptSize(resolveSize(style.MaxSize, basis), adjustment)
		if style.Position == Relative {
			it.relativeInset = f.relativeInset(style.Inset)
		}
		items = append(items, it)
	}
	return items
}

func (f *flexbox) alignSelf(style *Style) Align {
	return resolveNormal(style.AlignSelf.UnwrapOr(f.alignItems), Stretch).
		resolveSelf(style.Direction, f.style.Direction, !f.row)
}

// relativeInset returns the offset of a relative item. The main offset of an RTL
// row points left, like its main axis.
func (f *flexbox) relativeInset(inset Rect[Length]) Size[float32] {
	pick := func(first, second Float) float32 {
		return first.Or(mapFloat(second, func(v float32) float32 { return -v })).UnwrapOr(0)
	}
	left, right := inset.Left.resolve(f.innerSize.Width), inset.Right.resolve(f.innerSize.Width)
	offset := Size[float32]{
		Width:  pick(left, right),
		Height: pick(inset.Top.resolve(f.innerSize.Height), inset.Bottom.resolve(f.innerSize.Height)),
	}
	if f.rtl {
		offset.Width = pick(right, left)
		if !f.row {
			offset.Width = -offset.Width
		}
	}
	return offset
}

// availableSpace returns the space for the items.
func (f *flexbox) availableSpace(outer Size[AvailableSpace]) Size[AvailableSpace] {
	insets := sumAxes(f.contentInset)
	zero := Some[float32](0)
	return Size[AvailableSpace]{
		Width:  outer.Width.or(f.known.Width).sub(insets.Width).maybeMax(zero),
		Height: outer.Height.or(f.known.Height).sub(insets.Height).maybeMax(zero),
	}
}

func (f *flexbox) determineBaseSizes(items []flexItem, available Size[AvailableSpace]) {
	row := f.row
	parentCross := f.innerSize.cross(row)
	parentSize := Size[Float]{}.withCross(row, parentCross)
	var mainBasis Float
	if f.knownIsDefinite.main(row) {
		mainBasis = f.innerSize.main(row)
	}

	for i := range items {
		it := &items[i]
		ratio := it.style.AspectRatio
		margin := sumAxes(it.margin)
		paddingBorder := it.paddingBorder()
		lo, hi := it.transferredLimits()

		crossSpace := available.cross(row)
		switch crossSpace.kind {
		case definite:
			space := fmax(parentCross.UnwrapOr(crossSpace.value)-margin.cross(row), 0)
			crossSpace = Definite(maybeClamp(space, lo.cross(row), hi.cross(row)))
		case minContent:
			crossSpace = crossSpace.or(lo.cross(row))
		case maxContent:
			crossSpace = crossSpace.or(hi.cross(row))
		}

		cross := optClamp(it.size.cross(row), lo.cross(row), hi.cross(row))
		crossIsDefinite := cross.Valid
		if !cross.Valid && it.alignSelf == alignStretch && !it.crossMarginAuto(row) {
			cross = crossSpace.Definite()
			crossIsDefinite = !f.wrap && f.definiteCross && parentCross.Valid
		}
		known := Size[Float]{}.withCross(row, cross)

		measure := func(main AvailableSpace) float32 {
			return f.tree.measureChild(it.node, &Input{
				SizingMode:      ContentSize,
				Axis:            requestAxis(row),
				KnownDimensions: known,
				ParentSize:      parentSize,
				AvailableSpace:  Size[AvailableSpace]{}.withMain(row, main).withCross(row, crossSpace),
			}).main(row)
		}

		// The main size replaces a flex basis of auto.
		style := it.style.FlexBasis
		basis := optAdd(style.resolve(mainBasis), it.style.sizeAdjustment(paddingBorder).main(row))
		if style.kind == kindAuto {
			style = it.style.Size.main(row)
			basis = it.size.main(row)
		}
		var space Option[AvailableSpace]
		if !basis.Valid {
			stretch := optMax(optSub(mainBasis, margin.main(row)), Some[float32](0))
			basis, space = resolveSizingKeyword(style, stretch, mainBasis)
		}
		if !basis.Valid && crossIsDefinite && ratio.Valid && cross.Valid {
			if row {
				basis = Some(cross.Value * ratio.Value)
			} else {
				basis = Some(cross.Value / ratio.Value)
			}
		}
		it.basisIsDefinite = basis.Valid
		if !basis.Valid {
			main := MaxContent
			if available.main(row).kind == minContent {
				main = MinContent
			}
			basis = Some(measure(space.UnwrapOr(main)))
		}

		// The specification does not floor the flex base size by the padding and
		// border, but browsers do.
		floor := paddingBorder.main(row)
		it.basis = fmax(basis.Value, floor)
		it.innerBasis = it.basis - floor

		// https://www.w3.org/TR/css-flexbox-1/#min-size-auto
		overflow := Size[Overflow]{it.style.Overflow.X, it.style.Overflow.Y}.main(row)
		switch minMain := it.minSize.main(row); {
		case minMain.Valid:
			it.minMain = minMain.Value
		case overflow.scrollContainer():
			it.minMain = 0
		default:
			size := maybeMin(maybeMin(measure(MinContent), it.size.main(row)), hi.main(row))
			it.minMain = fmax(size, floor)
		}

		minMain := fmax(maybeMax(it.minMain, lo.main(row)), floor)
		inner := maybeClamp(it.basis, Some(minMain), hi.main(row))
		it.hypotheticalInner.setMain(row, inner)
		it.hypotheticalOuter.setMain(row, inner+margin.main(row))
	}
}

func (f *flexbox) collectLines(items []flexItem, available Size[AvailableSpace]) []flexLine {
	row := f.row
	// A main size derived from the content is indefinite, and the container was
	// sized with all items in one line.
	if !f.wrap || !f.knownIsDefinite.main(row) {
		return []flexLine{{items: items}}
	}

	space := available.main(row)
	if limit := f.maxSize.main(row); limit.Valid {
		v := space.Definite().UnwrapOr(limit.Value)
		if !f.definiteMain {
			v = fmin(v, limit.Value)
		}
		space = Definite(maybeMax(v, f.minSize.main(row)))
	} else if !row && !f.definiteMain && space.kind == definite {
		// The automatic height of a column depends on its content, not on the
		// space that an ancestor has.
		space = MaxContent
	}

	switch space.kind {
	case maxContent:
		return []flexLine{{items: items}}
	case minContent:
		lines := make([]flexLine, len(items))
		for i := range items {
			lines[i].items = items[i : i+1]
		}
		return lines
	}

	var lines []flexLine
	gap := f.gap.main(row)
	for len(items) > 0 {
		var length float32
		n := 0
		for ; n < len(items); n++ {
			if n > 0 {
				length += gap
			}
			length += items[n].hypotheticalOuter.main(row)
			if n > 0 && length > space.value {
				break
			}
		}
		lines = append(lines, flexLine{items: items[:n]})
		items = items[n:]
	}
	return lines
}

// determineMainSize sets the main size of a container that has no known one.
func (f *flexbox) determineMainSize(lines []flexLine, available Size[AvailableSpace]) {
	row := f.row
	inset := sumAxes(f.contentInset).main(row)
	space := available.main(row)

	var size float32
	switch {
	case space.kind == definite:
		size = f.longestLine(lines) + inset
		if len(lines) > 1 {
			size = fmax(size, space.value)
		}
	case space.kind == minContent && f.wrap:
		size = f.longestLine(lines) + inset
	default:
		for i := range lines {
			size = fmax(size, f.contentLength(&lines[i], available))
		}
		size += inset
	}

	size = maybeClamp(size, f.minSize.main(row), f.maxSize.main(row))
	size = fmax(size, inset-f.gutter.main(row))
	f.containerSize.setMain(row, size)
	f.innerContainerSize.setMain(row, fmax(size-inset, 0))
}

func (f *flexbox) longestLine(lines []flexLine) float32 {
	row := f.row
	var longest Float
	for i := range lines {
		items := lines[i].items
		var length float32
		for j := range items {
			it := &items[j]
			size := maybeMax(it.basis, it.minSize.main(row)) + sumAxes(it.margin).main(row)
			length += fmax(size, it.paddingBorder().main(row))
		}
		length += sumGaps(f.gap.main(row), len(items))
		longest = Some(maybeMax(length, longest))
	}
	return longest.UnwrapOr(0)
}

// contentLength returns the length of a line under a min-content or max-content
// constraint. Each item uses its own flex fraction instead of the largest one of
// the line, which differs from the specification but matches browsers.
// See https://www.w3.org/TR/css-flexbox-1/#intrinsic-main-sizes.
func (f *flexbox) contentLength(line *flexLine, available Size[AvailableSpace]) float32 {
	row := f.row
	var sum, largest float32
	for i := range line.items {
		it := &line.items[i]
		margin := sumAxes(it.margin).main(row)
		diff := f.contentContribution(it, available) - margin - it.basis
		grow, shrink := fmax(1, it.style.FlexGrow), fmax(1, it.style.FlexShrink)*it.innerBasis
		it.contentFraction = 0
		switch {
		case diff > 0:
			it.contentFraction = diff / grow
		case diff < 0:
			it.contentFraction = diff / shrink
		}

		size := it.basis + margin
		switch {
		case it.contentFraction > 0:
			size = it.basis + grow*it.contentFraction + margin
		case it.contentFraction < 0 && shrink != 0:
			size = it.basis + shrink*it.contentFraction + margin
		}
		sum += size
		// Chrome makes a wrapping row at least as wide as its largest item.
		// This matters if another item has a negative margin.
		if f.wrap && row {
			largest = fmax(largest, size)
		}
	}
	return fmax(largest, sum+sumGaps(f.gap.main(row), len(line.items)))
}

// contentContribution returns the outer min-content or max-content contribution
// of an item. See https://www.w3.org/TR/css-flexbox-1/#intrinsic-item-contributions.
func (f *flexbox) contentContribution(it *flexItem, available Size[AvailableSpace]) float32 {
	row := f.row
	margin := sumAxes(it.margin)
	styleMin, preferred, styleMax := it.minSize.main(row), it.size.main(row), it.maxSize.main(row)

	// Browsers include the preferred size only in rows.
	basis := it.basis
	if row {
		basis = maybeMax(basis, preferred)
	}
	var basisMin, basisMax Float
	if it.style.FlexShrink == 0 {
		basisMin = Some(basis)
	}
	if it.style.FlexGrow == 0 {
		basisMax = Some(basis)
	}
	lo := fmax(optMax(styleMin, basisMin).Or(basisMin).UnwrapOr(it.minMain), it.minMain)
	hi := optMin(styleMax, basisMax).Or(basisMax).UnwrapOr(float32(math.Inf(1)))

	var inner float32
	switch {
	case preferred.Valid && (hi <= lo || hi <= preferred.Value):
		return fmax(fmin(preferred.Value, hi), lo) + margin.main(row)
	case hi <= lo:
		return lo + margin.main(row)
	case it.scrollContainer():
		return it.basis + margin.main(row)
	case preferred.Valid:
		inner = fmax(preferred.Value, it.paddingBorder().main(row))
	default:
		parentCross := f.innerSize.cross(row)
		space := available.cross(row).mapDefinite(func(v float32) float32 {
			return fmax(parentCross.UnwrapOr(v)-margin.cross(row), 0)
		}).maybeClamp(it.minSize.cross(row), it.maxSize.cross(row))

		minSize, maxSize := it.transferredLimits()
		cross := optClamp(it.size.cross(row), minSize.cross(row), maxSize.cross(row))
		if it.alignSelf == alignStretch {
			cross = cross.Or(space.Definite())
		}
		inner = f.tree.measureChild(it.node, &Input{
			SizingMode:      ContentSize,
			Axis:            requestAxis(row),
			KnownDimensions: Size[Float]{}.withCross(row, cross),
			ParentSize:      f.innerSize,
			AvailableSpace:  available.withCross(row, space),
		}).main(row)
		if ratio := it.style.AspectRatio; ratio.Valid && cross.Valid {
			if row {
				inner = fmax(inner, cross.Value*ratio.Value)
			} else {
				inner = fmax(inner, cross.Value/ratio.Value)
			}
		}
	}

	// The flex basis is a floor only in columns. This matches browsers and is not
	// in the specification.
	if !row {
		inner = fmax(inner, it.basis)
	}
	return maybeClamp(inner+margin.main(row), styleMin, styleMax)
}

// isNormal reports whether v is neither zero, subnormal, infinite nor NaN.
func isNormal(v float32) bool {
	exponent := math.Float32bits(v) >> 23 & 0xff
	return exponent != 0 && exponent != 0xff
}

// resolveFlexibleLengths sets the main target sizes of the items.
// See https://www.w3.org/TR/css-flexbox-1/#resolve-flexible-lengths.
func (f *flexbox) resolveFlexibleLengths(line *flexLine) {
	row, items := f.row, line.items
	inner := f.innerSize.main(row).UnwrapOr(0)
	gaps := sumGaps(f.gap.main(row), len(items))

	hypothetical := gaps
	for i := range items {
		hypothetical += items[i].hypotheticalOuter.main(row)
	}
	growing, shrinking := hypothetical < inner, hypothetical > inner

	for i := range items {
		it := &items[i]
		size := it.hypotheticalInner.main(row)
		it.target.setMain(row, size)
		if !growing && !shrinking ||
			it.style.FlexGrow == 0 && it.style.FlexShrink == 0 ||
			growing && it.basis > size ||
			shrinking && it.basis < size {
			it.frozen = true
			it.outerTarget.setMain(row, size+sumAxes(it.margin).main(row))
		}
	}
	if !growing && !shrinking {
		return
	}

	// usedSpace also returns the flex factors of the items that are not frozen.
	usedSpace := func() (used, grow, shrink float32, frozen bool) {
		used, frozen = gaps, true
		for i := range items {
			it := &items[i]
			if it.frozen {
				used += it.outerTarget.main(row)
				continue
			}
			frozen = false
			used += it.basis + sumAxes(it.margin).main(row)
			grow += it.style.FlexGrow
			shrink += it.style.FlexShrink
		}
		return used, grow, shrink, frozen
	}
	used, _, _, _ := usedSpace()
	initialFree := inner - used

	for {
		used, grow, shrink, frozen := usedSpace()
		if frozen {
			return
		}

		free := inner - used
		switch {
		case growing && grow < 1:
			free = fmin(initialFree*grow-gaps, free)
		case shrinking && shrink < 1:
			free = fmax(initialFree*shrink-gaps, free)
		}

		if isNormal(free) {
			var scaled float32
			for i := range items {
				if it := &items[i]; !it.frozen {
					scaled += it.innerBasis * it.style.FlexShrink
				}
			}
			for i := range items {
				it := &items[i]
				switch {
				case it.frozen:
				case growing && grow > 0:
					it.target.setMain(row, it.basis+free*(it.style.FlexGrow/grow))
				case shrinking && shrink > 0 && scaled > 0:
					it.target.setMain(row, it.basis+free*(it.innerBasis*it.style.FlexShrink/scaled))
				}
			}
		}

		var violation float32
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			size := it.target.main(row)
			clamped := fmax(maybeClamp(size, Some(it.minMain), it.maxSize.main(row)), 0)
			it.violation = clamped - size
			violation += it.violation
			it.target.setMain(row, clamped)
			it.outerTarget.setMain(row, clamped+sumAxes(it.margin).main(row))
		}
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			switch {
			case violation > 0:
				it.frozen = it.violation > 0
			case violation < 0:
				it.frozen = it.violation < 0
			default:
				it.frozen = true
			}
		}
	}
}

// knownIsDefiniteFor reports which target dimensions of an item are definite. A
// width always is, because it is resolved before the content is laid out.
func (f *flexbox) knownIsDefiniteFor(it *flexItem) Size[bool] {
	if f.row {
		return Size[bool]{Width: true, Height: it.stretched(true) || it.size.Height.Valid}
	}
	return Size[bool]{Width: true, Height: f.definiteMain || it.basisIsDefinite}
}

func (f *flexbox) determineHypotheticalCross(line *flexLine, available Size[AvailableSpace]) {
	row := f.row
	lineIsKnown := !f.wrap && f.known.cross(row).Valid
	for i := range line.items {
		it := &line.items[i]
		// Nothing reads the hypothetical size of these items.
		if lineIsKnown && it.stretched(row) && !it.baselineAligned(row) {
			continue
		}

		margin := sumAxes(it.margin)
		floor := it.paddingBorder().cross(row)
		minSize, maxSize := it.transferredLimits()
		lo, hi := minSize.cross(row), maxSize.cross(row)

		cross := optMax(optClamp(it.size.cross(row), lo, hi), Some(floor))
		if !cross.Valid {
			space := available.cross(row).mapDefinite(func(v float32) float32 {
				return fmax(v-margin.cross(row), 0)
			}).maybeClamp(lo, hi).maybeMax(Some(floor))
			// determineUsedCross handles the stretch keyword.
			basis := f.innerSize.cross(row)
			stretch := optMax(optSub(basis, margin.cross(row)), Some[float32](0))
			_, keyword := resolveSizingKeyword(it.style.Size.cross(row), stretch, basis)
			mainSpace := Definite(fmax(f.containerSize.main(row)-margin.main(row), 0))

			size := f.tree.layoutChild(it.node, &Input{
				RunMode:                    ComputeSize,
				SizingMode:                 ContentSize,
				Axis:                       requestAxis(!row),
				KnownDimensions:            Size[Float]{}.withMain(row, Some(it.target.main(row))),
				KnownDimensionsAreDefinite: f.knownIsDefiniteFor(it),
				ParentSize:                 f.innerSize,
				AvailableSpace: Size[AvailableSpace]{}.withMain(row, mainSpace).
					withCross(row, keyword.UnwrapOr(space)),
			}).Size.cross(row)
			cross = Some(fmax(maybeClamp(size, lo, hi), floor))
		}
		it.hypotheticalInner.setCross(row, cross.Value)
		it.hypotheticalOuter.setCross(row, cross.Value+margin.cross(row))
	}
}

// determineBaselines sets the baselines of the items that align to each other.
// Without vertical writing modes, this is only possible in rows.
func (f *flexbox) determineBaselines(lines []flexLine, available Size[AvailableSpace]) {
	if !f.row {
		return
	}
	zero := Some[float32](0)
	for i := range lines {
		items := lines[i].items
		aligned := 0
		for j := range items {
			if items[j].baselineAligned(true) {
				aligned++
			}
		}
		if aligned <= 1 {
			continue
		}
		for j := range items {
			it := &items[j]
			if !it.baselineAligned(true) {
				continue
			}
			margin := sumAxes(it.margin)
			out := f.tree.layoutChild(it.node, &Input{
				RunMode:                    PerformLayout,
				SizingMode:                 ContentSize,
				Axis:                       RequestBoth,
				KnownDimensions:            someSize(Size[float32]{it.target.Width, it.hypotheticalInner.Height}),
				KnownDimensionsAreDefinite: f.knownIsDefiniteFor(it),
				ParentSize:                 f.innerSize,
				AvailableSpace: Size[AvailableSpace]{
					Width:  Definite(f.containerSize.Width).sub(margin.Width).maybeMax(zero),
					Height: available.Height.or(f.known.Height).sub(margin.Height).maybeMax(zero),
				},
			})
			height := out.Size.Height
			baseline := childFirstBaseline(out.Baselines.First, height, it.style.Overflow.Y)
			it.baseline = baseline.UnwrapOr(height) + it.margin.Top
		}
	}
}

func (f *flexbox) determineLineCross(lines []flexLine) {
	row := f.row
	inset := sumAxes(f.contentInset).cross(row)
	lo, hi := f.minSize.cross(row), f.maxSize.cross(row)
	if known := f.known.cross(row); !f.wrap && known.Valid {
		lines[0].crossSize = fmax(maybeClamp(known.Value, lo, hi)-inset, 0)
		return
	}

	for i := range lines {
		line := &lines[i]
		baseline := line.maxBaseline()
		for j := range line.items {
			it := &line.items[j]
			size := it.hypotheticalOuter.cross(row)
			if it.baselineAligned(row) {
				size += baseline - it.baseline
			}
			line.crossSize = fmax(line.crossSize, size)
		}
	}
	if !f.wrap {
		lines[0].crossSize = maybeClamp(lines[0].crossSize, optSub(lo, inset), optSub(hi, inset))
	}
}

// stretchLines handles align-content: stretch.
func (f *flexbox) stretchLines(lines []flexLine) {
	if f.alignContent != alignStretch {
		return
	}
	row := f.row
	lo, hi := f.minSize.cross(row), f.maxSize.cross(row)
	size := optSub(optClamp(f.known.cross(row).Or(lo), lo, hi), sumAxes(f.contentInset).cross(row))
	free := fmax(size.UnwrapOr(0), 0) - sumGaps(f.gap.cross(row), len(lines))
	for i := range lines {
		free -= lines[i].crossSize
	}
	if free > 0 {
		for i := range lines {
			lines[i].crossSize += free / float32(len(lines))
		}
	}
}

func (f *flexbox) determineUsedCross(lines []flexLine) {
	row := f.row
	for i := range lines {
		for j := range lines[i].items {
			it := &lines[i].items[j]
			margin := sumAxes(it.margin).cross(row)
			size := it.hypotheticalInner.cross(row)
			if it.stretched(row) {
				// Unlike in generateItems, a percentage resolves even against an
				// indefinite size of the container.
				limit := optAdd(it.style.MaxSize.cross(row).resolve(f.innerSize.cross(row)),
					it.style.sizeAdjustment(it.paddingBorder()).cross(row))
				size = maybeClamp(fmax(lines[i].crossSize-margin, 0), it.minSize.cross(row), limit)
			}
			it.target.setCross(row, size)
			it.outerTarget.setCross(row, size+margin)
		}
	}
}

// justify distributes the free space of each line to auto margins, or else as
// justify-content says.
func (f *flexbox) justify(lines []flexLine) {
	row := f.row
	gap := f.gap.main(row)
	for i := range lines {
		items := lines[i].items
		free := f.innerContainerSize.main(row) - sumGaps(gap, len(items))
		autoMargins := 0
		for j := range items {
			it := &items[j]
			free -= it.outerTarget.main(row)
			if it.marginIsAuto.mainStart(row) {
				autoMargins++
			}
			if it.marginIsAuto.mainEnd(row) {
				autoMargins++
			}
		}

		if free > 0 && autoMargins > 0 {
			margin := free / float32(autoMargins)
			for j := range items {
				it := &items[j]
				start, end := &it.margin.Top, &it.margin.Bottom
				if row {
					start, end = &it.margin.Left, &it.margin.Right
				}
				if it.marginIsAuto.mainStart(row) {
					*start = margin
				}
				if it.marginIsAuto.mainEnd(row) {
					*end = margin
				}
			}
			free = 0
		}

		keyword := alignmentFallback(free, len(items), f.justifyContent)
		for j := range items {
			it := &items[j]
			if f.reverse {
				it = &items[len(items)-1-j]
			}
			it.offsetMain = alignmentOffset(free, len(items), gap, keyword, f.reverse, j == 0)
		}
	}
}

// alignItemsInLines resolves the auto margins in the cross axis, and aligns the
// items that have none.
func (f *flexbox) alignItemsInLines(lines []flexLine) {
	row := f.row
	for i := range lines {
		line := &lines[i]
		baseline := line.maxBaseline()
		var belowBaseline float32
		for j := range line.items {
			if it := &line.items[j]; it.baselineAligned(row) {
				belowBaseline = fmax(belowBaseline, it.outerTarget.cross(row)-it.baseline)
			}
		}

		for j := range line.items {
			it := &line.items[j]
			free := line.crossSize - it.outerTarget.cross(row)
			start, end := &it.margin.Left, &it.margin.Right
			if row {
				start, end = &it.margin.Top, &it.margin.Bottom
			}
			startAuto, endAuto := it.marginIsAuto.crossStart(row), it.marginIsAuto.crossEnd(row)
			switch {
			case startAuto && endAuto:
				*start, *end = free/2, free/2
			case startAuto:
				*start = free
			case endAuto:
				*end = free
			case row && resolveSelfSafety(it.alignSelf, free < 0) == Baseline:
				if f.wrapReverse {
					it.offsetCross = line.crossSize - belowBaseline - it.baseline
				} else {
					it.offsetCross = baseline - it.baseline
				}
			default:
				it.offsetCross = f.crossOffset(it.alignSelf, free)
			}
		}
	}
}

func (f *flexbox) crossOffset(align Align, free float32) float32 {
	// The cross axis of a column runs from right to left in RTL.
	rtl := !f.row && f.rtl
	reversed := f.wrapReverse != rtl
	var atEnd bool
	switch resolveSelfSafety(align, free < 0) {
	case Start:
		atEnd = rtl
	case End:
		atEnd = !rtl
	case FlexStart, Stretch:
		atEnd = reversed
	case FlexEnd:
		atEnd = !reversed
	case Center:
		return free / 2
	case Baseline:
		atEnd = f.wrapReverse != (rtl && !f.wrap)
	}
	if atEnd {
		return free
	}
	return 0
}

// determineCrossSize sets the cross size of the container, and returns the total
// cross size of the lines without gaps.
func (f *flexbox) determineCrossSize(lines []flexLine) float32 {
	row := f.row
	var total float32
	for i := range lines {
		total += lines[i].crossSize
	}
	inset := sumAxes(f.contentInset).cross(row)
	size := f.known.cross(row).UnwrapOr(total + sumGaps(f.gap.cross(row), len(lines)) + inset)
	size = maybeClamp(size, f.minSize.cross(row), f.maxSize.cross(row))
	size = fmax(size, inset-f.gutter.cross(row))
	f.containerSize.setCross(row, size)
	f.innerContainerSize.setCross(row, fmax(size-inset, 0))
	return total
}

func (f *flexbox) alignLines(lines []flexLine, linesCross float32) {
	n, gap := len(lines), f.gap.cross(f.row)
	free := f.innerContainerSize.cross(f.row) - linesCross - sumGaps(gap, n)
	keyword := alignmentFallback(free, n, f.alignContent)
	for i := range lines {
		line := &lines[i]
		if f.wrapReverse {
			line = &lines[n-1-i]
		}
		line.offsetCross = alignmentOffset(free, n, gap, keyword, f.wrapReverse, i == 0)
	}
}

// placeLines performs the final layout of the items.
func (f *flexbox) placeLines(lines []flexLine) {
	row := f.row
	rtlColumn := !row && f.rtl
	offsetCross := f.contentInset.crossStart(row)
	if rtlColumn {
		offsetCross = f.containerSize.Width - f.contentInset.Right
	}
	for i := range lines {
		line := &lines[i]
		if f.wrapReverse {
			line = &lines[len(lines)-1-i]
		}

		advance := line.offsetCross + line.crossSize
		lineStart := offsetCross + line.offsetCross
		if rtlColumn {
			offsetCross -= advance
			lineStart = offsetCross
		} else {
			offsetCross += advance
		}

		offsetMain := f.contentInset.mainStart(row)
		if row && f.rtl {
			offsetMain = f.containerSize.Width - f.contentInset.Right
		}
		for j := range line.items {
			it := &line.items[j]
			if f.reverse {
				it = &line.items[len(line.items)-1-j]
			}
			offsetMain = f.placeItem(it, offsetMain, lineStart)
		}
	}
}

// placeItem returns the main offset for the next item.
func (f *flexbox) placeItem(it *flexItem, offsetMain, lineStart float32) float32 {
	row := f.row
	margin := sumAxes(it.margin)
	out := f.tree.layoutChild(it.node, &Input{
		RunMode:                    PerformLayout,
		SizingMode:                 ContentSize,
		Axis:                       RequestBoth,
		KnownDimensions:            someSize(it.target),
		KnownDimensionsAreDefinite: f.knownIsDefiniteFor(it),
		ParentSize:                 f.innerSize,
		AvailableSpace: mapSize(subSize(f.containerSize, margin), func(v float32) AvailableSpace {
			return Definite(fmax(v, 0))
		}),
	})
	size := out.Size

	main := offsetMain + it.offsetMain + it.margin.mainStart(row)
	cross := lineStart + it.offsetCross + it.margin.crossStart(row)
	baseline := childFirstBaseline(out.Baselines.First, size.Height, it.style.Overflow.Y).UnwrapOr(size.Height)
	if row {
		it.baseline = cross + baseline
	} else {
		it.baseline = main + baseline
	}

	advance := it.offsetMain + margin.main(row) + size.main(row)
	next := offsetMain + advance
	main += it.relativeInset.main(row)
	if row && f.rtl {
		next = offsetMain - advance
		main = offsetMain - it.offsetMain - it.margin.Right - it.relativeInset.Width - size.Width
	}
	cross += it.relativeInset.cross(row)
	location := Point[float32]{main, cross}
	if !row {
		location = Point[float32]{cross, main}
	}

	gutter := it.style.scrollbarGutter()
	f.tree.setLayout(it.node, Layout{
		Order:         it.order,
		Location:      location,
		Size:          size,
		ScrollbarSize: Size[float32]{gutter.X, gutter.Y},
		Margin:        it.margin,
		Padding:       it.padding,
		Border:        it.border,
	})
	it.candidates = out.OOFCandidates
	translateCandidates(it.candidates, location)
	return next
}

// collectCandidates returns, in document order, the out-of-flow children and the
// candidates from the subtrees of the items.
func (f *flexbox) collectCandidates(items []flexItem) []oofCandidate {
	row := f.row
	mainRTL, crossRTL := row && f.rtl, !row && f.rtl
	mainReversed, crossReversed := f.reverse != mainRTL, f.wrapReverse != crossRTL
	mainArea := Line[float32]{
		Start: f.contentInset.mainStart(row),
		End:   f.containerSize.main(row) - f.contentInset.mainEnd(row),
	}
	crossArea := Line[float32]{
		Start: f.contentInset.crossStart(row),
		End:   f.containerSize.cross(row) - f.contentInset.crossEnd(row),
	}

	var candidates []oofCandidate
	for order, child := range f.children {
		style := f.tree.style(child)
		if style.Display == DisplayNone {
			continue
		}
		if !style.Position.outOfFlow() {
			// The items are the in-flow children in document order.
			candidates = append(candidates, items[0].candidates...)
			items = items[1:]
			continue
		}

		// Chrome ignores the safe keyword of justify-content here.
		mainEdge := staticEdgeFor(f.justifyContent.Keyword, mainRTL, mainReversed)
		align := f.alignSelf(style)
		main := staticPosition{area: mainArea, align: staticAlign{edge: mainEdge, fallback: mainEdge}}
		cross := staticPosition{area: crossArea, align: staticAlignFor(align, crossRTL, crossReversed)}
		static := Point[staticPosition]{main, cross}
		if !row {
			static = Point[staticPosition]{cross, main}
		}
		candidates = append(candidates, oofCandidate{
			node:     child,
			order:    order,
			position: style.Position,
			static:   static,
		})
	}
	return candidates
}

func staticAlignFor(a Align, rtl, reversed bool) staticAlign {
	return staticAlign{
		edge:     staticEdgeFor(a.Keyword, rtl, reversed),
		safety:   a.Safety,
		fallback: staticEdgeFor(resolveSelfSafety(a, true), rtl, reversed),
	}
}

// staticEdgeFor maps a keyword to a side. Start and End follow the text
// direction, and the other keywords also follow the reversal of the flex axis.
func staticEdgeFor(keyword AlignKeyword, rtl, reversed bool) staticEdge {
	var atEnd bool
	switch keyword {
	case Center, SpaceAround, SpaceEvenly:
		return staticCenter
	case Start, Baseline:
		atEnd = rtl
	case End:
		atEnd = !rtl
	case FlexEnd:
		atEnd = !reversed
	default:
		atEnd = reversed
	}
	if atEnd {
		return staticEnd
	}
	return staticStart
}

// firstBaseline returns the baseline of the visually first line.
// See https://www.w3.org/TR/css-flexbox-1/#flex-baselines.
func (f *flexbox) firstBaseline(lines []flexLine) Float {
	if len(lines) == 0 {
		return Float{}
	}
	line := &lines[0]
	if f.wrapReverse {
		line = &lines[len(lines)-1]
	}
	if len(line.items) == 0 {
		return Float{}
	}
	if !f.row && f.reverse {
		return Some(line.items[len(line.items)-1].baseline)
	}
	if f.row {
		for i := range line.items {
			if it := &line.items[i]; it.baselineAligned(true) {
				return Some(it.baseline)
			}
		}
	}
	return Some(line.items[0].baseline)
}
