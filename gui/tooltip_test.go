package gui

import (
	"testing"
	"time"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

var tipColor, tip2Color = RGB(0xabcdef), RGB(0xfedcba)

func tip(color Color) func(*Window, *App) Element {
	return func(*Window, *App) Element { return Div().Size(Px(20)).Bg(color) }
}

// expectTip draws a frame and checks which tooltip it has.
func (m *mouseTest) expectTip(t *testing.T, step string, want ...Color) {
	t.Helper()
	m.draw()
	var got []Color
	for _, q := range m.scene.Quads {
		if c := Color(q.Background); c == tipColor || c == tip2Color {
			got = append(got, c)
		}
	}
	if len(got) != len(want) || len(want) > 0 && got[0] != want[0] {
		t.Errorf("%s: tooltips %v, want %v", step, got, want)
	}
}

func TestTooltipAppearsAfterTheDelay(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().Size(Px(50)).Tooltip(tip(tipColor)).OnClick(m.onClick("click"))
	})
	fire := m.timers(tooltipDelay)
	expectTimers := func(step string, want int) {
		t.Helper()
		if n := fire(); n != want {
			t.Errorf("%s: %d timers, want %d", step, n, want)
		}
	}
	m.move(60, 60)
	expectTimers("outside", 0)
	m.move(10, 10)
	m.expectTip(t, "before the delay")
	m.move(12, 14)
	expectTimers("one wait for two moves", 1)
	m.expectTip(t, "after the delay", tipColor)
	if r, _ := m.hasQuad(tipColor); r != (scene.Rect{X: 26, Y: 30, Width: 40, Height: 40}) {
		t.Errorf("tooltip at %+v", r)
	}
	m.move(20, 20) // over the tooltip, which must not be in the way
	expectTimers("no wait while shown", 0)
	m.expectTip(t, "moved on the element", tipColor)
	if r, _ := m.hasQuad(tipColor); r.X != 26 {
		t.Error("the tooltip followed the pointer")
	}
	m.move(60, 60)
	expectTimers("left", 0)
	m.expectTip(t, "left")

	m.move(10, 10)
	m.move(60, 60)
	expectTimers("left before the delay", 0)
	m.move(10, 10)
	m.send(platform.MouseExit, 10, 10, -1)
	expectTimers("left the window before the delay", 0)
	m.move(10, 10)
	fire()
	m.send(platform.MouseExit, 10, 10, -1)
	m.expectTip(t, "left the window")
}

func TestTooltipGoesAwayOnPressAndScroll(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().Size(Px(50)).Tooltip(tip(tipColor)).OnClick(m.onClick("click"))
	})
	fire := m.timers(tooltipDelay)
	for name, act := range map[string]func(){
		"press":  func() { m.down(10, 10) },
		"scroll": func() { m.send(platform.MouseScroll, 10, 10, -1) },
	} {
		m.move(10, 10)
		act()
		if n := fire(); n != 0 {
			t.Errorf("%s: %d timers before the tooltip", name, n)
		}
		m.up(10, 10)
		m.move(10, 10)
		fire()
		m.expectTip(t, name+": shown", tipColor)
		act()
		m.expectTip(t, name)
		m.send(platform.MouseMove, 11, 11, 0)
		if n := fire(); n != 0 {
			t.Errorf("%s: %d timers with the button down", name, n)
		}
		m.up(10, 10)
	}
}

func TestTooltipFollowsItsElement(t *testing.T) {
	size, shown := Px(50), true
	m := newMouseTest(func(*mouseTest) Element {
		root := Div().SizeFull()
		if shown {
			root.Child(Div().ID("a").Size(size).Tooltip(tip(tipColor)))
		}
		return root
	})
	fire := m.timers(tooltipDelay)
	show := func() {
		size, shown = Px(50), true
		m.draw()
		m.move(60, 60)
		m.move(10, 10)
	}
	show()
	size = Px(5)
	m.draw()
	fire()
	size = Px(50)
	m.expectTip(t, "moved away before the delay")
	show()
	fire()
	size = Px(5)
	m.expectTip(t, "moved away")
	size = Px(50)
	m.expectTip(t, "came back")
	show()
	fire()
	shown = false
	m.expectTip(t, "element gone")
	shown = true
	m.expectTip(t, "element back")
}

func TestFrontmostTooltipWins(t *testing.T) {
	m := newMouseTest(func(*mouseTest) Element {
		return Div().SizeFull().Tooltip(tip(tipColor)).
			Child(Div().Size(Px(30)).Tooltip(tip(tip2Color)).Child(Div().Size(Px(10)).Occlude()))
	})
	fire := m.timers(tooltipDelay)
	m.move(20, 20)
	fire()
	m.expectTip(t, "child", tip2Color)
	m.move(40, 40)
	m.expectTip(t, "moved to the parent")
	fire()
	m.expectTip(t, "parent", tipColor)
	m.move(20, 20)
	fire()
	m.expectTip(t, "back to the child", tip2Color)
	m.move(5, 5)
	fire()
	m.expectTip(t, "covered")
}

func TestTooltipStaysInTheWindow(t *testing.T) {
	m := newMouseTest(func(*mouseTest) Element { return Div().SizeFull().Tooltip(tip(tipColor)) })
	fire := m.timers(tooltipDelay)
	m.move(90, 90)
	fire()
	m.expectTip(t, "corner", tipColor)
	if r, _ := m.hasQuad(tipColor); r != (scene.Rect{X: 138, Y: 138, Width: 40, Height: 40}) {
		t.Errorf("tooltip at %+v", r)
	}
}

func TestHoverableTooltip(t *testing.T) {
	shown := true
	m := newMouseTest(func(m *mouseTest) Element {
		root := Div().SizeFull().OnClick(m.onClick("root"))
		if shown {
			root.Child(Div().Size(Px(20)).HoverableTooltip(func(*Window, *App) Element {
				return Div().Size(Px(20)).Bg(tipColor).OnClick(m.onClick("tip")).Tooltip(tip(tip2Color)).
					Hover(func(d *DivElement) { d.Bg(tip2Color) })
			}))
		}
		return root.Child(Div().Size(Px(20)).Tooltip(tip(tip2Color)))
	})
	fire := m.timers(tooltipDelay)
	show := func() {
		t.Helper()
		shown = true
		m.draw()
		m.move(90, 90)
		fire()
		m.draw()
		m.move(15, 15)
		fire()
		m.expectTip(t, "shown", tipColor)
	}
	show()
	m.move(30, 25) // on the tooltip, over the other element
	m.expectTip(t, "hover style inside", tip2Color)
	if n := fire(); n != 0 {
		t.Errorf("%d timers inside the tooltip", n)
	}
	m.down(30, 25)
	m.up(30, 25)
	m.send(platform.MouseScroll, 30, 25, -1)
	m.expectTip(t, "pressed and scrolled inside", tip2Color)
	expectLog(t, m.log, "tip") // not the element behind it

	m.move(60, 60)
	m.expectTip(t, "just left", tipColor)
	m.move(15, 15)
	if n := fire(); n != 0 {
		t.Errorf("%d timers after coming back", n)
	}
	m.move(60, 60)
	m.move(61, 61)
	if n := fire(); n != 1 {
		t.Errorf("%d timers after leaving", n)
	}
	m.expectTip(t, "left")

	show()
	m.down(60, 60)
	m.up(60, 60)
	m.expectTip(t, "pressed outside")

	show()
	m.move(5, 30) // the other element, not under the tooltip
	m.expectTip(t, "waiting for the other", tipColor)
	if n := fire(); n != 2 {
		t.Errorf("%d timers, want one to hide and one to show", n)
	}
	m.expectTip(t, "the other", tip2Color)

	show()
	m.move(60, 60)
	shown = false
	m.draw()
	if n := fire(); n != 0 {
		t.Errorf("%d timers after the element went away", n)
	}
}

func TestTooltipHidesWhileDragging(t *testing.T) {
	m := newMouseTest(func(*mouseTest) Element { return Div().SizeFull().Tooltip(tip(tipColor)) })
	fire := m.timers(tooltipDelay)
	m.move(10, 10)
	fire()
	m.files(platform.FilesEntered, 10, 10, "/a")
	m.w.mouse.drag = &activeDrag{dragSource: &dragSource{value: 1}}
	m.expectTip(t, "dragging")
}

func TestPressInATooltipIsInsideItsElement(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().Child(Div().Size(Px(20)).
			OnMouseDownOut(func(MouseDownEvent, *Window, *App) { m.log = append(m.log, "out") }).
			HoverableTooltip(tip(tipColor)))
	})
	fire := m.timers(tooltipDelay)
	m.move(15, 15)
	fire()
	m.draw()
	m.move(30, 30)
	m.down(30, 30)
	expectLog(t, m.log)
	m.down(60, 60)
	expectLog(t, m.log, "out")
}

func TestMovingOnTheElementDoesNotRestartTheDelay(t *testing.T) {
	m := newMouseTest(func(*mouseTest) Element { return Div().SizeFull().Tooltip(tip(tipColor)) })
	started := 0
	m.w.app.after = func(time.Duration, func()) func() { started++; return func() {} }
	m.move(10, 10)
	m.move(20, 20)
	if started != 1 {
		t.Errorf("%d waits, want 1", started)
	}
}

func TestHoverableTooltipHidesWhenItsElementMovesAway(t *testing.T) {
	left := Px(0)
	m := newMouseTest(func(*mouseTest) Element {
		return Div().SizeFull().Child(Div().Absolute().Top(Px(0)).Left(left).Size(Px(20)).HoverableTooltip(tip(tipColor)))
	})
	fire := m.timers(tooltipDelay)
	m.move(10, 10)
	fire()
	m.expectTip(t, "shown", tipColor)
	left = Px(60)
	m.expectTip(t, "just moved", tipColor)
	if n := fire(); n != 1 {
		t.Errorf("%d timers, want 1", n)
	}
	m.expectTip(t, "moved away")
}
