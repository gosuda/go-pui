package gui

import (
	"math"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

func closeTo(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

func TestGradientLine(t *testing.T) {
	red, blue := RGB(0xff0000), RGB(0x0000ff)
	for _, c := range []struct {
		angle, from, to float32
		x, y, want      float32 // the share of the second color at a point of 80 x 40 pixels
	}{
		{0, 0, 1, 10, 40, 0}, {0, 0, 1, 70, 0, 1}, {0, 0, 1, 0, 10, 0.75},
		{90, 0, 1, 0, 5, 0}, {90, 0, 1, 80, 35, 1}, {90, 0, 1, 20, 0, 0.25},
		{180, 0, 1, 0, 10, 0.25}, {-90, 0, 1, 20, 0, 0.75}, {450, 0, 1, 20, 0, 0.25},
		{45, 0, 1, 0, 40, 0}, {45, 0, 1, 80, 0, 1}, {45, 0, 1, 40, 20, 0.5},
		{135, 0, 1, 0, 0, 0}, {135, 0, 1, 80, 40, 1},
		{90, 0.25, 0.75, 20, 0, 0}, {90, 0.25, 0.75, 60, 0, 1}, {90, 0.25, 0.75, 30, 0, 0.25},
		// Stops at the same position, or in the wrong order, make an edge at the first.
		{90, 0.5, 0.5, 39, 0, 0}, {90, 0.5, 0.5, 41, 0, 1},
		{90, 0.5, 0.2, 39, 0, 0}, {90, 0.5, 0.2, 41, 0, 1},
	} {
		g := LinearGradient{Angle: c.angle, From: ColorStop{red, c.from}, To: ColorStop{blue, c.to}}
		s := paint(2, Div().W(Px(40)).H(Px(20)).BgGradient(g))
		if len(s.Gradients) != 1 || len(s.Quads) != 0 {
			t.Fatalf("%+v: %d gradients and %d quads", c, len(s.Gradients), len(s.Quads))
		}
		got := s.Gradients[0]
		if got.Bounds != (scene.Rect{Width: 80, Height: 40}) || got.From != scene.Color(red) || got.To != scene.Color(blue) || got.Oklab != 0 {
			t.Errorf("%+v: gradient %+v", c, got)
		}
		if share := min(max(0, c.x*got.AxisX+c.y*got.AxisY+got.Offset), 1); !closeTo(share, c.want) {
			t.Errorf("%+v: share %v", c, share)
		}
	}
}

func TestGradientColors(t *testing.T) {
	white, clear := RGB(0xffffff), Color{R: 1}
	g := LinearGradient{From: ColorStop{white, 0}, To: ColorStop{clear, 1}}
	box := func() *DivElement { return Div().W(Px(40)).H(Px(20)) }

	got := paint(1, box().Rounded(5).Opacity(0.5).BgGradient(g)).Gradients[0]
	if got.From != (scene.Color{R: 0.5, G: 0.5, B: 0.5, A: 0.5}) || got.To != (scene.Color{}) {
		t.Errorf("premultiplied colors %v and %v", got.From, got.To)
	}
	if got.CornerRadii != (scene.Corners{TopLeft: 5, TopRight: 5, BottomRight: 5, BottomLeft: 5}) {
		t.Errorf("corners %v", got.CornerRadii)
	}

	// The values for red are from the article that describes Oklab.
	g = LinearGradient{From: ColorStop{white, 0}, To: ColorStop{RGB(0xff0000), 1}, Oklab: true}
	got = paint(1, box().BgGradient(g)).Gradients[0]
	for _, c := range [][2]scene.Color{{got.From, {R: 1, A: 1}}, {got.To, {R: 0.628, G: 0.2249, B: 0.1258, A: 1}}} {
		if !closeTo(c[0].R, c[1].R) || !closeTo(c[0].G, c[1].G) || !closeTo(c[0].B, c[1].B) || c[0].A != c[1].A {
			t.Errorf("Oklab color %v, want %v", c[0], c[1])
		}
	}
	if got.Oklab != 1 {
		t.Error("the colors are not mixed in Oklab")
	}
}

func TestGradientReplacesColor(t *testing.T) {
	g := LinearGradient{From: ColorStop{RGB(0xffffff), 0}, To: ColorStop{RGB(0), 1}}
	box := func() *DivElement { return Div().W(Px(40)).H(Px(20)) }
	for name, c := range map[string]struct {
		element          Element
		gradients, quads int
	}{
		"gradient last": {box().Bg(RGB(0xff0000)).BgGradient(g), 1, 0},
		"color last":    {box().BgGradient(g).Bg(RGB(0xff0000)), 0, 1},
		"with a border": {box().BgGradient(g).Border(1).BorderColor(RGB(0xff0000)), 1, 1},
		"transparent":   {box().BgGradient(LinearGradient{To: ColorStop{Position: 1}}), 0, 0},
		"faded out":     {box().BgGradient(g).Opacity(0), 0, 0},
		"empty":         {Div().W(Px(40)).BgGradient(g), 0, 0},
		"clipped":       {Div().H(Px(10)).OverflowHidden().Child(box().Mt(Px(10)).BgGradient(g)), 0, 0},
	} {
		if s := paint(1, c.element); len(s.Gradients) != c.gradients || len(s.Quads) != c.quads {
			t.Errorf("%s: %d gradients and %d quads, want %d and %d", name, len(s.Gradients), len(s.Quads), c.gradients, c.quads)
		}
	}
}
