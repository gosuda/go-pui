// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/events.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/platform.rs

package macos

import (
	"strconv"
	"strings"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

// menuBar has the functions given to SetMenus.
type menuBar struct {
	state  func(w *Window, id int) platform.MenuState
	choose func(w *Window, id int)
}

// SetMenus replaces the menu bar. State is asked before an item is shown or
// used, and choose is called when the user picks one. Both get the window that
// has the keyboard, or nil if that is none of the app's, such as a dialog.
func (a *App) SetMenus(menus []platform.Menu, state func(w *Window, id int) platform.MenuState, choose func(w *Window, id int)) {
	a.menus = menuBar{state, choose}
	bar := newMenu("")
	for _, m := range menus {
		menu := a.newSubmenu(m.Name, m.Items)
		item := newMenuItem(m.Name, 0)
		item.Send(sel("setSubmenu:"), menu)
		bar.Send(sel("addItem:"), item)
		if m.Name == "Window" {
			a.native.Send(sel("setWindowsMenu:"), menu) // lists the open windows
		}
	}
	a.native.Send(sel("setMainMenu:"), bar)
}

func newMenu(title string) objc.ID {
	return class("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(title)).Send(sel("autorelease"))
}

func newMenuItem(title string, action objc.SEL) objc.ID {
	return class("NSMenuItem").Send(sel("alloc")).
		Send(sel("initWithTitle:action:keyEquivalent:"), nsString(title), action, nsString("")).
		Send(sel("autorelease"))
}

func (a *App) newSubmenu(title string, items []platform.MenuItem) objc.ID {
	menu := newMenu(title)
	for _, i := range items {
		menu.Send(sel("addItem:"), a.newItem(i))
	}
	return menu
}

func (a *App) newItem(i platform.MenuItem) objc.ID {
	switch {
	case i.Name == "":
		return class("NSMenuItem").Send(sel("separatorItem"))
	case i.Submenu != nil:
		item := newMenuItem(i.Name, 0)
		item.Send(sel("setSubmenu:"), a.newSubmenu(i.Name, i.Submenu))
		return item
	}

	action := "chooseMenuItem:"
	switch i.Edit {
	case platform.EditCut:
		action = "cut:"
	case platform.EditCopy:
		action = "copy:"
	case platform.EditPaste:
		action = "paste:"
	case platform.EditSelectAll:
		action = "selectAll:"
	}
	item := newMenuItem(i.Name, sel(action))
	if i.Edit == platform.EditNone {
		item.Send(sel("setTarget:"), a.delegate)
	} // else a focused text field of the system goes before the delegate
	if objc.Send[bool](item, sel("respondsToSelector:"), sel("setAllowsAutomaticKeyEquivalentLocalization:")) {
		item.Send(sel("setAllowsAutomaticKeyEquivalentLocalization:"), false)
	}
	item.Send(sel("setTag:"), i.ID)
	if i.Checked {
		item.Send(sel("setState:"), 1)
	}
	setShortcut(item, a.menus.state(a.keyWindow(), i.ID))
	return item
}

// keyWindow returns the window that has the keyboard, or nil.
func (a *App) keyWindow() *Window { return a.windows[nativeKeyWindow(a)] }

// nativeKeyWindow is replaced in tests, as no window gets the keyboard while
// the screen is locked.
var nativeKeyWindow = func(a *App) objc.ID { return a.native.Send(sel("keyWindow")) }

func menuMethods() []objc.MethodDef {
	methods := []objc.MethodDef{{Cmd: sel("validateMenuItem:"), Fn: validateMenuItem}}
	for _, name := range []string{"chooseMenuItem:", "cut:", "copy:", "paste:", "selectAll:"} {
		methods = append(methods, objc.MethodDef{Cmd: sel(name), Fn: chooseMenuItem})
	}
	return methods
}

// validateMenuItem reports whether the user can pick an item.
func validateMenuItem(_ objc.ID, _ objc.SEL, item objc.ID) bool {
	a := current
	if a.menus.state == nil {
		return false
	}
	state := a.menus.state(a.keyWindow(), objc.Send[int](item, sel("tag")))
	setShortcut(item, state)
	return state.Enabled
}

func chooseMenuItem(_ objc.ID, _ objc.SEL, item objc.ID) {
	a := current
	if a.menus.choose == nil {
		return
	}
	w := a.keyWindow()
	// The menu bar gets a shortcut only if the window did not use it. The
	// window has run the action then, so do not run it again.
	if w != nil && w.lastEquivalent != nil {
		event := a.native.Send(sel("currentEvent"))
		if event != 0 && objc.Send[uint](event, sel("type")) == eventKeyDown && newKeyEvent(event) == *w.lastEquivalent {
			return
		}
	}
	a.menus.choose(w, objc.Send[int](item, sel("tag")))
}

func setShortcut(item objc.ID, state platform.MenuState) {
	key, m := menuKey(state.Key), state.Modifiers
	var mask uint
	if m.Function { // a menu cannot tell it from the plain key
		key, m = "", platform.Modifiers{}
	}
	for flag, on := range map[uint]bool{
		modifierShift: m.Shift, modifierControl: m.Control, modifierOption: m.Alt, modifierCommand: m.Platform,
	} {
		if on {
			mask |= flag
		}
	}
	if goString(item.Send(sel("keyEquivalent"))) != key || objc.Send[uint](item, sel("keyEquivalentModifierMask")) != mask {
		item.Send(sel("setKeyEquivalent:"), nsString(key))
		item.Send(sel("setKeyEquivalentModifierMask:"), mask)
	}
}

// menuKey returns the key equivalent for the name of a key.
func menuKey(name string) string {
	switch name {
	case "tab":
		return "\t"
	case "enter":
		return "\r"
	case "backspace": // events have other characters for these two
		return "\b"
	case "delete":
		return "\x7f"
	}
	for r, n := range namedKeys {
		if n == name {
			return string(r)
		}
	}
	if number, ok := strings.CutPrefix(name, "f"); ok {
		if n, err := strconv.Atoi(number); err == nil && n >= 1 && n <= functionKeyF35-functionKeyF1+1 {
			return string(rune(functionKeyF1 + n - 1))
		}
	}
	return name
}
