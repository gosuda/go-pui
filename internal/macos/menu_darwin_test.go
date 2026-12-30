package macos

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

func TestMenuKey(t *testing.T) {
	for name, want := range map[string]string{
		"s": "s", "?": "?", "f": "f", "tab": "\t", "enter": "\r", "backspace": "\b", "delete": "\x7f",
		"escape": "\x1b", "space": " ", "up": "\uf700", "f1": "\uf704", "f35": "\uf726", "f36": "f36", "": "",
	} {
		if got := menuKey(name); got != want {
			t.Errorf("menuKey(%q) = %q, want %q", name, got, want)
		}
	}
}

func init() {
	scenarios["the menu bar runs actions"] = func() error {
		return Run(func(a *App) error {
			w, err := openWindow(a, "menus", 300, 200)
			if err != nil {
				return err
			}
			defer a.Quit()
			key := w.native
			nativeKeyWindow = func(*App) objc.ID { return key }

			const (
				save = iota
				copyText
				off
			)
			states := map[int]platform.MenuState{
				save:     {Enabled: true, Key: "s", Modifiers: platform.Modifiers{Platform: true, Shift: true}},
				copyText: {Enabled: true, Key: "c", Modifiers: platform.Modifiers{Platform: true}},
				off:      {Key: "f5", Modifiers: platform.Modifiers{Control: true, Alt: true}},
			}
			var chosen []int
			var from *Window
			a.SetMenus([]platform.Menu{
				{Name: "App"},
				{Name: "File", Items: []platform.MenuItem{
					{Name: "저장", ID: save, Checked: true},
					{},
					{Name: "More", Submenu: []platform.MenuItem{
						{Name: "Copy", ID: copyText, Edit: platform.EditCopy},
						{Name: "Off", ID: off},
					}},
				}},
				{Name: "Window"},
			}, func(w *Window, id int) platform.MenuState {
				from = w
				return states[id]
			}, func(w *Window, id int) {
				from = w
				chosen = append(chosen, id)
			})

			at := func(menu objc.ID, i int) objc.ID { return menu.Send(sel("itemAtIndex:"), i) }
			bar := a.native.Send(sel("mainMenu"))
			if n := objc.Send[int](bar, sel("numberOfItems")); n != 3 {
				return fmt.Errorf("the menu bar has %d menus", n)
			}
			file := at(bar, 1).Send(sel("submenu"))
			more := at(file, 2).Send(sel("submenu"))
			if a.native.Send(sel("windowsMenu")) != at(bar, 2).Send(sel("submenu")) {
				return errors.New("the menu named Window does not list the windows")
			}
			if title := goString(at(file, 0).Send(sel("title"))); title != "저장" || objc.Send[int](at(file, 0), sel("state")) != 1 {
				return fmt.Errorf("the first item is %q or has no check mark", title)
			}
			if !objc.Send[bool](at(file, 1), sel("isSeparatorItem")) {
				return errors.New("an item without a name is no separator")
			}

			check := func(item objc.ID, enabled bool, key string, mask uint) error {
				item.Send(sel("menu")).Send(sel("update"))
				gotKey, gotMask := goString(item.Send(sel("keyEquivalent"))), objc.Send[uint](item, sel("keyEquivalentModifierMask"))
				if got := objc.Send[bool](item, sel("isEnabled")); got != enabled || gotKey != key || gotMask != mask {
					return fmt.Errorf("%s: enabled %v, key %q, modifiers %#x", goString(item.Send(sel("title"))), got, gotKey, gotMask)
				}
				return nil
			}
			if err := errors.Join(
				check(at(file, 0), true, "s", modifierCommand|modifierShift),
				check(at(more, 0), true, "c", modifierCommand),
				check(at(more, 1), false, "\uf708", modifierControl|modifierOption),
			); err != nil {
				return err
			}
			states[save] = platform.MenuState{Key: "d", Modifiers: platform.Modifiers{Platform: true}}
			if err := check(at(file, 0), false, "d", modifierCommand); err != nil {
				return fmt.Errorf("after a change: %w", err)
			}
			states[save] = platform.MenuState{Enabled: true}
			if err := check(at(file, 0), true, "", 0); err != nil {
				return fmt.Errorf("without a key: %w", err)
			}

			states[save] = platform.MenuState{Enabled: true, Key: "e", Modifiers: platform.Modifiers{Platform: true, Function: true}}
			if err := check(at(file, 0), true, "", 0); err != nil {
				return fmt.Errorf("with the fn key: %w", err)
			}
			if at(file, 0).Send(sel("target")) != a.delegate {
				return errors.New("an item does not go to the app")
			}
			if objc.Send[objc.SEL](at(more, 0), sel("action")) != sel("copy:") || at(more, 0).Send(sel("target")) != 0 {
				return errors.New("Copy does not go to text fields of the system")
			}

			// The window gets a shortcut first. If it returns the key, the menu
			// bar must not run the action a second time.
			states[save] = platform.MenuState{Enabled: true, Key: "s", Modifiers: platform.Modifiers{Platform: true}}
			file.Send(sel("update"))
			a.native.Send(sel("postEvent:atStart:"), newNativeKey(w, eventKeyDown, modifierCommand, "s", false, 1), true)
			event := a.native.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"),
				uint(1<<eventKeyDown), objc.ID(0), nsString("kCFRunLoopDefaultMode"), true)
			if event == 0 || a.native.Send(sel("currentEvent")) != event {
				return errors.New("the key is not the current event")
			}
			shortcut := func() { bar.Send(sel("performKeyEquivalent:"), event) }
			shortcut()
			if !slices.Equal(chosen, []int{save}) {
				return fmt.Errorf("a shortcut only the menu bar got chose %v", chosen)
			}
			w.view.Send(sel("performKeyEquivalent:"), event)
			shortcut()
			if !slices.Equal(chosen, []int{save}) {
				return fmt.Errorf("a shortcut the window got first chose %v", chosen)
			}
			w.lastEquivalent, chosen = nil, nil

			file.Send(sel("performActionForItemAtIndex:"), 0)
			if !slices.Equal(chosen, []int{save}) || from != w {
				return fmt.Errorf("chose %v from %p", chosen, from)
			}
			key = 0
			more.Send(sel("performActionForItemAtIndex:"), 0)
			if !slices.Equal(chosen, []int{save, copyText}) || from != nil {
				return fmt.Errorf("without a window: chose %v from %p", chosen, from)
			}

			a.SetMenus(nil, func(*Window, int) platform.MenuState { return platform.MenuState{} }, func(*Window, int) {})
			if n := objc.Send[int](a.native.Send(sel("mainMenu")), sel("numberOfItems")); n != 0 {
				return fmt.Errorf("%d menus are left", n)
			}
			return nil
		})
	}
}
