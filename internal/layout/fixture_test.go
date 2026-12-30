// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/tests/xml.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/tests/common/src/lib.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/mod.rs

package layout

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
)

type element struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []element  `xml:",any"`
	Text     string     `xml:",chardata"`
}

func (e *element) attr(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (e *element) child(name string) *element {
	for i := range e.Children {
		if e.Children[i].XMLName.Local == name {
			return &e.Children[i]
		}
	}
	return nil
}

// TestFixtures compares layouts with those of Chrome, which Taffy recorded.
// testdata/taffy.zip holds the fixtures of Taffy that use only supported features.
func TestFixtures(t *testing.T) {
	archive, err := zip.OpenReader("testdata/taffy.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if len(archive.File) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range archive.File {
		t.Run(strings.TrimSuffix(file.Name, ".xml"), func(t *testing.T) {
			r, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			var fixture element
			if err := xml.NewDecoder(r).Decode(&fixture); err != nil {
				t.Fatal(err)
			}
			runFixture(t, &fixture)
		})
	}
}

func runFixture(t *testing.T, fixture *element) {
	viewport := fixture.child("viewport")
	available := Size[AvailableSpace]{
		parseSpace(t, viewport.attr("width")),
		parseSpace(t, viewport.attr("height")),
	}
	tree := NewTree()
	root := build(t, tree, &fixture.child("input").Children[0])
	expected := &fixture.child("expectations").Children[0]
	rounded := fixture.attr("use-rounding") != "false"

	tree.Compute(root, available)
	compare(t, tree, root, expected, "root", rounded)

	// A layout that reuses cached results must not differ from the first one.
	for node := NodeID(1); node <= tree.last; node++ {
		tree.MarkDirty(node)
		tree.Compute(root, available)
	}
	if !t.Failed() {
		compare(t, tree, root, expected, "relayout", rounded)
	}
}

func compare(t *testing.T, tree *Tree, node NodeID, expected *element, path string, rounded bool) {
	t.Helper()
	layout := tree.Layout(node)
	if rounded {
		layout = roundLayout(tree, node)
	}
	got := [4]float32{layout.Location.X, layout.Location.Y, layout.Size.Width, layout.Size.Height}
	var want [4]float32
	ok := true
	for i, name := range [4]string{"x", "y", "width", "height"} {
		want[i] = parseFloat(t, expected.attr(name))
		// Written so that NaN fails.
		ok = ok && math.Abs(float64(got[i]-want[i])) < 0.1
	}
	if !ok {
		t.Errorf("%s: got x, y, width, height %v, want %v", path, got, want)
	}
	children := tree.children(node)
	if len(children) != len(expected.Children) {
		t.Fatalf("%s: got %d children, want %d", path, len(children), len(expected.Children))
	}
	for i, child := range children {
		compare(t, tree, child, &expected.Children[i], fmt.Sprintf("%s/%d", path, i), rounded)
	}
}

// roundLayout rounds the edges of a box in absolute coordinates, so that
// adjacent boxes stay adjacent.
func roundLayout(tree *Tree, node NodeID) Layout {
	absolute := func(node NodeID) (p Point[float32]) {
		var path []NodeID
		for ; node != 0; node = tree.ContainingBlock(node) {
			path = append(path, node)
		}
		for i := len(path) - 1; i >= 0; i-- {
			location := tree.Layout(path[i]).Location
			p.X += location.X
			p.Y += location.Y
		}
		return p
	}
	round := func(v float32) float32 { return float32(math.Floor(float64(v + 0.5))) }

	layout := tree.Layout(node)
	start := absolute(node)
	var parent Point[float32]
	if block := tree.ContainingBlock(node); block != 0 {
		parent = absolute(block)
	}
	layout.Location = Point[float32]{round(start.X) - round(parent.X), round(start.Y) - round(parent.Y)}
	layout.Size = Size[float32]{
		round(start.X+layout.Size.Width) - round(start.X),
		round(start.Y+layout.Size.Height) - round(start.Y),
	}
	return layout
}

func build(t *testing.T, tree *Tree, e *element) NodeID {
	style := parseStyle(t, e)
	if len(e.Children) == 0 {
		var measure MeasureFunc
		if e.Text != "" {
			measure = ahemText(strings.TrimSpace(e.Text), strings.Contains(e.attr("writing-mode"), "vertical"))
		}
		return tree.NewLeaf(style, measure)
	}
	children := make([]NodeID, len(e.Children))
	for i := range e.Children {
		children[i] = build(t, tree, &e.Children[i])
	}
	return tree.NewNode(style, children...)
}

// ahemText measures text in the Ahem font at 10px, in which every glyph is a
// square. Lines break only at zero-width spaces.
func ahemText(text string, vertical bool) MeasureFunc {
	const glyph = 10
	words := strings.Split(text, "\u200b")
	longest, total := 0, 0
	for _, word := range words {
		longest = max(longest, len(word))
		total += len(word)
	}
	return func(known Size[Float], available Size[AvailableSpace]) Measurement {
		// The inline axis is the main axis here.
		row := !vertical
		inline := known.main(row).Value
		if !known.main(row).Valid {
			switch space := available.main(row); space {
			case MinContent:
				inline = float32(longest) * glyph
			case MaxContent:
				inline = float32(total) * glyph
			default:
				inline = fmin(space.value, float32(total)*glyph)
			}
		}
		inline = fmax(inline, float32(longest)*glyph)

		perLine := int(inline / glyph)
		lines, length := 1, 0
		for _, word := range words {
			if length+len(word) > perLine {
				if length > 0 {
					lines++
				}
				length = len(word)
			} else {
				length += len(word)
			}
		}
		var size Size[float32]
		size.setMain(row, inline)
		size.setCross(row, float32(lines)*glyph)
		m := Measurement{Size: unwrapSize(known, size)}
		if row {
			m.Baseline = Some[float32](8)
		}
		return m
	}
}

func parseFloat(t *testing.T, s string) float32 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		t.Fatal(err)
	}
	return float32(v)
}

func parseSpace(t *testing.T, s string) AvailableSpace {
	switch s {
	case "", "max-content":
		return MaxContent
	case "min-content":
		return MinContent
	}
	return Definite(parseFloat(t, strings.TrimSuffix(s, "px")))
}

func parseLength(t *testing.T, s string) Length {
	t.Helper()
	switch s {
	case "auto":
		return Auto
	case "min-content":
		return MinContentLength
	case "max-content":
		return MaxContentLength
	case "fit-content":
		return FitContent
	case "stretch":
		return StretchLength
	case "content":
		return Content
	}
	if limit, ok := strings.CutPrefix(s, "fit-content("); ok {
		limit = strings.TrimSuffix(limit, ")")
		if v, ok := strings.CutSuffix(limit, "%"); ok {
			return FitContentPercent(parseFloat(t, v) / 100)
		}
		return FitContentPx(parseFloat(t, strings.TrimSuffix(limit, "px")))
	}
	if v, ok := strings.CutSuffix(s, "%"); ok {
		return Percent(parseFloat(t, v) / 100)
	}
	return Px(parseFloat(t, strings.TrimSuffix(s, "px")))
}

// splitTracks splits a track list at the spaces outside of parentheses.
func splitTracks(s string) []string {
	depth := 0
	return strings.FieldsFunc(s, func(r rune) bool {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		return r == ' ' && depth == 0
	})
}

func parseTracks(t *testing.T, s string) []TrackSize {
	t.Helper()
	var tracks []TrackSize
	for _, track := range splitTracks(s) {
		tracks = append(tracks, parseTrack(t, track))
	}
	return tracks
}

func parseTrack(t *testing.T, s string) TrackSize {
	t.Helper()
	if args, ok := strings.CutPrefix(s, "minmax("); ok {
		lo, hi, ok := strings.Cut(strings.TrimSuffix(args, ")"), ",")
		if !ok {
			t.Fatalf("invalid track %q", s)
		}
		return TrackSize{Min: parseLength(t, strings.TrimSpace(lo)), Max: parseTrackMax(t, strings.TrimSpace(hi))}
	}
	limit := parseTrackMax(t, s)
	if limit.kind == kindFr || limit.fitContent() {
		return TrackSize{Min: Auto, Max: limit}
	}
	return TrackSize{Min: limit, Max: limit}
}

func parseTrackMax(t *testing.T, s string) Length {
	t.Helper()
	if v, ok := strings.CutSuffix(s, "fr"); ok {
		return Fr(parseFloat(t, v))
	}
	return parseLength(t, s)
}

func parseTemplate(t *testing.T, s string) []TrackRepeat {
	t.Helper()
	var template []TrackRepeat
	for _, part := range splitTracks(s) {
		args, ok := strings.CutPrefix(part, "repeat(")
		if !ok {
			template = append(template, TrackRepeat{Count: 1, Tracks: []TrackSize{parseTrack(t, part)}})
			continue
		}
		count, tracks, ok := strings.Cut(strings.TrimSuffix(args, ")"), ",")
		if !ok {
			t.Fatalf("invalid repetition %q", part)
		}
		repeat := TrackRepeat{Tracks: parseTracks(t, tracks)}
		switch count = strings.TrimSpace(count); count {
		case "auto-fill":
			repeat.Count = AutoFill
		case "auto-fit":
			repeat.Count = AutoFit
		default:
			repeat.Count = int(parseFloat(t, count))
		}
		template = append(template, repeat)
	}
	return template
}

func parsePlacement(t *testing.T, s string) GridPlacement {
	t.Helper()
	if s == "auto" {
		return GridPlacement{}
	}
	number, span := strings.CutPrefix(s, "span ")
	n, err := strconv.Atoi(number)
	if err != nil {
		t.Fatal(err)
	}
	if span {
		return GridSpan(n)
	}
	return GridLine(n)
}

var alignKeywords = map[string]AlignKeyword{
	"normal": Normal, "start": Start, "end": End, "flex-start": FlexStart, "flex-end": FlexEnd,
	"self-start": SelfStart, "self-end": SelfEnd, "center": Center, "baseline": Baseline, "stretch": Stretch,
	"space-between": SpaceBetween, "space-evenly": SpaceEvenly, "space-around": SpaceAround,
}

func parseAlign(t *testing.T, s string) Align {
	t.Helper()
	var a Align
	if rest, ok := strings.CutPrefix(s, "safe "); ok {
		s, a.Safety = rest, Safe
	} else if rest, ok := strings.CutPrefix(s, "unsafe "); ok {
		s, a.Safety = rest, Unsafe
	}
	a.Keyword = keyword(t, s, alignKeywords)
	return a
}

func keyword[T any](t *testing.T, s string, values map[string]T) T {
	t.Helper()
	v, ok := values[s]
	if !ok {
		t.Fatalf("unknown keyword %q", s)
	}
	return v
}

func parseStyle(t *testing.T, e *element) Style {
	style := DefaultStyle()
	lengths := map[string]*Length{
		"width": &style.Size.Width, "height": &style.Size.Height,
		"min-width": &style.MinSize.Width, "min-height": &style.MinSize.Height,
		"max-width": &style.MaxSize.Width, "max-height": &style.MaxSize.Height,
		"column-gap": &style.Gap.Width, "row-gap": &style.Gap.Height,
		"flex-basis": &style.FlexBasis,
	}
	for prefix, r := range map[string]*Rect[Length]{
		"": &style.Inset, "margin-": &style.Margin, "padding-": &style.Padding, "border-": &style.Border,
	} {
		lengths[prefix+"left"], lengths[prefix+"right"] = &r.Left, &r.Right
		lengths[prefix+"top"], lengths[prefix+"bottom"] = &r.Top, &r.Bottom
	}
	overflow := map[string]Overflow{"visible": Visible, "clip": Clip, "hidden": Hidden, "scroll": Scroll}

	for _, a := range e.Attrs {
		v := a.Value
		if length, ok := lengths[a.Name.Local]; ok {
			*length = parseLength(t, v)
			continue
		}
		switch a.Name.Local {
		case "display":
			style.Display = keyword(t, v, map[string]Display{
				"flex": DisplayFlex, "block": DisplayBlock, "grid": DisplayGrid, "none": DisplayNone,
			})
		case "box-sizing":
			style.BoxSizing = keyword(t, v, map[string]BoxSizing{"border-box": BorderBox, "content-box": ContentBox})
		case "direction":
			style.Direction = keyword(t, v, map[string]Direction{"ltr": LTR, "rtl": RTL})
		case "overflow-x":
			style.Overflow.X = keyword(t, v, overflow)
		case "overflow-y":
			style.Overflow.Y = keyword(t, v, overflow)
		case "scrollbar-width":
			style.ScrollbarWidth = parseFloat(t, v)
		case "contain":
			style.Contain = keyword(t, v, map[string]Contain{
				"layout": ContainLayout, "paint": ContainPaint, "content": ContainLayout | ContainPaint,
			})
		case "position":
			style.Position = keyword(t, v, map[string]Position{
				"static": Static, "relative": Relative, "absolute": Absolute, "fixed": Fixed, "sticky": Sticky,
			})
		case "aspect-ratio":
			style.AspectRatio = Some(parseFloat(t, v))
		case "align-items":
			style.AlignItems = parseAlign(t, v)
		case "justify-items":
			style.JustifyItems = parseAlign(t, v)
		case "grid-template-rows":
			style.EditGrid().Rows = parseTemplate(t, v)
		case "grid-template-columns":
			style.EditGrid().Columns = parseTemplate(t, v)
		case "grid-auto-rows":
			style.EditGrid().AutoRows = parseTracks(t, v)
		case "grid-auto-columns":
			style.EditGrid().AutoColumns = parseTracks(t, v)
		case "grid-auto-flow":
			style.EditGrid().AutoFlow = keyword(t, v, map[string]GridAutoFlow{
				"row": FlowRow, "column": FlowColumn, "row dense": FlowRowDense, "column dense": FlowColumnDense,
			})
		case "grid-row-start":
			style.GridRow.Start = parsePlacement(t, v)
		case "grid-row-end":
			style.GridRow.End = parsePlacement(t, v)
		case "grid-column-start":
			style.GridColumn.Start = parsePlacement(t, v)
		case "grid-column-end":
			style.GridColumn.End = parsePlacement(t, v)
		case "align-self":
			if v != "auto" {
				style.AlignSelf = Some(parseAlign(t, v))
			}
		case "justify-self":
			if v != "auto" {
				style.JustifySelf = Some(parseAlign(t, v))
			}
		case "align-content":
			style.AlignContent = parseAlign(t, v)
		case "justify-content":
			style.JustifyContent = parseAlign(t, v)
		case "flex-direction":
			style.FlexDirection = keyword(t, v, map[string]FlexDirection{
				"row": Row, "column": Column, "row-reverse": RowReverse, "column-reverse": ColumnReverse,
			})
		case "flex-wrap":
			style.FlexWrap = keyword(t, v, map[string]FlexWrap{
				"nowrap": NoWrap, "wrap": Wrap, "wrap-reverse": WrapReverse,
			})
		case "flex-grow":
			style.FlexGrow = parseFloat(t, v)
		case "flex-shrink":
			style.FlexShrink = parseFloat(t, v)
		case "writing-mode":
			// Only the text measurement uses it.
		default:
			t.Fatalf("unknown attribute %q", a.Name.Local)
		}
	}
	return style
}
