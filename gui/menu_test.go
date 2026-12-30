package gui

import (
	"reflect"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

func TestMenuBarItems(t *testing.T) {
	b := newMenuBar([]Menu{
		{Name: "App", Items: []MenuItem{{Name: "Quit", Action: quit{}}}},
		{Name: "File", Items: []MenuItem{
			{Name: "Save", Action: save{}, Checked: true},
			{},
			{Name: "More", Items: []MenuItem{{Name: "Copy", Action: 1, Edit: EditCopy}}},
			{Name: "Empty", Items: []MenuItem{}},
		}},
	})
	want := []platform.Menu{
		{Name: "App", Items: []platform.MenuItem{{Name: "Quit", ID: 0}}},
		{Name: "File", Items: []platform.MenuItem{
			{Name: "Save", ID: 1, Checked: true},
			{},
			{Name: "More", Submenu: []platform.MenuItem{{Name: "Copy", ID: 2, Edit: platform.EditCopy}}},
			{Name: "Empty", Submenu: []platform.MenuItem{}},
		}},
	}
	if !reflect.DeepEqual(b.menus, want) {
		t.Errorf("got %+v, want %+v", b.menus, want)
	}
	for id, action := range []any{quit{}, save{}, 1} {
		if b.items[id].Action != action {
			t.Errorf("item %d runs %v, want %v", id, b.items[id].Action, action)
		}
	}
}

func TestMenuItemsFollowTheFocus(t *testing.T) {
	h := newHandles(1)[0]
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().Child(Div().TrackFocus(h).KeyContext("Editor").
			OnAction(func(a save, _ *Window, _ *App) { m.log = append(m.log, "save") }))
	})
	cx := m.w.app
	cx.OnAction(func(_ quit, w *Window, _ *App) {
		if w == nil {
			m.log = append(m.log, "quit without a window")
		} else {
			m.log = append(m.log, "quit")
		}
	})
	m.bind(t,
		KeyBinding{Keys: "cmd-s", Action: save{}, Context: "Editor"},
		KeyBinding{Keys: "cmd-q", Action: quit{}})
	b := newMenuBar([]Menu{{Items: []MenuItem{
		{Name: "Save", Action: save{}},
		{Name: "Quit", Action: quit{}},
		{Name: "Off", Action: quit{}, Disabled: true},
		{Name: "Nothing"},
	}}})
	cmd := platform.Modifiers{Platform: true}
	expect := func(w *Window, want ...platform.MenuState) {
		t.Helper()
		for id, state := range want {
			if got := b.state(cx, w, id); got != state {
				t.Errorf("item %d is %+v, want %+v", id, got, state)
			}
		}
	}
	quitState := platform.MenuState{Enabled: true, Key: "q", Modifiers: cmd}
	off := platform.MenuState{Key: "q", Modifiers: cmd}

	expect(nil, platform.MenuState{}, quitState, off, platform.MenuState{})
	expect(m.w, platform.MenuState{}, quitState, off, platform.MenuState{})
	m.w.Focus(h)
	m.draw()
	expect(m.w, platform.MenuState{Enabled: true, Key: "s", Modifiers: cmd}, quitState, off, platform.MenuState{})
	for _, id := range []int{-1, 4} {
		if got := b.state(cx, m.w, id); got != (platform.MenuState{}) {
			t.Errorf("unknown item %d is %+v", id, got)
		}
		b.choose(cx, m.w, id)
	}

	cx.update(func() {
		b.choose(cx, m.w, 0)
		b.choose(cx, m.w, 1)
		b.choose(cx, nil, 0)
		b.choose(cx, nil, 1)
	})
	expectLog(t, m.log, "save", "quit", "quit without a window")
}

func TestMenuShortcut(t *testing.T) {
	for _, test := range []struct {
		name     string
		bindings []KeyBinding
		want     string
	}{
		{"none", nil, ""},
		{"the last one", []KeyBinding{{Keys: "f1", Action: save{}}, {Keys: "f2", Action: save{}}}, "f2"},
		{"equal actions only", []KeyBinding{{Keys: "f1", Action: save{}}, {Keys: "f2", Action: save{true}}}, "f1"},
		{"single keys only", []KeyBinding{{Keys: "f1", Action: save{}}, {Keys: "f2 f3", Action: save{}}}, "f1"},
		{"taken by another action", []KeyBinding{{Keys: "f1", Action: save{}}, {Keys: "f2", Action: save{}}, {Keys: "f2", Action: quit{}}}, "f1"},
		{"turned off", []KeyBinding{{Keys: "f1", Action: save{}}, {Keys: "f1"}}, ""},
		{"another context", []KeyBinding{{Keys: "f1", Action: save{}}, {Keys: "f2", Action: save{}, Context: "List"}}, "f1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cx := &App{}
			if err := cx.BindKeys(test.bindings...); err != nil {
				t.Fatal(err)
			}
			k, ok := cx.keymap.shortcut(save{}, []keyContext{parseKeyContext("Editor")})
			if k.key != test.want || ok != (test.want != "") {
				t.Errorf("got %q, %v, want %q", k.key, ok, test.want)
			}
		})
	}
}

func TestMenuActionStartsAfresh(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element { return Div() })
	cx := m.w.app
	cx.OnAction(func(_ quit, w *Window, cx *App) {
		m.log = append(m.log, "first")
	})
	cx.OnAction(func(_ quit, w *Window, cx *App) {
		m.log = append(m.log, "last")
		cx.Propagate()
		if w != nil {
			w.closed = true
		}
	})
	cx.OnAction(func(save, *Window, *App) {})
	m.bind(t, KeyBinding{Keys: "a b", Action: save{}})
	b := newMenuBar([]Menu{{Items: []MenuItem{{Name: "Quit", Action: quit{}}}}})

	m.typeKeys("a")
	if len(m.w.keys.pending.keys) != 1 {
		t.Fatal("the key does not wait for the next one")
	}
	cx.stopped = true // by an earlier event
	b.choose(cx, nil, 0)
	expectLog(t, m.log, "last", "first")
	m.log = nil
	b.choose(cx, m.w, 0)
	expectLog(t, m.log, "last") // which closed the window
	if len(m.w.keys.pending.keys) != 0 {
		t.Error("a key still waits after a menu item was chosen")
	}
}
