package gui

import (
	"reflect"
	"testing"

	"github.com/gosuda/go-pui/internal/layout"
	"github.com/gosuda/go-pui/internal/scene"
)

func paint(scale float32, root Element) *scene.Scene {
	var s scene.Scene
	newCanvas(&s, Size{100, 100}, scale, fakeText{}).paintElement(nil, root)
	return &s
}

func expectQuads(t *testing.T, s *scene.Scene, want ...scene.Rect) {
	t.Helper()
	var got []scene.Rect
	for _, q := range s.Quads {
		got = append(got, q.Bounds)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("quads = %v, want %v", got, want)
	}
}

var ink = RGB(0x112233)

func TestDivStacksChildrenByDefault(t *testing.T) {
	s := paint(2, Div().P(Px(5)).Bg(ink).Children(
		Div().H(Px(10)).Bg(ink),
		Div().H(Px(20)).Mt(Px(3)).Bg(ink),
	))
	expectQuads(t, s, scene.Rect{Width: 200, Height: 86},
		scene.Rect{X: 10, Y: 10, Width: 180, Height: 20}, scene.Rect{X: 10, Y: 36, Width: 180, Height: 40})
}

func TestDivFlex(t *testing.T) {
	s := paint(1, Div().Flex().JustifyCenter().ItemsCenter().SizeFull().Child(Div().Size(Px(20)).Bg(ink)))
	expectQuads(t, s, scene.Rect{X: 40, Y: 40, Width: 20, Height: 20})
}

func TestAdjacentElementsHaveNoGaps(t *testing.T) {
	item := func() Element { return Div().Flex1().H(Relative(1)).Bg(ink) }
	s := paint(1, Div().Flex().SizeFull().Child(Div().Flex().Flex1().Children(item(), item(), item())))
	expectQuads(t, s, scene.Rect{Width: 33, Height: 100}, scene.Rect{X: 33, Width: 34, Height: 100},
		scene.Rect{X: 67, Width: 33, Height: 100})
}

func TestNestedPositionsAccumulateUnrounded(t *testing.T) {
	s := paint(1, Div().SizeFull().Child(Div().Absolute().Left(Relative(0.004)).Child(
		Div().Absolute().Left(Relative(0.4)).Size(Px(10)).Bg(ink))))
	expectQuads(t, s, scene.Rect{Width: 10, Height: 10})

	s = paint(1, Div().Size(Px(99)).Child(Div().Absolute().Left(Relative(1./3+0.001)).Size(Relative(0.5)).Child(
		Div().Absolute().Left(Relative(0.009)).Size(Px(10)).Bg(ink))))
	expectQuads(t, s, scene.Rect{X: 34, Width: 10, Height: 10})
}

func TestLengthsRoundBeforeLayout(t *testing.T) {
	row := Div().Flex()
	for range 3 {
		row.Child(Div().Size(Px(10.4)).Bg(ink))
	}
	expectQuads(t, paint(1, row), scene.Rect{Width: 10, Height: 10},
		scene.Rect{X: 10, Width: 10, Height: 10}, scene.Rect{X: 20, Width: 10, Height: 10})
}

func TestDivPaintOrder(t *testing.T) {
	s := paint(1, Div().Size(Px(50)).Bg(ink).Border(2).BorderColor(RGB(0xff0000)).
		Shadow(BoxShadow{Color: ink}).Child(Div().Size(Px(10)).Bg(ink)))
	if want := []scene.Batch{{Kind: scene.Shadows, Count: 1}, {Kind: scene.Quads, Count: 3}}; !reflect.DeepEqual(s.Batches, want) {
		t.Errorf("batches = %v, want %v", s.Batches, want)
	}
	outer := scene.Rect{Width: 50, Height: 50}
	expectQuads(t, s, outer, scene.Rect{X: 2, Y: 2, Width: 10, Height: 10}, outer)
	if got, want := s.Quads[2].BorderWidths, (scene.Edges{Top: 2, Right: 2, Bottom: 2, Left: 2}); got != want {
		t.Errorf("border = %v, want %v", got, want)
	}
}

func TestInsetShadowOrder(t *testing.T) {
	s := paint(1, Div().Size(Px(50)).Bg(ink).Border(1).BorderColor(ink).
		Shadow(BoxShadow{Color: ink, Inset: true, BlurRadius: 2}, BoxShadow{Color: ink}).Child(Div().Size(Px(10)).Bg(ink)))
	want := []scene.Batch{{Kind: scene.Shadows, Count: 1}, {Kind: scene.Quads, Count: 1},
		{Kind: scene.InsetShadows, Count: 1}, {Kind: scene.Quads, Start: 1, Count: 2}}
	if !reflect.DeepEqual(s.Batches, want) {
		t.Errorf("batches = %v, want %v", s.Batches, want)
	}
}

func TestShadowUsesRadiusThatFits(t *testing.T) {
	s := paint(1, Div().Size(Px(20)).Rounded(1000).Shadow(BoxShadow{Color: ink, SpreadRadius: -4}))
	if got := s.Shadows[0].CornerRadii.TopLeft; got != 6 {
		t.Errorf("radius = %v, want 6", got)
	}
	s = paint(1, Div().Size(Px(20)).Rounded(1000).Shadow(BoxShadow{Color: ink, SpreadRadius: 20}))
	if got := s.Shadows[0].CornerRadii.TopLeft; got != 27.5 {
		t.Errorf("radius = %v, want 27.5", got)
	}
}

func TestOverflowHiddenClipsChildren(t *testing.T) {
	child := func() Element { return Div().Size(Px(80)).FlexNone().Bg(ink) }
	inner := Div().Size(Px(30)).OverflowHidden().Child(child())
	s := paint(1, Div().Size(Px(20)).OverflowHidden().Border(2).BorderColor(ink).Children(inner))
	if got, want := s.Quads[0].ContentMask, (scene.Rect{X: 2, Y: 2, Width: 16, Height: 16}); got != want {
		t.Errorf("child mask = %v, want %v", got, want)
	}
	if got, want := s.Quads[1].ContentMask, (scene.Rect{Width: 100, Height: 100}); got != want {
		t.Errorf("border mask = %v, want %v", got, want)
	}
	s = paint(1, Div().Size(Px(20)).OverflowHidden().Border(2).Child(child()))
	if got, want := s.Quads[0].ContentMask, (scene.Rect{Width: 20, Height: 20}); got != want {
		t.Errorf("mask without a border color = %v, want %v", got, want)
	}
}

func TestOpacityMultiplies(t *testing.T) {
	s := paint(1, Div().Size(Px(20)).Opacity(0.5).Bg(ink).Children(
		Div().Size(Px(5)).Opacity(0.5).Bg(ink), Div().Size(Px(5)).Bg(ink)))
	var got []float32
	for _, q := range s.Quads {
		got = append(got, q.Background.A)
	}
	if want := []float32{0.5, 0.25, 0.5}; !reflect.DeepEqual(got, want) {
		t.Errorf("alpha = %v, want %v", got, want)
	}
}

func TestHiddenAndInvisible(t *testing.T) {
	block := func() *DivElement { return Div().H(Px(10)).Bg(ink).Child(Div().Size(Px(5)).Bg(ink)) }
	s := paint(1, Div().Children(block().Hidden(), block().Invisible(), Div().H(Px(10)).Bg(ink)))
	expectQuads(t, s, scene.Rect{Y: 10, Width: 100, Height: 10})
}

func TestStyleSides(t *testing.T) {
	type rect = layout.Rect[layout.Length]
	px, auto, zero := layout.Px, layout.Auto, layout.Px(0)
	for name, tt := range map[string]struct {
		div  *DivElement
		get  func(layout.Style) rect
		want rect
	}{
		"margin": {Div().M(Px(9)).Mx(Px(1)).My(Px(2)).Mr(Auto()).Mb(Px(4)),
			func(s layout.Style) rect { return s.Margin }, rect{Left: px(1), Right: auto, Top: px(2), Bottom: px(4)}},
		"margin sides": {Div().Ml(Px(1)).Mt(Px(2)),
			func(s layout.Style) rect { return s.Margin }, rect{Left: px(1), Right: zero, Top: px(2), Bottom: zero}},
		"padding": {Div().P(Px(9)).Px(Px(1)).Py(Px(2)).Pr(Px(3)).Pb(Relative(0.5)),
			func(s layout.Style) rect { return s.Padding }, rect{Left: px(1), Right: px(3), Top: px(2), Bottom: layout.Percent(0.5)}},
		"padding sides": {Div().Pl(Px(1)).Pt(Px(2)),
			func(s layout.Style) rect { return s.Padding }, rect{Left: px(1), Right: zero, Top: px(2), Bottom: zero}},
		"border": {Div().Border(9).BorderX(1).BorderY(2).BorderR(3).BorderB(0.1),
			func(s layout.Style) rect { return s.Border }, rect{Left: px(1), Right: px(3), Top: px(2), Bottom: px(1)}},
		"border sides": {Div().BorderL(1).BorderT(2),
			func(s layout.Style) rect { return s.Border }, rect{Left: px(1), Right: zero, Top: px(2), Bottom: zero}},
		"inset": {Div().Inset(Px(9)).Left(Px(1)).Right(Px(2)).Bottom(Auto()),
			func(s layout.Style) rect { return s.Inset }, rect{Left: px(1), Right: px(2), Top: px(9), Bottom: auto}},
		"top": {Div().Top(Px(1)),
			func(s layout.Style) rect { return s.Inset }, rect{Left: auto, Right: auto, Top: px(1), Bottom: auto}},
	} {
		if got := tt.get(tt.div.layoutStyle(1)); got != tt.want {
			t.Errorf("%s = %v, want %v", name, got, tt.want)
		}
	}
	d := Div().Rounded(9).RoundedT(1).RoundedR(2).RoundedB(3).RoundedL(4)
	if want := (Corners{TopLeft: 4, TopRight: 2, BottomRight: 3, BottomLeft: 4}); d.radii != want {
		t.Errorf("radii = %v, want %v", d.radii, want)
	}
	d.RoundedTL(5).RoundedTR(6).RoundedBR(7).RoundedBL(8)
	if want := (Corners{5, 6, 7, 8}); d.radii != want {
		t.Errorf("radii = %v, want %v", d.radii, want)
	}
}

func TestAbsoluteChildIsPlacedInItsParent(t *testing.T) {
	s := paint(1, Div().SizeFull().P(Px(10)).Child(Div().Size(Px(50)).Child(
		Div().Absolute().Right(Px(0)).Bottom(Px(0)).Size(Px(5)).Bg(ink))))
	expectQuads(t, s, scene.Rect{X: 55, Y: 55, Width: 5, Height: 5})
}
