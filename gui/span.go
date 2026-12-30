package gui

import (
	"sort"
	"strings"

	"github.com/gosuda/go-pui/internal/text"
)

// TextSpan is a part of a Spans element. Styles that are not set come from the
// Div elements around it.
type TextSpan struct {
	text  string
	style []func(*textStyle)
}

// Span returns a part of a text that can have its own style.
func Span(s string) *TextSpan { return &TextSpan{text: s} }

func (t *TextSpan) set(set func(*textStyle)) *TextSpan {
	t.style = append(t.style, set)
	return t
}

// TextColor sets the color of the text.
func (t *TextSpan) TextColor(c Color) *TextSpan {
	return t.set(func(s *textStyle) { s.color = c })
}

// Bg sets the color behind the text.
func (t *TextSpan) Bg(c Color) *TextSpan {
	return t.set(func(s *textStyle) { s.background = c })
}

// FontFamily sets the fonts, like the function of DivElement.
func (t *TextSpan) FontFamily(names ...string) *TextSpan {
	family := strings.Join(names, "\n")
	return t.set(func(s *textStyle) { s.font.Family = family })
}

// FontFeature sets an OpenType feature, like the function of DivElement.
func (t *TextSpan) FontFeature(tag string, value int) *TextSpan {
	return t.set(func(s *textStyle) { s.font.SetFeature(tag, value) })
}

// FontWeight sets the thickness of the text.
func (t *TextSpan) FontWeight(weight FontWeight) *TextSpan {
	return t.set(func(s *textStyle) { s.font.Weight = float32(weight) })
}

// Italic slants the text, if the font has an italic style.
func (t *TextSpan) Italic() *TextSpan {
	return t.set(func(s *textStyle) { s.font.Italic = true })
}

// NotItalic turns off an inherited Italic.
func (t *TextSpan) NotItalic() *TextSpan {
	return t.set(func(s *textStyle) { s.font.Italic = false })
}

// Underline draws a line below the text.
func (t *TextSpan) Underline() *TextSpan {
	return t.set(func(s *textStyle) { s.underline, s.wavy = true, false })
}

// WavyUnderline draws a wavy line below the text, like a spell checker.
func (t *TextSpan) WavyUnderline() *TextSpan {
	return t.set(func(s *textStyle) { s.underline, s.wavy = true, true })
}

// UnderlineColor sets the color of underlines. The color of the text is used if
// c is transparent, which is the default.
func (t *TextSpan) UnderlineColor(c Color) *TextSpan {
	return t.set(func(s *textStyle) { s.underlineColor = c })
}

// LineThrough draws a line through the text.
func (t *TextSpan) LineThrough() *TextSpan {
	return t.set(func(s *textStyle) { s.lineThrough = true })
}

// NoTextDecoration turns off inherited underlines and LineThrough.
func (t *TextSpan) NoTextDecoration() *TextSpan {
	return t.set(func(s *textStyle) { s.underline, s.lineThrough = false, false })
}

type spansElement []*TextSpan

// Spans returns an element that shows the spans as one text, like Text. Lines
// can break within a span, and only where the whole text allows it.
func Spans(spans ...*TextSpan) Element { return spansElement(spans) }

func (e spansElement) build(b builder) box {
	var all strings.Builder
	styles := make([]styleRange, 0, len(e))
	for _, span := range e {
		if span.text == "" {
			continue
		}
		r := styleRange{start: all.Len(), style: b.style}
		for _, set := range span.style {
			set(&r.style)
		}
		styles = append(styles, r)
		all.WriteString(span.text)
	}
	return buildText(b, all.String(), styles)
}

// styleRange is the style of a text from a byte offset to the next range.
type styleRange struct {
	start int
	style textStyle
}

// stylesIn returns the styles of the text between two offsets, relative to the
// first one.
func stylesIn(styles []styleRange, start, end int) []styleRange {
	var in []styleRange
	for i, r := range styles {
		if r.start < end && (i+1 == len(styles) || styles[i+1].start > start) {
			r.start = max(0, r.start-start)
			in = append(in, r)
		}
	}
	return in
}

// fontChanges returns where the font of a text that starts with font changes.
func fontChanges(styles []styleRange, font text.Font) []text.FontChange {
	var changes []text.FontChange
	for _, r := range styles {
		if r.style.font != font {
			font = r.style.font
			changes = append(changes, text.FontChange{Start: r.start, Font: font})
		}
	}
	return changes
}

// splitRow visits the parts of row that have one style, from left to right. The
// mark of a truncated row has the style of the glyph before it, or of the one
// after it at the start of the row.
func splitRow(row text.Row, styles []styleRange, visit func(text.Row, textStyle)) {
	styleAt := func(index int) int {
		return sort.Search(len(styles), func(i int) bool { return styles[i].start > index }) - 1
	}
	current, piece := 0, text.Row{X: row.X}
	if len(row.Runs) > 1 && row.Runs[0].Glyphs[0].Index < 0 {
		current = max(0, styleAt(row.Runs[1].Glyphs[0].Index))
	}
	finish := func(end float32) {
		if len(piece.Runs) > 0 {
			piece.Width = end - piece.X
			visit(piece, styles[current].style)
		}
	}
	for _, run := range row.Runs {
		glyphs, first := run.Glyphs, 0
		for i, g := range glyphs {
			if g.Index < 0 || g.Index >= styles[current].start && (current+1 == len(styles) || g.Index < styles[current+1].start) {
				continue
			}
			if first < i {
				run.Glyphs = glyphs[first:i]
				piece.Runs = append(piece.Runs, run)
			}
			finish(g.X)
			piece, first = text.Row{X: g.X}, i
			current = styleAt(g.Index)
		}
		run.Glyphs = glyphs[first:]
		piece.Runs = append(piece.Runs, run)
	}
	finish(row.X + row.Width)
}
