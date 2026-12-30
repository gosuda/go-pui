// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/platform/app_menu.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/key_dispatch.rs

package gui

import (
	"reflect"
	"slices"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/system"
)

// Menu is a menu of the menu bar.
type Menu struct {
	// Name is the title. macOS shows the name of the app instead for the first
	// menu, and lists the open windows in one named "Window".
	Name  string
	Items []MenuItem
}

// MenuItem is an item of a Menu. The zero value is a line between other items.
type MenuItem struct {
	Name string
	// Action is sent to the focused element and those around it, and then to
	// App.OnAction, as by a key binding. The item shows the keys bound to an
	// equal action, and is disabled while no function handles the action.
	Action any
	// Edit also makes the item work in the text fields of the system's dialogs.
	Edit EditCommand
	// Checked shows a check mark. Call SetMenus again to change it.
	Checked bool
	// Disabled turns the item off even if a function handles the action.
	Disabled bool
	// Items makes the item open a submenu. The fields above except Name are
	// then not used.
	Items []MenuItem
}

// EditCommand is a command that text fields of the system know.
type EditCommand int

const (
	EditNone EditCommand = iota
	EditCut
	EditCopy
	EditPaste
	EditSelectAll
)

// SetMenus replaces the menu bar of macOS. Other systems have none for the
// whole app, so there it does nothing.
func (cx *App) SetMenus(menus ...Menu) {
	bar := newMenuBar(menus)
	cx.native.SetMenus(bar.menus, func(w *system.Window, id int) platform.MenuState {
		return bar.state(cx, cx.windows[w], id)
	}, func(w *system.Window, id int) {
		cx.update(func() { bar.choose(cx, cx.windows[w], id) })
	})
}

// menuBar has the items that run actions. Their IDs are indexes of items.
type menuBar struct {
	menus []platform.Menu
	items []MenuItem
}

func newMenuBar(menus []Menu) *menuBar {
	b := &menuBar{}
	for _, m := range menus {
		b.menus = append(b.menus, platform.Menu{Name: m.Name, Items: b.add(m.Items)})
	}
	return b
}

func (b *menuBar) add(items []MenuItem) []platform.MenuItem {
	added := make([]platform.MenuItem, 0, len(items))
	for _, i := range items {
		item := platform.MenuItem{Name: i.Name}
		switch {
		case i.Items != nil:
			item.Submenu = b.add(i.Items)
		case i.Name != "":
			item.ID, item.Edit, item.Checked = len(b.items), platform.EditCommand(i.Edit), i.Checked
			b.items = append(b.items, i)
		}
		added = append(added, item)
	}
	return added
}

// state describes an item while w has the keyboard, which can be nil.
func (b *menuBar) state(cx *App, w *Window, id int) platform.MenuState {
	if id < 0 || id >= len(b.items) { // of an earlier menu bar
		return platform.MenuState{}
	}
	item := b.items[id]
	state := platform.MenuState{Enabled: !item.Disabled && cx.handlesAction(item.Action, w)}
	var contexts []keyContext
	if w != nil {
		contexts = w.keyContexts()
	}
	if k, ok := cx.keymap.shortcut(item.Action, contexts); ok {
		state.Key, state.Modifiers = k.key, platform.Modifiers(k.modifiers)
	}
	return state
}

func (b *menuBar) choose(cx *App, w *Window, id int) {
	if id < 0 || id >= len(b.items) {
		return
	}
	if w == nil {
		cx.stopped = false
		cx.runAction(b.items[id].Action, nil)
		return
	}
	w.keys.clearPending()
	w.runAction(b.items[id].Action)
}

// handlesAction reports whether a function gets action while w has the
// keyboard, which can be nil.
func (cx *App) handlesAction(action any, w *Window) bool {
	handles := func(l actionListener) bool { return l.handles(action) }
	if w != nil && slices.ContainsFunc(w.keys.path(), func(i *interactivity) bool { return slices.ContainsFunc(i.action, handles) }) {
		return true
	}
	return slices.ContainsFunc(cx.actions, handles)
}

// shortcut returns the single key that runs action in contexts. If there are
// several, it is the one added last.
func (m keymap) shortcut(action any, contexts []keyContext) (keystroke, bool) {
	for i := range slices.Backward(m) {
		b := &m[i]
		if len(b.keys) != 1 || b.action == nil || !reflect.DeepEqual(b.action, action) {
			continue
		}
		// The context may not match, or another binding can take the key.
		if actions, _ := m.match(b.keys, contexts); len(actions) > 0 && reflect.DeepEqual(actions[0], action) {
			return b.keys[0], true
		}
	}
	return keystroke{}, false
}
