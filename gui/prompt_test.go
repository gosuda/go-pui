package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

// promptTest is a window whose content logs all input.
func promptTest() (m *mouseTest, focus FocusHandle) {
	focus = (&App{}).FocusHandle()
	m = newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().TrackFocus(focus).OnClick(m.onClick("content")).OnKeyDown(m.onKey("content")).
			OnMouseDownOut(func(MouseDownEvent, *Window, *App) { m.log = append(m.log, "out") })
	})
	m.w.Focus(focus)
	m.draw()
	return m, focus
}

func (m *mouseTest) ask(name string, buttons ...PromptButton) {
	m.w.app.update(func() {
		m.w.Prompt(PromptOptions{Message: "?", Buttons: buttons}, func(button int, _ *App) {
			m.log = append(m.log, fmt.Sprint(name, " ", button))
		})
	})
}

var saveButtons = []PromptButton{{Label: "a"}, {Label: "b"}, {Label: "c", Cancel: true}}

func TestPromptKeys(t *testing.T) {
	shiftTab := platform.KeyEvent{Key: "tab", Modifiers: platform.Modifiers{Shift: true}}
	for _, test := range []struct {
		name string
		keys func(m *mouseTest)
		want string
	}{
		{"enter", func(m *mouseTest) { m.press("enter") }, "ask 0"},
		{"tab", func(m *mouseTest) { m.press("tab"); m.press("space") }, "ask 1"},
		{"tab wraps", func(m *mouseTest) { m.press("tab"); m.press("tab"); m.press("tab"); m.press("enter") }, "ask 0"},
		{"shift-tab", func(m *mouseTest) { m.key(shiftTab); m.press("enter") }, "ask 2"},
		{"escape", func(m *mouseTest) { m.press("escape") }, "ask 2"},
	} {
		m, focus := promptTest()
		m.ask("ask", saveButtons...)
		m.draw()
		m.press("x")
		test.keys(m)
		if len(m.log) != 1 || m.log[0] != test.want {
			t.Errorf("%s: got %q, want %q", test.name, m.log, test.want)
		}
		if !focus.IsFocused(m.w) {
			t.Errorf("%s: the content did not get the focus back", test.name)
		}
		m.draw()
		m.log = nil
		m.press("x")
		expectLog(t, m.log, "content x")
	}
}

func TestPromptTakesInput(t *testing.T) {
	m, _ := promptTest()
	type save struct{}
	m.bind(t, KeyBinding{Keys: "s", Action: save{}})
	m.w.app.OnAction(func(save, *Window, *App) { m.log = append(m.log, "save") })

	m.down(2, 2)
	m.ask("ask", saveButtons...)
	m.typeKeys("s") // before the prompt is drawn
	m.up(2, 2)
	m.down(2, 2)
	m.up(2, 2)
	m.draw()
	m.down(2, 2)
	m.up(2, 2)
	m.typeKeys("s")
	m.key(platform.KeyEvent{Key: "escape", Held: true})
	expectLog(t, m.log)

	m.press("escape")
	m.draw()
	m.typeKeys("s")
	expectLog(t, m.log, "ask 2", "save")
}

func TestPromptEndsAPress(t *testing.T) {
	m, _ := promptTest()
	m.down(2, 2)
	m.ask("ask")
	m.draw()
	m.press("enter")
	m.draw()
	m.up(2, 2)
	expectLog(t, m.log, "ask 0")
}

func TestPromptOpenedByAKeyIsNotAnswered(t *testing.T) {
	m, _ := promptTest()
	m.key(platform.KeyEvent{Key: "enter"})
	m.ask("ask")
	m.draw()
	m.key(platform.KeyEvent{Key: "enter", Held: true})
	m.key(platform.KeyEvent{Kind: platform.KeyUp, Key: "enter"})
	expectLog(t, m.log, "content enter")
}

func TestPromptClick(t *testing.T) {
	m, _ := promptTest()
	m.ask("ask")
	m.draw()
	b := m.w.mouse.hitboxes[len(m.w.mouse.hitboxes)-1].bounds // the only button is in front
	x, y := float64(b.Origin.X+b.Size.Width/2), float64(b.Origin.Y+b.Size.Height/2)
	m.down(x, y)
	m.up(x, y)
	m.down(x, y) // before the next frame
	m.up(x, y)
	expectLog(t, m.log, "ask 0")
}

func TestPromptsWaitForEachOther(t *testing.T) {
	m, focus := promptTest()
	m.ask("first")
	m.ask("second")
	m.draw()
	m.press("enter")
	m.draw()
	expectLog(t, m.log, "first 0")
	m.press("enter")
	expectLog(t, m.log, "first 0", "second 0")
	if !focus.IsFocused(m.w) {
		t.Error("the content did not get the focus back")
	}
}

func TestPromptKeepsTheFocus(t *testing.T) {
	m, _ := promptTest()
	other := m.w.app.FocusHandle()
	m.ask("ask")
	m.draw()
	m.w.Focus(other)
	m.draw()
	m.press("enter")
	expectLog(t, m.log, "ask 0")
	if !other.IsFocused(m.w) {
		t.Error("the element that the app chose did not get the focus")
	}
}

func TestPromptKeepsScrollPositions(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OverflowYScroll().Child(Div().H(Px(500)).Bg(RGB(0xff0000)))
	})
	m.scroll(0, 30, false)
	want, _ := m.hasQuad(RGB(0xff0000))
	m.ask("ask")
	m.draw()
	m.scroll(0, 30, false)
	m.press("enter")
	m.draw()
	if got, _ := m.hasQuad(RGB(0xff0000)); got != want || got.Y != -60 {
		t.Errorf("content at %v, want %v", got, want)
	}
}

func TestPromptOfAClosedWindow(t *testing.T) {
	m, _ := promptTest()
	m.ask("first")
	m.ask("second")
	m.w.closed = true
	m.w.app.update(m.w.cancelPrompts)
	m.ask("third")
	expectLog(t, m.log, "first -1", "second -1", "third -1")
}

func TestNativePrompt(t *testing.T) {
	m, focus := promptTest()
	var got platform.Prompt
	var answer func(int)
	m.w.nativePrompt = func(p platform.Prompt, done func(int)) bool {
		got, answer = p, done
		return true
	}
	m.w.app.update(func() {
		m.w.Prompt(PromptOptions{Level: PromptCritical, Message: "m", Detail: "d", Buttons: saveButtons[1:]}, func(button int, _ *App) {
			m.log = append(m.log, fmt.Sprint(button))
		})
	})
	want := "{2 m d [{b false} {c true}]}"
	if fmt.Sprint(got) != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if !focus.IsFocused(m.w) || len(m.w.prompts) != 0 {
		t.Error("the prompt is also drawn in the window")
	}
	answer(1)
	expectLog(t, m.log, "1")
}
