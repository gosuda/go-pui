// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/style/grid.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/style/compact_length.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/types/coordinates.rs

package layout

// TrackSize is the sizing function of a row or column. The zero value is auto.
type TrackSize struct {
	// Min is a length, a percentage, Auto, MinContentLength or
	// MaxContentLength.
	Min Length
	// Max can also be a fraction of the free space or a fit-content limit.
	Max Length
}

// Repetitions of a TrackRepeat that depend on the size of the container.
const (
	// AutoFill repeats the tracks as often as they fit.
	AutoFill = -1
	// AutoFit is like AutoFill, but collapses the tracks without items.
	AutoFit = -2
)

// TrackRepeat is a part of a grid template: tracks that repeat Count times. A
// template can hold one AutoFill or AutoFit part, and then all of its tracks
// need a length or percentage as their minimum or maximum. An invalid template
// has no tracks.
type TrackRepeat struct {
	Count  int
	Tracks []TrackSize
}

func (r *TrackRepeat) auto() bool { return r.Count < 0 }

// GridTemplate holds the properties of a grid container.
type GridTemplate struct {
	Rows, Columns []TrackRepeat
	// AutoRows and AutoColumns are the sizes of the tracks outside the
	// template. They repeat, and the default is auto.
	AutoRows, AutoColumns []TrackSize
	AutoFlow              GridAutoFlow
}

// EditGrid returns the grid template, which it adds if there is none. Copies of
// a style share their template.
func (s *Style) EditGrid() *GridTemplate {
	if s.Grid == nil {
		s.Grid = &GridTemplate{}
	}
	return s.Grid
}

type GridAutoFlow uint8

const (
	// FlowRow fills each row before the next one, adding rows as needed.
	FlowRow GridAutoFlow = iota
	FlowColumn
	// FlowRowDense and FlowColumnDense also fill gaps left by earlier items.
	FlowRowDense
	FlowColumnDense
)

func (f GridAutoFlow) inline() bool { return f == FlowRow || f == FlowRowDense }

func (f GridAutoFlow) dense() bool { return f == FlowRowDense || f == FlowColumnDense }

type placementKind uint8

const (
	placeAuto placementKind = iota
	placeLine
	placeSpan
)

// GridPlacement is one edge of a grid item. The zero value is auto.
type GridPlacement struct {
	kind  placementKind
	value int16
}

func newPlacement(kind placementKind, n int) GridPlacement {
	// A line can be that far from the end of the explicit grid and still be
	// inside the limits of the grid.
	const limit = 3 * maxGridTracks
	return GridPlacement{kind, int16(min(max(n, -limit), limit))}
}

// GridLine places an edge at a line of the explicit grid. Lines count from 1,
// or from -1 at the end. Line 0 is invalid and behaves as auto.
func GridLine(n int) GridPlacement { return newPlacement(placeLine, n) }

// GridSpan makes an item cover n tracks.
func GridSpan(n int) GridPlacement { return newPlacement(placeSpan, n) }

// linePlacement is a GridPlacement whose lines count from 0 at the start of the
// explicit grid.
type linePlacement struct {
	kind  placementKind
	value int
}

func (g GridPlacement) resolve(explicit int) linePlacement {
	p := linePlacement{g.kind, int(g.value)}
	switch {
	case p.kind == placeSpan:
		p.value = min(max(p.value, 1), maxGridTracks)
	case p.kind == placeLine && p.value == 0:
		return linePlacement{}
	case p.kind == placeLine:
		if p.value > 0 {
			p.value--
		} else {
			p.value += explicit + 1
		}
		p.value = min(max(p.value, -maxGridTracks), maxGridTracks)
	}
	return p
}

func resolvePlacement(p Line[GridPlacement], explicit int) Line[linePlacement] {
	return Line[linePlacement]{p.Start.resolve(explicit), p.End.resolve(explicit)}
}

func isDefinite(p Line[linePlacement]) bool {
	return p.Start.kind == placeLine || p.End.kind == placeLine
}

// indefiniteSpan returns the number of tracks of an item without a line.
func indefiniteSpan(p Line[linePlacement]) int {
	switch {
	case p.Start.kind == placeSpan:
		return p.Start.value
	case p.End.kind == placeSpan:
		return p.End.value
	}
	return 1
}

// definiteLines returns the lines of an item that names at least one of them.
func definiteLines(p Line[linePlacement]) Line[int] {
	start, end := p.Start.value, p.End.value
	switch {
	case p.Start.kind == placeLine && p.End.kind == placeLine:
		if start == end {
			return Line[int]{start, start + 1}
		}
		return Line[int]{min(start, end), max(start, end)}
	case p.Start.kind == placeLine:
		return Line[int]{start, start + indefiniteSpan(p)}
	}
	return Line[int]{end - indefiniteSpan(p), end}
}

// absoluteLines returns the lines of an out-of-flow child. An absent line
// stands for the padding edge of the container.
func absoluteLines(p Line[linePlacement]) Line[Option[int]] {
	if !isDefinite(p) {
		return Line[Option[int]]{}
	}
	lines := definiteLines(p)
	result := Line[Option[int]]{Some(lines.Start), Some(lines.End)}
	if p.Start.kind == placeAuto {
		result.Start = Option[int]{}
	}
	if p.End.kind == placeAuto {
		result.End = Option[int]{}
	}
	return result
}

func (l Length) fixed() bool { return l.kind == kindPx || l.kind == kindPercent }

func (l Length) fitContent() bool {
	return l.kind == kindFitContentPx || l.kind == kindFitContentPercent
}

// intrinsic reports whether a track with this size depends on its items.
func (l Length) intrinsic() bool {
	return l.kind == kindAuto || l.kind == kindMinContent || l.maxOrFitContent()
}

func (l Length) maxOrFitContent() bool { return l.kind == kindMaxContent || l.fitContent() }

func (l Length) usesPercentage() bool {
	return l.kind == kindPercent || l.kind == kindFitContentPercent
}

// behavesAsAuto includes percentages of an absent basis.
func (l Length) behavesAsAuto(basis Float) bool {
	return l.kind == kindAuto || !basis.Valid && l.usesPercentage()
}

// fitContentLimit is absent for other kinds of lengths.
func (l Length) fitContentLimit(basis Float) Float {
	switch l.kind {
	case kindFitContentPx:
		return Some(l.value)
	case kindFitContentPercent:
		return mapFloat(basis, func(v float32) float32 { return v * l.value })
	}
	return Float{}
}

// definiteLimit returns a definite length or fit-content limit.
func (l Length) definiteLimit(basis Float) Float {
	return l.fitContentLimit(basis).Or(l.resolve(basis))
}
