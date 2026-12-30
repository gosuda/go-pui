package gui

import (
	"fmt"
	"testing"
	"time"

	"github.com/gosuda/go-pui/internal/platform"
)

type (
	save struct{ all bool }
	quit struct{}
)

// timers replaces the timers of m's app, which must all have the same delay. It returns a function that ends the
// running timers, and reports how many there were.
func (m *mouseTest) timers(delay time.Duration) (fire func() int) {
	type timer struct{ fn func() }
	running := map[*timer]bool{}
	m.w.app.after = func(d time.Duration, fn func()) func() {
		if d != delay {
			panic(d)
		}
		t := &timer{fn}
		running[t] = true
		return func() { delete(running, t) }
	}
	return func() int {
		n := len(running)
		for t := range running {
			delete(running, t)
			m.w.app.update(t.fn)
		}
		return n
	}
}

func (m *mouseTest) bind(t *testing.T, bindings ...KeyBinding) {
	t.Helper()
	if err := m.w.app.BindKeys(bindings...); err != nil {
		t.Fatal(err)
	}
}

// typeKeys presses keys that type a character.
func (m *mouseTest) typeKeys(keys ...string) (handled bool) {
	for _, key := range keys {
		handled = m.key(platform.KeyEvent{Key: key, Char: key})
	}
	return handled
}

func TestActionsBubbleUntilUsed(t *testing.T) {
	h, propagate := newHandles(1)[0], false
	m := newMouseTest(func(m *mouseTest) Element {
		on := func(name string) func(save, *Window, *App) {
			return func(a save, _ *Window, cx *App) {
				m.log = append(m.log, fmt.Sprint(name, " ", a.all))
				if propagate {
					cx.Propagate()
				}
			}
		}
		return Div().OnAction(on("root")).OnKeyDown(m.onKey("key")).Child(
			Div().TrackFocus(h).OnAction(on("child")).OnAction(func(quit, *Window, *App) { m.log = append(m.log, "quit") }))
	})
	for _, name := range []string{"app 1", "app 2"} {
		m.w.app.OnAction(func(save, *Window, *App) {
			m.log = append(m.log, name)
			if propagate {
				m.w.app.Propagate()
			}
		})
	}
	m.bind(t, KeyBinding{Keys: "s", Action: save{true}}, KeyBinding{Keys: "q", Action: quit{}}, KeyBinding{Keys: "x", Action: 1})
	expect := func(want ...string) {
		t.Helper()
		expectLog(t, m.log, want...)
		m.log = nil
	}

	if !m.typeKeys("s") {
		t.Error("a used action does not count as handled")
	}
	expect("root true")
	m.w.Focus(h)
	m.typeKeys("s", "q")
	expect("child true", "quit")
	propagate = true
	if m.typeKeys("s") {
		t.Error("an unused action counts as handled")
	}
	expect("child true", "root true", "app 2", "app 1", "key s")
	m.typeKeys("x")
	expect("key x")

	propagate = false
	m.w.app.update(func() {
		m.w.DispatchAction(save{})
		expect()
	})
	expect("child false")
	m.w.closed = true
	m.w.app.update(func() { m.w.DispatchAction(save{}) })
	expect()
}

func TestNextBindingRunsIfTheFirstIsNotUsed(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().KeyContext("Root").OnKeyDown(m.onKey("key")).
			OnAction(func(save, *Window, *App) { m.log = append(m.log, "save") })
	})
	m.bind(t, KeyBinding{Keys: "a", Action: save{}, Context: "Root"}, KeyBinding{Keys: "a", Action: quit{}, Context: "Root"},
		KeyBinding{Keys: "b", Action: save{}, Context: "Other"})
	m.typeKeys("a", "b")
	expectLog(t, m.log, "save", "key b")
}

func TestKeyContextsAreThoseAroundTheFocus(t *testing.T) {
	h := newHandles(2)
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().KeyContext("Pane").OnAction(func(a save, _ *Window, _ *App) { m.log = append(m.log, fmt.Sprint(a.all)) }).
			Child(Div().KeyContext("Editor").Child(Div().TrackFocus(h[0]))).
			Child(Div().KeyContext("List").TrackFocus(h[1]))
	})
	m.bind(t, KeyBinding{Keys: "a", Action: save{true}, Context: "Pane > Editor"}, KeyBinding{Keys: "a", Action: save{false}, Context: "List"})
	for i := range h {
		m.w.Focus(h[i])
		m.typeKeys("a")
	}
	m.w.Blur()
	m.typeKeys("a")
	expectLog(t, m.log, "true", "false")
}

func TestLongerBindings(t *testing.T) {
	h := newHandles(2)
	var field Entity[editor]
	typing := false
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().OnKeyDown(m.onKey("key")).
			OnAction(func(a int, _ *Window, _ *App) { m.log = append(m.log, fmt.Sprint(a)) }).
			Child(Div().TrackFocus(h[1])).
			Child(Div().TrackFocus(h[0]).Child(PaintFunc(func(_ *Canvas, bounds Bounds) {
				if typing {
					HandleInput(m.w, h[0], bounds, field)
				}
			})))
	})
	fire := m.timers(pendingTimeout)
	m.w.app.update(func() { field = m.w.app.New(func(*Context[editor]) *editor { return &editor{} }) })
	m.bind(t, KeyBinding{Keys: "a b c", Action: 1}, KeyBinding{Keys: "g", Action: 2}, KeyBinding{Keys: "g h", Action: 3},
		KeyBinding{Keys: "p", Action: 4}, KeyBinding{Keys: "p q r", Action: 5})
	m.w.Focus(h[0])
	expect := func(step string, timers int, want ...string) {
		t.Helper()
		if n := fire(); n != timers {
			t.Errorf("%s: %d timers, want %d", step, n, timers)
		}
		t.Log(step)
		expectLog(t, m.log, want...)
		m.log = nil
	}

	if !m.typeKeys("a") {
		t.Error("a waiting key does not count as handled")
	}
	expect("waits without a timeout", 0)
	m.typeKeys("b", "c")
	expect("complete", 0, "1")
	m.typeKeys("a", "b", "x")
	expect("does not go together", 0, "key a", "key b", "key x")
	m.typeKeys("a", "a", "b", "c")
	expect("starts again", 0, "key a", "1")
	m.typeKeys("g")
	expect("shorter one after the timeout", 1, "2")
	m.typeKeys("g", "h")
	expect("longer one in time", 0, "3")
	m.typeKeys("g", "x")
	expect("shorter one before another key", 0, "2", "key x")
	m.typeKeys("p", "q", "x")
	expect("keys after the shorter one", 0, "4", "key q", "key x")
	m.typeKeys("p", "q")
	expect("timeout after the second key", 1, "4", "key q")
	m.typeKeys("a")
	m.w.Focus(h[1])
	m.typeKeys("b")
	expect("focus moved", 0, "key b")
	m.typeKeys("g")
	m.w.Focus(h[0])
	expect("focus moved before the timeout", 0)

	typing = true
	m.draw()
	m.typeKeys("a", "b")
	expect("text field", 1, "key a", "key b")
	m.typeKeys("a", "x")
	m.key(platform.KeyEvent{Key: "a", Char: "a"})
	m.key(platform.KeyEvent{Key: "enter", Char: "\n"})
	expect("text field before another key", 0, "key a", "key x", "key a", "key enter")
	m.w.app.update(func() {
		expectLog(t, field.Read(m.w.app).log, "replace <nil>a", "replace <nil>b", "replace <nil>a", "replace <nil>a")
	})
}

func TestBoundKeysGoBeforeTheInputMethod(t *testing.T) {
	h := newHandles(1)[0]
	var field Entity[editor]
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().TrackFocus(h).Child(PaintFunc(func(_ *Canvas, bounds Bounds) { HandleInput(m.w, h, bounds, field) }))
	})
	m.timers(pendingTimeout)
	m.w.app.update(func() { field = m.w.app.New(func(*Context[editor]) *editor { return &editor{} }) })
	m.bind(t, KeyBinding{Keys: "a", Action: quit{}}, KeyBinding{Keys: "b c", Action: quit{}})
	m.w.Focus(h)
	m.draw()
	accepts := func(key string) bool {
		return m.w.native.Input().AcceptsText(platform.KeyEvent{Key: key, Char: key})
	}
	if accepts("a") || !accepts("b") || !accepts("c") {
		t.Errorf("a %v, b %v, c %v", accepts("a"), accepts("b"), accepts("c"))
	}
	m.typeKeys("b")
	if accepts("c") {
		t.Error("the input method gets the second key of a binding")
	}
}

func TestBoundKeyDoesNotClick(t *testing.T) {
	h := newHandles(1)[0]
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().TrackFocus(h).OnClick(m.onClick("click")).OnAction(func(quit, *Window, *App) { m.log = append(m.log, "quit") })
	})
	m.bind(t, KeyBinding{Keys: "enter", Action: quit{}})
	m.w.Focus(h)
	m.press("enter")
	m.press("space")
	expectLog(t, m.log, "quit", "click")
	m.key(platform.KeyEvent{Key: "space"})
	m.key(platform.KeyEvent{Key: "enter"})
	m.key(platform.KeyEvent{Kind: platform.KeyUp, Key: "space"})
	expectLog(t, m.log, "quit", "click", "quit")
}

func TestStoppedEarlierKeyDoesNotStopTheNext(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().OnKeyDown(func(e KeyDownEvent, _ *Window, cx *App) {
			if e.Key == "a" {
				cx.StopPropagation()
			}
		}).OnKeyDown(m.onKey("key"))
	})
	m.bind(t, KeyBinding{Keys: "a b", Action: quit{}})
	if m.typeKeys("a", "x") {
		t.Error("the second key counts as handled")
	}
	expectLog(t, m.log, "key x")
}
