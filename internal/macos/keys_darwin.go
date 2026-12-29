// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/events.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// KeyKind says what a KeyEvent reports.
type KeyKind int

const (
	KeyDown KeyKind = iota
	KeyUp
	ModifiersChanged // only Modifiers and CapsLock are set
)

// KeyEvent is a keyboard event in a window.
type KeyEvent struct {
	Kind KeyKind
	Modifiers
	Key      string // the key's name, or what it types without modifiers
	Char     string // what the key types, or empty
	Held     bool   // a repeat of a key that is held down
	CapsLock bool
}

const (
	eventKeyUp        = 11
	eventFlagsChanged = 12

	modifierCapsLock = 1 << 16

	functionKeyFirst = 0xf700
	functionKeyF1    = 0xf704
	functionKeyF35   = 0xf726
	functionKeyLast  = 0xf747
)

var namedKeys = map[rune]string{
	' ':    "space",
	'\t':   "tab",
	0x19:   "tab", // with Shift
	'\r':   "enter",
	0x03:   "enter", // on the number pad
	0x7f:   "backspace",
	0x1b:   "escape",
	0xf700: "up",
	0xf701: "down",
	0xf702: "left",
	0xf703: "right",
	0xf728: "delete",
	0xf729: "home",
	0xf72b: "end",
	0xf72c: "pageup",
	0xf72d: "pagedown",
	0xf746: "insert", // AppKit reports Help
}

func newKeyEvent(native objc.ID) KeyEvent {
	flags := objc.Send[uint](native, sel("modifierFlags"))
	e := KeyEvent{Modifiers: newModifiers(flags)}
	switch objc.Send[uint](native, sel("type")) {
	case eventFlagsChanged:
		e.Kind = ModifiersChanged
		e.CapsLock = flags&modifierCapsLock != 0
		return e
	case eventKeyUp:
		e.Kind = KeyUp
	default:
		e.Held = objc.Send[bool](native, sel("isARepeat"))
	}

	characters := objc.Send[string](native.Send(sel("charactersIgnoringModifiers")), sel("UTF8String"))
	first, _ := utf8.DecodeRuneInString(characters)
	if first >= functionKeyFirst && first <= functionKeyLast {
		e.Function = false // AppKit sets it for every arrow and function key
	}
	switch name := namedKeys[first]; {
	case characters != "" && name != "":
		e.Key = name
		switch first {
		case ' ', '\t':
			e.Char = string(first)
		case '\r', 0x03:
			e.Char = "\n"
		}
	case first >= functionKeyF1 && first <= functionKeyF35:
		e.Key = fmt.Sprint("f", first-functionKeyF1+1)
	default:
		code := objc.Send[uint16](native, sel("keyCode"))
		e.translate(func(modifiers uint32) string { return keyboard.translate(code, modifiers) }, keyboard.commandLayout())
	}
	return e
}

// Modifiers of UCKeyTranslate.
const (
	layoutCommand = 1
	layoutShift   = 2
	layoutOption  = 8
)

// translate sets Key and Char from the keyboard layout. Typed returns what the
// key types with modifiers. CommandLayout is set if shortcuts use the
// characters that the key types with Command.
//
// Layouts that behave in different ways:
//
//	                 key  none  cmd    cmd-shift
//	Armenian         s    ս     cmd-s  cmd-shift-s  not ASCII, so the command layout is used
//	Dvorak+QWERTY    s    o     cmd-s  cmd-shift-s  command changes the layout
//	Ukrainian+QWERTY s    с     cmd-s  cmd-shift-s  macOS reports cmd-s for both
//	Czech            7    ý     cmd-ý  cmd-7        numbers need shift
//	Norwegian        7    7     cmd-7  cmd-/        macOS reports cmd-7 for both
//	Russian          7    7     cmd-7  cmd-&        shift-7 types a period without command
//	German QWERTZ    ;    ö     cmd-ö  cmd-Ö        only a to z keep the shift modifier
func (e *KeyEvent) translate(typed func(modifiers uint32) string, commandLayout bool) {
	plain, shifted := typed(0), typed(layoutShift)
	if e.Platform || commandLayout {
		command, both := typed(layoutCommand), typed(layoutCommand|layoutShift)
		if both != command {
			shifted = both
		} else if upper := asciiUpper(command); upper != command {
			shifted = upper
		}
		plain = command
	}
	if !e.Control && !e.Platform && !e.Function {
		var modifiers uint32
		if e.Shift {
			modifiers |= layoutShift
		}
		if e.Alt {
			modifiers |= layoutOption
		}
		e.Char = typed(modifiers)
	}
	e.Key = plain
	if e.Shift && strings.ContainsFunc(plain, func(r rune) bool { return r < 'a' || r > 'z' }) {
		e.Key, e.Shift = shifted, false
	}
}

func asciiUpper(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		return r
	}, s)
}

func isASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII })
}

// keyboardLayout reads the user's keyboard layout and input method.
type keyboardLayout struct {
	copyLayout func() objc.ID
	copySource func() objc.ID
	property   func(source, key objc.ID) objc.ID
	kind       func() uint8
	keyFunc    func(layout uintptr, code, action uint16, modifiers, kind, options uint32,
		deadKeys *uint32, capacity uint, length *uint, buffer *uint16) int32

	layoutData, sourceType, asciiCapable, inputMode objc.ID // constants
}

var keyboard keyboardLayout

func (k *keyboardLayout) load() error {
	carbon, err := purego.Dlopen("/System/Library/Frameworks/Carbon.framework/Carbon", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
	if err != nil {
		return fmt.Errorf("load Carbon: %w", err)
	}
	for name, fn := range map[string]any{
		"TISCopyCurrentKeyboardLayoutInputSource": &k.copyLayout,
		"TISCopyCurrentKeyboardInputSource":       &k.copySource,
		"TISGetInputSourceProperty":               &k.property,
		"LMGetKbdType":                            &k.kind,
		"UCKeyTranslate":                          &k.keyFunc,
	} {
		purego.RegisterLibFunc(fn, carbon, name)
	}
	for name, value := range map[string]*objc.ID{
		"kTISPropertyUnicodeKeyLayoutData":      &k.layoutData,
		"kTISPropertyInputSourceType":           &k.sourceType,
		"kTISPropertyInputSourceIsASCIICapable": &k.asciiCapable,
		"kTISTypeKeyboardInputMode":             &k.inputMode,
	} {
		address, err := purego.Dlsym(carbon, name)
		if err != nil {
			return fmt.Errorf("load Carbon: %w", err)
		}
		*value = **(**objc.ID)(unsafe.Pointer(&address))
	}
	return nil
}

// translate returns what a key types with modifiers. A dead key returns its accent.
func (k *keyboardLayout) translate(code uint16, modifiers uint32) string {
	const spaceKey = 49
	source := k.copyLayout()
	if source == 0 {
		return ""
	}
	defer source.Send(sel("release"))
	data := k.property(source, k.layoutData)
	if data == 0 {
		return ""
	}
	layout := objc.Send[uintptr](data, sel("bytes"))
	var deadKeys uint32
	var length uint
	var buffer [4]uint16
	press := func(code uint16) {
		k.keyFunc(layout, code, 0, modifiers, uint32(k.kind()), 0, &deadKeys, uint(len(buffer)), &length, &buffer[0])
	}
	press(code)
	if deadKeys != 0 {
		press(spaceKey)
	}
	return string(utf16.Decode(buffer[:min(length, uint(len(buffer)))]))
}

// commandLayout reports whether the layout types ASCII only with Command.
func (k *keyboardLayout) commandLayout() bool {
	return !isASCII(k.translate(0, 0)) && isASCII(k.translate(0, layoutCommand))
}

// composes reports whether the input source is an input method, such as the
// Korean one, and not a plain keyboard layout.
func (k *keyboardLayout) composes() bool {
	source := k.copySource()
	if source == 0 {
		return false
	}
	defer source.Send(sel("release"))
	kind, ascii := k.property(source, k.sourceType), k.property(source, k.asciiCapable)
	return kind != 0 && objc.Send[bool](kind, sel("isEqual:"), k.inputMode) &&
		!(ascii != 0 && objc.Send[bool](ascii, sel("boolValue")))
}

// OnKey sets the function that receives the window's keyboard events. It
// reports whether it handled the event.
func (w *Window) OnKey(fn func(KeyEvent) bool) { w.onKey = fn }

func (w *Window) sendKey(e KeyEvent) bool { return w.onKey != nil && w.onKey(e) }

func acceptsFirstResponder(_ objc.ID, _ objc.SEL) bool { return true }

func keyDown(view objc.ID, _ objc.SEL, native objc.ID) { handleKeyDown(view, native, false) }

// performKeyEquivalent gets shortcuts before the menu bar does.
func performKeyEquivalent(view objc.ID, _ objc.SEL, native objc.ID) bool {
	return handleKeyDown(view, native, true)
}

// keyChanged handles keyUp: and flagsChanged:.
func keyChanged(view objc.ID, _ objc.SEL, native objc.ID) {
	if w := current.views[view]; w != nil {
		w.sendKey(newKeyEvent(native))
	}
}

func handleKeyDown(view, native objc.ID, equivalent bool) bool {
	w := current.views[view]
	if w == nil {
		return false
	}
	e := newKeyEvent(native)
	if e.Kind != KeyDown {
		return false
	}
	// AppKit sends an unhandled key equivalent again as a key down event.
	last := w.lastEquivalent
	w.lastEquivalent = nil
	if equivalent {
		w.lastEquivalent = &e
	} else if last != nil && *last == e {
		return false
	}

	if w.inputMethodFirst(e) {
		// The input method calls doCommandBySelector: for keys it does not use.
		w.command, w.commandHandled = &e, nil
		handled := w.interpret(native)
		w.command = nil
		if w.commandHandled != nil {
			return *w.commandHandled
		}
		return handled || w.sendKey(e)
	}
	if w.sendKey(e) || w.native == 0 { // the callback can close the window
		return true
	}
	// Shortcuts of macOS, like cmd-`, only work if the input method does not get them.
	if equivalent && e.Modifiers != (Modifiers{Function: true}) {
		return false
	}
	return w.interpret(native)
}

// inputMethodFirst reports whether the input method gets a key before the app.
func (w *Window) inputMethodFirst(e KeyEvent) bool {
	if w.input != nil {
		if _, composing := w.input.MarkedRange(); composing {
			return true
		}
	}
	if e.Control || e.Function || e.Platform {
		return false // it could take shortcuts like cmd-` for a dead key
	}
	if e.Char == "" {
		return true // arrows and escape can control a candidate menu
	}
	return !strings.ContainsFunc(e.Char, unicode.IsControl) &&
		w.input != nil && w.input.AcceptsText(e) && keyboard.composes()
}

// interpret passes a key to the input method, which calls the methods in
// input_darwin.go.
func (w *Window) interpret(native objc.ID) bool {
	context := w.view.Send(sel("inputContext"))
	return context != 0 && objc.Send[bool](context, sel("handleEvent:"), native)
}
