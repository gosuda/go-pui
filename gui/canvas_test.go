package gui

import (
	"reflect"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

func TestPaintQuadAlignsToDevicePixels(t *testing.T) {
	var s scene.Scene
	c := newCanvas(&s, Size{100, 100}, 2, nil)
	c.PaintQuad(Quad{
		Bounds:       Bounds{Point{0.3, 1}, Size{10, 20}},
		Background:   RGB(0xff0000),
		CornerRadii:  Corners{TopLeft: 3, TopRight: 100, BottomLeft: -1},
		BorderWidths: Edges{Top: 0.1, Left: 1.5},
		BorderColor:  RGB(0),
	})
	want := scene.Quad{
		Bounds:       scene.Rect{X: 1, Y: 2, Width: 20, Height: 40},
		CornerRadii:  scene.Corners{TopLeft: 6, TopRight: 10},
		BorderWidths: scene.Edges{Top: 1, Left: 3},
		Background:   scene.Color{R: 1, A: 1},
		BorderColor:  scene.Color{A: 1},
		ContentMask:  scene.Rect{Width: 200, Height: 200},
	}
	if len(s.Quads) != 1 || s.Quads[0] != want {
		t.Errorf("got %+v, want %+v", s.Quads, want)
	}
}

func TestInvisiblePrimitivesAreSkipped(t *testing.T) {
	var s scene.Scene
	c := newCanvas(&s, Size{100, 100}, 1, nil)
	bounds := Bounds{Size: Size{10, 10}}
	c.PaintQuad(Quad{Bounds: bounds})
	c.PaintQuad(Quad{Bounds: bounds, BorderColor: RGB(0)})
	c.PaintQuad(Quad{Bounds: Bounds{Size: Size{-5, 10}}, Background: RGB(0)})
	c.PaintShadow(bounds, Corners{}, BoxShadow{BlurRadius: 5})
	c.PaintShadow(bounds, Corners{}, BoxShadow{Color: RGB(0), SpreadRadius: -5})
	c.PaintQuad(Quad{Bounds: Bounds{Point{100, 0}, Size{10, 10}}, Background: RGB(0)})
	c.PaintShadow(Bounds{Point{110, 0}, Size{10, 10}}, Corners{}, BoxShadow{Color: RGB(0), BlurRadius: 3})
	c.faded(0).PaintQuad(Quad{Bounds: bounds, Background: RGB(0)})
	if len(s.Batches) != 0 {
		t.Errorf("got batches %v", s.Batches)
	}
}

func TestPaintShadowSpread(t *testing.T) {
	var s scene.Scene
	c := newCanvas(&s, Size{100, 100}, 2, nil)
	c.PaintShadow(Bounds{Point{10, 10}, Size{20, 20}}, Corners{TopLeft: 4},
		BoxShadow{Color: RGBA(0x00000080), Offset: Point{1, 2}, BlurRadius: 3, SpreadRadius: 2})
	got := s.Shadows[0]
	if want := (scene.Rect{X: 18, Y: 20, Width: 48, Height: 48}); got.Bounds != want {
		t.Errorf("bounds = %v, want %v", got.Bounds, want)
	}
	if want := (scene.Corners{TopLeft: 12}); got.CornerRadii != want {
		t.Errorf("radii = %v, want %v", got.CornerRadii, want)
	}
	if got.BlurRadius != 6 {
		t.Errorf("blur = %v, want 6", got.BlurRadius)
	}
}

func TestPaintInsetShadow(t *testing.T) {
	bounds, radii, color := Bounds{Point{10, 20}, Size{40, 20}}, AllCorners(5), RGBA(0x00000080)
	draw := func(opacity float32, shadow BoxShadow) *scene.Scene {
		var s scene.Scene
		shadow.Inset = true
		newCanvas(&s, Size{100, 100}, 2, nil).faded(opacity).PaintShadow(bounds, radii, shadow)
		return &s
	}
	corners := func(r float32) scene.Corners {
		return scene.Corners{TopLeft: r, TopRight: r, BottomRight: r, BottomLeft: r}
	}
	shape, mask := scene.Rect{X: 20, Y: 40, Width: 80, Height: 40}, scene.Rect{Width: 200, Height: 200}

	want := scene.InsetShadow{Bounds: shape, CornerRadii: corners(10), Hole: scene.Rect{X: 26, Y: 48, Width: 72, Height: 32},
		HoleRadii: corners(6), Color: scene.Color(color), ContentMask: mask, BlurRadius: 6}
	s := draw(1, BoxShadow{Color: color, Offset: Point{1, 2}, BlurRadius: 3, SpreadRadius: 2})
	if len(s.InsetShadows) != 1 || len(s.Shadows) != 0 || s.InsetShadows[0] != want {
		t.Errorf("shadows %+v, want %+v", s.InsetShadows, want)
	}
	got := draw(0.5, BoxShadow{Color: color, SpreadRadius: -2}).InsetShadows[0]
	if got.Hole != (scene.Rect{X: 16, Y: 36, Width: 88, Height: 48}) || got.HoleRadii != corners(14) || got.Color.A != color.A/2 {
		t.Errorf("negative spread and opacity: %+v", got)
	}

	// Without a hole, the shadow covers everything.
	s = draw(1, BoxShadow{Color: color, BlurRadius: 3, SpreadRadius: 10})
	quad := scene.Quad{Bounds: shape, CornerRadii: corners(10), Background: scene.Color(color), ContentMask: mask}
	if len(s.InsetShadows) != 0 || len(s.Quads) != 1 || s.Quads[0] != quad {
		t.Errorf("no hole: %+v and quads %+v", s.InsetShadows, s.Quads)
	}

	for name, b := range map[string]Bounds{"outside": {Point{110, 0}, Size{10, 10}}, "empty": {Size: Size{Width: 10}}} {
		bounds = b
		if s := draw(1, BoxShadow{Color: color, SpreadRadius: -5}); len(s.Batches) != 0 {
			t.Errorf("%s: %+v", name, s.Batches)
		}
	}
	bounds = Bounds{Size: Size{10, 10}}
	if s := draw(1, BoxShadow{BlurRadius: 3}); len(s.Batches) != 0 {
		t.Errorf("transparent: %+v", s.Batches)
	}
}

func TestRoundTiesTowardZero(t *testing.T) {
	for in, want := range map[float32]float32{0: 0, 0.5: 0, 1.5: 1, 2.5: 2, 1.5001: 2, -1.5: -1, -1.5001: -2} {
		if got := round(in); got != want {
			t.Errorf("round(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestDashedBorder(t *testing.T) {
	var s scene.Scene
	c := newCanvas(&s, Size{100, 100}, 1, nil)
	c.paintElement(nil, Div().Size(Px(50)).Bg(RGB(0xff0000)).Border(Px(2)).BorderColor(RGB(0)).BorderDashed())
	c.PaintQuad(Quad{Bounds: Bounds{Size: Size{10, 10}}, Background: RGB(0), BorderDashed: true}) // no border
	want := []scene.Batch{{Kind: scene.Quads, Count: 1}, {Kind: scene.DashedQuads, Start: 1, Count: 1}, {Kind: scene.Quads, Start: 2, Count: 1}}
	if !reflect.DeepEqual(s.Batches, want) {
		t.Errorf("batches = %+v, want %+v", s.Batches, want)
	}
}
