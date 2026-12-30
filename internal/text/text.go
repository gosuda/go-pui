// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/text_system/line_layout.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/text_system/line_wrapper.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/text_system.rs

// Package text holds shaped text and breaks it into rows.
package text

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"
)

// Font selects a typeface.
type Font struct {
	// Family has the names of the fonts to try, separated by line breaks. An
	// empty name stands for the system font.
	Family string
	Weight float32 // from 100 to 900
	Italic bool
	// Features has OpenType features sorted by tag, such as "liga=0,tnum=1". It
	// is a string so that fonts can be map keys. Use SetFeature to change it.
	Features string
}

// SetFeature sets an OpenType feature. It ignores tags that are not four ASCII
// letters or digits, and values that do not fit in 31 bits.
func (f *Font) SetFeature(tag string, value int) {
	if len(tag) != 4 || value < 0 || value > math.MaxInt32 {
		return
	}
	for _, c := range []byte(tag) {
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return
		}
	}
	feature := tag + "=" + strconv.Itoa(value)
	if f.Features == "" {
		f.Features = feature
		return
	}
	features := slices.DeleteFunc(strings.Split(f.Features, ","), func(s string) bool { return s[:4] == tag })
	features = append(features, feature)
	slices.Sort(features)
	f.Features = strings.Join(features, ",")
}

// EachFeature visits the tags and values of the OpenType features.
func (f Font) EachFeature(visit func(tag string, value int)) {
	if f.Features == "" {
		return
	}
	for feature := range strings.SplitSeq(f.Features, ",") {
		value, _ := strconv.Atoi(feature[5:])
		visit(feature[:4], value)
	}
}

// FontChange sets the font of a text from a byte offset on.
type FontChange struct {
	Start int
	Font  Font
}

// FontID identifies a font at one size, as chosen by the platform.
type FontID int

type Glyph struct {
	ID    uint16
	X, Y  float32 // from the start of the baseline, with Y growing down
	Index int     // byte offset in the text, or -1 for the mark of a truncated row
}

// Run is a series of glyphs in one font.
type Run struct {
	Font   FontID
	Color  bool // the glyphs have their own colors, like emoji
	Glyphs []Glyph
}

// Line is shaped text without line breaks.
type Line struct {
	Runs                   []Run
	Width, Ascent, Descent float32
}

// Baseline returns the distance from the top of a row to its baseline.
func (l *Line) Baseline(rowHeight float32) float32 {
	return (rowHeight-l.Ascent-l.Descent)/2 + l.Ascent
}

// XForIndex returns where the character at a byte offset starts, or the end of
// the line if there is none.
func (l *Line) XForIndex(index int) float32 {
	best, x := -1, l.Width
	for _, run := range l.Runs {
		for _, g := range run.Glyphs {
			if g.Index >= index && (best < 0 || g.Index < best) {
				best, x = g.Index, g.X
			}
		}
	}
	return x
}

// IndexForX returns the byte offset of the character at x. There is none past
// the end of the line.
func (l *Line) IndexForX(x float32) (int, bool) {
	if x >= l.Width {
		return 0, false
	}
	first := 0
	for _, run := range slices.Backward(l.Runs) {
		for _, g := range slices.Backward(run.Glyphs) {
			if g.X <= x {
				return g.Index, true
			}
			first = g.Index
		}
	}
	return first, true
}

// ClosestIndexForX returns the character boundary of s, the text of l, that is
// closest to x.
func (l *Line) ClosestIndexForX(s string, x float32) int {
	index, start := -1, float32(0)
	for _, run := range l.Runs {
		for _, g := range run.Glyphs {
			if g.Index == index {
				continue
			}
			if index >= 0 && g.X >= x {
				if g.X-x < x-start {
					return g.Index
				}
				return index
			}
			index, start = g.Index, g.X
		}
	}
	if index >= 0 && l.Width-x >= x-start {
		return index
	}
	return len(s)
}

// Raster describes one image of a glyph.
type Raster struct {
	Font     FontID
	Glyph    uint16
	Color    bool
	Shift    uint8 // to the right, in quarters of a device pixel
	Dilation uint8 // how much to thicken the strokes, from 0 to 4
	Scale    float32
}

// Bitmap is a drawn glyph. Pixels has one byte of coverage per pixel, or four
// bytes of BGRA with straight alpha for color glyphs.
type Bitmap struct {
	X, Y          int // top left corner, relative to the glyph's origin
	Width, Height int
	Pixels        []byte
}

// Row is the part of a line between two breaks. Glyph positions are those of
// the unbroken line, so subtract X.
type Row struct {
	Runs     []Run
	X, Width float32
	start    cluster
}

type position struct{ run, glyph int }

func (p position) after(q position) bool {
	return p.run > q.run || (p.run == q.run && p.glyph > q.glyph)
}

// cluster is a group of glyphs that stay together.
type cluster struct {
	at        position
	x         float32
	preferred bool // a good place to start a row
}

// Wrap breaks l, the shaped form of s, into rows no wider than width. A word
// that does not fit on a row of its own is broken anywhere.
func (l *Line) Wrap(s string, width float32) []Row {
	if l.Width <= width {
		return []Row{{Runs: l.Runs, Width: l.Width}}
	}
	var starts []cluster
	start := cluster{}
	var preferred *cluster
	clusters := l.clusters(s)
	for i, c := range clusters {
		if c.preferred {
			preferred = &clusters[i]
		}
		end := l.Width
		if i+1 < len(clusters) {
			end = clusters[i+1].x
		}
		// After a break at an earlier cluster, this one can still overflow.
		for c.at.after(start.at) && end-start.x > width {
			next := c
			if preferred != nil && preferred.at.after(start.at) {
				next = *preferred
			}
			start = next
			starts = append(starts, start)
		}
	}
	rows := make([]Row, 0, len(starts)+1)
	from := cluster{}
	for _, next := range starts {
		rows = append(rows, l.row(from, next))
		from = next
	}
	return append(rows, l.row(from, cluster{at: position{run: len(l.Runs)}, x: l.Width}))
}

// Truncate returns a row that starts like row, one of the rows of l, and ends
// with mark. It shows as much of the rest of s, the text of l, as fits in width.
func (l *Line) Truncate(s string, row Row, width float32, mark *Line) Row {
	end := cluster{at: position{run: len(l.Runs)}, x: l.Width}
	if l.Width-row.X+mark.Width > width {
		end = row.start
		for _, c := range l.clusters(s) {
			if c.x-row.X+mark.Width > width {
				break
			}
			end = c
		}
	}
	cut := l.row(row.start, end)
	cut.addMark(mark)
	return cut
}

// Elide returns l, the shaped form of s, with mark in place of the part that
// does not fit in width. The text after the mark gets the share tail of the
// space, and what the text before it leaves over. l must be wider than width.
func (l *Line) Elide(s string, width, tail float32, mark *Line) Row {
	space := width - mark.Width
	var before cluster
	after := cluster{at: position{run: len(l.Runs)}, x: l.Width}
	for _, c := range l.clusters(s) {
		if c.x <= space*(1-tail) {
			before = c
		}
		if l.Width-c.x <= space-before.x {
			after = c
			break
		}
	}
	row := l.row(cluster{}, before)
	row.addMark(mark)
	end := l.row(after, cluster{at: position{run: len(l.Runs)}, x: l.Width})
	row.add(end.Runs, row.Width-after.x)
	row.Width += end.Width
	return row
}

// addMark puts mark at the end of r.
func (r *Row) addMark(mark *Line) {
	first := len(r.Runs)
	r.add(mark.Runs, r.X+r.Width)
	for _, run := range r.Runs[first:] {
		for i := range run.Glyphs {
			run.Glyphs[i].Index = -1
		}
	}
	r.Width += mark.Width
}

// add appends copies of runs, moved to the right by x.
func (r *Row) add(runs []Run, x float32) {
	for _, run := range runs {
		run.Glyphs = slices.Clone(run.Glyphs)
		for i := range run.Glyphs {
			run.Glyphs[i].X += x
		}
		r.Runs = append(r.Runs, run)
	}
}

func (l *Line) row(from, to cluster) Row {
	row := Row{X: from.x, Width: max(0, min(to.x, l.Width)-from.x), start: from}
	for i := from.at.run; i < len(l.Runs) && i <= to.at.run; i++ {
		run := l.Runs[i]
		first, last := 0, len(run.Glyphs)
		if i == from.at.run {
			first = from.at.glyph
		}
		if i == to.at.run {
			last = to.at.glyph
		}
		if first < last {
			run.Glyphs = run.Glyphs[first:last]
			row.Runs = append(row.Runs, run)
		}
	}
	return row
}

func (l *Line) clusters(s string) []cluster {
	// starts maps the offset of each character to that of its cluster.
	starts := make([]int, len(s))
	for i := range starts {
		starts[i] = len(s)
	}
	for _, run := range l.Runs {
		for _, g := range run.Glyphs {
			starts[g.Index] = g.Index
		}
	}
	start := 0
	for index, rest, state := 0, s, -1; rest != ""; {
		var grapheme string
		grapheme, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if starts[index] == index {
			start = index
		}
		for offset := range grapheme {
			if offset > 0 {
				starts[index+offset] = start
			}
		}
		index += len(grapheme)
	}
	var breaks []int
	for index, rest, state := 0, s, -1; rest != ""; {
		if starts[index] == index {
			breaks = append(breaks, index)
		}
		var segment string
		segment, rest, _, state = uniseg.FirstLineSegmentInString(rest, state)
		index += len(segment)
	}

	var clusters []cluster
	previous := -1
	segmentStart, segmentEnd := 0, 0 // empty until the first character
	for i, run := range l.Runs {
		for j, g := range run.Glyphs {
			index := starts[g.Index]
			if index == previous {
				continue
			}
			previous = index
			c := cluster{at: position{i, j}, x: g.X}
			// Glyphs of right-to-left text are not in text order, so look for a
			// change of segment instead of a break at this index.
			if s[index] != ' ' && (index < segmentStart || index >= segmentEnd) {
				c.preferred = segmentEnd > 0
				segment := sort.SearchInts(breaks, index+1)
				segmentStart, segmentEnd = 0, len(s)
				if segment > 0 {
					segmentStart = breaks[segment-1]
				}
				if segment < len(breaks) {
					segmentEnd = breaks[segment]
				}
			}
			clusters = append(clusters, c)
		}
	}
	return clusters
}
