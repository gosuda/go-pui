// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/input.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/text_system/line.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/elements/text.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/style.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/styled.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/text_system.rs

package gpui

import (
	"math"
	"strings"

	"github.com/gosuda/go-pui/internal/layout"
	"github.com/gosuda/go-pui/internal/text"
)

// FontWeight is the thickness of a font, from 100 to 900.
type FontWeight float32

const (
	Thin       FontWeight = 100
	ExtraLight FontWeight = 200
	Light      FontWeight = 300
	Normal     FontWeight = 400
	Medium     FontWeight = 500
	Semibold   FontWeight = 600
	Bold       FontWeight = 700
	ExtraBold  FontWeight = 800
	Black      FontWeight = 900
)

// textStyle holds the styles that children inherit.
type textStyle struct {
	color      Color
	font       text.Font
	size       Pixels
	lineHeight DefiniteLength
	align      float32 // share of the free space to the left of each row
	nowrap     bool
}

var defaultTextStyle = textStyle{
	color:      RGB(0),
	font:       text.Font{Weight: float32(Normal)},
	size:       16,
	lineHeight: Relative(math.Phi),
}

func (s *textStyle) rowHeight() float32 {
	height := s.lineHeight.pixels(s.size)
	return float32(math.Round(float64(height)))
}

type textElement string

// Text returns an element that shows s and wraps it to the available width. It
// takes its style from the Div elements around it.
func Text(s string) Element { return textElement(s) }

func (e textElement) build(b builder) box {
	var paragraphs []string
	var lines []*text.Line
	for paragraph := range strings.SplitSeq(string(e), "\n") {
		paragraph = strings.TrimSuffix(paragraph, "\r")
		paragraphs = append(paragraphs, paragraph)
		lines = append(lines, b.text.Shape(paragraph, b.style.font, float32(b.style.size)))
	}
	style, height := b.style, b.style.rowHeight()
	rows := func(i int, width layout.Float) []text.Row {
		if style.nowrap || !width.Valid {
			width.Value = float32(math.Inf(1))
		}
		return lines[i].Wrap(paragraphs[i], width.Value)
	}
	measure := func(known layout.Size[layout.Float], available layout.Size[layout.AvailableSpace]) layout.Measurement {
		width := known.Width.Or(available.Width.Definite())
		width.Value /= b.scale
		var size layout.Size[float32]
		for i := range lines {
			for _, row := range rows(i, width) {
				size.Width = max(size.Width, row.Width)
				size.Height += height
			}
		}
		return layout.Measurement{
			Size:     layout.Size[float32]{Width: ceil(size.Width * b.scale), Height: ceil(size.Height * b.scale)},
			Baseline: layout.Some(lines[0].Baseline(height) * b.scale),
		}
	}
	paint := func(c *Canvas, bounds Bounds, width Pixels, _ func(*Canvas)) {
		top := bounds.Origin.Y
		for i, line := range lines {
			baseline := Pixels(line.Baseline(height))
			for _, row := range rows(i, layout.Some(float32(width))) {
				free := bounds.Size.Width - Pixels(row.Width)
				c.paintRow(Point{X: bounds.Origin.X + free*Pixels(style.align), Y: top + baseline}, row, style.color)
				top += Pixels(height)
			}
		}
	}
	leaf := layout.DefaultStyle()
	leaf.Position = layout.Relative
	return box{node: b.tree.NewLeaf(leaf, measure), paint: paint}
}

func ceil(v float32) float32 { return float32(math.Ceil(float64(v))) }

// ShapedLine is a line of text that is ready to draw. Indexes are byte offsets.
type ShapedLine struct {
	text   string
	line   *text.Line
	system textSystem
	font   text.Font
	size   float32
}

// ShapeLine prepares s, which has no line breaks, in the text style of the
// elements around the canvas.
func (c *Canvas) ShapeLine(s string) *ShapedLine {
	return (&ShapedLine{system: c.text, font: c.style.font, size: float32(c.style.size)}).WithText(s)
}

// WithText returns a line that shows s in the style of l. Unlike ShapeLine, it
// also works between frames, when an input method asks for BoundsForRange.
func (l *ShapedLine) WithText(s string) *ShapedLine {
	changed := *l
	changed.text, changed.line = s, l.system.Shape(s, l.font, l.size)
	return &changed
}

// Text returns the text of the line.
func (l *ShapedLine) Text() string { return l.text }

// LineHeight returns the height of a row of text in the current style.
func (c *Canvas) LineHeight() Pixels { return Pixels(c.style.rowHeight()) }

// TextColor returns the color of text in the current style.
func (c *Canvas) TextColor() Color { return c.style.color }

// PaintLine draws l in a row of LineHeight whose top left corner is origin.
func (c *Canvas) PaintLine(l *ShapedLine, origin Point, color Color) {
	origin.Y += Pixels(l.line.Baseline(c.style.rowHeight()))
	c.paintRow(origin, text.Row{Runs: l.line.Runs, Width: l.line.Width}, color)
}

// Width returns the width of the line.
func (l *ShapedLine) Width() Pixels { return Pixels(l.line.Width) }

// XForIndex returns where the character at index starts, or the end of the
// line if there is none.
func (l *ShapedLine) XForIndex(index int) Pixels { return Pixels(l.line.XForIndex(index)) }

// IndexForX returns the index of the character at x. There is none past the end
// of the line.
func (l *ShapedLine) IndexForX(x Pixels) (int, bool) { return l.line.IndexForX(float32(x)) }

// ClosestIndexForX returns the character boundary closest to x.
func (l *ShapedLine) ClosestIndexForX(x Pixels) int {
	return l.line.ClosestIndexForX(l.text, float32(x))
}

func (d *DivElement) setText(set func(*textStyle)) *DivElement {
	d.text = append(d.text, set)
	return d
}

// TextColor sets the color of text in the element.
func (d *DivElement) TextColor(c Color) *DivElement {
	return d.setText(func(s *textStyle) { s.color = c })
}

// TextSize sets the font size of text in the element. The default is 16.
func (d *DivElement) TextSize(size Pixels) *DivElement {
	return d.setText(func(s *textStyle) { s.size = size })
}

// TextXs sets the font size to 12.
func (d *DivElement) TextXs() *DivElement { return d.TextSize(12) }

// TextSm sets the font size to 14.
func (d *DivElement) TextSm() *DivElement { return d.TextSize(14) }

// TextBase sets the font size to 16.
func (d *DivElement) TextBase() *DivElement { return d.TextSize(16) }

// TextLg sets the font size to 18.
func (d *DivElement) TextLg() *DivElement { return d.TextSize(18) }

// TextXl sets the font size to 20.
func (d *DivElement) TextXl() *DivElement { return d.TextSize(20) }

// Text2xl sets the font size to 24.
func (d *DivElement) Text2xl() *DivElement { return d.TextSize(24) }

// Text3xl sets the font size to 30.
func (d *DivElement) Text3xl() *DivElement { return d.TextSize(30) }

// FontFamily sets the font of text in the element. The system font is used if
// it is empty or not installed.
func (d *DivElement) FontFamily(name string) *DivElement {
	return d.setText(func(s *textStyle) { s.font.Family = name })
}

// FontWeight sets the thickness of text in the element.
func (d *DivElement) FontWeight(weight FontWeight) *DivElement {
	return d.setText(func(s *textStyle) { s.font.Weight = float32(weight) })
}

// LineHeight sets the height of each row of text. A Relative height is a
// multiple of the font size.
func (d *DivElement) LineHeight(v DefiniteLength) *DivElement {
	return d.setText(func(s *textStyle) { s.lineHeight = v })
}

// TextLeft aligns text to the left. This is the default.
func (d *DivElement) TextLeft() *DivElement {
	return d.setText(func(s *textStyle) { s.align = 0 })
}

// TextCenter centers text.
func (d *DivElement) TextCenter() *DivElement {
	return d.setText(func(s *textStyle) { s.align = 0.5 })
}

// TextRight aligns text to the right.
func (d *DivElement) TextRight() *DivElement {
	return d.setText(func(s *textStyle) { s.align = 1 })
}

// WhitespaceNormal wraps text to the available width. This is the default.
func (d *DivElement) WhitespaceNormal() *DivElement {
	return d.setText(func(s *textStyle) { s.nowrap = false })
}

// WhitespaceNowrap keeps text on one row, except for line breaks in the text.
func (d *DivElement) WhitespaceNowrap() *DivElement {
	return d.setText(func(s *textStyle) { s.nowrap = true })
}
