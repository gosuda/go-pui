// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/examples/input.rs

// Command input shows two text fields that work with input methods. Tab moves
// between them.
package main

import (
	"log"
	"unicode/utf16"

	"github.com/gosuda/go-pui/gpui"
	"github.com/rivo/uniseg"
)

// span is a range of byte offsets.
type span struct{ start, end int }

type textInput struct {
	focus       gpui.FocusHandle
	content     string
	placeholder string
	selected    span
	reversed    bool  // the cursor is at the start of the selection
	marked      *span // text that is still being composed
	selecting   bool  // the mouse is dragging a selection

	// From the last frame.
	line   *gpui.ShapedLine
	bounds gpui.Bounds
}

func newTextInput(cx *gpui.App, placeholder string) gpui.Entity[textInput] {
	return cx.New(func(cx *gpui.Context[textInput]) *textInput {
		return &textInput{focus: cx.FocusHandle(), placeholder: placeholder}
	})
}

func (t *textInput) cursor() int {
	if t.reversed {
		return t.selected.start
	}
	return t.selected.end
}

func (t *textInput) moveTo(offset int) {
	t.selected, t.reversed = span{offset, offset}, false
}

func (t *textInput) selectTo(offset int) {
	if t.reversed {
		t.selected.start = offset
	} else {
		t.selected.end = offset
	}
	if t.selected.end < t.selected.start {
		t.reversed = !t.reversed
		t.selected = span{t.selected.end, t.selected.start}
	}
}

// previous returns the start of the character before offset.
func (t *textInput) previous(offset int) int {
	last := 0
	for g := uniseg.NewGraphemes(t.content); g.Next(); {
		start, _ := g.Positions()
		if start >= offset {
			break
		}
		last = start
	}
	return last
}

// next returns the end of the character at offset.
func (t *textInput) next(offset int) int {
	for g := uniseg.NewGraphemes(t.content); g.Next(); {
		if start, _ := g.Positions(); start > offset {
			return start
		}
	}
	return len(t.content)
}

func (t *textInput) onKeyDown(e gpui.KeyDownEvent, _ *gpui.Window, cx *gpui.Context[textInput]) {
	shift := e.Modifiers == gpui.Modifiers{Shift: true}
	plain := e.Modifiers == gpui.Modifiers{}
	command := e.Modifiers == gpui.Modifiers{Platform: true}
	empty := t.selected.start == t.selected.end
	switch {
	case shift && e.Key == "left":
		t.selectTo(t.previous(t.cursor()))
	case shift && e.Key == "right":
		t.selectTo(t.next(t.cursor()))
	case plain && e.Key == "left" && empty:
		t.moveTo(t.previous(t.cursor()))
	case plain && e.Key == "left":
		t.moveTo(t.selected.start)
	case plain && e.Key == "right" && empty:
		t.moveTo(t.next(t.cursor()))
	case plain && e.Key == "right":
		t.moveTo(t.selected.end)
	case plain && e.Key == "home":
		t.moveTo(0)
	case plain && e.Key == "end":
		t.moveTo(len(t.content))
	case command && e.Key == "a":
		t.moveTo(0)
		t.selectTo(len(t.content))
	case plain && e.Key == "backspace":
		if empty {
			t.selectTo(t.previous(t.cursor()))
		}
		t.replace(nil, "")
	case plain && e.Key == "delete":
		if empty {
			t.selectTo(t.next(t.cursor()))
		}
		t.replace(nil, "")
	default:
		return // the input method gets the key
	}
	cx.StopPropagation()
	cx.Notify()
}

func (t *textInput) indexAt(p gpui.Point) int {
	switch {
	case t.content == "" || t.line == nil || p.Y < t.bounds.Origin.Y:
		return 0
	case p.Y > t.bounds.Origin.Y+t.bounds.Size.Height:
		return len(t.content)
	}
	return min(t.line.ClosestIndexForX(p.X-t.bounds.Origin.X), len(t.content))
}

func (t *textInput) onMouseDown(e gpui.MouseDownEvent, _ *gpui.Window, cx *gpui.Context[textInput]) {
	t.selecting = true
	if e.Modifiers.Shift {
		t.selectTo(t.indexAt(e.Position))
	} else {
		t.moveTo(t.indexAt(e.Position))
	}
	cx.Notify()
}

func (t *textInput) onMouseUp(gpui.MouseUpEvent, *gpui.Window, *gpui.Context[textInput]) {
	t.selecting = false
}

func (t *textInput) onMouseMove(e gpui.MouseMoveEvent, _ *gpui.Window, cx *gpui.Context[textInput]) {
	if e.Pressed != gpui.LeftButton {
		t.selecting = false // released outside
	}
	if t.selecting {
		t.selectTo(t.indexAt(e.Position))
		cx.Notify()
	}
}

func (t *textInput) offsetFromUTF16(offset int) int {
	count := 0
	for i, r := range t.content {
		if count >= offset {
			return i
		}
		count += utf16.RuneLen(r)
	}
	return len(t.content)
}

func (t *textInput) offsetToUTF16(offset int) int {
	count := 0
	for i, r := range t.content {
		if i >= offset {
			break
		}
		count += utf16.RuneLen(r)
	}
	return count
}

func (t *textInput) fromUTF16(r gpui.UTF16Range) span {
	return span{t.offsetFromUTF16(r.Start), t.offsetFromUTF16(r.End)}
}

func (t *textInput) toUTF16(s span) gpui.UTF16Range {
	return gpui.UTF16Range{Start: t.offsetToUTF16(s.start), End: t.offsetToUTF16(s.end)}
}

// replace puts text in place of r, or of the marked text or the selection if r
// is nil. It returns where the text is.
func (t *textInput) replace(r *gpui.UTF16Range, text string) span {
	old := t.selected
	if r != nil {
		old = t.fromUTF16(*r)
	} else if t.marked != nil {
		old = *t.marked
	}
	t.content = t.content[:old.start] + text + t.content[old.end:]
	t.marked = nil
	t.moveTo(old.start + len(text))
	return span{old.start, old.start + len(text)}
}

func (t *textInput) TextForRange(r gpui.UTF16Range, _ *gpui.Window, _ *gpui.Context[textInput]) (string, gpui.UTF16Range, bool) {
	s := t.fromUTF16(r)
	return t.content[s.start:s.end], t.toUTF16(s), true
}

func (t *textInput) SelectedTextRange(*gpui.Window, *gpui.Context[textInput]) (gpui.UTF16Range, bool) {
	return t.toUTF16(t.selected), true
}

func (t *textInput) MarkedTextRange(*gpui.Window, *gpui.Context[textInput]) (gpui.UTF16Range, bool) {
	if t.marked == nil {
		return gpui.UTF16Range{}, false
	}
	return t.toUTF16(*t.marked), true
}

func (t *textInput) UnmarkText(_ *gpui.Window, cx *gpui.Context[textInput]) {
	t.marked = nil
	cx.Notify()
}

func (t *textInput) ReplaceTextInRange(r *gpui.UTF16Range, text string, _ *gpui.Window, cx *gpui.Context[textInput]) {
	t.replace(r, text)
	cx.Notify()
}

func (t *textInput) ReplaceAndMarkTextInRange(r *gpui.UTF16Range, text string, selected *gpui.UTF16Range, _ *gpui.Window, cx *gpui.Context[textInput]) {
	added := t.replace(r, text)
	if text != "" {
		t.marked = &added
	}
	if selected != nil {
		start, length := t.offsetToUTF16(added.start), 0
		for _, r := range text {
			length += utf16.RuneLen(r)
		}
		t.selected = t.fromUTF16(gpui.UTF16Range{
			Start: start + min(selected.Start, length),
			End:   start + min(selected.End, length),
		})
	}
	cx.Notify()
}

func (t *textInput) BoundsForRange(r gpui.UTF16Range, element gpui.Bounds, _ *gpui.Window, _ *gpui.Context[textInput]) (gpui.Bounds, bool) {
	if t.line == nil {
		return gpui.Bounds{}, false
	}
	line := t.line
	if line.Text() != t.content { // changed since the last frame
		line = line.WithText(t.content)
	}
	return area(element, line, t.fromUTF16(r)), true
}

func (t *textInput) CharacterIndexForPoint(p gpui.Point, _ *gpui.Window, _ *gpui.Context[textInput]) (int, bool) {
	if t.line == nil || t.line.Text() != t.content {
		return 0, false
	}
	return t.offsetToUTF16(t.line.ClosestIndexForX(p.X - t.bounds.Origin.X)), true
}

// area returns the part of bounds that s takes up in line.
func area(bounds gpui.Bounds, line *gpui.ShapedLine, s span) gpui.Bounds {
	start, end := line.XForIndex(s.start), line.XForIndex(s.end)
	bounds.Origin.X += start
	bounds.Size.Width = end - start
	return bounds
}

func (t *textInput) paint(c *gpui.Canvas, bounds gpui.Bounds, w *gpui.Window) {
	line, color := c.ShapeLine(t.content), c.TextColor()
	t.line, t.bounds = line, bounds
	if t.content == "" {
		c.PaintLine(c.ShapeLine(t.placeholder), bounds.Origin, gpui.RGBA(0x00000055))
	}
	if t.selected.start != t.selected.end {
		c.PaintQuad(gpui.Quad{Bounds: area(bounds, line, t.selected), Background: gpui.RGBA(0x3311ff30)})
	}
	c.PaintLine(line, bounds.Origin, color)
	if t.marked != nil {
		underline := area(bounds, line, *t.marked)
		underline.Origin.Y += bounds.Size.Height - 2
		underline.Size.Height = 1
		c.PaintQuad(gpui.Quad{Bounds: underline, Background: color})
	}
	if t.selected.start == t.selected.end && t.focus.IsFocused(w) {
		cursor := area(bounds, line, t.selected)
		cursor.Size.Width = 2
		c.PaintQuad(gpui.Quad{Bounds: cursor, Background: gpui.RGB(0x0000ff)})
	}
}

func (t *textInput) Render(w *gpui.Window, cx *gpui.Context[textInput]) gpui.Element {
	entity := cx.Entity()
	return gpui.Div().TrackFocus(t.focus).
		OnKeyDown(cx.Listener((*textInput).onKeyDown)).
		OnMouseDown(gpui.LeftButton, cx.Listener((*textInput).onMouseDown)).
		OnMouseUp(gpui.LeftButton, cx.Listener((*textInput).onMouseUp)).
		OnMouseMove(cx.Listener((*textInput).onMouseMove)).
		WFull().P(gpui.Px(4)).Bg(gpui.RGB(0xffffff)).
		Border(2).BorderColor(gpui.RGB(0x9ca3af)).Rounded(6).
		FocusStyle(func(d *gpui.DivElement) { d.BorderColor(gpui.RGB(0x2563eb)) }).
		TextSize(24).LineHeight(gpui.Px(30)).
		Child(gpui.Div().H(gpui.Px(30)).OverflowHidden().
			Child(gpui.PaintFunc(func(c *gpui.Canvas, bounds gpui.Bounds) {
				gpui.HandleInput(w, t.focus, bounds, entity)
				t.paint(c, bounds, w)
			})))
}

type form struct{ first, second gpui.Entity[textInput] }

func (f *form) onKeyDown(e gpui.KeyDownEvent, w *gpui.Window, cx *gpui.Context[form]) {
	if e.Key != "tab" {
		return
	}
	next := f.first.Read(cx).focus
	if next.IsFocused(w) {
		next = f.second.Read(cx).focus
	}
	w.Focus(next)
	cx.StopPropagation()
}

func (f *form) Render(_ *gpui.Window, cx *gpui.Context[form]) gpui.Element {
	return gpui.Div().Flex().FlexCol().Gap(gpui.Px(16)).SizeFull().P(gpui.Px(24)).
		Bg(gpui.RGB(0xe5e7eb)).
		OnKeyDown(cx.Listener((*form).onKeyDown)).
		Child(gpui.View(f.first)).
		Child(gpui.View(f.second))
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		first := newTextInput(cx, "Type here...")
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{Title: "Input", Size: gpui.Size{Width: 400, Height: 200}},
			func(cx *gpui.Context[form]) *form {
				return &form{first: first, second: newTextInput(cx.App, "여기에 입력...")}
			})
		if err != nil {
			return err
		}
		w.Focus(first.Read(cx).focus)
		w.OnClose(cx.Quit)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
