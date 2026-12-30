package gui

import (
	"reflect"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

func spans20(spans ...*TextSpan) *DivElement {
	return Div().TextSize(20).LineHeight(Relative(1)).Child(Spans(spans...))
}

func expectColors(t *testing.T, s *scene.Scene, want ...Color) {
	t.Helper()
	var got []Color
	for _, g := range s.Glyphs {
		got = append(got, Color(g.Color))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("colors = %v, want %v", got, want)
	}
}

func TestSpansWrapAsOneText(t *testing.T) {
	red, blue := RGB(0xff0000), RGB(0x0000ff)
	s := paint(1, spans20(Span("a").TextColor(red), Span(""), Span("b c").TextColor(blue), Span("d")).W(Px(35)).TextColor(ink))
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15}, [2]float32{0, 35}, [2]float32{10, 35})
	expectColors(t, s, red, blue, blue, ink)

	s = paint(1, spans20(Span("a\r\nb").TextColor(red), Span("c\n\n").TextColor(blue), Span("d").TextColor(ink)))
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{0, 35}, [2]float32{10, 35}, [2]float32{0, 75})
	expectColors(t, s, red, red, blue, ink)

	for _, empty := range []*DivElement{spans20(), spans20(Span(""))} {
		expectQuads(t, paint(1, empty.Bg(ink)), scene.Rect{Width: 100, Height: 20})
	}
}

func TestSpanBackgroundAndDecoration(t *testing.T) {
	s := paint(2, spans20(Span("a"), Span("bc").Bg(ink), Span("d").Underline(), Span("e").LineThrough()).TextRight())
	expectQuads(t, s, scene.Rect{X: 120, Width: 40, Height: 40}, scene.Rect{X: 160, Y: 36, Width: 20, Height: 2},
		scene.Rect{X: 180, Y: 22, Width: 20, Height: 2})
	expectGlyphs(t, s, [2]float32{100, 30}, [2]float32{120, 30}, [2]float32{140, 30}, [2]float32{160, 30}, [2]float32{180, 30})

	// The background is behind the text of all rows, and wraps with the text.
	s = paint(1, spans20(Span("ab "), Span("cd ef").Bg(ink)).W(Px(35)))
	expectQuads(t, s, scene.Rect{Y: 20, Width: 30, Height: 20}, scene.Rect{Y: 40, Width: 20, Height: 20})
	if s.Batches[0].Kind != scene.Quads || len(s.Batches) != 2 {
		t.Errorf("batches = %v", s.Batches)
	}

	s = paint(1, spans20(Span("a"), Span("b").NoTextDecoration()).Underline().LineThrough())
	expectQuads(t, s, scene.Rect{Y: 18, Width: 10, Height: 1}, scene.Rect{Y: 11, Width: 10, Height: 1})
}

func TestTruncatedSpans(t *testing.T) {
	red, blue := RGB(0xff0000), RGB(0x0000ff)
	s := paint(1, spans20(Span("ab").TextColor(red), Span("cdefg").TextColor(blue).Underline()).W(Px(45)).Truncate())
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15}, [2]float32{20, 15}, [2]float32{30, 15})
	expectColors(t, s, red, red, blue, blue)
	expectQuads(t, s, scene.Rect{X: 20, Y: 18, Width: 20, Height: 1})
}

func TestSpansTruncatedAtTheStartOrMiddle(t *testing.T) {
	red, blue := RGB(0xff0000), RGB(0x0000ff)
	spans := func() *DivElement {
		return spans20(Span("abcd").TextColor(red), Span("efg").TextColor(blue)).W(Px(45))
	}
	expectColors(t, paint(1, spans().TruncateStart()), blue, blue, blue, blue)
	expectColors(t, paint(1, spans().TruncateMiddle()), red, red, red, blue)
	expectColors(t, paint(1, spans().W(Px(5)).TruncateStart()), red)
}

func TestSplitRowKeepsRunsTogether(t *testing.T) {
	glyph := func(index int, x float32) text.Glyph { return text.Glyph{Index: index, X: x} }
	first := []text.Glyph{glyph(0, 10), glyph(1, 20), glyph(2, 30)}
	second := []text.Glyph{glyph(4, 40), glyph(3, 50)} // right to left
	styles := []styleRange{{style: textStyle{size: 1}}, {start: 2, style: textStyle{size: 2}}, {start: 4, style: textStyle{size: 3}}}
	var got []text.Row
	var sizes []Pixels
	splitRow(text.Row{X: 10, Width: 50, Runs: []text.Run{{Font: 1, Glyphs: first}, {Font: 2, Glyphs: second}}}, styles,
		func(row text.Row, style textStyle) { got, sizes = append(got, row), append(sizes, style.size) })
	want := []text.Row{
		{X: 10, Width: 20, Runs: []text.Run{{Font: 1, Glyphs: first[:2]}}},
		{X: 30, Width: 10, Runs: []text.Run{{Font: 1, Glyphs: first[2:]}}},
		{X: 40, Width: 10, Runs: []text.Run{{Font: 2, Glyphs: second[:1]}}},
		{X: 50, Width: 10, Runs: []text.Run{{Font: 2, Glyphs: second[1:]}}},
	}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(sizes, []Pixels{1, 2, 3, 2}) {
		t.Errorf("rows = %+v with sizes %v", got, sizes)
	}
}

func TestSplitRowSkipsEmptyParts(t *testing.T) {
	row := text.Row{Width: 10, Runs: []text.Run{{Glyphs: []text.Glyph{{Index: 3}}}}}
	var sizes []Pixels
	splitRow(row, []styleRange{{style: textStyle{size: 1}}, {start: 3, style: textStyle{size: 2}}},
		func(_ text.Row, style textStyle) { sizes = append(sizes, style.size) })
	if !reflect.DeepEqual(sizes, []Pixels{2}) {
		t.Errorf("sizes = %v, want 2", sizes)
	}
}

type changeLog struct {
	fakeText
	changes *[][]text.FontChange
}

func (l changeLog) Shape(s string, font text.Font, size float32, changes ...text.FontChange) *text.Line {
	*l.changes = append(*l.changes, changes)
	return l.fakeText.Shape(s, font, size, changes...)
}

func TestSpanFonts(t *testing.T) {
	var got [][]text.FontChange
	c := newCanvas(&scene.Scene{}, Size{100, 100}, 1, changeLog{changes: &got})
	c.paintElement(nil, Div().Italic().Child(Spans(
		Span("a").TextColor(ink), Span("").FontWeight(Black), Span("b").FontWeight(Bold), Span("c\n").NotItalic(),
		Span("d").FontWeight(Light), Span("e").FontFamily("Menlo", "", "Arial"), Span("f"), Span("\ng").FontWeight(Thin))))
	c.paintElement(nil, Div().Child(Spans(Span("a").Italic())))
	base, upright := text.Font{Weight: 400, Italic: true}, text.Font{Weight: 400}
	want := [][]text.FontChange{
		{{Start: 1, Font: text.Font{Weight: 700, Italic: true}}, {Start: 2, Font: upright}},
		{{Start: 0, Font: text.Font{Weight: 300, Italic: true}}, {Start: 1, Font: text.Font{Family: "Menlo\n\nArial", Weight: 400, Italic: true}}, {Start: 2, Font: base}},
		{{Start: 0, Font: text.Font{Weight: 100, Italic: true}}},
		{{Start: 0, Font: base}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("changes = %v, want %v", got, want)
	}
}

func TestSpansWithBlankParagraphs(t *testing.T) {
	red := RGB(0xff0000)
	s := paint(1, spans20(Span("\nab").TextColor(red)).LineClamp(1))
	expectGlyphs(t, s, [2]float32{0, 15})
	expectColors(t, s, red)
	s = paint(1, spans20(Span("a"), Span("\n\nb").TextColor(red)).LineClamp(2))
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{0, 35})
	expectColors(t, s, RGB(0), red)
}

func TestFontFeatures(t *testing.T) {
	var got [][]text.FontChange
	c := newCanvas(&scene.Scene{}, Size{100, 100}, 1, changeLog{changes: &got})
	c.paintElement(nil, Div().FontFeature("ss01", 2).FontFeature("liga", 0).Child(Spans(
		Span("a").FontFeature("tnum", 1), Span("b").FontFeature("ss01", 3), Span("c"))))
	want := []text.FontChange{
		{Start: 0, Font: text.Font{Weight: 400, Features: "liga=0,ss01=2,tnum=1"}},
		{Start: 1, Font: text.Font{Weight: 400, Features: "liga=0,ss01=3"}},
		{Start: 2, Font: text.Font{Weight: 400, Features: "liga=0,ss01=2"}},
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("font changes = %v, want %v", got, want)
	}
}
