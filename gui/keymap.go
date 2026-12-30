// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/keymap.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/keymap/context.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/platform/keystroke.rs

package gui

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"unicode"
)

// KeyBinding runs an action when keys are pressed.
type KeyBinding struct {
	// Keys is a key with its modifiers, such as "cmd-shift-p", or several to
	// press one after another, separated by spaces, such as "cmd-k cmd-c". The
	// modifiers are ctrl, alt, shift, cmd, fn and secondary, which is cmd on
	// macOS and ctrl on other systems. The key is a name from
	// KeyDownEvent or the character it types. Shift only goes with the letters
	// a to z and named keys: write "cmd-?", not "cmd-shift-/".
	Keys string
	// Action is the value given to OnAction functions of its type. Nil turns
	// off the bindings for Keys that were added before, where Context matches.
	Action any
	// Context limits the binding to a focus inside an element with a matching
	// KeyContext. Empty matches everywhere. "Editor" matches a name, and
	// "mode == insert" and "mode != insert" match a value. They combine with
	// !, &&, || and parentheses. "Pane > Editor" matches an Editor in a Pane.
	Context string
}

// BindKeys adds key bindings. If several match, the one whose context is
// nearest to the focused element wins, and then the one added last. A binding
// without a context counts as nearest. If one of the bindings is not valid,
// BindKeys returns an error and adds none.
func (cx *App) BindKeys(bindings ...KeyBinding) error {
	added := make(keymap, 0, len(bindings))
	for _, b := range bindings {
		parsed, err := b.parse()
		if err != nil {
			return fmt.Errorf("bind %q: %w", b.Keys, err)
		}
		added = append(added, parsed)
	}
	cx.keymap = append(cx.keymap, added...)
	return nil
}

func (b KeyBinding) parse() (binding, error) {
	parsed := binding{action: b.Action}
	for keys := range strings.FieldsSeq(b.Keys) {
		k, err := parseKeystroke(keys)
		if err != nil {
			return binding{}, err
		}
		parsed.keys = append(parsed.keys, k)
	}
	if parsed.keys == nil {
		return binding{}, errors.New("no keys")
	}
	if strings.TrimSpace(b.Context) != "" {
		var err error
		if parsed.context, err = parsePredicate(b.Context); err != nil {
			return binding{}, fmt.Errorf("context %q: %w", b.Context, err)
		}
	}
	return parsed, nil
}

// keystroke is a key pressed with modifiers.
type keystroke struct {
	key       string
	char      string // what it typed; empty in a binding
	modifiers Modifiers
}

func parseKeystroke(s string) (keystroke, error) {
	var k keystroke
	rest := s
	for {
		name, after, found := strings.Cut(rest, "-")
		if !found || name == "" { // the key, which can be "-"
			break
		}
		modifier := k.modifiers.named(name)
		if modifier == nil {
			return keystroke{}, fmt.Errorf("%q has an unknown modifier %q", s, name)
		}
		*modifier = true
		rest = after
	}
	if rest == "" || rest != "-" && strings.Contains(rest, "-") || new(Modifiers).named(rest) != nil {
		return keystroke{}, fmt.Errorf("%q has no key", s)
	}
	if len(rest) == 1 && rest[0] >= 'A' && rest[0] <= 'Z' {
		k.modifiers.Shift = true
	}
	// Other letters keep their case, as in key events.
	k.key = strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}, rest)
	return k, nil
}

// named returns the modifier that a binding calls name, or nil.
func (m *Modifiers) named(name string) *bool {
	switch strings.ToLower(name) {
	case "ctrl":
		return &m.Control
	case "alt":
		return &m.Alt
	case "shift":
		return &m.Shift
	case "cmd":
		return &m.Platform
	case "fn":
		return &m.Function
	case "secondary":
		if runtime.GOOS == "darwin" {
			return &m.Platform
		}
		return &m.Control
	}
	return nil
}

// matches reports whether typing k is what bound asks for: its key, or the
// character it typed. Some layouts need Alt for characters like "$".
func (k keystroke) matches(bound keystroke) bool {
	if k.key == bound.key && k.modifiers == bound.modifiers {
		return true
	}
	// Alt and Shift went into the character. So did Control if Alt is also
	// held, because AltGr is reported as both.
	left := Modifiers{Control: k.modifiers.Control && !k.modifiers.Alt, Platform: k.modifiers.Platform}
	return k.char != "" && k.char != k.key && k.char == bound.key && left == bound.modifiers
}

type binding struct {
	keys    []keystroke
	action  any
	context predicate // nil matches everywhere
}

// depth returns how many of contexts lead to the innermost one that b matches.
func (b *binding) depth(contexts []keyContext) (int, bool) {
	if b.context == nil {
		return len(contexts), true
	}
	for depth := len(contexts); depth > 0; depth-- {
		if b.context(contexts[:depth], contexts) {
			return depth, true
		}
	}
	return 0, false
}

type keymap []binding

// match returns the actions bound to input, the one to try first at the start.
// More reports whether further keys can complete a longer binding. Contexts
// are those around the focus, from the root.
func (m keymap) match(input []keystroke, contexts []keyContext) (actions []any, more bool) {
	type match struct{ index, depth int }
	var matches []match
	var longer []int
	for i := range m {
		b := &m[i]
		if len(b.keys) < len(input) || !slices.EqualFunc(input, b.keys[:len(input)], keystroke.matches) {
			continue
		}
		depth, ok := b.depth(contexts)
		switch {
		case !ok:
		case len(b.keys) > len(input):
			longer = append(longer, i)
		default:
			matches = append(matches, match{i, depth})
		}
	}
	slices.SortFunc(matches, func(a, b match) int {
		return cmp.Or(b.depth-a.depth, b.index-a.index)
	})
	first := -1
	for _, found := range matches {
		action := m[found.index].action
		if action == nil {
			break // turns off the rest
		}
		if first < 0 {
			first = found.index
		}
		actions = append(actions, action)
	}

	// A binding hides longer ones added before it.
	var waiting [][]keystroke
	for _, i := range longer {
		switch b := &m[i]; {
		case i < first:
		case b.action == nil:
			waiting = slices.DeleteFunc(waiting, func(keys []keystroke) bool { return slices.Equal(keys, b.keys) })
		default:
			waiting = append(waiting, b.keys)
		}
	}
	return actions, len(waiting) > 0
}

// keyContext is what an element's KeyContext says, by name. Plain names have
// an empty value.
type keyContext map[string]string

func parseKeyContext(s string) keyContext {
	c := keyContext{}
	for entry := range strings.FieldsSeq(s) {
		name, value, _ := strings.Cut(entry, "=")
		c[name] = value
	}
	return c
}

// predicate reports whether the last of contexts matches. All also has the
// contexts inside it.
type predicate func(contexts, all []keyContext) bool

func parsePredicate(s string) (predicate, error) {
	p := predicateParser{rest: s}
	result := p.child()
	if p.err == nil && strings.TrimSpace(p.rest) != "" {
		p.fail()
	}
	return result, p.err
}

// predicateParser has a method for each operator, from the one that binds
// least. After an error, the predicates they return are not valid.
type predicateParser struct {
	rest string
	err  error
}

func (p *predicateParser) fail() {
	if p.err == nil {
		p.err = errors.New("unexpected end")
		if p.rest != "" {
			p.err = fmt.Errorf("unexpected %q", p.rest)
		}
	}
}

func (p *predicateParser) skip(token string) (found bool) {
	p.rest = strings.TrimSpace(p.rest)
	p.rest, found = strings.CutPrefix(p.rest, token)
	return found
}

func (p *predicateParser) child() predicate {
	left := p.or()
	for p.skip(">") {
		parent, child := left, p.or()
		left = func(contexts, all []keyContext) bool {
			for i := 1; i < len(contexts); i++ {
				if parent(contexts[:i], all) {
					return child(contexts[i:], contexts[i:])
				}
			}
			return false
		}
	}
	return left
}

func (p *predicateParser) or() predicate {
	left := p.and()
	for p.skip("||") {
		a, b := left, p.and()
		left = func(contexts, all []keyContext) bool { return a(contexts, all) || b(contexts, all) }
	}
	return left
}

func (p *predicateParser) and() predicate {
	left := p.primary()
	for p.skip("&&") {
		a, b := left, p.primary()
		left = func(contexts, all []keyContext) bool { return a(contexts, all) && b(contexts, all) }
	}
	return left
}

func (p *predicateParser) primary() predicate {
	switch {
	case p.skip("("):
		inner := p.child()
		if !p.skip(")") {
			p.fail()
		}
		return inner
	case p.skip("!"):
		inner := p.primary()
		return func(_, all []keyContext) bool {
			for i := range all {
				if inner(all[:i+1], all) {
					return false
				}
			}
			return true
		}
	}
	name := p.name()
	switch {
	case p.skip("=="):
		value := p.name()
		return func(contexts, _ []keyContext) bool { return contexts[len(contexts)-1][name] == value }
	case p.skip("!="):
		value := p.name()
		return func(contexts, _ []keyContext) bool { return contexts[len(contexts)-1][name] != value }
	}
	return func(contexts, _ []keyContext) bool {
		_, ok := contexts[len(contexts)-1][name]
		return ok
	}
}

func (p *predicateParser) name() string {
	p.rest = strings.TrimSpace(p.rest)
	end := strings.IndexFunc(p.rest, func(r rune) bool {
		return r != '_' && r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if end < 0 {
		end = len(p.rest)
	}
	if end == 0 {
		p.fail()
	}
	name := p.rest[:end]
	p.rest = p.rest[end:]
	return name
}
