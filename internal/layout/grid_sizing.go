// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/track_sizing.rs

package layout

import (
	"cmp"
	"slices"
)

// trackSizer computes the sizes of the tracks of one axis, following
// https://www.w3.org/TR/css-grid-1/#algo-track-sizing.
type trackSizer struct {
	tree   *Tree
	inline bool
	// tracks belong to the axis, and otherTracks to the other one.
	tracks, otherTracks []gridTrack
	items               []gridItem

	minSize, maxSize          Float
	alignment, otherAlignment Align
	available                 AvailableSpace
	// inner is the size of the content box of the container.
	inner Size[Float]
	// estimate returns the sizes of otherTracks.
	estimate trackEstimate
}

func (s *trackSizer) run(alignBaselines bool) {
	inner := s.inner.main(s.inline)
	basis := inner.Or(s.minSize)
	final := true
	for i := range s.tracks {
		t := &s.tracks[i]
		low := t.min.resolve(basis)
		t.base = low.UnwrapOr(0)
		t.limit = fmax(t.max.resolve(basis).UnwrapOr(infinity), t.base)
		t.fitContent = t.max.fitContentLimit(inner).UnwrapOr(infinity)
		final = final && low.Valid && t.base == t.limit
	}
	if alignBaselines {
		s.alignBaselines()
	}
	if final {
		return
	}

	adjustment := gutterAdjustment(s.otherAlignment, s.inner.cross(s.inline), s.estimate, s.otherTracks)
	for i := 2; i < len(s.otherTracks); i += 2 {
		s.otherTracks[i].alignment = adjustment
	}

	s.resolveIntrinsic()
	s.maximize()

	// The tracks expand only into the size of the container itself, not into
	// all available space.
	expansion := MaxContent
	if inner.Valid {
		expansion = Definite(inner.Value)
	} else if s.inline && s.available == MinContent {
		expansion = MinContent
	}
	s.expandFlexible(expansion)
	if s.alignment == (Align{Keyword: Stretch}) {
		s.stretchAuto(expansion)
	}
}

// gutterAdjustment estimates the space that content alignment adds to each
// inner gutter.
func gutterAdjustment(alignment Align, inner Float, estimate trackEstimate, tracks []gridTrack) float32 {
	var innerWeight, outerWeight int
	switch alignment.Keyword {
	case SpaceBetween:
		innerWeight = 1
	case SpaceAround:
		innerWeight, outerWeight = 2, 1
	case SpaceEvenly:
		innerWeight, outerWeight = 1, 1
	}
	if innerWeight == 0 || len(tracks) <= 1 || !inner.Valid {
		return 0
	}
	var used float32
	for i := range tracks {
		size := estimate(&tracks[i], inner)
		if !size.Valid {
			return 0
		}
		used += size.Value
	}
	weights := (len(tracks)-3)/2*innerWeight + 2*outerWeight
	if weights == 0 {
		return 0
	}
	return fmax(0, inner.Value-used) / float32(weights) * float32(innerWeight)
}

// alignBaselines sets the shims of the items that share a row.
func (s *trackSizer) alignBaselines() {
	var items []*gridItem
	for i := range s.items {
		if s.items[i].baselineAligned() {
			items = append(items, &s.items[i])
		}
	}
	start := func(it *gridItem) int { return it.lines(!s.inline).Start }
	slices.SortStableFunc(items, func(a, b *gridItem) int { return cmp.Compare(start(a), start(b)) })

	for len(items) > 0 {
		n := 1
		for n < len(items) && start(items[n]) == start(items[0]) {
			n++
		}
		row := items[:n]
		items = items[n:]
		if n == 1 {
			continue
		}
		fromMarginBox := func(it *gridItem) float32 {
			return it.baseline.UnwrapOr(0) + it.style.Margin.Top.resolveOrZero(s.inner.Width)
		}
		highest := -infinity
		for _, it := range row {
			out := s.tree.layoutChild(it.node, &Input{
				RunMode:        PerformLayout,
				SizingMode:     InherentSize,
				Axis:           RequestBoth,
				ParentSize:     s.inner,
				AvailableSpace: Size[AvailableSpace]{MinContent, MinContent},
			})
			height := out.Size.Height
			baseline := childFirstBaseline(out.Baselines.First, height, it.style.Overflow.Y)
			it.baseline = Some(baseline.UnwrapOr(height))
			highest = fmax(highest, fromMarginBox(it))
		}
		for _, it := range row {
			it.shim = highest - fromMarginBox(it)
			it.knownArea = Option[Size[Float]]{}
		}
	}
}

// contributionAreas returns the grid area of an item, and the same area without
// the size in the axis of the tracks.
func (s *trackSizer) contributionAreas(it *gridItem) (area, available Size[Float]) {
	if !it.area.Valid {
		it.area = Some(it.gridArea(s.inline, s.tracks, s.otherTracks, s.inner, s.estimate))
	}
	area = it.area.Value
	return area, area.withMain(s.inline, Float{})
}

// The contributions are sizes of the margin box.

func (s *trackSizer) minContent(it *gridItem) float32 {
	area, available := s.contributionAreas(it)
	return it.minContentSize(s.tree, s.inline, area, available) + it.margins(available.Width).main(s.inline)
}

func (s *trackSizer) maxContent(it *gridItem) float32 {
	area, available := s.contributionAreas(it)
	return it.maxContentSize(s.tree, s.inline, area, available) + it.margins(available.Width).main(s.inline)
}

func (s *trackSizer) minimum(it *gridItem) float32 {
	area, available := s.contributionAreas(it)
	return it.minimumSize(s.tree, s.inline, s.tracks, area, s.inner) + it.margins(available.Width).main(s.inline)
}

// contentLimit returns the sum of the definite limits of the spanned tracks.
func (s *trackSizer) contentLimit(it *gridItem) Float {
	inner := s.inner.main(s.inline)
	return it.trackLimit(s.inline, s.tracks, func(t *gridTrack) Float { return t.max.definiteLimit(inner) })
}

// automaticMinimum returns the space that an item needs in tracks with an
// automatic minimum. Under a content constraint this is the limited min-content
// contribution, but browsers do not apply that rule to scroll containers.
func (s *trackSizer) automaticMinimum(it *gridItem, flexible bool) float32 {
	minimum := s.minimum(it)
	if s.available.kind == definite || it.scrolls(s.inline) {
		return minimum
	}
	limited := fmax(maybeMin(s.minContent(it), s.contentLimit(it)), minimum)
	if flexible {
		return fmax(minimum, scaleFlexible(limited, it.spanned(s.inline, s.tracks)))
	}
	return limited
}

// scaleFlexible reduces the space beyond the inflexible tracks if the sum of
// the flex factors is less than one. A 0fr track can then collapse.
func scaleFlexible(space float32, tracks []gridTrack) float32 {
	var inflexible, factors float32
	for i := range tracks {
		if t := &tracks[i]; t.flexible() {
			factors += t.flexFactor()
		} else {
			inflexible += t.base
		}
	}
	return inflexible + fmax(space-inflexible, 0)*fmin(factors, 1)
}

func (s *trackSizer) resolveIntrinsic() {
	// Items go from the smallest span to the largest. Those that cross a
	// flexible track come last, all together.
	items := make([]*gridItem, 0, len(s.items))
	for i := range s.items {
		if !s.items[i].crossesFlexible.main(s.inline) {
			items = append(items, &s.items[i])
		}
	}
	slices.SortStableFunc(items, func(a, b *gridItem) int {
		return cmp.Compare(a.span(s.inline), b.span(s.inline))
	})
	inflexible := len(items)
	for i := range s.items {
		if s.items[i].crossesFlexible.main(s.inline) {
			items = append(items, &s.items[i])
		}
	}

	for start := 0; start < inflexible; {
		span := items[start].span(s.inline)
		end := start + 1
		for end < inflexible && items[end].span(s.inline) == span {
			end++
		}
		if span == 1 {
			s.fitSingle(items[start:end])
		} else {
			s.fitSpanning(items[start:end], false)
		}
		start = end
	}
	if inflexible < len(items) {
		s.fitSpanning(items[inflexible:], true)
	}

	for i := range s.tracks {
		if t := &s.tracks[i]; t.limit == infinity {
			t.limit = t.base
		}
	}
}

// fitSingle grows the tracks to fit items that cover one inflexible track.
func (s *trackSizer) fitSingle(items []*gridItem) {
	inner := s.inner.main(s.inline)
	for _, it := range items {
		t := &it.spanned(s.inline, s.tracks)[0]
		switch {
		case t.min.kind == kindMinContent:
			t.base = fmax(t.base, s.minContent(it))
		case t.min.kind == kindMaxContent:
			t.base = fmax(t.base, s.maxContent(it))
		case t.min.behavesAsAuto(inner):
			t.base = fmax(t.base, s.automaticMinimum(it, false))
		}

		if !t.intrinsic() && !(t.max.usesPercentage() && !inner.Valid) {
			continue
		}
		// The min-content contribution is computed for every item in an
		// intrinsic track, because the check for another sizing pass compares
		// it with the cached one.
		var content float32
		if t.intrinsic() {
			content = s.minContent(it)
		}
		var planned float32
		switch {
		case t.max.fitContent():
			planned = fmin(s.maxContent(it), t.fitContent)
			if !it.scrolls(s.inline) {
				planned = fmax(planned, content)
			}
		case t.maxContentAlike(inner):
			planned = s.maxContent(it)
		case t.max.intrinsic():
			planned = content
		}
		t.plannedLimit = fmax(t.plannedLimit, planned)
	}

	for i := range s.tracks {
		t := &s.tracks[i]
		if t.plannedLimit > 0 {
			if t.limit == infinity {
				t.limit = t.plannedLimit
			} else {
				t.limit = fmax(t.limit, t.plannedLimit)
			}
		}
		t.infinitelyGrowable = false
		t.plannedLimit = 0
		t.limit = fmax(t.limit, t.base)
	}
}

// maxContentAlike includes percentages of an absent basis, which behave as
// auto.
func (t *gridTrack) maxContentAlike(basis Float) bool {
	return t.max.behavesAsAuto(basis) || t.max.maxOrFitContent()
}

// fitSpanning grows the tracks to fit items that cover several tracks, or any
// flexible one.
func (s *trackSizer) fitSpanning(items []*gridItem, flexible bool) {
	inner := s.inner.main(s.inline)
	growthLimit := func(t *gridTrack) float32 { return t.limit }
	intrinsicMax := func(t *gridTrack) bool { return t.max.intrinsic() }
	contentMax := func(t *gridTrack) bool { return t.max.maxOrFitContent() }
	// Scroll containers do not grow a track beyond its fit-content limit.
	minimumLimit := func(it *gridItem) func(*gridTrack) float32 {
		if it.scrolls(s.inline) {
			return (*gridTrack).fitContentLimited
		}
		return growthLimit
	}

	// Intrinsic minimums.
	intrinsicMin := func(t *gridTrack) bool { return !t.min.resolve(inner).Valid }
	for _, it := range items {
		if it.crossesIntrinsic.main(s.inline) {
			space := s.automaticMinimum(it, flexible)
			growBases(flexible, space, it.spanned(s.inline, s.tracks), intrinsicMin, minimumLimit(it), intrinsicMax)
		}
	}
	s.flushBases()

	// Content-based minimums.
	contentMin := func(t *gridTrack) bool { return t.min.kind == kindMinContent || t.min.kind == kindMaxContent }
	for _, it := range items {
		if tracks := it.spanned(s.inline, s.tracks); anyTrack(tracks, contentMin) {
			growBases(flexible, s.minContent(it), tracks, contentMin, minimumLimit(it), intrinsicMax)
		}
	}
	s.flushBases()

	// Max-content minimums.
	maxContentMin := func(t *gridTrack) bool { return t.min.kind == kindMaxContent }
	if s.available == MaxContent {
		autoMin := func(t *gridTrack) bool { return t.min.kind == kindAuto && t.max.kind != kindMinContent }
		unlimited := func(*gridTrack) float32 { return infinity }
		for _, it := range items {
			tracks := it.spanned(s.inline, s.tracks)
			hasMaxContent := anyTrack(tracks, maxContentMin)
			if !hasMaxContent && !anyTrack(tracks, autoMin) {
				continue
			}
			space := maybeMin(s.maxContent(it), s.contentLimit(it))
			if flexible {
				space = scaleFlexible(space, tracks)
			}
			// Browsers prefer max-content tracks to auto ones, although the
			// specification does not mention it.
			if hasMaxContent {
				growBases(flexible, space, tracks, maxContentMin, unlimited, contentMax)
			} else {
				growBases(flexible, space, tracks, autoMin, (*gridTrack).fitContentLimited, contentMax)
			}
		}
		s.flushBases()
	}
	for _, it := range items {
		if tracks := it.spanned(s.inline, s.tracks); anyTrack(tracks, maxContentMin) {
			growBases(flexible, s.maxContent(it), tracks, maxContentMin, growthLimit, contentMax)
		}
	}
	s.flushBases()

	for i := range s.tracks {
		t := &s.tracks[i]
		t.limit = fmax(t.limit, t.base)
	}
	if flexible {
		return // a flexible track has no intrinsic maximum
	}

	// Intrinsic maximums.
	indefiniteMax := func(t *gridTrack) bool { return !t.max.resolve(inner).Valid }
	for _, it := range items {
		if tracks := it.spanned(s.inline, s.tracks); anyTrack(tracks, indefiniteMax) {
			growLimits(s.minContent(it), tracks, indefiniteMax)
		}
	}
	s.flushLimits(true)

	// Max-content maximums.
	maxContentMax := func(t *gridTrack) bool { return t.maxContentAlike(inner) }
	for _, it := range items {
		if tracks := it.spanned(s.inline, s.tracks); anyTrack(tracks, maxContentMax) {
			growLimits(s.maxContent(it), tracks, maxContentMax)
		}
	}
	s.flushLimits(false)
}

func anyTrack(tracks []gridTrack, f func(*gridTrack) bool) bool {
	for i := range tracks {
		if f(&tracks[i]) {
			return true
		}
	}
	return false
}

func (s *trackSizer) flushBases() {
	for i := range s.tracks {
		t := &s.tracks[i]
		t.base += t.plannedBase
		t.plannedBase = 0
	}
}

func (s *trackSizer) flushLimits(infinitelyGrowable bool) {
	for i := range s.tracks {
		t := &s.tracks[i]
		grows := t.plannedLimit > 0
		if grows {
			t.limit = t.limitOrBase() + t.plannedLimit
		}
		t.infinitelyGrowable = grows && infinitelyGrowable
		t.plannedLimit = 0
	}
}

func (t *gridTrack) limitOrBase() float32 {
	if t.limit == infinity {
		return t.base
	}
	return t.limit
}

func equalShare(*gridTrack) float32 { return 1 }

// growBases plans larger base sizes for the affected tracks, so that tracks
// cover space. Tracks matching beyond grow past their limits first.
func growBases(
	flexible bool, space float32, tracks []gridTrack,
	affected func(*gridTrack) bool, limit func(*gridTrack) float32, beyond func(*gridTrack) bool,
) {
	share := equalShare
	if flexible {
		all := affected
		affected = func(t *gridTrack) bool { return t.flexible() && all(t) }
		// Like Chrome, use the plain ratios of the affected tracks even if the
		// sum of their flex factors is less than one.
		var factors float32
		for i := range tracks {
			if affected(&tracks[i]) {
				factors += tracks[i].flexFactor()
			}
		}
		if factors > 0 {
			share = (*gridTrack).flexFactor
		}
	}
	if space <= 0 || !anyTrack(tracks, affected) {
		return
	}

	base := func(t *gridTrack) float32 { return t.base }
	extra := space
	for i := range tracks {
		extra -= tracks[i].base
	}
	extra = distribute(fmax(0, extra), tracks, affected, share, base, limit)
	if extra > 0.000001 {
		preferred := func(t *gridTrack) bool { return affected(t) && beyond(t) }
		if !anyTrack(tracks, preferred) {
			preferred = affected
		}
		distribute(extra, tracks, preferred, share, base, func(t *gridTrack) float32 { return t.fitContent })
	}
	for i := range tracks {
		t := &tracks[i]
		t.plannedBase = fmax(t.plannedBase, t.increase)
		t.increase = 0
	}
}

// growLimits plans larger growth limits for the affected tracks.
func growLimits(space float32, tracks []gridTrack, affected func(*gridTrack) bool) {
	if space <= 0 {
		return
	}
	extra := space
	for i := range tracks {
		extra -= tracks[i].limitOrBase()
	}
	fitContent := func(t *gridTrack) float32 { return t.fitContent }
	growable := func(t *gridTrack) bool {
		return affected(t) && (t.infinitelyGrowable || t.limit == infinity)
	}
	extra = distribute(fmax(0, extra), tracks, growable, equalShare, (*gridTrack).limitOrBase, fitContent)
	if extra > 0 {
		distribute(extra, tracks, affected, equalShare, (*gridTrack).limitOrBase, fitContent)
	}
	for i := range tracks {
		t := &tracks[i]
		t.plannedLimit = fmax(t.plannedLimit, t.increase)
		t.increase = 0
	}
}

// distribute adds space to the increase of the affected tracks, in proportion
// to their shares, until size plus increase reaches the limit. It returns the
// space that is left.
func distribute(
	space float32, tracks []gridTrack,
	affected func(*gridTrack) bool, share, size, limit func(*gridTrack) float32,
) float32 {
	const threshold = 0.01
	// Each round freezes a track. The bound matters only for lengths that are
	// not finite.
	for range len(tracks) + 1 {
		if space <= threshold {
			break
		}
		var shares float32
		step := infinity
		for i := range tracks {
			t := &tracks[i]
			if current := size(t) + t.increase; affected(t) && current < limit(t) {
				shares += share(t)
				step = fmin(step, (limit(t)-size(t)-t.increase)/share(t))
			}
		}
		if shares == 0 {
			break
		}
		step = fmin(step, space/shares)
		for i := range tracks {
			t := &tracks[i]
			if !affected(t) {
				continue
			}
			increase := step * share(t)
			if increase > 0 && size(t)+t.increase+increase <= limit(t)+threshold {
				t.increase += increase
				space -= increase
			}
		}
	}
	return space
}

func sumBases(tracks []gridTrack) float32 {
	var sum float32
	for i := range tracks {
		sum += tracks[i].base
	}
	return sum
}

// maximize grows the tracks up to their growth limits.
func (s *trackSizer) maximize() {
	switch s.available.kind {
	case maxContent:
		for i := range s.tracks {
			s.tracks[i].base = s.tracks[i].limit
		}
	case definite:
		free := s.available.value - sumBases(s.tracks)
		if free <= 0 {
			return
		}
		all := func(*gridTrack) bool { return true }
		base := func(t *gridTrack) float32 { return t.base }
		distribute(free, s.tracks, all, equalShare, base, (*gridTrack).fitContentLimited)
		for i := range s.tracks {
			t := &s.tracks[i]
			t.base += t.increase
			t.increase = 0
		}
	}
}

// expandFlexible gives the free space to the flexible tracks.
func (s *trackSizer) expandFlexible(available AvailableSpace) {
	if !anyTrack(s.tracks, (*gridTrack).flexible) {
		return
	}
	var fraction float32
	switch available.kind {
	case definite:
		if available.value-sumBases(s.tracks) > 0 {
			fraction = fractionSize(s.tracks, available.value)
		}
	case maxContent:
		fraction = s.contentFraction()
	}
	for i := range s.tracks {
		if t := &s.tracks[i]; t.flexible() {
			t.base = fmax(t.base, t.flexFactor()*fraction)
		}
	}
}

// contentFraction returns the size of 1fr in a container without a definite
// size.
func (s *trackSizer) contentFraction() float32 {
	var fraction float32
	for i := range s.tracks {
		if t := &s.tracks[i]; t.flexible() {
			fraction = fmax(fraction, t.base/fmax(t.flexFactor(), 1))
		}
	}
	for i := range s.items {
		if it := &s.items[i]; it.crossesFlexible.main(s.inline) {
			fraction = fmax(fraction, fractionSize(it.spanned(s.inline, s.tracks), s.maxContent(it)))
		}
	}

	var total float32
	for i := range s.tracks {
		t := &s.tracks[i]
		if t.flexible() {
			total += fmax(t.base, t.flexFactor()*fraction)
		} else {
			total += t.base
		}
	}
	switch {
	case total < s.minSize.UnwrapOr(0):
		return fractionSize(s.tracks, s.minSize.Value)
	case total > s.maxSize.UnwrapOr(infinity):
		return fractionSize(s.tracks, s.maxSize.Value)
	}
	return fraction
}

// fractionSize returns the size of 1fr with which the tracks fill space.
func fractionSize(tracks []gridTrack, space float32) float32 {
	if space == 0 {
		return 0
	}
	// Tracks whose base size is larger than their share count as inflexible.
	// Each round finds at least one more of them. The bound matters only for
	// lengths that are not finite.
	size := infinity
	for range len(tracks) + 1 {
		var used, factors float32
		for i := range tracks {
			t := &tracks[i]
			if t.flexible() && t.flexFactor()*size >= t.base {
				factors += t.flexFactor()
			} else {
				used += t.base
			}
		}
		previous := size
		size = (space - used) / fmax(factors, 1)
		valid := true
		for i := range tracks {
			t := &tracks[i]
			if t.flexible() && !(t.flexFactor()*size >= t.base || t.flexFactor()*previous < t.base) {
				valid = false
				break
			}
		}
		if valid {
			break
		}
	}
	return size
}

// stretchAuto divides the remaining space equally among the auto tracks.
func (s *trackSizer) stretchAuto(available AvailableSpace) {
	count := 0
	for i := range s.tracks {
		if s.tracks[i].max.kind == kindAuto {
			count++
		}
	}
	size := available.Definite().Or(s.minSize)
	if count == 0 || !size.Valid {
		return
	}
	free := size.Value - sumBases(s.tracks)
	if free <= 0 {
		return
	}
	for i := range s.tracks {
		if t := &s.tracks[i]; t.max.kind == kindAuto {
			t.base += free / float32(count)
		}
	}
}
