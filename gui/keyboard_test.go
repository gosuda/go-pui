package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

func (m *mouseTest) key(e platform.KeyEvent) (handled bool) {
	m.w.app.update(func() { handled = m.w.handleKey(e) })
	return handled
}

func (m *mouseTest) press(key string) {
	m.key(platform.KeyEvent{Key: key})
	m.key(platform.KeyEvent{Kind: platform.KeyUp, Key: key})
}

func (m *mouseTest) onKey(name string) func(KeyDownEvent, *Window, *App) {
	return func(e KeyDownEvent, _ *Window, _ *App) { m.log = append(m.log, name+" "+e.Key) }
}

func newHandles(n int) (handles []FocusHandle) {
	for range n {
		handles = append(handles, (&App{}).FocusHandle())
	}
	return handles
}

func TestKeysBubbleFromTheFocusToTheRoot(t *testing.T) {
	h, stop := newHandles(2), false
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().OnKeyDown(m.onKey("root")).Children(
			Div().OnKeyDown(m.onKey("parent")).Child(
				Div().TrackFocus(h[0]).OnKeyDown(func(e KeyDownEvent, w *Window, cx *App) {
					m.onKey("child")(e, w, cx)
					if stop {
						cx.StopPropagation()
					}
				})),
			Div().TrackFocus(h[1]).OnKeyDown(m.onKey("other")))
	})
	if m.key(platform.KeyEvent{Key: "a"}) {
		t.Error("an unstopped key counts as handled")
	}
	expectLog(t, m.log, "root a")
	m.log = nil
	m.w.Focus(h[0])
	m.key(platform.KeyEvent{Key: "b"})
	expectLog(t, m.log, "child b", "parent b", "root b")
	m.log = nil
	m.w.Focus(h[1])
	m.key(platform.KeyEvent{Key: "b"})
	expectLog(t, m.log, "other b", "root b")
	m.w.Focus(h[0])
	m.log, stop = nil, true
	if !m.key(platform.KeyEvent{Key: "c"}) {
		t.Error("a stopped key does not count as handled")
	}
	expectLog(t, m.log, "child c")
	m.log = nil
	m.w.Blur()
	m.key(platform.KeyEvent{Key: "d"})
	expectLog(t, m.log, "root d")
}

func TestKeyListenersGetTheirEvents(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().
			OnKeyDown(func(e KeyDownEvent, _ *Window, _ *App) { m.log = append(m.log, fmt.Sprintf("%+v", e)) }).
			OnKeyUp(func(e KeyUpEvent, _ *Window, _ *App) { m.log = append(m.log, "up "+e.Key) }).
			OnModifiersChanged(func(e ModifiersChangedEvent, _ *Window, _ *App) {
				m.log = append(m.log, fmt.Sprint("modifiers ", e.Modifiers.Shift, e.CapsLock))
			})
	})
	shift := platform.Modifiers{Shift: true}
	m.key(platform.KeyEvent{Kind: platform.ModifiersChanged, Modifiers: shift, CapsLock: true})
	m.key(platform.KeyEvent{Key: "a", Char: "A", Modifiers: shift, Held: true})
	m.key(platform.KeyEvent{Kind: platform.KeyUp, Key: "a"})
	want := KeyDownEvent{Key: "a", Char: "A", Modifiers: Modifiers{Shift: true}, Held: true}
	expectLog(t, m.log, "modifiers true true", fmt.Sprintf("%+v", want), "up a")
}

func TestMousePressMovesFocus(t *testing.T) {
	h, prevent := newHandles(2), false
	m := newMouseTest(func(*mouseTest) Element {
		return Div().SizeFull().TrackFocus(h[0]).Child(
			Div().Size(Px(50)).TrackFocus(h[1]).OnMouseDown(LeftButton, func(_ MouseDownEvent, w *Window, _ *App) {
				if prevent {
					w.PreventDefault()
				}
			}))
	})
	m.down(60, 60)
	if !h[0].IsFocused(m.w) {
		t.Error("the parent did not get the focus")
	}
	prevent = true
	m.down(10, 10)
	if !h[0].IsFocused(m.w) {
		t.Error("the focus moved although the default was prevented")
	}
	prevent = false
	m.down(10, 10)
	if !h[1].IsFocused(m.w) || h[0].IsFocused(m.w) {
		t.Error("the child did not keep the focus")
	}
}

func TestFocusStyles(t *testing.T) {
	h := newHandles(1)[0]
	base, focus, visible, hover := RGB(0x111111), RGB(0x222222), RGB(0x333333), RGB(0x444444)
	hovers := false
	m := newMouseTest(func(*mouseTest) Element {
		d := Div().Size(Px(50)).Bg(base).TrackFocus(h).
			FocusVisible(func(d *DivElement) { d.Bg(visible) }).
			FocusStyle(func(d *DivElement) { d.Bg(focus) })
		if hovers {
			d.Hover(func(d *DivElement) { d.Bg(hover) })
		}
		return d
	})
	check := func(step string, want Color) {
		t.Helper()
		m.draw()
		if got := m.background(); got != want {
			t.Errorf("%s: background %v, want %v", step, got, want)
		}
	}
	check("start", base)
	m.down(10, 10)
	check("click", focus)
	m.key(platform.KeyEvent{Key: "a"})
	check("key", visible)
	m.send(platform.MouseExit, 10, 10, -1)
	check("leave the window", visible)
	hovers = true
	m.move(10, 10)
	check("move", hover)
	m.key(platform.KeyEvent{Key: "a"})
	check("key over a hovered element", visible)
	m.w.Blur()
	check("blur", base)
}

func TestEnterAndSpaceClickTheFocusedElement(t *testing.T) {
	h := newHandles(2)
	prevent := false
	m := newMouseTest(func(m *mouseTest) Element {
		button := func(name string, h FocusHandle) Element {
			return Div().TrackFocus(h).OnClick(func(e ClickEvent, _ *Window, _ *App) {
				m.log = append(m.log, fmt.Sprint(name, e.Keyboard))
			}).OnKeyDown(func(_ KeyDownEvent, w *Window, _ *App) {
				if prevent {
					w.PreventDefault()
				}
			})
		}
		return Div().OnClick(m.onClick("root")).Children(button("a", h[0]), button("b", h[1]))
	})
	expect := func(step string, want ...string) {
		t.Helper()
		t.Log(step)
		expectLog(t, m.log, want...)
		m.log = nil
	}
	up := func(key string) { m.key(platform.KeyEvent{Kind: platform.KeyUp, Key: key}) }

	m.press("enter")
	expect("no focus")
	m.w.Focus(h[0])
	m.press("enter")
	m.press("space")
	m.press("x")
	expect("focus", "atrue", "atrue")

	m.key(platform.KeyEvent{Key: "enter", Modifiers: platform.Modifiers{Shift: true}})
	up("enter")
	expect("modifier")

	m.key(platform.KeyEvent{Key: "enter"})
	m.key(platform.KeyEvent{Key: "enter", Held: true})
	up("enter")
	expect("repeat", "atrue")

	m.key(platform.KeyEvent{Key: "enter"})
	up("x")
	up("enter")
	expect("another key in between")

	m.key(platform.KeyEvent{Key: "enter"})
	m.w.Focus(h[1])
	m.key(platform.KeyEvent{Key: "enter", Held: true})
	up("enter")
	expect("focus moved")

	m.key(platform.KeyEvent{Key: "enter"})
	m.w.Focus(h[0])
	m.w.Focus(h[1])
	up("enter")
	expect("focus moved and came back")

	prevent = true
	m.press("enter")
	expect("prevented")
}

// editor is a text field that logs what the input method does.
type editor struct{ log []string }

func (e *editor) TextForRange(r UTF16Range, _ *Window, _ *Context[editor]) (string, UTF16Range, bool) {
	return "text", UTF16Range{r.Start, r.Start + 4}, true
}

func (e *editor) SelectedTextRange(*Window, *Context[editor]) (UTF16Range, bool) {
	return UTF16Range{1, 2}, true
}

func (e *editor) MarkedTextRange(*Window, *Context[editor]) (UTF16Range, bool) {
	return UTF16Range{3, 4}, true
}

func (e *editor) UnmarkText(*Window, *Context[editor]) { e.log = append(e.log, "unmark") }

func (e *editor) ReplaceTextInRange(r *UTF16Range, text string, _ *Window, _ *Context[editor]) {
	e.log = append(e.log, fmt.Sprint("replace ", r, text))
}

func (e *editor) ReplaceAndMarkTextInRange(r *UTF16Range, text string, selected *UTF16Range, _ *Window, _ *Context[editor]) {
	e.log = append(e.log, fmt.Sprint("mark ", r, text, selected))
}

func (e *editor) BoundsForRange(r UTF16Range, element Bounds, _ *Window, _ *Context[editor]) (Bounds, bool) {
	element.Origin.X += Pixels(r.Start)
	return element, true
}

func (e *editor) CharacterIndexForPoint(p Point, _ *Window, _ *Context[editor]) (int, bool) {
	return int(p.X + p.Y), true
}

func TestInputGoesToTheFocusedEntity(t *testing.T) {
	h := newHandles(2)
	var entities []Entity[editor]
	m := newMouseTest(func(m *mouseTest) Element {
		root := Div().Pt(Px(10))
		for i, e := range entities {
			root.Child(Div().Size(Px(20)).TrackFocus(h[i]).Child(PaintFunc(func(_ *Canvas, bounds Bounds) {
				HandleInput(m.w, h[i], bounds, e)
			})))
		}
		return root
	})
	m.w.app.update(func() {
		for range 2 {
			entities = append(entities, m.w.app.New(func(*Context[editor]) *editor { return &editor{} }))
		}
	})
	m.draw()
	if m.w.native.Input() != nil {
		t.Fatal("there is an input without a focus")
	}
	m.w.Focus(h[1])
	m.draw()
	input := m.w.native.Input()
	if input == nil {
		t.Fatal("there is no input")
	}
	input.Replace(nil, "a")
	input.Replace(&platform.Range{Start: 1, End: 2}, "b")
	input.Mark(nil, "한", &platform.Range{Start: 0, End: 1})
	input.Unmark()
	expectLog(t, entities[1].Read(m.w.app).log, "replace <nil>a", "replace &{1 2}b", "mark <nil>한&{0 1}", "unmark")
	expectLog(t, entities[0].Read(m.w.app).log)

	if r, ok := input.SelectedRange(); r != (platform.Range{Start: 1, End: 2}) || !ok {
		t.Errorf("selected %v %v", r, ok)
	}
	if r, ok := input.MarkedRange(); r != (platform.Range{Start: 3, End: 4}) || !ok {
		t.Errorf("marked %v %v", r, ok)
	}
	if s, r, ok := input.Text(platform.Range{Start: 5, End: 6}); s != "text" || r != (platform.Range{Start: 5, End: 9}) || !ok {
		t.Errorf("text %q %v %v", s, r, ok)
	}
	if x, y, width, height, ok := input.Bounds(platform.Range{Start: 7}); x != 7 || y != 30 || width != 20 || height != 20 || !ok {
		t.Errorf("bounds %v %v %v %v %v", x, y, width, height, ok)
	}
	if i, ok := input.IndexAt(3, 4); i != 7 || !ok {
		t.Errorf("index %v %v", i, ok)
	}
	m.w.Blur()
	if m.w.native.Input() != nil {
		t.Error("the input stayed after the focus left")
	}
	m.w.Focus(h[1])
	m.draw()
	entities = nil
	m.draw()
	if m.w.native.Input() != nil {
		t.Error("the input stayed after its element went away")
	}
}

func TestShapedLineUsesTheInheritedStyle(t *testing.T) {
	var line *ShapedLine
	s := paint(1, Div().TextSize(20).LineHeight(Px(24)).TextColor(ink).Child(PaintFunc(func(c *Canvas, bounds Bounds) {
		if c.LineHeight() != 24 || c.TextColor() != ink {
			t.Errorf("line height %v, color %v", c.LineHeight(), c.TextColor())
		}
		line = c.ShapeLine("ab")
		c.PaintLine(line, Point{5, 0}, c.TextColor())
	})))
	expectGlyphs(t, s, [2]float32{5, 17}, [2]float32{15, 17})
	if line.Width() != 20 || line.WithText("abc").Width() != 30 || line.Text() != "ab" {
		t.Errorf("width %v, longer %v, text %q", line.Width(), line.WithText("abc").Width(), line.Text())
	}
	if line.XForIndex(1) != 10 || line.ClosestIndexForX(16) != 2 {
		t.Errorf("x %v, index %v", line.XForIndex(1), line.ClosestIndexForX(16))
	}
	if i, ok := line.IndexForX(16); i != 1 || !ok {
		t.Errorf("index %v %v", i, ok)
	}
}
