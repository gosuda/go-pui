package gui

import (
	"reflect"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// fakeText makes every character as wide as half the font size. The tile's
// position shows the raster options.
type fakeText struct{}

func (fakeText) Shape(s string, font text.Font, size float32) *text.Line {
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
