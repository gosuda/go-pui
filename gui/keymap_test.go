package gui

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func contextStack(s string) (contexts []keyContext) {
	if s == "" {
		return nil
	}
	for c := range strings.SplitSeq(s, "/") {
		contexts = append(contexts, parseKeyContext(c))
	}
	return contexts
}

func TestParseKeystroke(t *testing.T) {
	for s, want := range map[string]keystroke{
		"a":                        {key: "a"},
		"A":                        {key: "a", modifiers: Modifiers{Shift: true}},
		"Enter":                    {key: "enter"},
		"-":                        {key: "-"},
		"ctrl--":                   {key: "-", modifiers: Modifiers{Control: true}},
		"cmd-ㅎ":                    {key: "ㅎ", modifiers: Modifiers{Platform: true}},
		"CTRL-alt-shift-cmd-fn-f1": {key: "f1", modifiers: Modifiers{true, true, true, true, true}},
	} {
		if got, err := parseKeystroke(s); got != want || err != nil {
			t.Errorf("%q: %+v %v, want %+v", s, got, err, want)
		}
	}
	for _, s := range []string{"ctrl-", "ctrl", "ctrl-shift", "a-b", "a-", "ctrl-k--", "ctrl-k-", "hyper-a"} {
		if got, err := parseKeystroke(s); err == nil {
			t.Errorf("%q: %+v, want an error", s, got)
		}
	}
}

func TestSecondaryModifier(t *testing.T) {
	mac := runtime.GOOS == "darwin"
	want := keystroke{key: "c", modifiers: Modifiers{Control: !mac, Platform: mac}}
	if got, err := parseKeystroke("secondary-c"); got != want || err != nil {
		t.Errorf("%+v %v, want %+v", got, err, want)
	}
}

func TestTypedCharactersMatchBindings(t *testing.T) {
	for _, tt := range []struct {
		typed, char, bound string
		want               bool
	}{
		{"a", "a", "a", true},
		{"a", "a", "b", false},
		{"shift-a", "A", "a", false},
		{"alt-s", "s", "s", false},
		{"alt-s", "ß", "ß", true},
		{"alt-s", "ß", "alt-s", true},
		{"alt-s", "ß", "s", false},
		{"ctrl-alt-q", "@", "@", true},
		{"ctrl-alt-q", "@", "ctrl-@", false},
		{"ctrl-;", "ö", "ctrl-ö", true},
		{"ctrl-;", "ö", "ö", false},
		{"cmd-;", "ö", "cmd-ö", true},
		{"cmd-;", "ö", "ö", false},
	} {
		typed, err := parseKeystroke(tt.typed)
		if err != nil {
			t.Fatal(err)
		}
		bound, err := parseKeystroke(tt.bound)
		if err != nil {
			t.Fatal(err)
		}
		typed.char = tt.char
		if typed.matches(bound) != tt.want {
			t.Errorf("%s typing %s matches %s: %v", tt.typed, tt.char, tt.bound, !tt.want)
		}
	}
}

func TestContextPredicates(t *testing.T) {
	for _, tt := range []struct {
		predicate, contexts string
		want                bool
	}{
		{"Editor", "Editor", true},
		{"Editor", "Pane", false},
		{"Editor", "", false},
		{"mode", "Editor mode=insert", true},
		{"mode == insert", "Editor mode=insert", true},
		{"mode==normal", "Editor mode=insert", false},
		{"mode != normal", "Editor mode=insert", true},
		{"mode != insert", "Editor mode=insert", false},
		{"mode != insert", "Editor", true},
		{"a && b", "a b", true},
		{"a && b", "a", false},
		{"a || b", "b", true},
		{"a || b", "c", false},
		{"a || b && c", "a", true},
		{"(a || b) && c", "a", false},
		{"!a", "b", true},
		{"!a", "a/b", false}, // anywhere around the focus
		{"!(a && b)", "a", true},
		{"!!a", "a", true},
		{"a > b", "a/b", true},
		{"a > b", "a/x/b", true}, // not only the direct parent
		{"a > b", "b/a", false},
		{"a > b", "a b", false},
		{"Workspace > Pane > Editor", "Workspace/Pane/Editor", true},
		{"Pane > (Pane > Editor)", "Workspace/Pane/Editor", false},
		{"Pane > !Workspace", "Pane/Editor", true},
		{"Pane > !Workspace", "Pane/Workspace", false},
		{"Pane > !Workspace", "Workspace/Pane/Editor", true},
		{"a > b || c", "a/c", true},
	} {
		p, err := parsePredicate(tt.predicate)
		if err != nil {
			t.Errorf("%q: %v", tt.predicate, err)
			continue
		}
		contexts := contextStack(tt.contexts)
		if got := len(contexts) > 0 && p(contexts, contexts); got != tt.want {
			t.Errorf("%q in %q: %v", tt.predicate, tt.contexts, got)
		}
	}
	for _, s := range []string{"a b", "a &&", "(a", "a)", "== a", "a ==", "!", "a & b", "()", "> a"} {
		if _, err := parsePredicate(s); err == nil {
			t.Errorf("%q is valid", s)
		}
	}
}

func TestKeymapPrecedence(t *testing.T) {
	b := func(keys string, action any, context string) KeyBinding { return KeyBinding{keys, action, context} }
	for _, tt := range []struct {
		name            string
		bindings        []KeyBinding
		input, contexts string
		want            []any
		more            bool
	}{
		{"last first", []KeyBinding{b("a", 1, ""), b("a", 2, ""), b("b", 3, "")}, "a", "", []any{2, 1}, false},
		{"deepest first", []KeyBinding{b("a", 1, "in"), b("a", 2, "out")}, "a", "out/in", []any{1, 2}, false},
		{"no context is deepest", []KeyBinding{b("a", 1, "out"), b("a", 2, ""), b("a", 3, "out")}, "a", "out/in", []any{2, 3, 1}, false},
		{"other context", []KeyBinding{b("a", 1, "x")}, "a", "out/in", nil, false},
		{"turned off", []KeyBinding{b("a", 1, ""), b("a", nil, ""), b("a", 2, "")}, "a", "", []any{2}, false},
		{"turned off elsewhere", []KeyBinding{b("a", 1, ""), b("a", nil, "x")}, "a", "in", []any{1}, false},
		{"outer one turned off", []KeyBinding{b("a", 1, "out"), b("a", 2, "in"), b("a", nil, "out")}, "a", "out/in", []any{2}, false},
		{"longer", []KeyBinding{b("a b", 1, "")}, "a", "", nil, true},
		{"longer in another context", []KeyBinding{b("a b", 1, "x")}, "a", "in", nil, false},
		{"both", []KeyBinding{b("a", 1, ""), b("a b", 2, "")}, "a", "", []any{1}, true},
		{"longer one hidden", []KeyBinding{b("a b", 2, ""), b("a", 1, "")}, "a", "", []any{1}, false},
		{"longer one turned off", []KeyBinding{b("a b", 1, ""), b("a b", nil, "")}, "a", "", nil, false},
		{"another longer one left", []KeyBinding{b("a b", 1, ""), b("a c", 2, ""), b("a b", nil, "")}, "a", "", nil, true},
		{"longer one bound again", []KeyBinding{b("a b", 1, ""), b("a b", nil, ""), b("a b", 2, "")}, "a", "", nil, true},
		{"complete", []KeyBinding{b("a b", 1, "")}, "a b", "", []any{1}, false},
		{"too many", []KeyBinding{b("a", 1, "")}, "a b", "", nil, false},
	} {
		cx := &App{}
		if err := cx.BindKeys(tt.bindings...); err != nil {
			t.Fatal(err)
		}
		var input []keystroke
		for s := range strings.FieldsSeq(tt.input) {
			input = append(input, keystroke{key: s})
		}
		actions, more := cx.keymap.match(input, contextStack(tt.contexts))
		if !slices.Equal(actions, tt.want) || more != tt.more {
			t.Errorf("%s: %v %v, want %v %v", tt.name, actions, more, tt.want, tt.more)
		}
	}
}

func TestBindKeysAddsAllOrNone(t *testing.T) {
	cx := &App{}
	for _, bad := range []KeyBinding{{Keys: ""}, {Keys: "a hyper-b"}, {Keys: "a", Context: "("}} {
		if err := cx.BindKeys(KeyBinding{Keys: "a"}, bad); err == nil || len(cx.keymap) != 0 {
			t.Errorf("%+v: error %v, %d bindings", bad, err, len(cx.keymap))
		}
	}
}

// BenchmarkKeymap looks up a key in a keymap of the size of a large editor's.
func BenchmarkKeymap(b *testing.B) {
	cx := &App{}
	for i := range 2000 {
		err := cx.BindKeys(KeyBinding{Keys: fmt.Sprintf("cmd-%c %c", 'a'+i%26, 'a'+i/26%26), Action: i, Context: "Workspace > Editor && mode == insert"})
		if err != nil {
			b.Fatal(err)
		}
	}
	contexts := contextStack("Workspace/Pane/Editor mode=insert")
	input := []keystroke{{key: "x", char: "x"}}
	b.ReportAllocs()
	for b.Loop() {
		cx.keymap.match(input, contexts)
	}
}
