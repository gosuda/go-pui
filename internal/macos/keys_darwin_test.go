package macos

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

func TestTranslate(t *testing.T) {
	// What a key types: alone, with shift, with command, and with both.
	type layout [4]string
	var (
		us        = layout{"s", "S", "s", "s"}
		armenian  = layout{"ս", "Ս", "s", "S"}
		dvorak    = layout{"o", "O", "s", "S"}
		czech     = layout{"ý", "7", "ý", "7"}
		norwegian = layout{"7", "/", "7", "/"}
		german    = layout{"ö", "Ö", "ö", "Ö"}
	)
	shift, command := platform.Modifiers{Shift: true}, platform.Modifiers{Platform: true}
	both := platform.Modifiers{Shift: true, Platform: true}
	tests := []struct {
		name          string
		layout        layout
		commandLayout bool
		held          platform.Modifiers
		key, char     string
		want          platform.Modifiers
	}{
		{"letter", us, false, platform.Modifiers{}, "s", "s", platform.Modifiers{}},
		{"shifted letter", us, false, shift, "s", "S", shift},
		{"control has no char", us, false, platform.Modifiers{Control: true}, "s", "", platform.Modifiers{Control: true}},
		{"function has no char", us, false, platform.Modifiers{Function: true}, "s", "", platform.Modifiers{Function: true}},
		{"command", us, false, command, "s", "", command},
		{"command shift", us, false, both, "s", "", both},
		{"armenian", armenian, true, platform.Modifiers{}, "s", "ս", platform.Modifiers{}},
		{"armenian command", armenian, true, command, "s", "", command},
		{"dvorak", dvorak, false, platform.Modifiers{}, "o", "o", platform.Modifiers{}},
		{"dvorak command", dvorak, false, command, "s", "", command},
		{"czech command", czech, false, command, "ý", "", command},
		{"czech command shift", czech, false, both, "7", "", command},
		{"norwegian shift", norwegian, false, shift, "/", "/", platform.Modifiers{}},
		{"norwegian command shift", norwegian, false, both, "/", "", command},
		{"german command shift", german, false, both, "Ö", "", command},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := platform.KeyEvent{Modifiers: test.held}
			translateKey(&e, func(modifiers uint32) string {
				i := 0
				if modifiers&layoutShift != 0 {
					i |= 1
				}
				if modifiers&layoutCommand != 0 {
					i |= 2
				}
				return test.layout[i]
			}, test.commandLayout)
			if want := (platform.KeyEvent{Modifiers: test.want, Key: test.key, Char: test.char}); e != want {
				t.Errorf("got %+v, want %+v", e, want)
			}
		})
	}
}

func TestNSRange(t *testing.T) {
	if r := newNSRange(platform.Range{Start: 2, End: 5}, true); r != (nsRange{2, 3}) || *r.toRange() != (platform.Range{Start: 2, End: 5}) {
		t.Errorf("got %v", r)
	}
	if r := newNSRange(platform.Range{}, false); r.toRange() != nil {
		t.Errorf("missing range became %v", r.toRange())
	}
}

func TestInputMethodFirst(t *testing.T) {
	composing := &fakeInput{marked: &platform.Range{Start: 0, End: 1}}
	for _, tt := range []struct {
		name  string
		input platform.InputHandler
		e     platform.KeyEvent
		want  bool
	}{
		{"arrow", nil, platform.KeyEvent{Key: "left"}, true},
		{"shortcut", &fakeInput{}, platform.KeyEvent{Key: "`", Modifiers: platform.Modifiers{Platform: true}}, false},
		{"control", &fakeInput{}, platform.KeyEvent{Key: "a", Modifiers: platform.Modifiers{Control: true}}, false},
		{"shortcut while composing", composing, platform.KeyEvent{Key: "a", Modifiers: platform.Modifiers{Platform: true}}, true},
		{"enter", &fakeInput{}, platform.KeyEvent{Key: "enter", Char: "\n"}, false},
		{"enter while composing", composing, platform.KeyEvent{Key: "enter", Char: "\n"}, true},
		{"text without a field", nil, platform.KeyEvent{Key: "a", Char: "a"}, false},
	} {
		if got := (&Window{input: tt.input}).inputMethodFirst(tt.e); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// fakeInput records the calls of the input method.
type fakeInput struct {
	marked *platform.Range
	log    []string
}

func (f *fakeInput) add(format string, args ...any) {
	f.log = append(f.log, fmt.Sprintf(format, args...))
}

func (f *fakeInput) AcceptsText(platform.KeyEvent) bool { return true }
func (f *fakeInput) SelectedRange() (platform.Range, bool) {
	return platform.Range{Start: 1, End: 3}, true
}
func (f *fakeInput) MarkedRange() (platform.Range, bool) {
	if f.marked == nil {
		return platform.Range{}, false
	}
	return *f.marked, true
}
func (f *fakeInput) Text(r platform.Range) (string, platform.Range, bool) {
	return "한", platform.Range{Start: r.Start, End: r.Start + 1}, true
}
func (f *fakeInput) Replace(r *platform.Range, text string) {
	f.add("replace %v %s", r, text)
	f.marked = nil
}
func (f *fakeInput) Mark(r *platform.Range, text string, selected *platform.Range) {
	f.add("mark %v %s %v", r, text, selected)
	f.marked = &platform.Range{Start: 0, End: 1}
}
func (f *fakeInput) Unmark() {
	f.add("unmark")
	f.marked = nil
}
func (f *fakeInput) Bounds(platform.Range) (x, y, width, height float64, ok bool) {
	return 10, 20, 30, 40, true
}
func (f *fakeInput) IndexAt(x, y float64) (int, bool) {
	f.add("index %v %v", x, y)
	return 7, true
}

func newNativeKey(w *Window, kind, flags uint, characters string, repeat bool, code uint16) objc.ID {
	return class("NSEvent").Send(
		sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
		kind, point{}, flags, float64(0), objc.Send[int](w.native, sel("windowNumber")), objc.ID(0),
		nsString(characters), nsString(characters), repeat, code)
}

func init() {
	scenarios["keys reach the window"] = func() error {
		const down = 10
		var got []platform.KeyEvent
		err := Run(func(app *App) error {
			w, err := openWindow(app, "keys", 300, 200)
			if err != nil {
				return err
			}
			if objc.Send[objc.ID](w.native, sel("firstResponder")) != w.view {
				return errors.New("the view is not the first responder")
			}
			w.OnKey(func(e platform.KeyEvent) bool { got = append(got, e); return true })
			w.view.Send(sel("keyDown:"), newNativeKey(w, down, modifierFunction, "\uf700", true, 126))
			w.view.Send(sel("keyDown:"), newNativeKey(w, down, modifierShift, "\x19", false, 48))
			w.view.Send(sel("keyDown:"), newNativeKey(w, down, 0, "\r", false, 36))
			w.view.Send(sel("keyDown:"), newNativeKey(w, down, modifierFunction, "\uf70f", false, 111))
			w.view.Send(sel("keyUp:"), newNativeKey(w, eventKeyUp, 0, " ", false, 49))
			if !objc.Send[bool](w.view, sel("performKeyEquivalent:"), newNativeKey(w, down, modifierCommand, "\x1b", false, 53)) {
				return errors.New("handled shortcut goes to the menu bar")
			}

			// An unhandled shortcut comes back as a key down event.
			w.OnKey(func(e platform.KeyEvent) bool { got = append(got, e); return false })
			shortcut := newNativeKey(w, down, modifierCommand, "\x7f", false, 51)
			if objc.Send[bool](w.view, sel("performKeyEquivalent:"), shortcut) {
				return errors.New("unhandled shortcut is kept from the menu bar")
			}
			w.view.Send(sel("keyDown:"), shortcut)
			app.Quit()
			return nil
		})
		want := []platform.KeyEvent{
			{Key: "up", Held: true},
			{Key: "tab", Modifiers: platform.Modifiers{Shift: true}},
			{Key: "enter", Char: "\n"},
			{Key: "f12"},
			{Kind: platform.KeyUp, Key: "space", Char: " "},
			{Key: "escape", Modifiers: platform.Modifiers{Platform: true}},
			{Key: "backspace", Modifiers: platform.Modifiers{Platform: true}},
		}
		if err == nil && !slices.Equal(got, want) {
			return fmt.Errorf("got %+v", got)
		}
		return err
	}
	scenarios["input method edits text"] = func() error {
		return Run(func(app *App) error {
			w, err := openWindow(app, "input", 300, 200)
			if err != nil {
				return err
			}
			protocol := objc.GetProtocol("NSTextInputClient")
			if !objc.Send[bool](w.view, sel("conformsToProtocol:"), protocol) || w.view.Send(sel("inputContext")) == 0 {
				return errors.New("the view does not take text input")
			}
			none := nsRange{Location: notFound}
			if r := objc.Send[nsRange](w.view, sel("selectedRange")); r != none {
				return fmt.Errorf("selection without a text field: %v", r)
			}

			input := &fakeInput{}
			w.SetInput(input)
			// On amd64, purego v0.11.3 passes a struct wrongly when only part of it
			// fits in the registers, so NSInvocation makes this call.
			mark := sel("setMarkedText:selectedRange:replacementRange:")
			call := class("NSInvocation").Send(sel("invocationWithMethodSignature:"), w.view.Send(sel("methodSignatureForSelector:"), mark))
			marked, selected := nsString("하"), nsRange{1, 0}
			call.Send(sel("setSelector:"), mark)
			call.Send(sel("setArgument:atIndex:"), unsafe.Pointer(&marked), 2)
			call.Send(sel("setArgument:atIndex:"), unsafe.Pointer(&selected), 3)
			call.Send(sel("setArgument:atIndex:"), unsafe.Pointer(&none), 4)
			call.Send(sel("invokeWithTarget:"), w.view)
			if !objc.Send[bool](w.view, sel("hasMarkedText")) {
				return errors.New("no marked text")
			}
			if r := objc.Send[nsRange](w.view, sel("markedRange")); r != (nsRange{0, 1}) {
				return fmt.Errorf("marked range = %v", r)
			}
			if r := objc.Send[nsRange](w.view, sel("selectedRange")); r != (nsRange{1, 2}) {
				return fmt.Errorf("selected range = %v", r)
			}
			attributed := class("NSAttributedString").Send(sel("alloc")).Send(sel("initWithString:"), nsString("한"))
			w.view.Send(sel("insertText:replacementRange:"), attributed, nsRange{2, 3})
			w.view.Send(sel("unmarkText"))

			var actual nsRange
			text := w.view.Send(sel("attributedSubstringForProposedRange:actualRange:"), nsRange{4, 9}, &actual)
			if got := goString(text); got != "한" || actual != (nsRange{4, 1}) {
				return fmt.Errorf("substring = %q %v", got, actual)
			}

			frame := objc.Send[rect](w.native, sel("frame"))
			r := objc.Send[rect](w.view, sel("firstRectForCharacterRange:actualRange:"), nsRange{0, 1}, (*nsRange)(nil))
			want := rect{point{frame.Origin.X + 10, frame.Origin.Y + 200 - 60}, size{30, 40}}
			if r != want {
				return fmt.Errorf("first rect = %v, want %v", r, want)
			}
			at := point{frame.Origin.X + 5, frame.Origin.Y + 200 - 6}
			if i := objc.Send[uint](w.view, sel("characterIndexForPoint:"), at); i != 7 {
				return fmt.Errorf("index = %d", i)
			}

			// A click ends the composition.
			input.marked = &platform.Range{Start: 0, End: 1}
			w.view.Send(sel("mouseDown:"), class("NSEvent").Send(
				sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
				uint(eventLeftMouseDown), point{30, 150}, uint(0), float64(0), objc.Send[int](w.native, sel("windowNumber")),
				objc.ID(0), 0, 1, float32(1)))
			if input.marked != nil {
				return errors.New("still composing after a click")
			}

			wantLog := []string{"mark <nil> 하 &{1 1}", "replace &{2 5} 한", "unmark", "index 5 6", "unmark"}
			if !slices.Equal(input.log, wantLog) {
				return fmt.Errorf("log = %q", input.log)
			}

			// A key that the input method returns goes to the app once.
			var keys []string
			w.OnKey(func(e platform.KeyEvent) bool { keys = append(keys, e.Key); return true })
			input.marked = &platform.Range{Start: 0, End: 1}
			w.view.Send(sel("keyDown:"), newNativeKey(w, 10, modifierFunction, "\uf702", false, 123))
			if !slices.Equal(keys, []string{"left"}) {
				return fmt.Errorf("keys = %q", keys)
			}
			w.OnKey(func(e platform.KeyEvent) bool { keys = append(keys, e.Key); return false })
			if objc.Send[bool](w.view, sel("performKeyEquivalent:"), newNativeKey(w, 10, modifierFunction, "\uf703", false, 124)) {
				return errors.New("a key that the app ignores counts as handled")
			}
			if !slices.Equal(keys, []string{"left", "right"}) {
				return fmt.Errorf("keys = %q", keys)
			}
			app.Quit()
			return nil
		})
	}
}
