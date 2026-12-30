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

package gui

import (
	"math"
	"slices"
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

// textStyle holds the styles that children inherit. Closures copy it without an
// allocation as long as it has at most 128 bytes.
type textStyle struct {
	color      Color
	font       text.Font
	lineHeight DefiniteLength
	size       Pixels
	align      float32 // share of the free space to the left of each row
	tail       float32 // share of the space for the text after "…"
	maxRows    int32   // no limit if 0

	underlineColor Color // that of the text if transparent
	background     Color // only set for a TextSpan

	nowrap                 bool
	ellipsis               bool // truncate rows that are too wide
	underline, lineThrough bool
	wavy                   bool // for the underline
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

func (e textElement) build(b builder) box { return buildText(b, string(e), nil) }

// buildText shows s in the given styles, or in the style of b if there are none.
func buildText(b builder, s string, styles []styleRange) box {
	// Closures below hold these, so assign them once to save allocations.
	paragraphs, lines, styled := shapeParagraphs(b, s, styles)
	background := slices.ContainsFunc(styles, func(r styleRange) bool { return r.style.background.A > 0 })
	style, height := b.style, b.style.rowHeight()
	var mark *text.Line
	if style.ellipsis || style.maxRows > 0 {
		mark = b.text.Shape("…", b.style.font, float32(b.style.size))
	}
	rows := func(width layout.Float, visit func(int, text.Row)) {
		limit := float32(math.Inf(1))
		if width.Valid {
			limit = width.Value
		}
		wrap := limit
		if style.nowrap {
			wrap = float32(math.Inf(1))
		}
		count := 0
		for i, line := range lines {
			wrapped := line.Wrap(paragraphs[i], wrap)
			for j, row := range wrapped {
				count++
				last := count == int(style.maxRows)
				more := last && (j+1 < len(wrapped) || slices.ContainsFunc(paragraphs[i+1:], notBlank))
				wide := style.ellipsis && row.Width > limit
				if wide && !more && style.nowrap && style.tail > 0 {
					row = line.Elide(paragraphs[i], limit, style.tail, mark)
				} else if wide || more {
					row = line.Truncate(paragraphs[i], row, limit, mark)
				}
				visit(i, row)
				if last {
					return
				}
			}
		}
	}
	measure := func(known layout.Size[layout.Float], available layout.Size[layout.AvailableSpace]) layout.Measurement {
		width := known.Width.Or(available.Width.Definite())
		width.Value /= b.scale
		var size layout.Size[float32]
		rows(width, func(_ int, row text.Row) {
			size.Width = max(size.Width, row.Width)
			size.Height += height
		})
		return layout.Measurement{
			Size:     layout.Size[float32]{Width: ceil(size.Width * b.scale), Height: ceil(size.Height * b.scale)},
			Baseline: layout.Some(lines[0].Baseline(height) * b.scale),
		}
	}
	paint := func(c *Canvas, bounds Bounds, width Pixels, _ func(*Canvas)) {
		if b.window != nil && b.window.accessible && notBlank(s) {
			k := &b.window.keys
			k.nodes = append(k.nodes, keyNode{interactivity: &interactivity{}, parent: k.parent, key: b.key.child("", b.index), bounds: bounds, mask: c.mask, text: s})
		}
		draw := func(paint func(*Canvas, *text.Line, Point, float32, text.Row, textStyle)) {
			top := bounds.Origin.Y
			rows(layout.Some(float32(width)), func(i int, row text.Row) {
				free := bounds.Size.Width - Pixels(row.Width)
				origin := Point{X: bounds.Origin.X + free*Pixels(style.align), Y: top}
				top += Pixels(height)
				if styled == nil {
					paint(c, lines[i], origin, height, row, style)
					return
				}
				splitRow(row, styled[i], func(piece text.Row, style textStyle) {
					paint(c, lines[i], Point{X: origin.X + Pixels(piece.X-row.X), Y: origin.Y}, height, piece, style)
				})
			})
		}
		if background {
			draw((*Canvas).paintTextBackground)
		}
		draw((*Canvas).paintText)
	}
	leaf := layout.DefaultStyle()
	leaf.Position = layout.Relative
	return box{node: b.tree.NewLeaf(leaf, measure), paint: paint}
}

// shapeParagraphs splits s at line breaks and shapes the parts. It also returns
// the styles of each part if styles is not empty.
func shapeParagraphs(b builder, s string, styles []styleRange) (paragraphs []string, lines []*text.Line, styled [][]styleRange) {
	start := 0
	for paragraph := range strings.SplitSeq(s, "\n") {
		next := start + len(paragraph) + 1
		paragraph = strings.TrimSuffix(paragraph, "\r")
		var changes []text.FontChange
		if len(styles) > 0 {
			// An empty paragraph has the style of its line break.
			in := stylesIn(styles, start, start+max(1, len(paragraph)))
			styled = append(styled, in)
			changes = fontChanges(in, b.style.font)
		}
		paragraphs = append(paragraphs, paragraph)
		lines = append(lines, b.text.Shape(paragraph, b.style.font, float32(b.style.size), changes...))
		start = next
	}
	return paragraphs, lines, styled
}

// paintTextBackground fills the space behind row, whose top left corner is
// origin.
func (c *Canvas) paintTextBackground(_ *text.Line, origin Point, height float32, row text.Row, style textStyle) {
	size := Size{Width: Pixels(row.Width), Height: Pixels(height)}
	c.PaintQuad(Quad{Bounds: Bounds{Origin: origin, Size: size}, Background: style.background})
}

// paintText draws row, a part of line, with its top left corner at origin.
func (c *Canvas) paintText(line *text.Line, origin Point, height float32, row text.Row, style textStyle) {
	baseline := line.Baseline(height)
	at := func(y float32) Point { return Point{X: origin.X, Y: origin.Y + Pixels(y)} }
	if style.underline {
		paint, color := c.paintStroke, style.color
		if style.wavy {
			paint = c.paintWave
		}
		if style.underlineColor.A > 0 {
			color = style.underlineColor
		}
		paint(at(baseline+0.618*line.Descent), Pixels(row.Width), color)
	}
	c.paintRow(at(baseline), row, style.color)
	if style.lineThrough {
		c.paintStroke(at((0.5*line.Ascent+baseline)/2), Pixels(row.Width), style.color)
	}
}

func notBlank(s string) bool { return strings.TrimSpace(s) != "" }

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

// FontFamily sets the fonts of text in the element. Each character uses the
// first font that is installed and has it, and then the fonts of the system. An
// empty name stands for the system font.
func (d *DivElement) FontFamily(names ...string) *DivElement {
	family := strings.Join(names, "\n")
	return d.setText(func(s *textStyle) { s.font.Family = family })
}

// FontFeature sets an OpenType feature of the fonts, such as "tnum" for digits
// of equal width. 0 turns it off and 1 turns it on, and some features have more
// values. Features that a font does not have do nothing. Other features stay as
// they are.
func (d *DivElement) FontFeature(tag string, value int) *DivElement {
	return d.setText(func(s *textStyle) { s.font.SetFeature(tag, value) })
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

// Truncate keeps text on one row and ends it with "…" if it is too wide.
func (d *DivElement) Truncate() *DivElement { return d.truncate(0) }

// TruncateStart keeps text on one row and starts it with "…" if it is too wide.
func (d *DivElement) TruncateStart() *DivElement { return d.truncate(1) }

// TruncateMiddle keeps text on one row and replaces its middle with "…" if it
// is too wide. More of the start than of the end is kept.
func (d *DivElement) TruncateMiddle() *DivElement { return d.truncate(1. / 3) }

func (d *DivElement) truncate(tail float32) *DivElement {
	return d.OverflowHidden().setText(func(s *textStyle) { s.nowrap, s.ellipsis, s.tail = true, true, tail })
}

// LineClamp limits each Text in the element to a number of rows, and ends the
// last one with "…" if there is more. There is no limit if rows is 0.
func (d *DivElement) LineClamp(rows int) *DivElement {
	return d.OverflowHidden().setText(func(s *textStyle) { s.maxRows = int32(min(rows, math.MaxInt32)) })
}

// Italic slants text, if the font has an italic style.
func (d *DivElement) Italic() *DivElement {
	return d.setText(func(s *textStyle) { s.font.Italic = true })
}

// NotItalic turns off an inherited Italic.
func (d *DivElement) NotItalic() *DivElement {
	return d.setText(func(s *textStyle) { s.font.Italic = false })
}

// Underline draws a line below each Text in the element.
func (d *DivElement) Underline() *DivElement {
	return d.setText(func(s *textStyle) { s.underline, s.wavy = true, false })
}

// WavyUnderline draws a wavy line below each Text in the element, like a spell
// checker.
func (d *DivElement) WavyUnderline() *DivElement {
	return d.setText(func(s *textStyle) { s.underline, s.wavy = true, true })
}

// UnderlineColor sets the color of underlines in the element. The color of the
// text is used if c is transparent, which is the default.
func (d *DivElement) UnderlineColor(c Color) *DivElement {
	return d.setText(func(s *textStyle) { s.underlineColor = c })
}

// LineThrough draws a line through each Text in the element.
func (d *DivElement) LineThrough() *DivElement {
	return d.setText(func(s *textStyle) { s.lineThrough = true })
}

// NoTextDecoration turns off inherited underlines and LineThrough.
func (d *DivElement) NoTextDecoration() *DivElement {
	return d.setText(func(s *textStyle) { s.underline, s.lineThrough = false, false })
}
