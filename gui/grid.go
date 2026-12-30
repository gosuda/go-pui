// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/styled.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/taffy.rs

package gui

import "github.com/gosuda/go-pui/internal/layout"

// Grid lays out the children in rows and columns. Children without a place of
// their own fill each row before the next one, and rows are added as needed.
func (d *DivElement) Grid() *DivElement {
	d.layout.Display = layout.DisplayGrid
	return d
}

func gridTracks(n int, lo, hi layout.Length) []layout.TrackRepeat {
	if n <= 0 {
		return nil
	}
	return []layout.TrackRepeat{{Count: n, Tracks: []layout.TrackSize{{Min: lo, Max: hi}}}}
}

// GridCols divides the grid into n columns of equal width, whatever their
// content is.
func (d *DivElement) GridCols(n int) *DivElement {
	d.layout.EditGrid().Columns = gridTracks(n, layout.Px(0), layout.Fr(1))
	return d
}

// GridColsMinContent is like GridCols, but no column gets narrower than its
// content can.
func (d *DivElement) GridColsMinContent(n int) *DivElement {
	d.layout.EditGrid().Columns = gridTracks(n, layout.MinContentLength, layout.Fr(1))
	return d
}

// GridColsMaxContent makes n columns that are as wide as their content, or
// narrower if there is not enough space.
func (d *DivElement) GridColsMaxContent(n int) *DivElement {
	d.layout.EditGrid().Columns = gridTracks(n, layout.Px(0), layout.MaxContentLength)
	return d
}

// GridRows divides the grid into n rows of equal height, whatever their content
// is.
func (d *DivElement) GridRows(n int) *DivElement {
	d.layout.EditGrid().Rows = gridTracks(n, layout.Px(0), layout.Fr(1))
	return d
}

// GridRowsMinContent is like GridRows, but no row gets lower than its content
// can.
func (d *DivElement) GridRowsMinContent(n int) *DivElement {
	d.layout.EditGrid().Rows = gridTracks(n, layout.MinContentLength, layout.Fr(1))
	return d
}

// GridRowsMaxContent makes n rows that are as high as their content, or lower if
// there is not enough space.
func (d *DivElement) GridRowsMaxContent(n int) *DivElement {
	d.layout.EditGrid().Rows = gridTracks(n, layout.Px(0), layout.MaxContentLength)
	return d
}

// ColStart places the left edge of a grid item at a column line. Lines count
// from 1 at the left, or from -1 at the right edge of the last column that the
// grid defines.
func (d *DivElement) ColStart(line int) *DivElement {
	d.layout.GridColumn.Start = layout.GridLine(line)
	return d
}

// ColStartAuto restores the automatic left edge.
func (d *DivElement) ColStartAuto() *DivElement {
	d.layout.GridColumn.Start = layout.GridPlacement{}
	return d
}

// ColEnd places the right edge of a grid item at a column line.
func (d *DivElement) ColEnd(line int) *DivElement {
	d.layout.GridColumn.End = layout.GridLine(line)
	return d
}

// ColEndAuto restores the automatic right edge.
func (d *DivElement) ColEndAuto() *DivElement {
	d.layout.GridColumn.End = layout.GridPlacement{}
	return d
}

// ColSpan makes a grid item n columns wide. It replaces ColStart and ColEnd;
// call one of them after it to also set an edge.
func (d *DivElement) ColSpan(n int) *DivElement {
	d.layout.GridColumn = layout.Line[layout.GridPlacement]{Start: layout.GridSpan(n), End: layout.GridSpan(n)}
	return d
}

// ColSpanFull makes a grid item as wide as all columns that the grid defines.
func (d *DivElement) ColSpanFull() *DivElement { return d.ColStart(1).ColEnd(-1) }

// RowStart places the top edge of a grid item at a row line. Lines count from 1
// at the top, or from -1 at the bottom edge of the last row that the grid
// defines.
func (d *DivElement) RowStart(line int) *DivElement {
	d.layout.GridRow.Start = layout.GridLine(line)
	return d
}

// RowStartAuto restores the automatic top edge.
func (d *DivElement) RowStartAuto() *DivElement {
	d.layout.GridRow.Start = layout.GridPlacement{}
	return d
}

// RowEnd places the bottom edge of a grid item at a row line.
func (d *DivElement) RowEnd(line int) *DivElement {
	d.layout.GridRow.End = layout.GridLine(line)
	return d
}

// RowEndAuto restores the automatic bottom edge.
func (d *DivElement) RowEndAuto() *DivElement {
	d.layout.GridRow.End = layout.GridPlacement{}
	return d
}

// RowSpan makes a grid item n rows high. It replaces RowStart and RowEnd; call
// one of them after it to also set an edge.
func (d *DivElement) RowSpan(n int) *DivElement {
	d.layout.GridRow = layout.Line[layout.GridPlacement]{Start: layout.GridSpan(n), End: layout.GridSpan(n)}
	return d
}

// RowSpanFull makes a grid item as high as all rows that the grid defines.
func (d *DivElement) RowSpanFull() *DivElement { return d.RowStart(1).RowEnd(-1) }
