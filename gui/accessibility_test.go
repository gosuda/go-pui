package gui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

// newAccessibleTest is newMouseTest with assistive technology in use.
func newAccessibleTest(render func(m *mouseTest) Element) *mouseTest {
	m := newMouseTest(render)
	m.w.accessible = true
	m.draw()
	return m
}

// tree returns the role, label and parent of each accessible element.
func (m *mouseTest) tree() []string {
	var tree []string
	for _, n := range m.w.accessibleNodes() {
		tree = append(tree, fmt.Sprint(n.Role, " ", n.Label, " ", n.Parent))
	}
	return tree
}

func (m *mouseTest) act(id uint64, action platform.AccessibleAction) (ok bool) {
	m.w.app.update(func() { ok = m.w.handleAccessible(id, action) })
	return ok
}

func expectTree(t *testing.T, m *mouseTest, want ...string) {
	t.Helper()
	if got := m.tree(); !slices.Equal(got, want) {
		t.Errorf("tree %q, want %q", got, want)
	}
}

func TestAccessibleTree(t *testing.T) {
	m := newAccessibleTest(func(m *mouseTest) Element {
		return Div().
			Child(Text("plain")).
			Child(Text(" ")).
			Child(Div().Accessible(Accessibility{Role: RoleList, Label: "list"}).
				Child(Div().Child(Div().Accessible(Accessibility{Role: RoleListItem}).Child(Text("row"))))).
			Child(Div().OnClick(m.onClick("a")).Child(Div().Child(Text("Save"))).Child(Text("all"))).
			Child(Div().OnClick(m.onClick("b")).Accessible(Accessibility{Label: "Close"}).Child(Text("x")))
	})
	expectTree(t, m,
		fmt.Sprint(platform.RoleText, " plain -1"),
		fmt.Sprint(platform.RoleList, " list -1"),
		fmt.Sprint(platform.RoleListItem, "  1"),
		fmt.Sprint(platform.RoleText, " row 2"),
		fmt.Sprint(platform.RoleButton, " Save all -1"),
		fmt.Sprint(platform.RoleButton, " Close -1"))
}

func TestTextIsOnlyKeptForAssistiveTechnology(t *testing.T) {
	m := newMouseTest(func(*mouseTest) Element { return Div().Child(Text("plain")) })
	if got := len(m.w.keys.nodes); got != 1 {
		t.Errorf("%d nodes, want 1", got)
	}
}

func TestAccessibleElementsKeepTheirID(t *testing.T) {
	first := false
	m := newAccessibleTest(func(m *mouseTest) Element {
		d := Div()
		if first {
			d.Child(Div().ID("new").OnClick(m.onClick("new")))
		}
		return d.Child(Div().ID("old").OnClick(m.onClick("old")))
	})
	id := m.w.accessibleNodes()[0].ID
	first = true
	m.draw()
	if nodes := m.w.accessibleNodes(); len(nodes) != 2 || nodes[1].ID != id || nodes[0].ID == id {
		t.Errorf("nodes %v, want the second to have ID %d", nodes, id)
	}
}

func TestAccessibleActions(t *testing.T) {
	var focus FocusHandle
	disabled := false
	m := newAccessibleTest(func(m *mouseTest) Element {
		change := func(name string) func(*Window, *App) {
			return func(*Window, *App) { m.log = append(m.log, name) }
		}
		if focus.id == nil {
			focus = m.w.app.FocusHandle()
		}
		return Div().
			Child(Div().H(Px(10)).TrackFocus(focus).OnClick(m.onClick("press")).Accessible(Accessibility{Disabled: disabled})).
			Child(Div().H(Px(20)).Accessible(Accessibility{Role: RoleSlider, OnIncrement: change("more"), OnDecrement: change("less")}))
	})
	nodes := m.w.accessibleNodes()
	button, slider := nodes[0], nodes[1]
	if !button.Press || !button.Focusable || button.Focused || button.Adjust {
		t.Errorf("button %+v", button)
	}
	if slider.Press || slider.Focusable || !slider.Adjust {
		t.Errorf("slider %+v", slider)
	}
	if want := (platform.Rect{Y: 10, Width: 100, Height: 20}); slider.Bounds != want {
		t.Errorf("bounds %v, want %v", slider.Bounds, want)
	}
	for _, step := range []struct {
		id     uint64
		action platform.AccessibleAction
		want   bool
	}{
		{button.ID, platform.AccessiblePress, true},
		{button.ID, platform.AccessibleIncrement, false},
		{slider.ID, platform.AccessibleIncrement, true},
		{slider.ID, platform.AccessibleDecrement, true},
		{slider.ID, platform.AccessiblePress, false},
		{slider.ID, platform.AccessibleFocus, false},
		{button.ID, platform.AccessibleFocus, true},
		{1, platform.AccessiblePress, false},
	} {
		if got := m.act(step.id, step.action); got != step.want {
			t.Errorf("action %d on %d: %v, want %v", step.action, step.id, got, step.want)
		}
	}
	expectLog(t, m.log, "press", "more", "less")
	m.draw()
	if !m.w.accessibleNodes()[0].Focused {
		t.Error("the button does not have the focus")
	}

	disabled = true
	m.draw()
	if n := m.w.accessibleNodes()[0]; n.Press || !n.Disabled || m.act(n.ID, platform.AccessiblePress) {
		t.Errorf("disabled button %+v can be pressed", n)
	}
}

func TestPromptHidesTheContentFromAssistiveTechnology(t *testing.T) {
	m, _ := promptTest()
	m.w.accessible = true
	m.ask("ask", saveButtons...)
	m.draw()
	var labels []string
	for _, n := range m.w.accessibleNodes() {
		labels = append(labels, n.Label)
	}
	want := []string{"?"}
	for _, b := range saveButtons {
		want = append(want, b.Label)
	}
	if !slices.Equal(labels, want) {
		t.Errorf("labels %q, want %q", labels, want)
	}
}

func TestAccessibleBoundsAreClipped(t *testing.T) {
	m := newAccessibleTest(func(m *mouseTest) Element {
		return Div().H(Px(30)).OverflowHidden().
			Child(Div().ID("same").H(Px(20)).OnClick(m.onClick("a"))).
			Child(Div().ID("same").H(Px(20)).OnClick(m.onClick("b"))).
			Child(Div().H(Px(20)).OnClick(m.onClick("c")))
	})
	nodes := m.w.accessibleNodes()
	if len(nodes) != 2 {
		t.Fatalf("%d nodes, want 2, as two have the same ID", len(nodes))
	}
	if got := nodes[1]; got.Bounds.Height != 20 || got.Visible.Height != 0 {
		t.Errorf("the hidden element has bounds %v and visible %v", got.Bounds, got.Visible)
	}
	if got := nodes[0]; got.Visible != got.Bounds {
		t.Errorf("visible %v, want %v", got.Visible, got.Bounds)
	}
}

func TestAccessibleTextField(t *testing.T) {
	var h FocusHandle
	var e Entity[editor]
	value := ""
	m := newAccessibleTest(func(m *mouseTest) Element {
		if h.id == nil {
			h, e = m.w.app.FocusHandle(), m.w.app.New(func(*Context[editor]) *editor { return &editor{} })
		}
		return Div().Child(Div().TrackFocus(h).Accessible(Accessibility{Label: "Name", Value: value}).
			Child(Div().H(Px(20)).Child(PaintFunc(func(_ *Canvas, bounds Bounds) { HandleInput(m.w, h, bounds, e) }))))
	})
	nodes := m.w.accessibleNodes()
	if len(nodes) != 1 {
		t.Fatalf("%d nodes, want 1", len(nodes))
	}
	n := nodes[0]
	if n.Role != platform.RoleTextField || n.Label != "Name" || n.Value != "text" || n.Input == nil || !n.Focusable || n.Focused {
		t.Errorf("text field %+v", n)
	}
	if want := (platform.Range{Start: 1, End: 2}); n.Selection != want {
		t.Errorf("selection %v, want %v", n.Selection, want)
	}
	if !m.act(n.ID, platform.AccessibleFocus) || !h.IsFocused(m.w) {
		t.Error("the text field did not get the focus")
	}
	value = "hidden"
	m.draw()
	if n := m.w.accessibleNodes()[0]; n.Value != "hidden" || n.Input != nil || n.Role != platform.RoleTextField {
		t.Errorf("text field with its own value %+v", n)
	}
}
