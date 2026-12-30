package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

func (m *mouseTest) drag(x, y float64) { m.send(platform.MouseMove, x, y, 0) }

func (m *mouseTest) onDrop(name string) func(int, *Window, *App) {
	return func(value int, _ *Window, _ *App) { m.log = append(m.log, fmt.Sprint(name, " ", value)) }
}

// at places a box of 20x20 at x, y.
func at(x, y float32) *DivElement { return Div().Absolute().Left(Px(x)).Top(Px(y)).Size(Px(20)) }

func (m *mouseTest) hasQuad(color Color) (scene.Rect, bool) {
	for _, q := range m.scene.Quads {
		if Color(q.Background) == color {
			return q.Bounds, true
		}
	}
	return scene.Rect{}, false
}

func TestDragStartsAfterTheThreshold(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnClick(m.onClick("parent")).
			Child(at(0, 0).OnClick(m.onClick("click")).OnDrag(7, nil)).
			Child(at(50, 50).OnDrop(m.onDrop("drop")))
	})
	m.down(10, 10)
	m.drag(12, 10)
	if m.w.Dragged() != nil {
		t.Error("a move of 2 started a drag")
	}
	m.up(12, 10)
	expectLog(t, m.log, "click", "parent")
	m.drag(60, 60)
	if m.w.Dragged() != nil {
		t.Error("a drag started after the release")
	}
	m.log = nil

	m.down(10, 10)
	m.drag(12, 12) // 2.8 in a straight line
	if m.w.Dragged() != 7 {
		t.Errorf("dragged = %v, want 7", m.w.Dragged())
	}
	m.up(12, 12) // on the element, but not a click
	expectLog(t, m.log)
	if m.w.Dragged() != nil {
		t.Error("the drag did not end")
	}

	m.down(10, 10)
	m.drag(60, 60)
	m.up(60, 60)
	expectLog(t, m.log, "drop 7")
	m.drag(10, 10)
	m.up(60, 60)
	expectLog(t, m.log, "drop 7")
}

func TestDragNeedsTheLeftButton(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnDrop(m.onDrop("drop")).Child(at(0, 0).OnDrag(7, nil))
	})
	m.send(platform.MouseDown, 10, 10, 1)
	m.send(platform.MouseMove, 60, 60, 1)
	m.drag(60, 60)
	if m.w.Dragged() != nil {
		t.Error("the right button started a drag")
	}
	m.down(10, 10)
	m.move(60, 60)
	if m.w.Dragged() != nil {
		t.Error("a move without a button started a drag")
	}
	m.drag(60, 60)
	m.send(platform.MouseUp, 60, 60, 1)
	expectLog(t, m.log)
	m.up(60, 60)
	expectLog(t, m.log, "drop 7")
}

func TestLostReleaseEndsTheDrag(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnDrop(m.onDrop("drop")).Child(at(0, 0).OnDrag(7, nil))
	})
	m.down(10, 10)
	m.drag(60, 60)
	m.down(60, 60)
	m.up(60, 60)
	m.down(10, 10)
	m.down(60, 60)
	m.drag(70, 70)
	m.up(70, 70)
	expectLog(t, m.log)
}

func TestInnermostElementIsDragged(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnDrop(m.onDrop("drop")).OnDrag(1, nil).Child(at(0, 0).OnDrag(2, nil))
	})
	for _, x := range []float64{10, 50} {
		m.down(x, 10)
		m.drag(x+10, 10)
		m.up(x+10, 10)
	}
	expectLog(t, m.log, "drop 2", "drop 1")
}

func TestDropTarget(t *testing.T) {
	over := RGB(0x123407)
	m := newMouseTest(func(m *mouseTest) Element {
		mark := func(d *DivElement, value int) { d.Bg(RGB(0x123400 + uint32(value))) }
		return Div().SizeFull().
			Child(at(0, 0).OnDrag(7, nil)).
			Child(Div().Absolute().Left(Px(0)).Top(Px(40)).Size(Px(60)).
				OnDrop(m.onDrop("outer")).DragOver(mark).
				OnMouseUp(LeftButton, func(MouseUpEvent, *Window, *App) { m.log = append(m.log, "up") }).
				Child(at(0, 0).OnDrop(m.onDrop("inner")).DragOver(mark)).
				Child(at(20, 0).OnDrop(func(string, *Window, *App) { m.log = append(m.log, "string") }).DragOver(func(d *DivElement, _ string) { d.Bg(over) })).
				Child(at(40, 0).OnDrop(m.onDrop("refuses")).DragOver(mark).
					CanDrop(func(string) bool { return false }).
					CanDrop(func(v int) bool { return v != 7 })).
				Child(at(0, 20).OnDrop(m.onDrop("accepts")).DragOver(mark).
					CanDrop(func(string) bool { return false }).
					CanDrop(func(v int) bool { return v == 7 })))
	})
	for _, tt := range []struct {
		x, y float64
		want string
		top  float32 // of the marked element, in device pixels
		size float32
	}{
		{10, 50, "inner 7", 80, 40},
		{30, 50, "outer 7", 80, 120},
		{50, 50, "outer 7", 80, 120},
		{10, 70, "accepts 7", 120, 40},
		{50, 90, "outer 7", 80, 120},
	} {
		m.log = nil
		m.down(10, 10)
		m.drag(tt.x, tt.y)
		m.draw()
		if got, ok := m.hasQuad(over); !ok || got.X != 0 || got.Y != tt.top || got.Width != tt.size {
			t.Errorf("%v, %v: marked %v %v", tt.x, tt.y, got, ok)
		}
		m.up(tt.x, tt.y)
		expectLog(t, m.log, tt.want)
		m.draw()
		if _, ok := m.hasQuad(over); ok {
			t.Errorf("%v, %v: still marked after the drop", tt.x, tt.y)
		}
	}
	m.log = nil
	m.down(10, 10)
	m.drag(90, 10)
	m.up(90, 10)
	expectLog(t, m.log)
}

func TestDropTargetMovesUnderAStillPointer(t *testing.T) {
	over, y := RGB(0x123456), float32(0)
	m := newMouseTest(func(m *mouseTest) Element {
		mark := func(d *DivElement, _ int) { d.Bg(over) }
		return Div().SizeFull().Child(at(0, 0).OnDrag(7, nil)).
			Child(at(50, y).OnDrop(m.onDrop("first")).DragOver(mark)).
			Child(at(50, y+20).OnDrop(m.onDrop("second")).DragOver(mark))
	})
	m.down(10, 10)
	m.drag(60, 30)
	m.draw()
	y = 20
	m.draw()
	if got, _ := m.hasQuad(over); got.Y != 40 {
		t.Errorf("marked %v, want the first element", got)
	}
	m.up(60, 30)
	expectLog(t, m.log, "first 7")
}

func TestDropListenersCanStopOrClose(t *testing.T) {
	stop := func(*Window, *App) {}
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().Child(at(0, 0).OnDrag(7, nil)).
			OnDrop(m.onDrop("first")).
			OnDrop(func(_ int, w *Window, cx *App) { m.log = append(m.log, "last"); stop(w, cx) })
	})
	drop := func() {
		m.log = nil
		m.down(10, 10)
		m.drag(60, 60)
		m.up(60, 60)
	}
	drop()
	expectLog(t, m.log, "last", "first 7")
	stop = func(_ *Window, cx *App) { cx.StopPropagation() }
	drop()
	expectLog(t, m.log, "last")
	stop = func(w *Window, _ *App) { w.closed = true }
	drop()
	expectLog(t, m.log, "last")
}

func TestDragMove(t *testing.T) {
	stop := false
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().
			OnDragMove(func(e DragMoveEvent[int], w *Window, _ *App) {
				m.log = append(m.log, fmt.Sprint("root ", e.Value))
			}).
			OnDragMove(func(DragMoveEvent[string], *Window, *App) { m.log = append(m.log, "string") }).
			Child(at(0, 0).OnDrag(7, nil)).
			// The visible part is smaller than the element.
			Child(at(30, 0).OverflowHidden().Child(at(-10, 0).W(Px(100)).OnDragMove(func(e DragMoveEvent[int], w *Window, _ *App) {
				m.log = append(m.log, fmt.Sprint(e.Position, e.Bounds.Origin, e.Bounds.Size))
				if stop {
					w.StopDrag()
				}
			})))
	})
	m.down(10, 10)
	m.drag(11, 10)
	expectLog(t, m.log)
	m.drag(150, -10)
	expectLog(t, m.log, "{150 -10} {20 0} {100 20}", "root 7")
	m.log, stop = nil, true
	m.drag(10, 90)
	m.drag(10, 80)
	expectLog(t, m.log, "{10 90} {20 0} {100 20}")
}

func TestDragPreview(t *testing.T) {
	color := RGB(0x123456)
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnDrop(m.onDrop("drop")).
			Child(at(10, 10).OnDrag(7, func(value int) Element {
				return Div().Bg(color).OnDrop(m.onDrop("preview")).DragOver(func(d *DivElement, _ int) { d.Bg(RGB(0)) }).OnKeyDown(func(KeyDownEvent, *Window, *App) {}).
					Child(Div().Size(Px(float32(value))))
			}))
	})
	m.down(15, 12)
	m.draw()
	if _, ok := m.hasQuad(color); ok {
		t.Error("preview shown before the drag")
	}
	nodes := len(m.w.keys.nodes)
	m.drag(55, 62)
	m.draw()
	want := scene.Rect{X: 100, Y: 120, Width: 14, Height: 14} // pressed 5, 2 inside the element
	if got, _ := m.hasQuad(color); got != want {
		t.Errorf("preview at %v, want %v", got, want)
	}
	if got := Color(m.scene.Quads[len(m.scene.Quads)-1].Background); got != color {
		t.Error("the preview is not in front")
	}
	if got := len(m.w.keys.nodes); got != nodes {
		t.Errorf("%d elements get keys, want %d", got, nodes)
	}
	m.up(55, 62)
	expectLog(t, m.log, "drop 7")
	m.draw()
	if _, ok := m.hasQuad(color); ok {
		t.Error("preview shown after the drop")
	}
}

func TestStylesAndCursorDuringADrag(t *testing.T) {
	hover, active := RGB(0x111111), RGB(0x222222)
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().
			Child(at(0, 0).Cursor(CursorPointingHand).OnDrag(1, nil).Active(func(d *DivElement) { d.Bg(active) })).
			Child(at(30, 0).OnDrag(2, nil)).
			Child(at(50, 50).Cursor(CursorText).Hover(func(d *DivElement) { d.Bg(hover) }))
	})
	for _, tt := range []struct {
		x    float64
		want CursorStyle
	}{{10, CursorPointingHand}, {40, CursorText}} {
		m.down(tt.x, 10)
		m.drag(60, 60)
		m.draw()
		if got := CursorStyle(m.w.native.Cursor()); got != tt.want {
			t.Errorf("from %v: cursor = %d, want %d", tt.x, got, tt.want)
		}
		if _, ok := m.hasQuad(hover); ok {
			t.Error("hover style during a drag")
		}
		if _, ok := m.hasQuad(active); ok {
			t.Error("active style during a drag")
		}
		m.up(60, 60)
		m.draw()
		if _, ok := m.hasQuad(hover); !ok {
			t.Error("no hover style after the drag")
		}
	}
}

func TestDragWhenTheElementGoesAway(t *testing.T) {
	shown := true
	m := newMouseTest(func(m *mouseTest) Element {
		root := Div().SizeFull().OnDrop(m.onDrop("drop"))
		if shown {
			root.Child(at(0, 0).ID("source").OnDrag(7, nil))
		}
		return root
	})
	m.down(10, 10)
	m.drag(60, 60)
	shown = false
	m.draw()
	m.up(60, 60)
	expectLog(t, m.log, "drop 7") // like a list row that scrolls out of view

	shown = true
	m.draw()
	m.down(10, 10)
	shown = false
	m.draw()
	shown = true
	m.draw()
	m.drag(60, 60)
	if m.w.Dragged() != nil {
		t.Error("a press on an element that went away started a drag")
	}
}
