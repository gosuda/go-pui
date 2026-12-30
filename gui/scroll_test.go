package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

// scroll sends a wheel event at (10, 10) and draws the next frame.
func (m *mouseTest) scroll(x, y float64, lines bool) {
	m.w.app.update(func() {
		m.w.handleMouse(platform.MouseEvent{Kind: platform.MouseScroll, X: 10, Y: 10, Button: -1, ScrollX: x, ScrollY: y, Lines: lines})
	})
	m.draw()
}

func expectOffset(t *testing.T, step string, h *ScrollHandle, x, y Pixels) {
	t.Helper()
	if got := h.Offset(); got != (Point{x, y}) {
		t.Errorf("%s: offset %v, want {%v %v}", step, got, x, y)
	}
}

func square(size float32) *DivElement { return Div().Size(Px(size)).Bg(RGB(0xffffff)) }

func TestScrollMovesAndLimitsTheContent(t *testing.T) {
	var h ScrollHandle
	height := float32(300)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(100)).P(Px(10)).OverflowYScroll().TrackScroll(&h).
			Child(Div().W(Px(50)).H(Px(height)).Bg(RGB(0xffffff)))
	})
	if h.MaxOffset() != (Point{0, 220}) { // with the padding on both ends
		t.Fatalf("max offset %v", h.MaxOffset())
	}
	m.scroll(0, 30, false)
	expectOffset(t, "down", &h, 0, 30)
	if y := m.scene.Quads[0].Bounds.Y; y != -40 {
		t.Errorf("content at %v device pixels", y)
	}
	m.scroll(0, 1, true)
	expectOffset(t, "one line", &h, 0, 56)
	m.scroll(0, 1000, false)
	expectOffset(t, "past the end", &h, 0, 220)
	height = 200
	m.draw()
	expectOffset(t, "shorter content", &h, 0, 120)
	m.scroll(0, -1000, false)
	expectOffset(t, "past the start", &h, 0, 0)
}

func TestScrollAxes(t *testing.T) {
	for _, tt := range []struct {
		name         string
		set          func(*DivElement) *DivElement
		x, y         float64
		wantX, wantY Pixels
	}{
		{"both, mostly down", (*DivElement).OverflowScroll, 5, 20, 0, 20},
		{"both, mostly right", (*DivElement).OverflowScroll, -20, 5, 0, 0},
		{"both, right", (*DivElement).OverflowScroll, 20, 5, 20, 0},
		{"x follows a vertical wheel", (*DivElement).OverflowXScroll, 0, 20, 20, 0},
		{"x prefers its own axis", (*DivElement).OverflowXScroll, 5, 20, 5, 0},
		{"y follows a horizontal wheel", (*DivElement).OverflowYScroll, 20, 0, 0, 20},
		{"y prefers its own axis", (*DivElement).OverflowYScroll, 20, 5, 0, 5},
		{"hidden", (*DivElement).OverflowHidden, 20, 20, 0, 0},
	} {
		var h ScrollHandle
		m := newMouseTest(func(*mouseTest) Element {
			return tt.set(Div().Size(Px(50)).TrackScroll(&h)).Child(square(200))
		})
		m.scroll(tt.x, tt.y, false)
		expectOffset(t, tt.name, &h, tt.wantX, tt.wantY)
		if mask := m.scene.Quads[0].ContentMask; mask.Width != 100 || mask.Height != 100 {
			t.Errorf("%s: content is clipped to %v", tt.name, mask)
		}
	}
}

func TestInnerContainerScrollsFirst(t *testing.T) {
	var outer, inner ScrollHandle
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(100)).OverflowYScroll().TrackScroll(&outer).
			Child(Div().Size(Px(50)).OverflowYScroll().TrackScroll(&inner).Child(square(80))).
			Child(square(200))
	})
	m.scroll(0, 40, false)
	expectOffset(t, "inner", &inner, 0, 30)
	expectOffset(t, "outer waits", &outer, 0, 0)
	m.scroll(0, 5, false)
	expectOffset(t, "inner at its end", &inner, 0, 30)
	expectOffset(t, "outer", &outer, 0, 5)
}

func TestScrollWheelListener(t *testing.T) {
	var h ScrollHandle
	var act func(*Window, *App)
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().Size(Px(100)).OverflowYScroll().TrackScroll(&h).
			Child(square(300).OnScrollWheel(func(e ScrollWheelEvent, w *Window, cx *App) {
				m.log = append(m.log, fmt.Sprint(e.Position, e.Delta, e.Lines))
				act(w, cx)
			}))
	})
	act = func(w *Window, _ *App) { w.PreventDefault() }
	m.scroll(1, 2, true)
	act = func(_ *Window, cx *App) { cx.StopPropagation() }
	m.scroll(0, 3, false)
	expectOffset(t, "prevented and stopped", &h, 0, 0)
	act = func(*Window, *App) {}
	m.scroll(0, 4, false)
	expectOffset(t, "allowed", &h, 0, 4)
	expectLog(t, m.log, "{10 10} {1 2} true", "{10 10} {0 3} false", "{10 10} {0 4} false")
}

func TestScrollPositionLastsWhileTheElementIsShown(t *testing.T) {
	shown := true
	m := newMouseTest(func(*mouseTest) Element {
		root := Div()
		if shown {
			root.Child(Div().ID("list").Size(Px(50)).OverflowYScroll().Child(square(200)))
		}
		return root
	})
	expect := func(step string, want float32) {
		t.Helper()
		if y := m.scene.Quads[0].Bounds.Y; y != want {
			t.Errorf("%s: content at %v, want %v", step, y, want)
		}
	}
	m.scroll(0, 10, false)
	m.draw()
	expect("next frames", -20)
	shown = false
	m.draw()
	shown = true
	m.draw()
	expect("shown again", 0)
}

func TestScrollHandleMethods(t *testing.T) {
	var h ScrollHandle
	count := 10
	m := newMouseTest(func(*mouseTest) Element {
		list := Div().Size(Px(100)).P(Px(10)).OverflowYScroll().TrackScroll(&h)
		for range count {
			list.Child(square(40))
		}
		return list
	})
	for _, tt := range []struct {
		name string
		do   func()
		want Pixels
	}{
		{"item below", func() { h.ScrollToItem(3) }, 80},
		{"visible item", func() { h.ScrollToItem(2) }, 80},
		{"item above", func() { h.ScrollToItem(1) }, 40},
		{"missing item", func() { h.ScrollToItem(10) }, 40},
		{"offset", func() { h.ScrollTo(Point{5, 60}) }, 60},
		{"bottom", func() { h.ScrollToBottom() }, 320},
		{"offset replaces bottom", func() { h.ScrollToBottom(); h.ScrollTo(Point{}) }, 0},
		{"bottom of new content", func() { count = 11; h.ScrollToBottom() }, 360},
		{"offset past the end", func() { h.ScrollTo(Point{0, 1000}) }, 360},
	} {
		tt.do()
		m.draw()
		expectOffset(t, tt.name, &h, 0, tt.want)
	}
}

func TestHoverFollowsScrolledContent(t *testing.T) {
	m := newMouseTest(func(*mouseTest) Element {
		list := Div().Size(Px(100)).OverflowYScroll()
		for range 10 {
			list.Child(square(40).Hover(func(d *DivElement) { d.Bg(RGB(0)) }))
		}
		return list
	})
	m.move(10, 10)
	m.scroll(0, 40, false)
	for i, q := range m.scene.Quads {
		if hovered := Color(q.Background) == RGB(0); hovered != (q.Bounds.Y == 0) {
			t.Errorf("quad %d at %v: hovered %v", i, q.Bounds.Y, hovered)
		}
	}
}

func TestScrollToItemThatDoesNotFit(t *testing.T) {
	var h ScrollHandle
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(100)).OverflowYScroll().TrackScroll(&h).Child(square(40)).Child(square(150)).Child(square(200))
	})
	h.ScrollToItem(1)
	m.draw()
	expectOffset(t, "start of the item", &h, 0, 40)
	m.scroll(0, 10, false)
	expectOffset(t, "scrolled afterwards", &h, 0, 50)
}

func TestScrollStopsWhenTheElementNoLongerScrolls(t *testing.T) {
	var h ScrollHandle
	set := (*DivElement).OverflowScroll
	m := newMouseTest(func(*mouseTest) Element {
		return set(Div().Size(Px(50)).TrackScroll(&h)).Child(square(200))
	})
	m.scroll(20, 0, false)
	if x := m.scene.Quads[0].Bounds.X; x != -40 {
		t.Errorf("content at %v device pixels", x)
	}
	set = (*DivElement).OverflowYScroll
	m.draw()
	expectOffset(t, "only y scrolls", &h, 0, 0)
	if h.MaxOffset() != (Point{0, 150}) {
		t.Errorf("max offset %v", h.MaxOffset())
	}
}

func TestStopPropagationStopsScrollingOfTheSameElement(t *testing.T) {
	var h ScrollHandle
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(100)).OverflowYScroll().TrackScroll(&h).
			OnScrollWheel(func(_ ScrollWheelEvent, _ *Window, cx *App) { cx.StopPropagation() }).
			Child(square(300))
	})
	m.scroll(0, 10, false)
	expectOffset(t, "stopped", &h, 0, 0)
}

func TestScrollContainersShrinkInBothAxes(t *testing.T) {
	for _, tt := range []struct {
		name  string
		outer *DivElement
		set   func(*DivElement) *DivElement
	}{
		{"x in a column", Div().Flex().FlexCol(), (*DivElement).OverflowXScroll},
		{"y in a row", Div().Flex(), (*DivElement).OverflowYScroll},
	} {
		s := paint(1, tt.outer.Size(Px(50)).Child(tt.set(Div().Bg(RGB(0xffffff))).Child(square(200))))
		if b := s.Quads[0].Bounds; b.Width != 50 || b.Height != 50 {
			t.Errorf("%s: bounds %v", tt.name, b)
		}
	}
}
