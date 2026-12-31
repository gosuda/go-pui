//go:build linux || windows

package desktop

import (
	"fmt"
	"math"
	"testing"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

// field is a text field that records what the window does to it.
type field struct {
	marked bool
	log    []string
}

func (f *field) AcceptsText(platform.KeyEvent) bool    { return true }
func (f *field) SelectedRange() (platform.Range, bool) { return platform.Range{}, true }
func (f *field) MarkedRange() (platform.Range, bool)   { return platform.Range{}, f.marked }
func (f *field) Text(r platform.Range) (string, platform.Range, bool) {
	return "", r, false
}
func (f *field) Replace(r *platform.Range, s string) {
	f.marked = false
	f.log = append(f.log, fmt.Sprintf("replace %v %q", r, s))
}
func (f *field) Mark(r *platform.Range, s string, selected *platform.Range) {
	f.marked = s != ""
	f.log = append(f.log, fmt.Sprintf("mark %v %q %v", r, s, selected))
}
func (f *field) Unmark() { f.marked = false; f.log = append(f.log, "unmark") }
func (f *field) Bounds(platform.Range) (x, y, width, height float64, ok bool) {
	return 10, 20, 1, 16, true
}
func (f *field) IndexAt(x, y float64) (int, bool) { return 0, false }

func (f *field) expect(t *testing.T, want ...string) {
	t.Helper()
	if fmt.Sprint(f.log) != fmt.Sprint(want) {
		t.Errorf("got %q, want %q", f.log, want)
	}
	f.log = nil
}

func TestKeyEvents(t *testing.T) {
	// The layout types ö and Ö with the key of ;, and Ж and ж where the key code is Latin.
	typed := map[sdl.Keycode][3]sdl.Keycode{ // plain, Shift, AltGr
		'a': {'a', 'A', 'æ'}, '1': {'1', '!', '¹'}, 'ö': {'ö', 'Ö', 0}, 'q': {'q', 'Q', '@'}, 'v': {'ж', 'Ж', 0},
	}
	const num, shift, ctrl, alt, super, altGr, caps = sdl.KMOD_NUM, sdl.KMOD_LSHIFT, sdl.KMOD_RCTRL, sdl.KMOD_LALT, sdl.KMOD_LGUI, sdl.KMOD_MODE, sdl.KMOD_CAPS
	none := platform.Modifiers{}
	for _, tt := range []struct {
		key       sdl.Keycode
		mod       sdl.Keymod
		name      string
		char      string
		modifiers platform.Modifiers
	}{
		{'a', 0, "a", "a", none},
		{'a', shift, "a", "A", platform.Modifiers{Shift: true}},
		{'a', caps, "a", "A", none},
		{'a', ctrl, "a", "", platform.Modifiers{Control: true}},
		{'a', alt, "a", "", platform.Modifiers{Alt: true}},
		{'a', super, "a", "", platform.Modifiers{Platform: true}},
		{'a', ctrl | shift, "a", "", platform.Modifiers{Control: true, Shift: true}},
		{'1', shift, "!", "!", none},
		{'1', ctrl | shift, "!", "", platform.Modifiers{Control: true}},
		{'ö', shift, "Ö", "Ö", none},
		{'q', altGr, "q", "@", none},
		{'v', 0, "v", "ж", none},
		{sdl.K_SPACE, 0, "space", " ", none},
		{sdl.K_TAB, shift, "tab", "\t", platform.Modifiers{Shift: true}},
		{sdl.K_RETURN, 0, "enter", "\n", none},
		{sdl.K_KP_ENTER, 0, "enter", "\n", none},
		{sdl.K_LEFT, shift, "left", "", platform.Modifiers{Shift: true}},
		{sdl.K_DELETE, 0, "delete", "", none},
		{sdl.K_F1, 0, "f1", "", none},
		{sdl.K_F12, 0, "f12", "", none},
		{sdl.K_F13, 0, "f13", "", none},
		{sdl.K_F24, 0, "f24", "", none},
		{sdl.K_KP_1, num, "1", "1", none},
		{sdl.K_KP_1, 0, "end", "", none},
		{sdl.K_KP_9, num | shift, "pageup", "", platform.Modifiers{Shift: true}},
		{sdl.K_KP_PLUS, 0, "+", "+", none},
	} {
		native := &sdl.KeyboardEvent{Key: tt.key, Mod: tt.mod, Down: true, Repeat: true}
		e, ok := newKeyEvent(native, func(m sdl.Keymod) sdl.Keycode {
			switch {
			case m&altGr != 0:
				return typed[tt.key][2]
			case m&(shift|caps) != 0:
				return typed[tt.key][1]
			}
			return typed[tt.key][0]
		})
		if want := (platform.KeyEvent{Modifiers: tt.modifiers, Key: tt.name, Char: tt.char, Held: true}); !ok || e != want {
			t.Errorf("key %#x with %#x = %+v %v, want %+v", tt.key, tt.mod, e, ok, want)
		}
	}
	nothing := func(sdl.Keymod) sdl.Keycode { return 0 }
	if e, ok := newKeyEvent(&sdl.KeyboardEvent{Key: sdl.K_LSHIFT, Mod: shift | caps, Down: true}, nothing); !ok ||
		e != (platform.KeyEvent{Kind: platform.ModifiersChanged, Modifiers: platform.Modifiers{Shift: true}, CapsLock: true}) {
		t.Errorf("Shift = %+v %v", e, ok)
	}
	if e, ok := newKeyEvent(&sdl.KeyboardEvent{Key: sdl.K_UP}, nothing); !ok || e != (platform.KeyEvent{Kind: platform.KeyUp, Key: "up"}) {
		t.Errorf("released key = %+v %v", e, ok)
	}
	for _, key := range []sdl.Keycode{0, sdl.K_KP_1 + 4, sdl.K_SCANCODE_MASK | 0x7f} { // unknown, 5 without Num Lock, mute
		if e, ok := newKeyEvent(&sdl.KeyboardEvent{Key: key, Down: true}, nothing); ok {
			t.Errorf("key %#x without a name = %+v", key, e)
		}
	}
}

func TestComposition(t *testing.T) {
	f := &field{}
	w := &Window{app: &App{}, input: f}
	w.composing("", 0, 0)
	f.expect(t)
	w.composing("하", -1, -1)
	w.composing("😀한글", 1, 1)
	w.composing("한", 5, 3)
	w.composing("한글", 1, 9)
	f.expect(t, `mark <nil> "하" &{1 1}`, `mark <nil> "😀한글" &{2 3}`, `mark <nil> "한" &{1 1}`, `mark <nil> "한글" &{1 2}`)
	w.composing("", 0, 0)
	w.text("한")
	w.text("")
	f.expect(t, `mark <nil> "" <nil>`, `replace <nil> "한"`)
	w.endComposition()
	f.expect(t)
	f.marked = true
	w.endComposition()
	f.expect(t, "unmark")
	w.input = nil
	w.composing("하", 0, 0)
	w.text("하")
	w.endComposition()
}

func TestTextFinishedByCtrlIsKept(t *testing.T) {
	if sdl.GetCurrentVideoDriver() != "x11" {
		t.Skip("only X11 drops the text")
	}
	defer sdl.SetModState(sdl.GetModState())
	f := &field{}
	w := &Window{app: &App{}, input: f}
	ctrl := &sdl.KeyboardEvent{Key: sdl.K_LCTRL, Mod: sdl.KMOD_LCTRL, Down: true}

	sdl.SetModState(sdl.KMOD_LCTRL)
	w.composing("한", 0, 1)
	w.composing("", 0, 0)
	w.key(ctrl) // SDL dropped the text
	w.key(ctrl)
	f.expect(t, `mark <nil> "한" &{0 1}`, `mark <nil> "" <nil>`, `replace <nil> "한"`)

	w.composing("글", 0, 1)
	w.composing("", 0, 0)
	w.text("글") // SDL did not drop it
	w.key(ctrl)
	f.expect(t, `mark <nil> "글" &{0 1}`, `mark <nil> "" <nil>`, `replace <nil> "글"`)

	sdl.SetModState(0)
	w.composing("ㄱ", 0, 1)
	w.composing("", 0, 0) // deleted
	w.key(ctrl)
	f.expect(t, `mark <nil> "ㄱ" &{0 1}`, `mark <nil> "" <nil>`)
}

func TestHandledKeysDoNotType(t *testing.T) {
	f := &field{}
	handled := false
	w := &Window{app: &App{}, input: f, onKey: func(platform.KeyEvent) bool { return handled }}
	press := func(mod sdl.Keymod, down bool) {
		w.key(&sdl.KeyboardEvent{Key: sdl.K_SPACE, Mod: mod, Down: down})
	}
	press(0, true)
	w.text("a")
	handled = true
	press(0, true)
	w.text("b")
	w.text("c") // from an input method
	press(0, false)
	w.text("d")
	handled = false
	press(sdl.KMOD_LGUI, true)
	w.text("e")
	f.expect(t, `replace <nil> "a"`, `replace <nil> "c"`, `replace <nil> "d"`)
}

func TestPinchReportsChanges(t *testing.T) {
	var p pinchScale
	var zoom []float64
	for _, step := range []struct {
		kind  sdl.EventType
		scale float32
		phase platform.Phase
	}{
		{sdl.EVENT_PINCH_BEGIN, 0, platform.PhaseStarted}, {sdl.EVENT_PINCH_UPDATE, 1.5, platform.PhaseMoved},
		{sdl.EVENT_PINCH_UPDATE, 3, platform.PhaseMoved}, {sdl.EVENT_PINCH_UPDATE, 0, platform.PhaseMoved},
		{sdl.EVENT_PINCH_END, 0, platform.PhaseEnded},
		{sdl.EVENT_PINCH_BEGIN, 0, platform.PhaseStarted}, {sdl.EVENT_PINCH_UPDATE, 0.5, platform.PhaseMoved},
	} {
		e := p.next(step.kind, step.scale)
		if e.Kind != platform.MousePinch || e.Phase != step.phase {
			t.Errorf("%v = %+v", step, e)
		}
		zoom = append(zoom, math.Round(e.Zoom*100)/100)
	}
	if fmt.Sprint(zoom) != "[0 0.5 1 0 0 0 -0.5]" {
		t.Errorf("zoom = %v", zoom)
	}
}

func TestPressedButton(t *testing.T) {
	for state, want := range map[sdl.MouseButtonFlags]int{0: -1, 1: 0, 1 << 2: 1, 1 << 1: 2, 1 << 3: 3, 1 << 4: 4, 1 | 1<<2: 0} {
		if got := pressedButton(state); got != want {
			t.Errorf("state %b = button %d, want %d", state, got, want)
		}
	}
}

func TestEveryCursorExists(t *testing.T) {
	for c := platform.CursorArrow; c <= platform.CursorContextMenu; c++ {
		cursor, err := sdl.CreateSystemCursor(cursors[c])
		if err != nil {
			t.Errorf("cursor %d: %v", c, err)
			continue
		}
		cursor.Destroy()
	}
}

func TestClipboard(t *testing.T) {
	for _, tt := range []struct{ write, want string }{
		{"한글 😀\nsecond", "한글 😀\nsecond"}, {"a\x00b", "ab"}, {"a\xffb", "a\uFFFDb"}, {"", ""},
	} {
		WriteClipboard(tt.write)
		if s, ok := ReadClipboard(); s != tt.want || ok != (tt.want != "") {
			t.Errorf("wrote %q, read %q %v", tt.write, s, ok)
		}
	}
}
