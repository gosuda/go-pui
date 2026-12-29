// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import (
	"math"

	"github.com/ebitengine/purego/objc"
)

// Range is a range of UTF-16 code units, which AppKit counts text in.
type Range struct{ Start, End int }

// InputHandler is the text field that an input method edits. Methods that
// return a bool report whether there is a result.
type InputHandler interface {
	// AcceptsText reports whether an input method can take a key that types a
	// character before OnKey gets it.
	AcceptsText(KeyEvent) bool
	SelectedRange() (Range, bool)
	// MarkedRange returns the text that is still being composed.
	MarkedRange() (Range, bool)
	// Text returns the text in a range, and the range adjusted to the text.
	Text(Range) (string, Range, bool)
	// Replace replaces a range and ends the composition. A nil range is the
	// marked text, or the selection if there is none.
	Replace(r *Range, text string)
	// Mark is like Replace, but the new text is still being composed. Selected
	// is relative to the new text.
	Mark(r *Range, text string, selected *Range)
	// Unmark ends the composition and keeps its text.
	Unmark()
	// Bounds returns where a range is, in points from the top left of the
	// content area.
	Bounds(Range) (x, y, width, height float64, ok bool)
	// IndexAt returns the index of the character at a position.
	IndexAt(x, y float64) (int, bool)
}

// SetInput sets the text field that has the focus, or nil if there is none.
func (w *Window) SetInput(input InputHandler) { w.input = input }

// Input returns the text field set by SetInput.
func (w *Window) Input() InputHandler { return w.input }

const notFound = math.MaxInt // NSNotFound

// nsRange is NSRange.
type nsRange struct{ Location, Length uint }

func newNSRange(r Range, ok bool) nsRange {
	if !ok {
		return nsRange{Location: notFound}
	}
	return nsRange{uint(r.Start), uint(r.End - r.Start)}
}

// toRange returns nil if r is not a valid range.
func (r nsRange) toRange() *Range {
	if r.Location >= notFound {
		return nil
	}
	return &Range{int(r.Location), int(r.Location + r.Length)}
}

// textInputMethods implement NSTextInputClient.
func textInputMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("hasMarkedText"), Fn: hasMarkedText},
		{Cmd: sel("markedRange"), Fn: markedRange},
		{Cmd: sel("selectedRange"), Fn: selectedRange},
		{Cmd: sel("insertText:replacementRange:"), Fn: insertText},
		{Cmd: sel("setMarkedText:selectedRange:replacementRange:"), Fn: setMarkedText},
		{Cmd: sel("unmarkText"), Fn: unmarkText},
		{Cmd: sel("validAttributesForMarkedText"), Fn: validAttributesForMarkedText},
		{Cmd: sel("attributedSubstringForProposedRange:actualRange:"), Fn: attributedSubstring},
		{Cmd: sel("firstRectForCharacterRange:actualRange:"), Fn: firstRect},
		{Cmd: sel("characterIndexForPoint:"), Fn: characterIndex},
		{Cmd: sel("doCommandBySelector:"), Fn: doCommand},
	}
}

// inputOf returns the text field that has the focus in a view's window, or nil.
func inputOf(view objc.ID) InputHandler {
	if w := current.views[view]; w != nil {
		return w.input
	}
	return nil
}

func hasMarkedText(view objc.ID, _ objc.SEL) bool {
	input := inputOf(view)
	if input == nil {
		return false
	}
	_, ok := input.MarkedRange()
	return ok
}

func markedRange(view objc.ID, _ objc.SEL) nsRange {
	if input := inputOf(view); input != nil {
		return newNSRange(input.MarkedRange())
	}
	return newNSRange(Range{}, false)
}

func selectedRange(view objc.ID, _ objc.SEL) nsRange {
	if input := inputOf(view); input != nil {
		return newNSRange(input.SelectedRange())
	}
	return newNSRange(Range{}, false)
}

func insertText(view objc.ID, _ objc.SEL, text objc.ID, replaced nsRange) {
	if input := inputOf(view); input != nil {
		input.Replace(replaced.toRange(), goString(text))
	}
}

func setMarkedText(view objc.ID, _ objc.SEL, text objc.ID, selected, replaced nsRange) {
	if input := inputOf(view); input != nil {
		input.Mark(replaced.toRange(), goString(text), selected.toRange())
	}
}

func unmarkText(view objc.ID, _ objc.SEL) {
	if input := inputOf(view); input != nil {
		input.Unmark()
	}
}

func validAttributesForMarkedText(_ objc.ID, _ objc.SEL) objc.ID {
	return class("NSArray").Send(sel("array"))
}

func attributedSubstring(view objc.ID, _ objc.SEL, proposed nsRange, actual *nsRange) objc.ID {
	input, r := inputOf(view), proposed.toRange()
	if input == nil || r == nil || r.Start == r.End {
		return 0
	}
	text, adjusted, ok := input.Text(*r)
	if !ok {
		return 0
	}
	if actual != nil {
		*actual = newNSRange(adjusted, true)
	}
	return class("NSAttributedString").Send(sel("alloc")).
		Send(sel("initWithString:"), nsString(text)).Send(sel("autorelease"))
}

// firstRect tells the input method where to show its candidates.
func firstRect(view objc.ID, _ objc.SEL, characters nsRange, _ *nsRange) rect {
	input, r := inputOf(view), characters.toRange()
	if input == nil || r == nil {
		return rect{}
	}
	x, y, width, height, ok := input.Bounds(*r)
	if !ok {
		return rect{}
	}
	// AppKit measures from the bottom.
	bottom := objc.Send[rect](view, sel("bounds")).Size.Height - y - height
	return objc.Send[rect](current.views[view].native, sel("convertRectToScreen:"),
		rect{point{x, bottom}, size{width, height}})
}

func characterIndex(view objc.ID, _ objc.SEL, screen point) uint {
	input := inputOf(view)
	if input == nil {
		return notFound
	}
	p := objc.Send[point](current.views[view].native, sel("convertPointFromScreen:"), screen)
	index, ok := input.IndexAt(p.X, objc.Send[rect](view, sel("bounds")).Size.Height-p.Y)
	if !ok {
		return notFound
	}
	return uint(index)
}

// doCommand gets the keys that the input method does not use. The selector is
// AppKit's name for what the key does in a text field, which the app decides.
func doCommand(view objc.ID, _ objc.SEL, _ objc.SEL) {
	w := current.views[view]
	if w == nil || w.command == nil {
		return
	}
	e := *w.command
	w.command = nil
	handled := w.sendKey(e)
	w.commandHandled = &handled
}

// goString returns the text of an NSString or NSAttributedString.
func goString(text objc.ID) string {
	if objc.Send[bool](text, sel("isKindOfClass:"), class("NSAttributedString")) {
		text = text.Send(sel("string"))
	}
	return objc.Send[string](text, sel("UTF8String"))
}
