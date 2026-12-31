//go:build linux || windows

package desktop

import (
	"log/slog"
	"math"
	"unicode/utf16"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

// SetInput sets the text field that receives text, or nil. The input method
// follows after the next frame.
func (w *Window) SetInput(input platform.InputHandler) { w.input = input }

// Input returns the text field set by SetInput.
func (w *Window) Input() platform.InputHandler { return w.input }

// updateInput turns the input method on or off, and tells it where the caret is.
func (w *Window) updateInput() {
	if active := w.native.TextInputActive(); active != (w.input != nil) {
		change := w.native.StartTextInput
		if active {
			change = w.native.StopTextInput
		}
		if err := change(); err != nil {
			slog.Error("go-pui: change text input", "error", err)
		}
	}
	if w.input == nil {
		return
	}
	selected, ok := w.input.SelectedRange()
	if !ok {
		return
	}
	x, y, width, height, ok := w.input.Bounds(selected)
	if !ok || w.native == nil {
		return
	}
	unit, _ := w.toPoints(1, 1)
	area := sdl.Rect{X: int32(math.Round(x / unit)), Y: int32(math.Round(y / unit)),
		W: int32(math.Ceil(width / unit)), H: int32(math.Ceil(height / unit))}
	if err := w.native.SetTextInputArea(&area, 0); err != nil {
		slog.Error("go-pui: move the input method", "error", err)
	}
}

// text inserts what a key or the input method typed.
func (w *Window) text(s string) {
	skip := w.skipText
	w.skipText, w.lost = false, ""
	if !skip && w.input != nil && s != "" {
		w.app.hidePointer()
		w.input.Replace(nil, s)
	}
}

// composing shows text that the input method has not finished. The selection
// counts characters, and is negative if there is none.
func (w *Window) composing(s string, start, length int) {
	w.insertLost()
	marked := w.marked
	w.marked = s
	if w.input == nil {
		return
	}
	if s == "" {
		if dropsText(sdl.GetModState()) {
			w.lost = marked
		}
		// Without marked text, this would delete the selection.
		if _, ok := w.input.MarkedRange(); ok {
			w.input.Mark(nil, "", nil)
		}
		return
	}
	w.app.hidePointer()
	characters := []rune(s)
	if start < 0 || start > len(characters) {
		start = len(characters)
	}
	end := min(start+max(length, 0), len(characters))
	from := len(utf16.Encode(characters[:start]))
	w.input.Mark(nil, s, &platform.Range{Start: from, End: from + len(utf16.Encode(characters[start:end]))})
}

// dropsText reports whether SDL ignores text while the modifiers are held. On
// X11, that includes what the input method finishes when Ctrl or Alt goes down.
func dropsText(m sdl.Keymod) bool {
	return m&(sdl.KMOD_CTRL|sdl.KMOD_ALT) != 0 && sdl.GetCurrentVideoDriver() == "x11"
}

// insertLost inserts finished text if the next event shows that SDL dropped it.
func (w *Window) insertLost() {
	s := w.lost
	w.lost = ""
	if s != "" && w.input != nil {
		w.input.Replace(nil, s)
	}
}

// endComposition keeps the marked text when the user clicks or the window loses
// the keyboard. Otherwise the input method would go on with it at the new
// position, or the next composition would replace it.
func (w *Window) endComposition() {
	w.insertLost()
	w.marked = ""
	if w.input == nil {
		return
	}
	if _, ok := w.input.MarkedRange(); !ok {
		return
	}
	w.input.Unmark()
	if w.native == nil {
		return
	}
	// ClearComposition does nothing on Linux. Stopping resets the input method,
	// and SDL drops the text that it then commits, which the field already has.
	// The next frame starts it again.
	if err := w.native.StopTextInput(); err != nil {
		slog.Error("go-pui: end composition", "error", err)
	}
	w.Refresh()
}
