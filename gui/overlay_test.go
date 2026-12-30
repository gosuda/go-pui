package gui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

// colors returns the backgrounds in drawing order.
func (m *mouseTest) colors() []Color {
	var got []Color
	for _, q := range m.scene.Quads {
		got = append(got, Color(q.Background))
	}
	return got
}

func TestDeferredIsDrawnLastByPriority(t *testing.T) {
	c := func(i uint32) Color { return RGB(0x100000 + i) }
	box := func(i uint32) *DivElement { return Div().Size(Px(10)).Bg(c(i)) }
	m := newMouseTest(func(*mouseTest) Element {
		return Div().SizeFull().Children(
			Deferred(box(5)).Priority(1),
			Deferred(box(2).Child(Deferred(box(3)).Priority(-1))),
			Deferred(box(4)),
			box(1),
		)
	})
	if want := []Color{c(1), c(2), c(3), c(4), c(5)}; !slices.Equal(m.colors(), want) {
		t.Errorf("drew %v, want %v", m.colors(), want)
	}
}

func TestDeferredKeepsItsPlaceWithoutClipping(t *testing.T) {
	menu, after := RGB(0x123456), RGB(0x654321)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().SizeFull().Child(Div().Size(Px(20)).OverflowHidden().Opacity(0.5).
			Child(Deferred(Div().W(Px(60)).H(Px(10)).Bg(menu))).
			Child(Div().Size(Px(5)).Bg(after)))
	})
	last := m.scene.Quads[len(m.scene.Quads)-1]
	if want := (scene.Rect{Width: 120, Height: 20}); last.Bounds != want || last.ContentMask != (scene.Rect{Width: 200, Height: 200}) {
		t.Errorf("bounds %v clipped to %v", last.Bounds, last.ContentMask)
	}
	if last.Background.A != 0.5 {
		t.Errorf("alpha %v, want that of the parent", last.Background.A)
	}
	faded := after
	faded.A = 0.5
	if got, _ := m.hasQuad(faded); got.Y != 20 {
		t.Errorf("the next element is at %v", got)
	}
}

func TestDeferredGetsInputAsAChild(t *testing.T) {
	h := newHandles(1)[0]
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().Children(
			Div().Size(Px(20)).OnKeyDown(func(KeyDownEvent, *Window, *App) { m.log = append(m.log, "parent key") }).
				Child(Deferred(Div().Size(Px(20)).TrackFocus(h).Occlude().OnClick(m.onClick("menu")))),
			Div().Absolute().Left(Px(0)).Top(Px(0)).Size(Px(20)).OnClick(m.onClick("sibling")),
		)
	})
	m.send(platform.MouseDown, 5, 5, 0)
	m.send(platform.MouseUp, 5, 5, 0)
	m.w.app.update(func() { m.w.handleKey(platform.KeyEvent{Kind: platform.KeyDown, Key: "x"}) })
	if want := []string{"menu", "parent key"}; !slices.Equal(m.log, want) {
		t.Errorf("got %q, want %q", m.log, want)
	}
}

func TestAnchoredPlace(t *testing.T) {
	window := Size{100, 100}
	button := Bounds{Point{40, 40}, Size{20, 10}}
	for _, tt := range []struct {
		name   string
		e      *AnchoredElement
		target Bounds
		corner Anchor
		size   Size
		want   Point
	}{
		{"below", Anchored(nil).Offset(Point{0, 2}), button, BottomLeft, Size{30, 20}, Point{40, 52}},
		{"flips with its offset", Anchored(nil).Offset(Point{0, 2}), Bounds{Point{40, 80}, Size{20, 10}}, BottomLeft, Size{30, 20}, Point{40, 58}},
		{"stays on the side with more room", Anchored(nil), button, BottomLeft, Size{30, 60}, Point{40, 40}},
		{"right of the parent", Anchored(nil), button, TopRight, Size{30, 20}, Point{60, 40}},
		{"left of the parent", Anchored(nil), button, TopRight, Size{41, 20}, Point{59, 40}},
		{"flips to the left", Anchored(nil), Bounds{Point{70, 40}, Size{20, 10}}, TopRight, Size{30, 20}, Point{40, 40}},
		{"snaps instead", Anchored(nil).SnapToWindow(), Bounds{Point{40, 80}, Size{20, 10}}, BottomLeft, Size{30, 20}, Point{40, 80}},
		{"flips to keep the margin", Anchored(nil).WindowMargin(4), Bounds{Point{40, 70}, Size{20, 10}}, BottomLeft, Size{30, 18}, Point{40, 52}},
		{"aligned with the parent", Anchored(nil), Bounds{Point{70, 40}, Size{20, 10}}, BottomLeft, Size{40, 20}, Point{60, 50}},
		{"centered with an offset", Anchored(nil).Anchor(TopCenter).Offset(Point{10, 0}), Bounds{Point{70, 40}, Size{20, 10}}, BottomCenter, Size{30, 20}, Point{70, 50}},
		{"margin", Anchored(nil).SnapToWindow().WindowMargin(4), Bounds{Point{90, 0}, Size{}}, BottomRight, Size{30, 20}, Point{66, 4}},
		{"too large", Anchored(nil).WindowMargin(4), button, BottomLeft, Size{200, 200}, Point{4, 4}},
		{"centered", Anchored(nil).Anchor(TopCenter), button, BottomCenter, Size{30, 20}, Point{35, 50}},
		{"end aligned", Anchored(nil).Anchor(TopRight), button, BottomRight, Size{30, 20}, Point{30, 50}},
		{"anchored at its end", Anchored(nil).Anchor(BottomRight), button, TopLeft, Size{30, 20}, Point{10, 20}},
	} {
		if got := tt.e.place(tt.target, tt.corner, tt.size, window); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestAnchoredInTheTree(t *testing.T) {
	color, next := RGB(0x123456), RGB(0x654321)
	for _, tt := range []struct {
		name  string
		place func(*AnchoredElement)
		want  scene.Rect
	}{
		{"in place", func(*AnchoredElement) {}, scene.Rect{X: 40, Y: 80, Width: 60, Height: 40}},
		{"attached", func(e *AnchoredElement) { e.Attach(BottomLeft) }, scene.Rect{X: 20, Y: 100, Width: 60, Height: 40}},
		{"attached last", func(e *AnchoredElement) { e.Position(Point{1, 1}).Attach(TopRight) }, scene.Rect{X: 100, Y: 60, Width: 60, Height: 40}},
		{"at a point", func(e *AnchoredElement) { e.Position(Point{50, 60}) }, scene.Rect{X: 100, Y: 120, Width: 60, Height: 40}},
		{"at a point near the corner", func(e *AnchoredElement) { e.Attach(TopLeft).Position(Point{90, 95}) }, scene.Rect{X: 120, Y: 150, Width: 60, Height: 40}},
	} {
		m := newMouseTest(func(*mouseTest) Element {
			e := Anchored(Div().W(Px(30)).H(Px(20)).Bg(color))
			tt.place(e)
			return Div().SizeFull().Child(Div().Absolute().Left(Px(10)).Top(Px(30)).W(Px(40)).H(Px(20)).P(Px(10)).
				Child(Deferred(e)).Child(Div().Size(Px(3)).Bg(next)))
		})
		if got, _ := m.hasQuad(color); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
		if got, _ := m.hasQuad(next); got.X != 40 || got.Y != 80 {
			t.Errorf("%s: the next element moved to %v", tt.name, got)
		}
	}
}

func TestAnchoredTakesNoSpace(t *testing.T) {
	color, next := RGB(0x123456), RGB(0x654321)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Flex().Gap(Px(10)).Child(Anchored(Div().Bg(color).Child(Div().W(Px(30)).H(Px(20))))).
			Child(Div().Size(Px(5)).Bg(next))
	})
	if got, _ := m.hasQuad(next); got.X != 0 {
		t.Errorf("the next element is at %v", got)
	}
	if got, _ := m.hasQuad(color); got != (scene.Rect{Width: 60, Height: 40}) {
		t.Errorf("the child has bounds %v, want the size of its content", got)
	}
}

func TestAnchoredKeepsItsSizeWhileMoving(t *testing.T) {
	color, x := RGB(0x123456), Pixels(0)
	m := newMouseTest(func(*mouseTest) Element {
		return Anchored(Div().W(Relative(0.1015)).H(Px(5)).Bg(color)).Position(Point{x, 0})
	})
	for x = 10; x < 11; x += 0.1 {
		m.draw()
		if got, _ := m.hasQuad(color); got.Width != 20 {
			t.Errorf("at %v: %v", x, got)
		}
	}
}

func TestOverlayInADragPreview(t *testing.T) {
	color := RGB(0x123456)
	m := newMouseTest(func(*mouseTest) Element {
		return at(0, 0).OnDrag(7, func(int) Element { return Div().Child(Deferred(Div().Size(Px(4)).Bg(color))) })
	})
	m.send(platform.MouseDown, 5, 5, 0)
	m.drag(50, 50)
	m.draw()
	if _, ok := m.hasQuad(color); !ok {
		t.Error("the deferred part of the preview is missing")
	}
}

func TestMouseDownOutNeedsNoOtherListener(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return at(0, 0).OnMouseDownOut(func(MouseDownEvent, *Window, *App) { m.log = append(m.log, "out") })
	})
	m.send(platform.MouseDown, 5, 5, 0)
	m.send(platform.MouseDown, 50, 50, 0)
	if !slices.Equal(m.log, []string{"out"}) {
		t.Errorf("got %q", m.log)
	}
}

func TestAnchoredIsLimitedByTheWindow(t *testing.T) {
	color := RGB(0x123456)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(10)).Child(Anchored(Div().MaxW(Relative(1)).MaxH(Relative(1)).Bg(color).
			Child(Div().W(Px(300)).H(Px(500)))).WindowMargin(5))
	})
	if got, _ := m.hasQuad(color); got != (scene.Rect{X: 10, Y: 10, Width: 180, Height: 180}) {
		t.Errorf("got %v", got)
	}
}

func TestOverlaysInListRows(t *testing.T) {
	color := RGB(0x123456)
	row := func(i int) Element {
		return Div().H(Px(10)).Child(Deferred(Anchored(Div().Size(Px(4)).Bg(color)).Attach(BottomRight).Anchor(BottomRight)))
	}
	var state ListState
	for name, list := range map[string]func() *DivElement{
		"uniform": func() *DivElement { return UniformList(3, row) },
		"list":    func() *DivElement { return List(&state, 3, row) },
	} {
		m := newMouseTest(func(*mouseTest) Element { return list().W(Px(50)).H(Px(100)) })
		var got []string
		for _, q := range m.scene.Quads {
			if Color(q.Background) == color {
				got = append(got, fmt.Sprint(q.Bounds.X, " ", q.Bounds.Y))
			}
		}
		if want := []string{"92 12", "92 32", "92 52"}; !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestMouseDownOut(t *testing.T) {
	stop := false
	var handle ScrollHandle
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnMouseDown(LeftButton, func(MouseDownEvent, *Window, *App) { m.log = append(m.log, "root") }).
			Child(at(0, 0).Occlude().
				OnMouseDownOut(func(e MouseDownEvent, _ *Window, cx *App) {
					m.log = append(m.log, fmt.Sprint("out ", e.Button))
					if stop {
						cx.StopPropagation()
					}
				}).
				Child(Deferred(at(40, 0).Occlude())).
				Child(Deferred(at(40, 40).OverflowYScroll().TrackScroll(&handle).Scrollbar(RGB(0xff0000)).
					Child(Div().H(Px(200))))))
	})
	for _, tt := range []struct {
		name   string
		x, y   float64
		button int
		stop   bool
		want   []string
	}{
		{"on the element", 5, 5, 0, false, nil},
		{"on a child drawn elsewhere", 45, 5, 0, false, nil},
		{"on a scrollbar inside", 58, 45, 0, false, nil},
		{"elsewhere", 80, 80, 0, false, []string{"out 1", "root"}},
		{"right button", 80, 80, 1, false, []string{"out 2"}},
		{"stopped", 80, 80, 0, true, []string{"out 1"}},
	} {
		m.log, stop = nil, tt.stop
		m.send(platform.MouseDown, tt.x, tt.y, tt.button)
		m.send(platform.MouseUp, tt.x, tt.y, tt.button)
		if !slices.Equal(m.log, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, m.log, tt.want)
		}
	}
}
