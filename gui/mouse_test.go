package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/system"
)

// mouseTest is a 100x100 window at scale 2 that shows what render returns.
type mouseTest struct {
	w      *Window
	render func() Element
	scene  scene.Scene
	log    []string
}

func newMouseTest(render func(m *mouseTest) Element) *mouseTest {
	m := &mouseTest{w: &Window{app: &App{}, native: &system.Window{}}}
	m.render = func() Element { return render(m) }
	m.draw()
	return m
}

func (m *mouseTest) draw() {
	content := view(func(*Window, *App) Element { return m.render() })
	m.w.app.update(func() {
		m.w.drawFrame(newCanvas(&m.scene, Size{100, 100}, 2, fakeText{}), content)
	})
}

func (m *mouseTest) send(kind platform.MouseKind, x, y float64, button int) {
	m.w.app.update(func() { m.w.handleMouse(platform.MouseEvent{Kind: kind, X: x, Y: y, Button: button, Clicks: 1}) })
}

func (m *mouseTest) move(x, y float64) { m.send(platform.MouseMove, x, y, -1) }
func (m *mouseTest) down(x, y float64) { m.send(platform.MouseDown, x, y, 0) }
func (m *mouseTest) up(x, y float64)   { m.send(platform.MouseUp, x, y, 0) }

func (m *mouseTest) onClick(name string) func(ClickEvent, *Window, *App) {
	return func(ClickEvent, *Window, *App) { m.log = append(m.log, name) }
}

func (m *mouseTest) background() Color { return Color(m.scene.Quads[0].Background) }

func TestClickNeedsPressAndReleaseOnTheElement(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().Size(Px(50)).OnClick(m.onClick("click"))
	})
	m.down(10, 10)
	m.up(49, 49)
	expectLog(t, m.log, "click")
	m.down(10, 10)
	m.up(50, 10) // just outside
	m.up(10, 10)
	m.down(60, 10)
	m.up(10, 10)
	m.send(platform.MouseDown, 10, 10, 1)
	m.send(platform.MouseUp, 10, 10, 1)
	expectLog(t, m.log, "click")
}

func TestEventsBubbleFromFrontToBackUntilStopped(t *testing.T) {
	stop := false
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnClick(m.onClick("parent")).
			Child(Div().Size(Px(50)).OnClick(func(_ ClickEvent, _ *Window, cx *App) {
				m.log = append(m.log, "child")
				if stop {
					cx.StopPropagation()
				}
			}))
	})
	m.down(10, 10)
	m.up(10, 10)
	expectLog(t, m.log, "child", "parent")
	m.log, stop = nil, true
	m.down(10, 10)
	m.up(10, 10)
	expectLog(t, m.log, "child")
	m.down(60, 60)
	m.up(60, 60)
	expectLog(t, m.log, "child", "parent")
}

func TestOccludedAndClippedElementsGetNoEvents(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnClick(m.onClick("back")).
			Child(Div().Size(Px(20)).OverflowHidden().Child(Div().Size(Px(60)).OnClick(m.onClick("clipped")))).
			Child(Div().Absolute().Top(Px(50)).Left(Px(0)).Size(Px(20)).Occlude()).
			Child(Div().Invisible().Child(Div().Size(Px(20)).OnClick(m.onClick("invisible"))))
	})
	for _, y := range []float64{10, 30, 60} {
		m.down(10, y)
		m.up(10, y)
	}
	expectLog(t, m.log, "clipped", "back", "back")
}

func TestMouseListenersGetTheirEvents(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().
			OnMouseDown(RightButton, func(e MouseDownEvent, _ *Window, _ *App) {
				m.log = append(m.log, fmt.Sprint("down ", e.Position, e.ClickCount))
			}).
			OnMouseUp(RightButton, func(MouseUpEvent, *Window, *App) { m.log = append(m.log, "up") }).
			OnMouseMove(func(e MouseMoveEvent, _ *Window, _ *App) { m.log = append(m.log, fmt.Sprint("move ", e.Pressed)) })
	})
	m.move(1, 2)
	m.send(platform.MouseDown, 3, 4, 1)
	m.send(platform.MouseMove, 3, 4, 1)
	m.send(platform.MouseUp, 3, 4, 1)
	m.down(3, 4)
	m.up(3, 4)
	m.send(platform.MouseDown, 3, 4, 9) // unknown button
	expectLog(t, m.log, "move 0", "down {3 4} 1", fmt.Sprint("move ", int(RightButton)), "up")
}

func TestHoverAndActiveStyles(t *testing.T) {
	base, hover, active := RGB(0x111111), RGB(0x222222), RGB(0x333333)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(50)).Bg(base).
			Active(func(d *DivElement) { d.Bg(active) }).
			Hover(func(d *DivElement) { d.Bg(hover) })
	})
	check := func(step string, want Color) {
		t.Helper()
		m.draw()
		if got := m.background(); got != want {
			t.Errorf("%s: background %v, want %v", step, got, want)
		}
	}
	check("start", base)
	m.move(10, 10)
	m.send(platform.MouseDown, 10, 10, 9) // unknown button
	check("hover", hover)
	m.down(10, 10)
	check("press", active)
	m.move(60, 10)
	check("drag out", active)
	m.up(60, 10)
	check("release outside", base)
	m.move(10, 10)
	m.send(platform.MouseExit, 10, 10, -1)
	check("leave the window", base)
}

func TestHoverFollowsLayoutUnderAStillPointer(t *testing.T) {
	size := Px(5)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(size).Bg(RGB(0x111111)).Hover(func(d *DivElement) { d.Bg(RGB(0x222222)) })
	})
	m.move(10, 10)
	size = Px(50)
	m.draw()
	if len(m.scene.Quads) != 1 || m.background() != RGB(0x222222) {
		t.Errorf("quads %+v", m.scene.Quads)
	}
}

func TestPressFollowsTheElementID(t *testing.T) {
	ids := []string{"a", "b"}
	m := newMouseTest(func(m *mouseTest) Element {
		list := Div()
		for _, id := range ids {
			list.Child(Div().ID(id).Size(Px(20)).OnClick(m.onClick(id)))
		}
		return list
	})
	m.down(10, 30)
	ids = []string{"b", "a"}
	m.draw()
	m.up(10, 30) // now over a
	expectLog(t, m.log)
	m.down(10, 10)
	ids = []string{"a", "b"}
	m.draw()
	m.up(10, 30)
	expectLog(t, m.log, "b")
	m.down(10, 10)
	ids = nil
	m.draw()
	ids = []string{"a"}
	m.draw()
	m.up(10, 10) // a went away in between
	expectLog(t, m.log, "b")
}

func TestListenerUpdatesTheEntity(t *testing.T) {
	var e Entity[model]
	m := newMouseTest(func(m *mouseTest) Element {
		cx := e.context(m.w.app)
		return Div().SizeFull().OnClick(cx.Listener(func(this *model, _ ClickEvent, _ *Window, cx *Context[model]) { this.n++ }))
	})
	m.w.app.update(func() { e = newModel(m.w.app) })
	m.draw()
	m.down(1, 1)
	m.up(1, 1)
	if e.Read(m.w.app).n != 1 {
		t.Error("the listener did not update the entity")
	}
}
