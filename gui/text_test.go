package gui

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// fakeText makes every character as wide as half the font size. The tile's
// position shows the raster options.
type fakeText struct{}

func (fakeText) Shape(s string, font text.Font, size float32, _ ...text.FontChange) *text.Line {
	line := &text.Line{Ascent: size * 0.75, Descent: size * 0.25}
	for i, r := range s {
		line.Runs = append(line.Runs, text.Run{Color: r == '*', Glyphs: []text.Glyph{{ID: uint16(r), X: line.Width, Index: i}}})
		line.Width += size / 2
	}
	return line
}

func (fakeText) Icon(_ *scene.Vector, width, height int) (scene.Tile, error) {
	if width == 998 {
		return scene.Tile{}, nil
	}
	return scene.Tile{Page: 3, X: width, Y: height, Width: width, Height: height}, nil
}

func (fakeText) Mask(scene.MaskKey) (scene.Tile, bool) { return scene.Tile{}, false }

func (fakeText) AddMask(_ scene.MaskKey, b text.Bitmap) (scene.Tile, error) {
	return scene.Tile{Width: b.Width, Height: b.Height}, nil
}

func (fakeText) Dilation(r, g, b float32) uint8 { return uint8(4 * r) }

func (fakeText) Glyph(p text.Raster) (scene.Tile, error) {
	if p.Glyph == ' ' {
		return scene.Tile{}, nil
	}
	return scene.Tile{X: int(p.Shift), Y: int(p.Dilation), Width: 4, Height: 6, Top: -6}, nil
}

func glyphOrigins(s *scene.Scene) (origins [][2]float32) {
	for _, g := range s.Glyphs {
		origins = append(origins, [2]float32{g.Bounds.X, g.Bounds.Y + g.Bounds.Height})
	}
	return origins
}

func expectGlyphs(t *testing.T, s *scene.Scene, want ...[2]float32) {
	t.Helper()
	if got := glyphOrigins(s); !reflect.DeepEqual(got, want) {
		t.Errorf("glyphs at %v, want %v", got, want)
	}
}

func TestTextWrapsAndTakesSpace(t *testing.T) {
	s := paint(1, Div().W(Px(35)).TextSize(20).LineHeight(Px(24)).Bg(ink).Child(Text("ab cd")))
	expectQuads(t, s, scene.Rect{Width: 35, Height: 48})
	expectGlyphs(t, s, [2]float32{0, 17}, [2]float32{10, 17}, [2]float32{0, 41}, [2]float32{10, 41})
}

func TestTextNowrapAndLineBreaks(t *testing.T) {
	s := paint(1, Div().W(Px(35)).TextSize(20).LineHeight(Px(20)).WhitespaceNowrap().Bg(ink).Child(Text("abcd\r\n\ne")))
	expectQuads(t, s, scene.Rect{Width: 35, Height: 60})
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15}, [2]float32{20, 15}, [2]float32{30, 15}, [2]float32{0, 55})
}

func TestTextAlign(t *testing.T) {
	style := func() *DivElement { return Div().TextSize(20).LineHeight(Relative(1)) }
	expectGlyphs(t, paint(1, style().TextCenter().Child(Text("ab"))), [2]float32{40, 15}, [2]float32{50, 15})
	expectGlyphs(t, paint(1, style().TextRight().Child(Text("ab"))), [2]float32{80, 15}, [2]float32{90, 15})
}

func TestTextStyleIsInherited(t *testing.T) {
	red, blue := RGB(0xff0000), RGB(0x0000ff)
	s := paint(1, Div().TextColor(red).TextSize(20).LineHeight(Relative(1)).Children(
		Div().TextColor(blue).TextSize(40).Child(Text("a")), Text("b")))
	expectGlyphs(t, s, [2]float32{0, 30}, [2]float32{0, 55})
	if got, want := s.Glyphs[0].Color, scene.Color(blue); got != want {
		t.Errorf("inner color = %v, want %v", got, want)
	}
	if got, want := s.Glyphs[1].Color, scene.Color(red); got != want {
		t.Errorf("outer color = %v, want %v", got, want)
	}
	if got := s.Glyphs[1].Tile.Y; got != 4 {
		t.Errorf("dilation = %v, want 4", got)
	}
}

func TestDefaultRowHeightIsRounded(t *testing.T) {
	expectQuads(t, paint(1, Div().Bg(ink).Child(Text("a"))), scene.Rect{Width: 100, Height: 26})
}

func TestTextSitsOnBaseline(t *testing.T) {
	item := func(size Pixels) Element { return Div().TextSize(size).LineHeight(Relative(1)).Child(Text("a")) }
	s := paint(1, Div().Flex().ItemsBaseline().Children(item(40), item(20)))
	expectGlyphs(t, s, [2]float32{0, 30}, [2]float32{20, 30})
}

func TestGlyphsUseQuarterPixels(t *testing.T) {
	s := paint(2, Div().Flex().TextSize(20).LineHeight(Relative(1)).TextColor(RGBA(0x0000ff80)).Opacity(0.5).Child(
		Div().TextSize(20.7).Child(Text("aa*"))))
	// Characters are 20.7 device pixels wide.
	expectGlyphs(t, s, [2]float32{0, 31}, [2]float32{20, 31}, [2]float32{41, 31})
	if got := s.Glyphs[1].Tile.X; got != 3 {
		t.Errorf("shift = %v quarters, want 3", got)
	}
	if got := s.Glyphs[2]; got.Tile.X != 0 || got.Color != (scene.Color{A: 0.5}) {
		t.Errorf("color glyph = %+v", got)
	}
	if want := []scene.Batch{{Kind: scene.Glyphs, Count: 2}, {Kind: scene.ColorGlyphs, Start: 2, Count: 1}}; !reflect.DeepEqual(s.Batches, want) {
		t.Errorf("batches = %v, want %v", s.Batches, want)
	}
}

func TestClippedGlyphsAreSkipped(t *testing.T) {
	s := paint(1, Div().Size(Px(20)).OverflowHidden().TextSize(20).LineHeight(Relative(1)).WhitespaceNowrap().Child(Text("abcd")))
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15})
}

func TestTextWrapsInLogicalPixels(t *testing.T) {
	s := paint(2, Div().W(Px(35)).TextSize(20).LineHeight(Px(24)).Bg(ink).Child(Text("ab cd")))
	expectQuads(t, s, scene.Rect{Width: 70, Height: 96})
	expectGlyphs(t, s, [2]float32{0, 34}, [2]float32{20, 34}, [2]float32{0, 82}, [2]float32{20, 82})
}

func text20(s string) *DivElement {
	return Div().TextSize(20).LineHeight(Relative(1)).Bg(ink).Child(Text(s))
}

func TestTruncate(t *testing.T) {
	s := paint(1, text20("abcdefg\nab").W(Px(45)).Truncate())
	expectQuads(t, s, scene.Rect{Width: 45, Height: 40})
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15}, [2]float32{20, 15}, [2]float32{30, 15}, [2]float32{0, 35}, [2]float32{10, 35})
	s = paint(1, text20("abcd").W(Px(40)).Truncate())
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15}, [2]float32{20, 15}, [2]float32{30, 15})
	s = paint(2, text20("abcdefg").W(Px(25)).Truncate())
	expectGlyphs(t, s, [2]float32{0, 30}, [2]float32{20, 30})
	s = paint(1, Div().Truncate().Child(text20("abcdefg").W(Px(45)).WhitespaceNormal()))
	expectQuads(t, s, scene.Rect{Width: 45, Height: 40})
}

func TestTruncateStartAndMiddle(t *testing.T) {
	// "*" is a color glyph, which shows where the end of the text is.
	for _, tt := range []struct {
		name    string
		element *DivElement
		want    []scene.Batch
	}{
		{"start", text20("abcde*").TruncateStart(), []scene.Batch{{Kind: scene.Glyphs, Count: 3}, {Kind: scene.ColorGlyphs, Start: 3, Count: 1}}},
		{"middle", text20("abcde*").TruncateMiddle(), []scene.Batch{{Kind: scene.Glyphs, Count: 3}, {Kind: scene.ColorGlyphs, Start: 3, Count: 1}}},
		{"end again", Div().TruncateStart().Child(text20("abcde*").Truncate()), []scene.Batch{{Kind: scene.Glyphs, Count: 4}}},
		{"wrapped", Div().TruncateStart().Child(text20("abcde*").WhitespaceNormal().LineClamp(1)), []scene.Batch{{Kind: scene.Glyphs, Count: 4}}},
		{"more rows", text20("abcde*\nab").TruncateStart().LineClamp(1), []scene.Batch{{Kind: scene.Glyphs, Count: 4}}},
	} {
		s := paint(1, tt.element.W(Px(45)))
		var got []scene.Batch
		for _, b := range s.Batches {
			if b.Kind != scene.Quads {
				got = append(got, b)
			}
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: batches = %v, want %v", tt.name, got, tt.want)
		}
	}
	s := paint(1, text20("abcd").W(Px(40)).TruncateStart())
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15}, [2]float32{20, 15}, [2]float32{30, 15})
}

func TestTextThatFitsIsNotTruncated(t *testing.T) {
	s := paint(1, Div().TextSize(20).W(Px(40)).Truncate().Child(Text("abc*")))
	want := []scene.Batch{{Kind: scene.Glyphs, Count: 3}, {Kind: scene.ColorGlyphs, Start: 3, Count: 1}}
	if !reflect.DeepEqual(s.Batches, want) {
		t.Errorf("batches = %v, want %v", s.Batches, want)
	}
}

func TestTruncatedTextShrinksInFlex(t *testing.T) {
	for _, item := range []*DivElement{text20("abcdefg").Truncate(), text20("abcdefg").LineClamp(1)} {
		s := paint(1, Div().Flex().W(Px(45)).Child(item))
		expectQuads(t, s, scene.Rect{Width: 45, Height: 20})
	}
}

func TestLineClamp(t *testing.T) {
	for _, tt := range []struct {
		name, text string
		rows       int
		height     float32
		want       [][2]float32
	}{
		{"cut", "ab cd ef", 2, 40, [][2]float32{{0, 15}, {10, 15}, {0, 35}, {10, 35}, {20, 35}}},
		{"fits", "ab cd", 2, 40, [][2]float32{{0, 15}, {10, 15}, {0, 35}, {10, 35}}},
		{"line break", "ab\ncd", 1, 20, [][2]float32{{0, 15}, {10, 15}, {20, 15}}},
		{"blank rest", "ab\n \n", 1, 20, [][2]float32{{0, 15}, {10, 15}}},
		{"no limit", "ab cd ef", 0, 60, [][2]float32{{0, 15}, {10, 15}, {0, 35}, {10, 35}, {0, 55}, {10, 55}}},
		{"negative", "ab cd ef", -1, 60, [][2]float32{{0, 15}, {10, 15}, {0, 35}, {10, 35}, {0, 55}, {10, 55}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := paint(1, text20(tt.text).W(Px(35)).LineClamp(tt.rows))
			expectQuads(t, s, scene.Rect{Width: 35, Height: tt.height})
			expectGlyphs(t, s, tt.want...)
		})
	}
}

func TestLineClampDoesNotTruncateWideRows(t *testing.T) {
	s := paint(1, text20("abcdefg").W(Px(45)).WhitespaceNowrap().LineClamp(2))
	expectGlyphs(t, s, [2]float32{0, 15}, [2]float32{10, 15}, [2]float32{20, 15}, [2]float32{30, 15}, [2]float32{40, 15})
}

func TestTextDecoration(t *testing.T) {
	under, through := scene.Rect{X: 80, Y: 18, Width: 20, Height: 1}, scene.Rect{X: 80, Y: 11, Width: 20, Height: 1}
	plain := func() *DivElement { return Div().TextSize(20).LineHeight(Relative(1)).TextRight().TextColor(ink) }
	expectQuads(t, paint(1, plain().Underline().Child(Text("ab"))), under)
	expectQuads(t, paint(1, plain().LineThrough().Child(Text("ab"))), through)
	expectQuads(t, paint(1, plain().Underline().LineThrough().Child(Div().NoTextDecoration().Child(Text("ab")))))
	expectQuads(t, paint(1, plain().Underline().Child(Text(""))))
	expectQuads(t, paint(1, plain().Underline().TextColor(Color{}).Child(Text("ab"))))
	s := paint(2, plain().Underline().Opacity(0.5).Child(Text("ab\ncd")))
	expectQuads(t, s, scene.Rect{X: 160, Y: 36, Width: 40, Height: 2}, scene.Rect{X: 160, Y: 76, Width: 40, Height: 2})
	if got := s.Quads[0].Background; got.A != ink.A/2 {
		t.Errorf("color %v", got)
	}
}

func TestWavyUnderline(t *testing.T) {
	red := RGB(0xff0000)
	plain := func() *DivElement { return Div().TextSize(20).LineHeight(Relative(1)).TextColor(ink) }
	expect := func(e Element, want ...scene.Wave) {
		t.Helper()
		s := paint(2, e)
		for i := range s.Waves {
			s.Waves[i].ContentMask = scene.Rect{}
		}
		if len(s.Quads) != 0 || !reflect.DeepEqual(s.Waves, want) {
			t.Errorf("waves = %+v and quads = %+v, want %+v", s.Waves, s.Quads, want)
		}
	}
	bounds := scene.Rect{Y: 36, Width: 40, Height: 6}
	expect(plain().WavyUnderline().Child(Text("ab")), scene.Wave{Bounds: bounds, Color: scene.Color(ink), Thickness: 2})
	expect(plain().Underline().WavyUnderline().UnderlineColor(red).Child(Text("ab")), scene.Wave{Bounds: bounds, Color: scene.Color(red), Thickness: 2})
	expect(plain().WavyUnderline().NoTextDecoration().Child(Text("ab")))
	expectQuads(t, paint(1, plain().WavyUnderline().Underline().Child(Text("ab"))), scene.Rect{Y: 18, Width: 20, Height: 1})
	expect(plain().Child(Spans(Span("ab"), Span("cd").WavyUnderline().UnderlineColor(red))),
		scene.Wave{Bounds: scene.Rect{X: 40, Y: 36, Width: 40, Height: 6}, Color: scene.Color(red), Thickness: 2})

	s := paint(1, plain().WavyUnderline().UnderlineColor(red).Child(Spans(Span("ab").Underline())))
	expectQuads(t, s, scene.Rect{Y: 18, Width: 20, Height: 1})
	if got := s.Quads[0].Background; got != scene.Color(red) || len(s.Waves) != 0 {
		t.Errorf("color %v and %d waves", got, len(s.Waves))
	}
	if s := paint(1, Div().H(Px(10)).OverflowHidden().Child(plain().WavyUnderline().Child(Text("ab")))); len(s.Waves) != 0 {
		t.Error("a clipped wave was drawn")
	}
}

type fontLog struct {
	fakeText
	fonts *[]text.Font
}

func (l fontLog) Shape(s string, font text.Font, size float32, changes ...text.FontChange) *text.Line {
	*l.fonts = append(*l.fonts, font)
	return l.fakeText.Shape(s, font, size, changes...)
}

func TestItalic(t *testing.T) {
	var fonts []text.Font
	c := newCanvas(&scene.Scene{}, Size{100, 100}, 1, fontLog{fonts: &fonts})
	c.paintElement(nil, Div().Italic().Child(Text("a")).Child(Div().NotItalic().Child(Text("b"))))
	if want := []text.Font{{Weight: 400, Italic: true}, {Weight: 400}}; !reflect.DeepEqual(fonts, want) {
		t.Errorf("fonts %v, want %v", fonts, want)
	}
}

func TestTextStyleFitsInClosures(t *testing.T) {
	if size := unsafe.Sizeof(textStyle{}); size > 128 {
		t.Errorf("textStyle has %d bytes, so each text allocates a copy", size)
	}
}
