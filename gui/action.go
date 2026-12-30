// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/key_dispatch.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// actionListener gets the actions of one type.
type actionListener struct {
	handles func(action any) bool
	run     func(action any, w *Window, cx *App) // does nothing for other types
}

func newActionListener[A any](fn func(A, *Window, *App)) actionListener {
	return actionListener{
		handles: func(action any) bool { _, ok := action.(A); return ok },
		run: func(action any, w *Window, cx *App) {
			if a, ok := action.(A); ok {
				cx.stopped = true // unless fn calls Propagate
				fn(a, w, cx)
			}
		},
	}
}

// OnAction calls fn for actions of type A while the element or one inside it
// has the focus. Without a focus, only the root element gets actions. Actions
// come from BindKeys and Window.DispatchAction. The first function that gets
// an action uses it up, unless it calls App.Propagate.
func (d *DivElement) OnAction[A any](fn func(action A, w *Window, cx *App)) *DivElement {
	d.interactivity.action = append(d.interactivity.action, newActionListener(fn))
	return d
}

// OnAction calls fn for actions of type A that no element used up. The
// function added last goes first. W is nil if the action comes from the menu bar
// while no window of the app has the keyboard.
func (cx *App) OnAction[A any](fn func(action A, w *Window, cx *App)) {
	cx.actions = append(cx.actions, newActionListener(fn))
}

// Propagate passes the current action on to the elements around the one that
// handles it. If none uses it up, a key that caused it has its usual effect.
func (cx *App) Propagate() { cx.stopped = false }

// KeyContext describes the element to the contexts of key bindings. It is a
// list of names, which can have a value, separated by spaces, such as
// "Editor mode=insert".
func (d *DivElement) KeyContext(context string) *DivElement {
	d.interactivity.keyContext = context
	return d
}

// DispatchAction sends action to the focused element and those around it, as a
// key binding does. It runs after the current event.
func (w *Window) DispatchAction(action any) {
	w.app.push(func() {
		if !w.closed {
			w.runAction(action)
		}
	})
}

// runAction reports whether a listener used up action or closed the window.
func (w *Window) runAction(action any) bool {
	cx := w.app
	cx.stopped = false
	for _, i := range w.keys.path() {
		for _, l := range i.action {
			if l.run(action, w, cx); cx.stopped || w.closed {
				return true
			}
		}
	}
	return cx.runAction(action, w)
}

// runAction calls the functions of App.OnAction. W can be nil.
func (cx *App) runAction(action any, w *Window) bool {
	for _, l := range slices.Backward(cx.actions) {
		if l.run(action, w, cx); cx.stopped || w != nil && w.closed {
			return true
		}
	}
	return false
}

// pendingTimeout is how long keys wait for the rest of a longer binding if
// they also do something on their own.
const pendingTimeout = time.Second

// pendingKeys are the keys pressed so far of a longer binding.
type pendingKeys struct {
	keys   []keystroke
	cancel func() // stops the timeout, or nil if there is none
}

func (k *keyState) clearPending() {
	if k.pending.cancel != nil {
		k.pending.cancel()
	}
	k.pending = pendingKeys{}
}

// matchKeys looks up input in the contexts around the focus.
func (w *Window) matchKeys(input []keystroke) (actions []any, more bool) {
	if len(w.app.keymap) == 0 {
		return nil, false
	}
	return w.app.keymap.match(input, w.keyContexts())
}

// keyContexts returns the contexts around the focus, from the root.
func (w *Window) keyContexts() []keyContext {
	var contexts []keyContext
	for _, i := range slices.Backward(w.keys.path()) {
		if i.keyContext != "" {
			contexts = append(contexts, parseKeyContext(i.keyContext))
		}
	}
	return contexts
}

// handleBinding runs what a key is bound to, and reports whether that used up
// the key.
func (w *Window) handleBinding(typed keystroke) bool {
	k := &w.keys
	input, timed := append(k.pending.keys, typed), k.pending.cancel != nil
	k.clearPending()
	for {
		actions, more := w.matchKeys(input)
		if more {
			k.pending.keys = input
			if timed || len(actions) > 0 || typed.char != "" && w.native.Input() != nil {
				k.pending.cancel = w.app.after(pendingTimeout, w.flushPending)
			}
			return true
		}
		if len(actions) > 0 || len(input) == 1 {
			return slices.ContainsFunc(actions, w.runAction)
		}
		// The keys do not go together. Send the earlier ones on their own.
		input = append(w.replay(input[:len(input)-1]), typed)
		if w.closed {
			return true
		}
	}
}

// flushPending stops waiting for the rest of a longer binding.
func (w *Window) flushPending() {
	input := w.keys.pending.keys
	w.keys.clearPending()
	for len(input) > 0 && !w.closed {
		input = w.replay(input)
	}
}

// replay handles the longest start of input that is bound, or else its first
// key, and returns the rest.
func (w *Window) replay(input []keystroke) []keystroke {
	n := 1
	var actions []any
	for end := len(input); end > 0; end-- {
		if found, _ := w.matchKeys(input[:end]); len(found) > 0 {
			n, actions = end, found
			break
		}
	}
	key, cx := input[n-1], w.app
	cx.stopped = false
	if slices.ContainsFunc(actions, w.runAction) {
		return input[n:]
	}
	event := KeyDownEvent{Key: key.key, Char: key.char, Modifiers: key.modifiers}
	sendKey(w, w.keys.path(), func(i *interactivity) []func(KeyDownEvent, *Window, *App) { return i.keyDown }, event)
	if cx.stopped || w.closed || key.char == "" || strings.ContainsFunc(key.char, unicode.IsControl) {
		return input[n:]
	}
	if text := w.native.Input(); text != nil {
		text.Replace(nil, key.char)
	}
	return input[n:]
}
