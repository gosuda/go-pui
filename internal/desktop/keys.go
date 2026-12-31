//go:build linux || windows

package desktop

import (
	"fmt"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

var namedKeys = map[sdl.Keycode]string{
	sdl.K_SPACE:     "space",
	sdl.K_TAB:       "tab",
	sdl.K_LEFT_TAB:  "tab", // with Shift
	sdl.K_RETURN:    "enter",
	sdl.K_KP_ENTER:  "enter",
	sdl.K_BACKSPACE: "backspace",
	sdl.K_ESCAPE:    "escape",
	sdl.K_UP:        "up",
	sdl.K_DOWN:      "down",
	sdl.K_LEFT:      "left",
	sdl.K_RIGHT:     "right",
	sdl.K_DELETE:    "delete",
	sdl.K_HOME:      "home",
	sdl.K_END:       "end",
	sdl.K_PAGEUP:    "pageup",
	sdl.K_PAGEDOWN:  "pagedown",
	sdl.K_INSERT:    "insert",
}

// numberPad has what the keys type, and their names without Num Lock.
var numberPad = map[sdl.Keycode][2]string{
	sdl.K_KP_0:        {"0", "insert"},
	sdl.K_KP_1:        {"1", "end"},
	sdl.K_KP_1 + 1:    {"2", "down"},
	sdl.K_KP_1 + 2:    {"3", "pagedown"},
	sdl.K_KP_1 + 3:    {"4", "left"},
	sdl.K_KP_1 + 4:    {"5", ""},
	sdl.K_KP_1 + 5:    {"6", "right"},
	sdl.K_KP_1 + 6:    {"7", "home"},
	sdl.K_KP_1 + 7:    {"8", "up"},
	sdl.K_KP_9:        {"9", "pageup"},
	sdl.K_KP_PERIOD:   {".", "delete"},
	sdl.K_KP_DIVIDE:   {"/", "/"},
	sdl.K_KP_MULTIPLY: {"*", "*"},
	sdl.K_KP_MINUS:    {"-", "-"},
	sdl.K_KP_PLUS:     {"+", "+"},
	sdl.K_KP_EQUALS:   {"=", "="},
}

func newModifiers(m sdl.Keymod) platform.Modifiers {
	return platform.Modifiers{
		Control:  m&sdl.KMOD_CTRL != 0,
		Alt:      m&sdl.KMOD_ALT != 0,
		Shift:    m&sdl.KMOD_SHIFT != 0,
		Platform: m&sdl.KMOD_GUI != 0,
	}
}

// newKeyEvent translates an event. Typed returns what the key types with
// modifiers. It reports false for a key without a name.
func newKeyEvent(native *sdl.KeyboardEvent, typed func(sdl.Keymod) sdl.Keycode) (platform.KeyEvent, bool) {
	e := platform.KeyEvent{Modifiers: newModifiers(native.Mod), Held: native.Repeat}
	if !native.Down {
		e.Kind = platform.KeyUp
	}
	types := !e.Control && !e.Alt && !e.Platform
	key := native.Key
	switch {
	case key >= sdl.K_LCTRL && key <= sdl.K_RGUI, key == sdl.K_MODE, key == sdl.K_CAPSLOCK:
		return platform.KeyEvent{Kind: platform.ModifiersChanged, Modifiers: e.Modifiers, CapsLock: native.Mod&sdl.KMOD_CAPS != 0}, true
	case namedKeys[key] != "":
		e.Key = namedKeys[key]
		switch e.Key {
		case "space":
			e.Char = " "
		case "tab":
			e.Char = "\t"
		case "enter":
			e.Char = "\n"
		}
	case key >= sdl.K_F1 && key <= sdl.K_F12:
		e.Key = fmt.Sprint("f", key-sdl.K_F1+1)
	case key >= sdl.K_F13 && key <= sdl.K_F24:
		e.Key = fmt.Sprint("f", key-sdl.K_F13+13)
	case numberPad[key] != [2]string{}:
		names := numberPad[key]
		if native.Mod&sdl.KMOD_NUM == 0 || e.Shift {
			names[0] = names[1]
		}
		if e.Key = names[0]; len(e.Key) == 1 && types {
			e.Char = e.Key
		}
	default:
		e.Key = character(key)
		if types {
			e.Char = character(typed(native.Mod & (sdl.KMOD_SHIFT | sdl.KMOD_CAPS | sdl.KMOD_MODE | sdl.KMOD_LEVEL5)))
		}
		// Only the letters a to z keep the shift modifier.
		if e.Shift && (key < 'a' || key > 'z') {
			if shifted := character(typed(sdl.KMOD_SHIFT)); shifted != "" {
				e.Key, e.Shift = shifted, false
			}
		}
	}
	return e, e.Key != ""
}

// character returns the character of a key code, or nothing if it has none.
func character(key sdl.Keycode) string {
	if key <= ' ' || key == sdl.K_DELETE || key&(sdl.K_SCANCODE_MASK|sdl.K_EXTENDED_MASK) != 0 {
		return ""
	}
	return string(rune(key))
}

// OnKey sets the function that receives the window's keyboard events. It
// reports whether it handled the event.
func (w *Window) OnKey(fn func(platform.KeyEvent) bool) { w.onKey = fn }

// key handles a key that the input method did not use. If the key types text,
// SDL reports it right after the key.
func (w *Window) key(native *sdl.KeyboardEvent) {
	w.insertLost()
	e, ok := newKeyEvent(native, func(m sdl.Keymod) sdl.Keycode { return native.Scancode.KeyFrom(m, false) })
	if !ok {
		return
	}
	if drag := w.app.drag; drag != nil && drag.cancel != nil {
		if e.Kind == platform.KeyDown {
			w.skipText = true
			if e.Key == "escape" {
				drag.cancel()
			}
		}
		return
	}
	handled := w.onKey != nil && w.onKey(e)
	w.skipText = e.Kind == platform.KeyDown && (handled || e.Platform)
}
