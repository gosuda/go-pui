package gui

import (
	"slices"
	"strings"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

func testSVG(t *testing.T, attributes string) *SVG {
	t.Helper()
	s, err := NewSVG([]byte(`<?xml version="1.0" encoding="ISO-8859-1"?><!-- a --><svg xmlns="http://www.w3.org/2000/svg" ` +
		attributes + `><rect width="1000" height="1000" fill="#f00"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewSVG(t *testing.T) {
	if got := testSVG(t, `viewBox="0 0 20 10"`).Size(); got != (Size{20, 10}) {
		t.Errorf("size = %v, want 20 by 10", got)
	}
	for _, data := range []string{"", "hello", "<html></html>", "<svg", `<svg xmlns="http://www.w3.org/2000/svg"><path`} {
		if s, err := NewSVG([]byte(data)); err == nil || s != nil {
			t.Errorf("read %q as %v", data, s)
		}
	}
	if _, err := NewSVG([]byte("<html></html>")); err == nil || !strings.Contains(err.Error(), "html") {
		t.Errorf("error = %v, want one that names the element", err)
	}
	data := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 2"/>`)
	s, err := NewSVG(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	if s.vector.SVG[0] != '<' {
		t.Error("the SVG changes with the caller's data")
	}
}

func TestSVGImage(t *testing.T) {
	s := testSVG(t, `viewBox="0 0 20 10"`)
	i, err := s.Image(3, 2)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := i.Size(); w != 3 || h != 2 {
		t.Errorf("size = %d, %d, want 3, 2", w, h)
	}
	if want := slices.Repeat([]byte{255, 0, 0, 255}, 6); !slices.Equal(i.texture.Pixels, want) {
		t.Errorf("pixels = %v, want red", i.texture.Pixels)
	}
	if i, err := s.Image(0, 2); err == nil || i != nil {
		t.Errorf("empty image = %v", i)
	}
}

func TestIcon(t *testing.T) {
	icon := testSVG(t, `viewBox="0 0 20 10"`)
	red := RGB(0xff0000)
	for _, tt := range []struct {
		name string
		root Element
		want scene.Rect // in device pixels
	}{
		{"own size", Div().Flex().ItemsStart().Child(Icon(icon)), scene.Rect{Width: 40, Height: 20}},
		{"width", Div().Flex().ItemsStart().Child(Icon(icon).W(Px(40))), scene.Rect{Width: 80, Height: 40}},
		{"centered", Icon(icon).Size(Px(40)), scene.Rect{Y: 20, Width: 80, Height: 40}},
		{"padding", Icon(icon).Size(Px(40)).P(Px(5)), scene.Rect{Y: 20, Width: 80, Height: 40}},
	} {
		s := paint(2, Div().TextColor(red).Child(tt.root))
		// The fake atlas uses the size as the position.
		tile := scene.Rect{X: tt.want.Width, Y: tt.want.Height, Width: tt.want.Width, Height: tt.want.Height}
		if len(s.Glyphs) != 1 || s.Glyphs[0].Bounds != tt.want || s.Glyphs[0].Tile != tile || Color(s.Glyphs[0].Color) != red {
			t.Errorf("%s: %+v, want one at %v", tt.name, s.Glyphs, tt.want)
		}
	}

	s := paint(2, Div().TextColor(red).Child(Icon(icon).TextColor(RGB(0x00ff00)).Opacity(0.5).Bg(ink).Child(Div().Size(Px(5)).Bg(ink))))
	if want := (scene.Color{G: 1, A: 0.5}); len(s.Glyphs) != 1 || s.Glyphs[0].Color != want {
		t.Errorf("glyphs = %+v, want one in %v", s.Glyphs, want)
	}
	var kinds []scene.Kind
	for _, b := range s.Batches {
		kinds = append(kinds, b.Kind)
		if b.Kind == scene.Glyphs && b.Page != 3 {
			t.Errorf("page = %d, want 3", b.Page)
		}
	}
	if want := []scene.Kind{scene.Quads, scene.Glyphs, scene.Quads}; !slices.Equal(kinds, want) {
		t.Errorf("order = %v, want %v", kinds, want)
	}

	for name, hidden := range map[string]Element{
		"empty box":    Icon(icon).W(Px(0)).H(Px(40)),
		"transparent":  Icon(icon).TextColor(Color{}),
		"clipped":      Div().Size(Px(10)).OverflowHidden().Child(Icon(icon).Absolute().Left(Px(20)).Top(Px(0))),
		"not drawable": Icon(icon).W(Px(499)).H(Px(249.5)),
	} {
		if s := paint(2, hidden); len(s.Glyphs) != 0 {
			t.Errorf("%s: %+v, want none", name, s.Glyphs)
		}
	}
}
