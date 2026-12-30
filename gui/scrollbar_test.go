package gui

import (
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

var thumbColor = RGB(0xff0000)

// newScrollbarTest shows content of the given size in a box of 100 by 100.
func newScrollbarTest(h *ScrollHandle, width, height float32, set func(*DivElement) *DivElement) *mouseTest {
	return newMouseTest(func(m *mouseTest) Element {
		return set(Div().Size(Px(100)).TrackScroll(h).Scrollbar(thumbColor)).
			Child(Div().W(Px(width)).H(Px(height)).
				Cursor(CursorText).
				Hover(func(d *DivElement) { d.Bg(RGB(0x00ff00)) }).
				OnMouseMove(func(MouseMoveEvent, *Window, *App) { m.log = append(m.log, "move") }).
				OnMouseDown(LeftButton, func(MouseDownEvent, *Window, *App) { m.log = append(m.log, "down") }).
				OnMouseUp(LeftButton, func(MouseUpEvent, *Window, *App) { m.log = append(m.log, "up") }).
				OnClick(m.onClick("click")))
	})
}

func (m *mouseTest) thumbs() []scene.Rect {
	var thumbs []scene.Rect
	for _, q := range m.scene.Quads {
		if Color(q.Background) == thumbColor {
			thumbs = append(thumbs, q.Bounds)
		}
	}
	return thumbs
}

func TestScrollbarThumb(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 50, 400, (*DivElement).OverflowYScroll)
	expect := func(step string, want scene.Rect) {
		t.Helper()
		if got := m.thumbs(); len(got) != 1 || got[0] != want {
			t.Errorf("%s: thumbs %v, want %v", step, got, want)
		}
	}
	expect("start", scene.Rect{X: 184, Y: 4, Width: 12, Height: 42})
	h.ScrollToBottom()
	m.draw()
	expect("end", scene.Rect{X: 184, Y: 154, Width: 12, Height: 42})

	h = ScrollHandle{}
	m = newScrollbarTest(&h, 50, 100_000, (*DivElement).OverflowYScroll)
	expect("long content", scene.Rect{X: 184, Y: 4, Width: 12, Height: 40})

	h = ScrollHandle{}
	m = newScrollbarTest(&h, 50, 100, (*DivElement).OverflowYScroll)
	if got := m.thumbs(); len(got) != 0 {
		t.Errorf("content that fits: thumbs %v", got)
	}
}

func TestScrollbarsLeaveTheCornerFree(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 200, 200, (*DivElement).OverflowScroll)
	h.ScrollTo(Point{100, 100})
	m.draw()
	want := []scene.Rect{{X: 94, Y: 184, Width: 82, Height: 12}, {X: 184, Y: 94, Width: 12, Height: 82}}
	if got := m.thumbs(); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("thumbs %v, want %v", got, want)
	}
	m.down(50, 95)
	m.drag(41, 95)
	m.up(41, 95)
	expectOffset(t, "x bar", &h, 80, 100)
}

func TestDragScrollbar(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 100, 400, (*DivElement).OverflowYScroll) // 4 pixels for each of the thumb
	m.down(95, 10)
	expectOffset(t, "press", &h, 0, 0)
	m.drag(95, 11)
	m.draw()
	expectOffset(t, "one pixel", &h, 0, 4)
	m.drag(20, 30)
	m.draw()
	expectOffset(t, "beside the bar", &h, 0, 80)
	if hovered := len(m.w.mouse.hovered) > 0; hovered || m.w.mouse.cursor != CursorArrow {
		t.Errorf("content reacts to the drag: hovered %v, cursor %v", hovered, m.w.mouse.cursor)
	}
	m.drag(20, 500)
	expectOffset(t, "past the end", &h, 0, 300)
	m.up(20, 50)
	expectLog(t, m.log)
	m.drag(20, 10)
	expectOffset(t, "after the release", &h, 0, 300)
	expectLog(t, m.log, "move")
	if len(m.w.mouse.hovered) == 0 {
		t.Error("no hover after the release")
	}
}

func TestPressBesideTheThumb(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 100, 400, (*DivElement).OverflowYScroll)
	h.ScrollToItem(0)
	m.down(95, 62.5)
	expectOffset(t, "below", &h, 0, 200)
	m.draw()
	m.drag(95, 65)
	expectOffset(t, "drag", &h, 0, 210)
	m.up(95, 65)
	m.draw()
	m.down(95, 12.5)
	expectOffset(t, "above", &h, 0, 0)
}

func TestScrollbarUsesTheLeftButton(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 100, 400, (*DivElement).OverflowYScroll)
	m.send(platform.MouseDown, 95, 62, 1)
	if m.w.mouse.scrollbar != nil {
		t.Error("another button drags the thumb")
	}
}

func TestLostReleaseEndsTheScrollbarDrag(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 100, 400, (*DivElement).OverflowYScroll)
	m.down(95, 10)
	m.down(20, 10)
	m.drag(20, 40)
	expectOffset(t, "new press on the content", &h, 0, 0)
}

func TestScrollbarOfUniformList(t *testing.T) {
	var h ScrollHandle
	m := newMouseTest(func(*mouseTest) Element {
		return UniformList(100_000, row40).Size(Px(100)).TrackScroll(&h).Scrollbar(thumbColor)
	})
	m.down(95, 10)
	m.drag(95, 86)
	m.draw()
	expectOffset(t, "end", &h, 0, 3_999_900)
	if got := m.thumbs(); len(got) != 1 || got[0].Y != 156 {
		t.Errorf("thumbs %v", got)
	}
}

func TestWheelOverTheScrollbar(t *testing.T) {
	var h ScrollHandle
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(12)).OverflowYScroll().TrackScroll(&h).Scrollbar(thumbColor).Child(square(400))
	})
	m.scroll(0, 7, false) // at (10, 10)
	expectOffset(t, "wheel", &h, 0, 7)
	if got := m.thumbs(); len(got) != 1 || got[0].Height != 16 {
		t.Errorf("thumb in a short track: %v", got)
	}
}

func TestScrollbarStaysInsideTheBorder(t *testing.T) {
	var h ScrollHandle
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(100)).Border(Px(5)).BorderColor(RGB(0xffffff)).OverflowYScroll().
			TrackScroll(&h).Scrollbar(thumbColor).Opacity(0.5).Child(Div().H(Px(400)))
	})
	last := m.scene.Quads[len(m.scene.Quads)-1]
	if last.Bounds.X != 174 || last.Bounds.Y != 14 || last.Background.A != 0.5 {
		t.Errorf("thumb %v with alpha %v", last.Bounds, last.Background.A)
	}
}

func TestScrollbarInAClippedAndMovedElement(t *testing.T) {
	var h ScrollHandle
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(100)).Child(Div().Mt(Px(20)).H(Px(50)).OverflowHidden().
			Child(Div().Size(Px(80)).OverflowYScroll().TrackScroll(&h).Scrollbar(thumbColor).Child(square(160))))
	})
	m.down(75, 72) // on the hidden part of the bar
	expectOffset(t, "hidden part", &h, 0, 0)
	m.up(75, 72)
	m.down(75, 25)
	m.drag(75, 45)
	expectOffset(t, "drag", &h, 0, 40)
}

func TestScrollbarDragReplacesPendingChanges(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 100, 400, (*DivElement).OverflowYScroll)
	m.down(95, 10)
	h.ScrollToBottom()
	m.drag(95, 20)
	m.draw()
	expectOffset(t, "drag", &h, 0, 40)
}

func TestScrollbarOfAResetHandle(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 100, 400, (*DivElement).OverflowYScroll)
	h = ScrollHandle{}
	m.down(95, 10)
	m.drag(95, 11)
	expectOffset(t, "before the next frame", &h, 0, 0)
	m.draw()
	m.drag(95, 10)
	if y := h.Offset().Y; !(y >= 0 && y <= 300) {
		t.Errorf("offset %v", y)
	}
}

func TestNoScrollbarByDefault(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().Size(Px(100)).OverflowYScroll().Child(square(400).OnClick(m.onClick("click")))
	})
	m.down(95, 10)
	m.up(95, 10)
	expectLog(t, m.log, "click")
}

func TestCursorOverTheScrollbar(t *testing.T) {
	var h ScrollHandle
	m := newScrollbarTest(&h, 100, 400, (*DivElement).OverflowYScroll)
	m.move(20, 50)
	if got := m.w.mouse.cursor; got != CursorText {
		t.Errorf("over the content: cursor %v", got)
	}
	m.move(95, 50)
	if got := m.w.mouse.cursor; got != CursorArrow {
		t.Errorf("over the bar: cursor %v", got)
	}
}
