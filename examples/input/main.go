// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/examples/input.rs

// Command input shows two text fields that work with input methods and the
// clipboard. Tab moves between them. On macOS, the menu bar has the same actions.
package main

import (
	"log"
	"strings"
	"unicode/utf16"

	"github.com/gosuda/go-pui/gui"
	"github.com/rivo/uniseg"
)

// Actions of the text fields.
type (
	left        struct{}
	right       struct{}
	selectLeft  struct{}
	selectRight struct{}
	selectAll   struct{}
	home        struct{}
	end         struct{}
	backspace   struct{}
	deleteNext  struct{}
	copyText    struct{}
	cut         struct{}
	paste       struct{}
	nextField   struct{}
	prevField   struct{}
	quit        struct{}
)

var bindings = []gui.KeyBinding{
	{Keys: "left", Action: left{}, Context: "TextInput"},
	{Keys: "right", Action: right{}, Context: "TextInput"},
	{Keys: "shift-left", Action: selectLeft{}, Context: "TextInput"},
	{Keys: "shift-right", Action: selectRight{}, Context: "TextInput"},
	{Keys: "secondary-a", Action: selectAll{}, Context: "TextInput"},
	{Keys: "home", Action: home{}, Context: "TextInput"},
	{Keys: "end", Action: end{}, Context: "TextInput"},
	{Keys: "backspace", Action: backspace{}, Context: "TextInput"},
	{Keys: "delete", Action: deleteNext{}, Context: "TextInput"},
	{Keys: "secondary-c", Action: copyText{}, Context: "TextInput"},
	{Keys: "secondary-x", Action: cut{}, Context: "TextInput"},
	{Keys: "secondary-v", Action: paste{}, Context: "TextInput"},
	{Keys: "tab", Action: nextField{}},
	{Keys: "shift-tab", Action: prevField{}},
	{Keys: "secondary-q", Action: quit{}},
}

var menus = []gui.Menu{
	{Name: "Input", Items: []gui.MenuItem{{Name: "Quit", Action: quit{}}}},
	{Name: "Edit", Items: []gui.MenuItem{
		{Name: "Cut", Action: cut{}, Edit: gui.EditCut},
		{Name: "Copy", Action: copyText{}, Edit: gui.EditCopy},
		{Name: "Paste", Action: paste{}, Edit: gui.EditPaste},
		{},
		{Name: "Select All", Action: selectAll{}, Edit: gui.EditSelectAll},
	}},
	{Name: "Window"},
}

// span is a range of byte offsets.
type span struct{ start, end int }

type textInput struct {
	focus       gui.FocusHandle
	content     string
	placeholder string
	selected    span
	reversed    bool  // the cursor is at the start of the selection
	marked      *span // text that is still being composed
	selecting   bool  // the mouse is dragging a selection

	// From the last frame.
	line   *gui.ShapedLine
	bounds gui.Bounds
}

func newTextInput(cx *gui.App, placeholder string) gui.Entity[textInput] {
	return cx.New(func(cx *gui.Context[textInput]) *textInput {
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

func (t *textInput) empty() bool { return t.selected.start == t.selected.end }

func (t *textInput) left(_ left, _ *gui.Window, cx *gui.Context[textInput]) {
	if t.empty() {
		t.moveTo(t.previous(t.cursor()))
	} else {
		t.moveTo(t.selected.start)
	}
	cx.Notify()
}

func (t *textInput) right(_ right, _ *gui.Window, cx *gui.Context[textInput]) {
	if t.empty() {
		t.moveTo(t.next(t.cursor()))
	} else {
		t.moveTo(t.selected.end)
	}
	cx.Notify()
}

func (t *textInput) selectLeft(_ selectLeft, _ *gui.Window, cx *gui.Context[textInput]) {
	t.selectTo(t.previous(t.cursor()))
	cx.Notify()
}

func (t *textInput) selectRight(_ selectRight, _ *gui.Window, cx *gui.Context[textInput]) {
	t.selectTo(t.next(t.cursor()))
	cx.Notify()
}

func (t *textInput) selectAll(_ selectAll, _ *gui.Window, cx *gui.Context[textInput]) {
	t.moveTo(0)
	t.selectTo(len(t.content))
	cx.Notify()
}

func (t *textInput) home(_ home, _ *gui.Window, cx *gui.Context[textInput]) {
	t.moveTo(0)
	cx.Notify()
}

func (t *textInput) end(_ end, _ *gui.Window, cx *gui.Context[textInput]) {
	t.moveTo(len(t.content))
	cx.Notify()
}

func (t *textInput) backspace(_ backspace, _ *gui.Window, cx *gui.Context[textInput]) {
	if t.empty() {
		t.selectTo(t.previous(t.cursor()))
	}
	t.replace(nil, "")
	cx.Notify()
}

func (t *textInput) deleteNext(_ deleteNext, _ *gui.Window, cx *gui.Context[textInput]) {
	if t.empty() {
		t.selectTo(t.next(t.cursor()))
	}
	t.replace(nil, "")
	cx.Notify()
}

func (t *textInput) copyText(_ copyText, _ *gui.Window, cx *gui.Context[textInput]) {
	if !t.empty() {
		cx.WriteClipboard(t.content[t.selected.start:t.selected.end])
	}
}

func (t *textInput) cut(_ cut, _ *gui.Window, cx *gui.Context[textInput]) {
	if !t.empty() {
		cx.WriteClipboard(t.content[t.selected.start:t.selected.end])
		t.replace(nil, "")
		cx.Notify()
	}
}

func (t *textInput) paste(_ paste, _ *gui.Window, cx *gui.Context[textInput]) {
	if text, ok := cx.ReadClipboard(); ok {
		t.replace(nil, strings.ReplaceAll(text, "\n", " "))
		cx.Notify()
	}
}

func (t *textInput) indexAt(p gui.Point) int {
	switch {
	case t.content == "" || t.line == nil || p.Y < t.bounds.Origin.Y:
		return 0
	case p.Y > t.bounds.Origin.Y+t.bounds.Size.Height:
		return len(t.content)
	}
	return min(t.line.ClosestIndexForX(p.X-t.bounds.Origin.X), len(t.content))
}

func (t *textInput) onMouseDown(e gui.MouseDownEvent, _ *gui.Window, cx *gui.Context[textInput]) {
	t.selecting = true
	if e.Modifiers.Shift {
		t.selectTo(t.indexAt(e.Position))
	} else {
		t.moveTo(t.indexAt(e.Position))
	}
	cx.Notify()
}

func (t *textInput) onMouseUp(gui.MouseUpEvent, *gui.Window, *gui.Context[textInput]) {
	t.selecting = false
}

func (t *textInput) onMouseMove(e gui.MouseMoveEvent, _ *gui.Window, cx *gui.Context[textInput]) {
	if e.Pressed != gui.LeftButton {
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

func (t *textInput) fromUTF16(r gui.UTF16Range) span {
	return span{t.offsetFromUTF16(r.Start), t.offsetFromUTF16(r.End)}
}

func (t *textInput) toUTF16(s span) gui.UTF16Range {
	return gui.UTF16Range{Start: t.offsetToUTF16(s.start), End: t.offsetToUTF16(s.end)}
}

// replace puts text in place of r, or of the marked text or the selection if r
// is nil. It returns where the text is.
func (t *textInput) replace(r *gui.UTF16Range, text string) span {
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

func (t *textInput) TextForRange(r gui.UTF16Range, _ *gui.Window, _ *gui.Context[textInput]) (string, gui.UTF16Range, bool) {
	s := t.fromUTF16(r)
	return t.content[s.start:s.end], t.toUTF16(s), true
}

func (t *textInput) SelectedTextRange(*gui.Window, *gui.Context[textInput]) (gui.UTF16Range, bool) {
	return t.toUTF16(t.selected), true
}

func (t *textInput) MarkedTextRange(*gui.Window, *gui.Context[textInput]) (gui.UTF16Range, bool) {
	if t.marked == nil {
		return gui.UTF16Range{}, false
	}
	return t.toUTF16(*t.marked), true
}

func (t *textInput) UnmarkText(_ *gui.Window, cx *gui.Context[textInput]) {
	t.marked = nil
	cx.Notify()
}

func (t *textInput) ReplaceTextInRange(r *gui.UTF16Range, text string, _ *gui.Window, cx *gui.Context[textInput]) {
	t.replace(r, text)
	cx.Notify()
}

func (t *textInput) ReplaceAndMarkTextInRange(r *gui.UTF16Range, text string, selected *gui.UTF16Range, _ *gui.Window, cx *gui.Context[textInput]) {
	added := t.replace(r, text)
	if text != "" {
		t.marked = &added
	}
	if selected != nil {
		start, length := t.offsetToUTF16(added.start), 0
		for _, r := range text {
			length += utf16.RuneLen(r)
		}
		t.selected = t.fromUTF16(gui.UTF16Range{
			Start: start + min(selected.Start, length),
			End:   start + min(selected.End, length),
		})
	}
	cx.Notify()
}

func (t *textInput) BoundsForRange(r gui.UTF16Range, element gui.Bounds, _ *gui.Window, _ *gui.Context[textInput]) (gui.Bounds, bool) {
	if t.line == nil {
		return gui.Bounds{}, false
	}
	line := t.line
	if line.Text() != t.content { // changed since the last frame
		line = line.WithText(t.content)
	}
	return area(element, line, t.fromUTF16(r)), true
}

func (t *textInput) CharacterIndexForPoint(p gui.Point, _ *gui.Window, _ *gui.Context[textInput]) (int, bool) {
	if t.line == nil || t.line.Text() != t.content {
		return 0, false
	}
	return t.offsetToUTF16(t.line.ClosestIndexForX(p.X - t.bounds.Origin.X)), true
}

// area returns the part of bounds that s takes up in line.
func area(bounds gui.Bounds, line *gui.ShapedLine, s span) gui.Bounds {
	start, end := line.XForIndex(s.start), line.XForIndex(s.end)
	bounds.Origin.X += start
	bounds.Size.Width = end - start
	return bounds
}

func (t *textInput) paint(c *gui.Canvas, bounds gui.Bounds, w *gui.Window) {
	line, color := c.ShapeLine(t.content), c.TextColor()
	t.line, t.bounds = line, bounds
	if t.content == "" {
		c.PaintLine(c.ShapeLine(t.placeholder), bounds.Origin, gui.RGBA(0x00000055))
	}
	if t.selected.start != t.selected.end {
		c.PaintQuad(gui.Quad{Bounds: area(bounds, line, t.selected), Background: gui.RGBA(0x3311ff30)})
	}
	c.PaintLine(line, bounds.Origin, color)
	if t.marked != nil {
		underline := area(bounds, line, *t.marked)
		underline.Origin.Y += bounds.Size.Height - 2
		underline.Size.Height = 1
		c.PaintQuad(gui.Quad{Bounds: underline, Background: color})
	}
	if t.selected.start == t.selected.end && t.focus.IsFocused(w) {
		cursor := area(bounds, line, t.selected)
		cursor.Size.Width = 2
		c.PaintQuad(gui.Quad{Bounds: cursor, Background: gui.RGB(0x0000ff)})
	}
}

func (t *textInput) Render(w *gui.Window, cx *gui.Context[textInput]) gui.Element {
	entity := cx.Entity()
	return gui.Div().TrackFocus(t.focus).TabIndex(0).Cursor(gui.CursorText).
		Accessible(gui.Accessibility{Role: gui.RoleTextField, Label: t.placeholder}).
		KeyContext("TextInput").
		OnAction(cx.Listener((*textInput).left)).
		OnAction(cx.Listener((*textInput).right)).
		OnAction(cx.Listener((*textInput).selectLeft)).
		OnAction(cx.Listener((*textInput).selectRight)).
		OnAction(cx.Listener((*textInput).selectAll)).
		OnAction(cx.Listener((*textInput).home)).
		OnAction(cx.Listener((*textInput).end)).
		OnAction(cx.Listener((*textInput).backspace)).
		OnAction(cx.Listener((*textInput).deleteNext)).
		OnAction(cx.Listener((*textInput).copyText)).
		OnAction(cx.Listener((*textInput).cut)).
		OnAction(cx.Listener((*textInput).paste)).
		OnMouseDown(gui.LeftButton, cx.Listener((*textInput).onMouseDown)).
		OnMouseUp(gui.LeftButton, cx.Listener((*textInput).onMouseUp)).
		OnMouseMove(cx.Listener((*textInput).onMouseMove)).
		WFull().P(gui.Px(4)).Bg(gui.RGB(0xffffff)).
		Border(2).BorderColor(gui.RGB(0x9ca3af)).Rounded(6).
		FocusStyle(func(d *gui.DivElement) { d.BorderColor(gui.RGB(0x2563eb)) }).
		TextSize(24).LineHeight(gui.Px(30)).
		Child(gui.Div().H(gui.Px(30)).OverflowHidden().
			Child(gui.PaintFunc(func(c *gui.Canvas, bounds gui.Bounds) {
				gui.HandleInput(w, t.focus, bounds, entity)
				t.paint(c, bounds, w)
			})))
}

type form struct{ first, second gui.Entity[textInput] }

func (f *form) nextField(_ nextField, w *gui.Window, _ *gui.Context[form]) { w.FocusNext() }
func (f *form) prevField(_ prevField, w *gui.Window, _ *gui.Context[form]) { w.FocusPrev() }

func (f *form) Render(_ *gui.Window, cx *gui.Context[form]) gui.Element {
	return gui.Div().Flex().FlexCol().Gap(gui.Px(16)).SizeFull().P(gui.Px(24)).
		Bg(gui.RGB(0xe5e7eb)).
		OnAction(cx.Listener((*form).nextField)).
		OnAction(cx.Listener((*form).prevField)).
		Child(gui.View(f.first)).
		Child(gui.View(f.second))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		if err := cx.BindKeys(bindings...); err != nil {
			return err
		}
		cx.OnAction(func(quit, *gui.Window, *gui.App) { cx.Quit() })
		cx.SetMenus(menus...)
		first := newTextInput(cx, "Type here...")
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Input", Size: gui.Size{Width: 400, Height: 200}},
			func(cx *gui.Context[form]) *form {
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
