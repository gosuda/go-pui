// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/explicit_grid.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/types/grid_track.rs

package layout

import "math"

var infinity = float32(math.Inf(1))

// gridTrack is a row, a column or the gutter between two of them. The tracks of
// an axis start and end with a gutter, so tracks have odd indexes and grid
// lines even ones.
type gridTrack struct {
	gutter, collapsed bool
	min, max          Length

	// offset is the start of the track in the content box of the container.
	offset float32
	// base and limit are the base size and growth limit.
	base, limit float32
	// alignment is the space that content alignment adds to a gutter.
	alignment float32

	// The other fields are for the track sizing algorithm.
	increase                  float32
	plannedBase, plannedLimit float32
	infinitelyGrowable        bool
	fitContent                float32
}

func newTrack(size TrackSize) gridTrack {
	return gridTrack{min: size.Min, max: size.Max, fitContent: infinity}
}

func newGutter(gap Length) gridTrack {
	return gridTrack{gutter: true, min: gap, max: gap, fitContent: infinity}
}

func (t *gridTrack) collapse() {
	t.collapsed = true
	t.min, t.max = Px(0), Px(0)
	t.fitContent = infinity
}

func (t *gridTrack) flexible() bool { return t.max.kind == kindFr }

func (t *gridTrack) flexFactor() float32 {
	if t.flexible() {
		return t.max.value
	}
	return 0
}

func (t *gridTrack) intrinsic() bool { return t.min.intrinsic() || t.max.intrinsic() }

func (t *gridTrack) usesPercentage() bool {
	return t.min.usesPercentage() || t.max.usesPercentage()
}

func (t *gridTrack) fitContentLimited() float32 { return fmin(t.limit, t.fitContent) }

// explicitTracks returns how often the automatic part of a template repeats,
// and the number of tracks of the whole template. container is the inner size
// that the tracks have to fit in or, if fill is true, have to cover.
func explicitTracks(template []TrackRepeat, gap Length, container Float, fill bool) (repetitions, tracks int) {
	automatic := -1
	fixed, before := 0, 0
	allFixed := true
	for i := range template {
		part := &template[i]
		if len(part.Tracks) == 0 {
			return 0, 0
		}
		for _, size := range part.Tracks {
			allFixed = allFixed && (size.Min.fixed() || size.Max.fixed())
		}
		if !part.auto() {
			fixed = min(fixed+min(part.Count, maxGridTracks)*len(part.Tracks), maxGridTracks)
			continue
		}
		if automatic >= 0 {
			return 0, 0
		}
		automatic, before = i, fixed
	}
	if automatic < 0 {
		return 0, fixed
	}
	if !allFixed {
		return 0, 0
	}

	repeated := template[automatic].Tracks
	repetitions = 1
	if container.Valid {
		repetitions = fittingRepetitions(template, repeated, fixed, gap, container, fill)
	}
	// Tracks before the automatic part take precedence over it.
	remaining := maxGridTracks - before
	repetitions = min(repetitions, (remaining+len(repeated)-1)/len(repeated))
	return repetitions, min(fixed+len(repeated)*repetitions, maxGridTracks)
}

func fittingRepetitions(
	template []TrackRepeat, repeated []TrackSize, fixed int, gap Length, container Float, fill bool,
) int {
	total := func(sizes []TrackSize) float32 {
		var sum float32
		for _, size := range sizes {
			low, high := size.Min.resolve(container), size.Max.resolve(container)
			sum += optMax(high, low).Or(low).Value
		}
		return sum
	}
	var used float32
	for i := range template {
		if !template[i].auto() {
			used += total(template[i].Tracks) * float32(template[i].Count)
		}
	}
	gapSize := gap.resolveOrZero(container)
	perRepetition := total(repeated)
	used += perRepetition + float32(fixed+len(repeated)-1)*gapSize
	if used > container.Value {
		return 1
	}

	more := float64((container.Value - used) / (perRepetition + float32(len(repeated))*gapSize))
	if fill {
		more = math.Ceil(more)
	} else {
		more = math.Floor(more)
	}
	switch {
	case more >= maxGridTracks:
		return maxGridTracks
	case more > 0:
		return int(more) + 1
	}
	return 1 // including NaN, for tracks without a size in a full container
}

// initTracks returns the tracks and gutters of one axis. It reuses the memory
// of tracks. occupied reports whether a track, counted without gutters, has
// items.
func initTracks(
	tracks []gridTrack, counts trackCounts, template []TrackRepeat, implicit []TrackSize, gap Length,
	repetitions int, occupied func(track int) bool,
) []gridTrack {
	if n := counts.total()*2 + 1; cap(tracks) < n {
		tracks = make([]gridTrack, 0, n)
	}
	tracks = append(tracks[:0], newGutter(gap))
	add := func(size TrackSize) { tracks = append(tracks, newTrack(size), newGutter(gap)) }
	addImplicit := func(n, first int) {
		for i := range n {
			var size TrackSize
			if len(implicit) > 0 {
				size = implicit[(first+i)%len(implicit)]
			}
			add(size)
		}
	}

	first := 0
	if len(implicit) > 0 {
		// The last track before the explicit grid has the last implicit size.
		first = len(implicit) - counts.before%len(implicit)
	}
	addImplicit(counts.before, first)

	track, end := counts.before, counts.before+counts.explicit
	for i := range template {
		part := &template[i]
		count := part.Count
		if part.auto() {
			count = repetitions
		}
		for n := range min(min(count, maxGridTracks)*len(part.Tracks), end-track) {
			add(part.Tracks[n%len(part.Tracks)])
			if part.Count == AutoFit && !occupied(track) {
				tracks[len(tracks)-2].collapse()
				tracks[len(tracks)-1].collapse()
			}
			track++
		}
		if part.Count == AutoFit && track == counts.total() {
			// No track follows, so the gutter before the collapsed tracks
			// collapses too.
			for j := len(tracks) - 1; j >= 0 && (tracks[j].gutter || tracks[j].collapsed); j-- {
				tracks[j].collapse()
			}
		}
	}

	addImplicit(counts.after, 0)
	tracks[0].collapse()
	tracks[len(tracks)-1].collapse()
	return tracks
}
