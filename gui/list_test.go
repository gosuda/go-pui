package gui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

// listTest shows a UniformList and records the rows that each frame builds.
type listTest struct {
	*mouseTest
	h     ScrollHandle
	count int
	built []int
}

func newListTest(count int, style func(*DivElement) *DivElement, row func(index int) Element) *listTest {
	l := &listTest{count: count}
	l.mouseTest = newMouseTest(func(*mouseTest) Element {
		l.built = nil
		return style(UniformList(l.count, func(i int) Element {
			l.built = append(l.built, i)
			return row(i)
		}).TrackScroll(&l.h))
	})
	return l
}

func (l *listTest) expectBuilt(t *testing.T, step string, want ...int) {
	t.Helper()
	if !slices.Equal(l.built, want) {
		t.Errorf("%s: built rows %v, want %v", step, l.built, want)
	}
}

func fixed(d *DivElement) *DivElement { return d.Size(Px(100)) }

func row40(int) Element { return Div().H(Px(40)).Bg(RGB(0xffffff)) }

func TestUniformListBuildsOnlyVisibleRows(t *testing.T) {
	l := newListTest(1000, fixed, row40)
	l.expectBuilt(t, "start", 0, 1, 2)
	expectQuads(t, &l.scene,
		scene.Rect{Width: 200, Height: 80},
		scene.Rect{Y: 80, Width: 200, Height: 80},
		scene.Rect{Y: 160, Width: 200, Height: 80})
	if l.h.MaxOffset() != (Point{0, 39900}) {
		t.Errorf("max offset %v", l.h.MaxOffset())
	}
	l.scroll(0, 60, false)
	l.expectBuilt(t, "between rows", 0, 1, 2, 3)
	expectQuads(t, &l.scene,
		scene.Rect{Y: -40, Width: 200, Height: 80},
		scene.Rect{Y: 40, Width: 200, Height: 80},
		scene.Rect{Y: 120, Width: 200, Height: 80})
	l.scroll(0, 20, false)
	l.expectBuilt(t, "at the edge of a row", 0, 2, 3, 4)
}

func TestUniformListBuildsNoExtraRows(t *testing.T) {
	zero := func(int) Element { return Div() }
	for _, tt := range []struct {
		name  string
		count int
		style func(*DivElement) *DivElement
		row   func(int) Element
		want  []int
	}{
		{"one row", 1, fixed, row40, []int{0}},
		{"rows without a height", 1000, fixed, zero, []int{0}},
		{"outside the window", 1000, func(d *DivElement) *DivElement { return fixed(d).Ml(Px(200)) }, row40, []int{0}},
	} {
		newListTest(tt.count, tt.style, tt.row).expectBuilt(t, tt.name, tt.want...)
	}
}

func TestUniformListHeightFollowsWrappedText(t *testing.T) {
	row := func(int) Element { return Text("aaaa bbbb cccc dddd eeee ffff") }
	height := func(root Element) float32 { return paint(1, root).Quads[0].Bounds.Height }
	for _, parent := range []func() *DivElement{
		func() *DivElement { return Div().W(Px(60)) },
		func() *DivElement { return Div().W(Px(60)).Flex() },
		func() *DivElement { return Div().W(Px(60)).Flex().FlexCol() },
	} {
		want := 3 * height(parent().Child(Div().OverflowYScroll().Bg(RGB(0)).Child(row(0))))
		if got := height(parent().Child(UniformList(3, row).Bg(RGB(0)))); got != want {
			t.Errorf("height %v, want %v", got, want)
		}
	}
}

func TestUniformListScrollHandle(t *testing.T) {
	l := newListTest(1000, func(d *DivElement) *DivElement { return fixed(d).P(Px(10)) }, row40)
	l.expectBuilt(t, "padding", 0, 1, 2)
	expectQuads(t, &l.scene, // none in the padding above the first row
		scene.Rect{X: 20, Y: 20, Width: 160, Height: 80},
		scene.Rect{X: 20, Y: 100, Width: 160, Height: 80},
		scene.Rect{X: 20, Y: 180, Width: 160, Height: 80})
	for _, tt := range []struct {
		name string
		do   func()
		want Pixels
	}{
		{"row below", func() { l.h.ScrollToItem(500) }, 19960},
		{"visible row", func() { l.h.ScrollToItem(499) }, 19960},
		{"row above", func() { l.h.ScrollToItem(100) }, 4000},
		{"missing row", func() { l.h.ScrollToItem(1000) }, 4000},
		{"first row", func() { l.h.ScrollToItem(0) }, 0},
		{"bottom", func() { l.h.ScrollToBottom() }, 39920},
		{"fewer rows", func() { l.count = 10 }, 320},
		{"no rows", func() { l.count = 0 }, 0},
		{"negative count", func() { l.count = -1 }, 0},
	} {
		tt.do()
		l.draw()
		expectOffset(t, tt.name, &l.h, 0, tt.want)
	}
	l.expectBuilt(t, "no rows")
}

func TestUniformListIsExactFarFromTheStart(t *testing.T) {
	l := newListTest(10_000_000, fixed, row40)
	l.h.ScrollToItem(9_000_000)
	l.draw()
	l.expectBuilt(t, "far away", 0, 8_999_998, 8_999_999, 9_000_000)
	expectQuads(t, &l.scene,
		scene.Rect{Y: -40, Width: 200, Height: 80},
		scene.Rect{Y: 40, Width: 200, Height: 80},
		scene.Rect{Y: 120, Width: 200, Height: 80})
	l.scroll(0, 0.5, false)
	if y := l.scene.Quads[0].Bounds.Y; y != -41 {
		t.Errorf("after one device pixel the row is at %v", y)
	}
}

func TestUniformListSize(t *testing.T) {
	list := func(count int) *DivElement { return UniformList(count, row40).Bg(RGB(0)) }
	for _, tt := range []struct {
		name string
		root Element
		want float32
	}{
		{"as tall as its rows", Div().Child(list(2)), 80},
		{"limited by a flex parent", Div().Flex().FlexCol().Size(Px(100)).Child(Div().H(Px(30)).FlexNone()).Child(list(50)), 70},
		{"empty", Div().Flex().FlexCol().Size(Px(100)).Child(list(0).H(Px(10))), 10},
	} {
		s := paint(1, tt.root)
		if got := s.Quads[0].Bounds; got.Width != 100 || got.Height != tt.want {
			t.Errorf("%s: %v, want height %v", tt.name, got, tt.want)
		}
	}
}

func TestUniformListUsesTheHeightOfTheFirstRow(t *testing.T) {
	l := newListTest(100, fixed, func(i int) Element {
		if i == 0 {
			return Div().H(Px(30)).My(Px(10)).Bg(RGB(0xffffff))
		}
		return Div().H(Relative(1)).Bg(RGB(0xffffff))
	})
	expectQuads(t, &l.scene,
		scene.Rect{Y: 20, Width: 200, Height: 60},
		scene.Rect{Y: 100, Width: 200, Height: 100})
}

func TestUniformListRowsReactToTheMouse(t *testing.T) {
	var clicked []int
	l := newListTest(100, fixed, func(i int) Element {
		return Div().H(Px(40)).Bg(RGB(0xffffff)).
			Hover(func(d *DivElement) { d.Bg(RGB(0)) }).
			OnClick(func(ClickEvent, *Window, *App) { clicked = append(clicked, i) })
	})
	l.scroll(0, 80, false)
	l.move(10, 50)
	l.draw()
	for i, q := range l.scene.Quads {
		if hovered := Color(q.Background) == RGB(0); hovered != (i == 1) {
			t.Errorf("quad %d: hovered %v", i, hovered)
		}
	}
	l.down(10, 50)
	l.draw()
	l.up(10, 50)
	if !reflect.DeepEqual(clicked, []int{3}) {
		t.Errorf("clicked rows %v", clicked)
	}
}
