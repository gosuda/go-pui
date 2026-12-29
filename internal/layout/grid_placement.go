// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/placement.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/implicit_grid.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/types/cell_occupancy.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/types/coordinates.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/grid/types/grid_track_counts.rs

package layout

import "slices"

// Grid lines are numbered from the start of the explicit grid, which is line 0.
// Lines before it are negative. Functions that work on one axis take whether it
// is the inline axis, whose tracks are the columns.

// maxGridTracks limits the lines of a grid to -maxGridTracks..maxGridTracks.
// See https://www.w3.org/TR/css-grid-1/#overlarge-grids.
const maxGridTracks = 10_000

// trackCounts holds the numbers of tracks in one axis.
type trackCounts struct {
	// before and after are the implicit tracks around the explicit grid.
	before, explicit, after int
}

func (c trackCounts) total() int { return c.before + c.explicit + c.after }

func (c trackCounts) startLine() int { return -c.before }

func (c trackCounts) endLine() int { return c.explicit + c.after }

// trackAfter returns the index of the track that starts at a line.
func (c trackCounts) trackAfter(line int) int { return line + c.before }

// itemPlacement holds the lines that an item asks for.
type itemPlacement struct{ column, row Line[linePlacement] }

func (p *itemPlacement) get(inline bool) Line[linePlacement] {
	if inline {
		return p.column
	}
	return p.row
}

// estimateGridSize returns the column and row counts that hold the explicit
// grid, all items with definite lines, and the largest span of the others.
func estimateGridSize(columns, rows int, placements []itemPlacement) (trackCounts, trackCounts) {
	return estimateTracks(columns, placements, true), estimateTracks(rows, placements, false)
}

func estimateTracks(explicit int, placements []itemPlacement, inline bool) trackCounts {
	var first, last, span int
	for i := range placements {
		p := placements[i].get(inline)
		if !isDefinite(p) {
			span = max(span, indefiniteSpan(p))
			continue
		}
		lines := definiteLines(p)
		first = min(first, max(lines.Start, -maxGridTracks))
		last = max(last, min(lines.End, maxGridTracks))
		span = max(span, 1)
	}
	counts := trackCounts{before: -first, explicit: explicit, after: max(last-explicit, 0)}
	counts.after += max(span-counts.total(), 0)
	return counts
}

// trackCells holds the occupied cells of one track.
type trackCells struct {
	// occupied is sorted, and its ranges do not touch each other.
	occupied []Line[int]
	// cursor is the end of the last item that was placed here automatically.
	cursor Option[int]
}

func (t *trackCells) occupy(r Line[int]) {
	first := len(t.occupied)
	for first > 0 && t.occupied[first-1].End >= r.Start {
		first--
	}
	end := first
	for end < len(t.occupied) && t.occupied[end].Start <= r.End {
		r.Start = min(r.Start, t.occupied[end].Start)
		r.End = max(r.End, t.occupied[end].End)
		end++
	}
	t.occupied = slices.Replace(t.occupied, first, end, r)
}

// collision returns the end of the last occupied range that overlaps r.
func (t *trackCells) collision(r Line[int]) Option[int] {
	for i := len(t.occupied) - 1; i >= 0 && t.occupied[i].End > r.Start; i-- {
		if t.occupied[i].Start < r.End {
			return Some(t.occupied[i].End)
		}
	}
	return Option[int]{}
}

// gridCells records which cells of a grid are occupied. Each cell is stored by
// row and by column.
type gridCells struct {
	columnCounts, rowCounts trackCounts
	columns, rows           []trackCells
}

func newGridCells(columns, rows trackCounts) *gridCells {
	return &gridCells{
		columnCounts: columns,
		rowCounts:    rows,
		columns:      make([]trackCells, columns.total()),
		rows:         make([]trackCells, rows.total()),
	}
}

// axis returns the tracks that follow each other in an axis.
func (g *gridCells) axis(inline bool) (*trackCounts, *[]trackCells) {
	if inline {
		return &g.columnCounts, &g.columns
	}
	return &g.rowCounts, &g.rows
}

// tracks returns the existing tracks between two lines, and the line at the
// start of the first one.
func (g *gridCells) tracks(inline bool, lines Line[int]) ([]trackCells, int) {
	counts, tracks := g.axis(inline)
	start := max(counts.trackAfter(lines.Start), 0)
	end := min(counts.trackAfter(lines.End), len(*tracks))
	if start >= end {
		return nil, 0
	}
	return (*tracks)[start:end], start - counts.before
}

// grow adds implicit tracks up to the end of lines. None are missing before the
// start, because estimateTracks counts all definite lines.
func (g *gridCells) grow(inline bool, lines Line[int]) {
	counts, tracks := g.axis(inline)
	if n := lines.End - counts.endLine(); n > 0 {
		*tracks = append(*tracks, make([]trackCells, n)...)
		counts.after += n
	}
}

// occupy marks an area as occupied, adding implicit tracks as needed. auto is
// true for an item that did not name its lines in both axes.
func (g *gridCells) occupy(inline bool, primary, secondary Line[int], auto bool) {
	g.grow(inline, primary)
	g.grow(!inline, secondary)
	across, _ := g.tracks(!inline, secondary)
	if auto {
		cursor := &across[0].cursor
		*cursor = Some(max(primary.End, cursor.UnwrapOr(primary.End)))
	}
	for i := range across {
		across[i].occupy(primary)
	}
	along, _ := g.tracks(inline, primary)
	for i := range along {
		along[i].occupy(secondary)
	}
}

// collision returns the first line in the primary axis that is after all
// occupied cells overlapping the area. It is absent if the area is free.
func (g *gridCells) collision(inline bool, primary, secondary Line[int]) Option[int] {
	var next Option[int]
	tracks, _ := g.tracks(!inline, secondary)
	for i := range tracks {
		if end := tracks[i].collision(primary); end.Valid {
			next = Some(max(end.Value, next.UnwrapOr(end.Value)))
		}
	}
	return next
}

// occupiedTrack returns the line after the last track between two lines that
// has an occupied cell.
func (g *gridCells) occupiedTrack(inline bool, lines Line[int]) Option[int] {
	tracks, first := g.tracks(inline, lines)
	for i := len(tracks) - 1; i >= 0; i-- {
		if len(tracks[i].occupied) > 0 {
			return Some(first + i + 1)
		}
	}
	return Option[int]{}
}

// placeItems sets the lines of all items, following
// https://www.w3.org/TR/css-grid-1/#auto-placement-algo. The placements are in
// the order of the items.
func placeItems(cells *gridCells, items []gridItem, placements []itemPlacement, flow GridAutoFlow) {
	inline := flow.inline()
	record := func(item *gridItem, primary, secondary Line[int], auto bool) {
		primary, secondary = limitLines(primary), limitLines(secondary)
		cells.occupy(inline, primary, secondary, auto)
		if inline {
			item.column, item.row = primary, secondary
		} else {
			item.column, item.row = secondary, primary
		}
	}

	for i := range placements {
		primary, secondary := placements[i].get(inline), placements[i].get(!inline)
		if isDefinite(primary) && isDefinite(secondary) {
			record(&items[i], definiteLines(primary), definiteLines(secondary), false)
		}
	}
	for i := range placements {
		primary, secondary := placements[i].get(inline), placements[i].get(!inline)
		if !isDefinite(primary) && isDefinite(secondary) {
			lines := definiteLines(secondary)
			record(&items[i], cells.findInTrack(primary, lines, flow), lines, true)
		}
	}

	// The estimated size of the grid and the items placed above have already
	// added all implicit tracks of the primary axis.
	primaryCounts, _ := cells.axis(inline)
	secondaryCounts, _ := cells.axis(!inline)
	start := gridPosition{primaryCounts.startLine(), secondaryCounts.startLine()}
	position := start
	for i := range placements {
		primary, secondary := placements[i].get(inline), placements[i].get(!inline)
		if isDefinite(secondary) {
			continue
		}
		p, s := cells.find(primary, secondary, flow, position)
		record(&items[i], p, s, true)
		if !flow.dense() {
			position = gridPosition{p.End, s.Start}
		}
	}
}

// gridPosition is where the search for a free area starts.
type gridPosition struct{ primary, secondary int }

// findInTrack returns free lines for an item with definite secondary lines.
func (g *gridCells) findInTrack(p Line[linePlacement], secondary Line[int], flow GridAutoFlow) Line[int] {
	inline := flow.inline()
	counts, _ := g.axis(inline)
	start := counts.startLine()
	if !flow.dense() {
		if tracks, first := g.tracks(!inline, secondary); len(tracks) > 0 && first == secondary.Start {
			start = tracks[0].cursor.UnwrapOr(start)
		}
	}
	return g.firstFree(inline, start, indefiniteSpan(p), secondary)
}

// firstFree moves an area along an axis from start until it is free.
func (g *gridCells) firstFree(inline bool, start, span int, across Line[int]) Line[int] {
	for {
		lines := Line[int]{start, start + span}
		next := g.collision(inline, lines, across)
		if !next.Valid {
			return lines
		}
		start = next.Value
	}
}

// find returns a free area for an item without definite secondary lines.
func (g *gridCells) find(primary, secondary Line[linePlacement], flow GridAutoFlow, at gridPosition) (Line[int], Line[int]) {
	inline := flow.inline()
	counts, _ := g.axis(inline)
	secondarySpan := indefiniteSpan(secondary)

	if isDefinite(primary) {
		lines := definiteLines(primary)
		start := at.secondary
		if flow.dense() {
			secondaryCounts, _ := g.axis(!inline)
			start = secondaryCounts.startLine()
		} else if lines.Start < at.primary {
			start++
		}
		return lines, g.firstFree(!inline, start, secondarySpan, lines)
	}

	span := indefiniteSpan(primary)
	first := counts.startLine()
	for {
		p := Line[int]{at.primary, at.primary + span}
		s := Line[int]{at.secondary, at.secondary + secondarySpan}
		if p.End > counts.endLine() {
			if at.primary == first {
				// The item never fits. limitLines shortens it.
				return p, s
			}
			at = gridPosition{first, at.secondary + 1}
			continue
		}
		if span >= counts.total() {
			// Only empty tracks can hold an item that fills the primary axis.
			next := g.occupiedTrack(!inline, s)
			if !next.Valid {
				return p, s
			}
			at = gridPosition{first, next.Value}
			continue
		}
		next := g.collision(inline, p, s)
		if !next.Valid {
			return p, s
		}
		at.primary = next.Value
	}
}

func limitLines(lines Line[int]) Line[int] {
	start := min(max(lines.Start, -maxGridTracks), maxGridTracks-1)
	return Line[int]{start, min(max(lines.End, start+1), maxGridTracks)}
}
