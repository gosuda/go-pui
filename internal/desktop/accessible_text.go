//go:build linux || windows

package desktop

import (
	"slices"
	"unicode"
	"unicode/utf16"

	"github.com/gosuda/go-pui/internal/platform"
)

// Units of text.
const (
	unitCharacter = iota
	unitWord
	unitLine // the whole paragraph, as InputHandler does not know where lines wrap
	unitDocument
)

// textUnit returns the unit of text around a character.
func textUnit(text []rune, offset, unit int) (start, end int) {
	offset = min(max(offset, 0), len(text))
	start, end = offset, offset
	switch unit {
	case unitCharacter:
		return start, min(offset+1, len(text))
	case unitWord: // with the space after it
		space := func(i int) bool { return unicode.IsSpace(text[i]) }
		for start > 0 && (start == len(text) || space(start) || !space(start-1)) {
			start--
		}
		end = start
		for end < len(text) && !space(end) {
			end++
		}
		for end < len(text) && space(end) {
			end++
		}
	case unitLine:
		for start > 0 && text[start-1] != '\n' {
			start--
		}
		for end < len(text) && text[end] != '\n' {
			end++
		}
		end = min(end+1, len(text))
	default:
		return 0, len(text)
	}
	return start, end
}

// utf16Len returns the number of UTF-16 code units of a text.
func utf16Len(text []rune) (n int) {
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}

// unitRange converts a range of characters to UTF-16 code units.
func unitRange(text []rune, start, end int) platform.Range {
	units := func(n int) int { return utf16Len(text[:min(max(n, 0), len(text))]) }
	return platform.Range{Start: units(start), End: units(end)}
}

// characterIndex converts a position in UTF-16 code units to characters.
func characterIndex(text []rune, units int) int {
	for i, r := range text {
		if units <= 0 {
			return i
		}
		units -= utf16.RuneLen(r)
	}
	return len(text)
}

// selectedCharacters returns the selection of a text field. The caret is at the
// end.
func selectedCharacters(n *platform.AccessibleNode) (start, end int) {
	text := []rune(n.Value)
	return characterIndex(text, n.Selection.Start), characterIndex(text, n.Selection.End)
}

// textSpan is a part of a text in characters.
type textSpan struct{ start, end int }

// clamp keeps the span inside a text of n characters.
func (s *textSpan) clamp(n int) {
	s.end = min(max(s.end, 0), n)
	s.start = min(max(s.start, 0), s.end)
}

// setStart and setEnd move one end, and the other one if it would be passed.
func (s *textSpan) setStart(at int) { s.start, s.end = at, max(s.end, at) }
func (s *textSpan) setEnd(at int)   { s.start, s.end = min(s.start, at), at }

// move moves the span by units, and returns by how many. An empty span stays
// empty, and another one becomes the unit at its new place.
func (s *textSpan) move(text []rune, unit, count int) int {
	if s.start == s.end {
		at, moved := moveByUnit(text, s.start, unit, count)
		s.start, s.end = at, at
		return moved
	}
	start, _ := textUnit(text, s.start, unit)
	at, moved := moveByUnit(text, start, unit, count)
	// There is no unit after the text, but an empty line after a final line break.
	if at == len(text) && moved > 0 && (unit != unitLine || text[at-1] != '\n') {
		moved--
		at, _ = textUnit(text, at-1, unit)
	}
	if moved != 0 {
		s.start, s.end = textUnit(text, at, unit)
	}
	return moved
}

// moveByUnit returns the start of the unit that is count units away, or an end
// of the text, and the number of units on the way.
func moveByUnit(text []rune, at, unit, count int) (to, moved int) {
	for ; moved < count && at < len(text); moved++ {
		_, at = textUnit(text, at, unit)
	}
	for ; moved > count && at > 0; moved-- {
		start, _ := textUnit(text, at, unit)
		if start == at {
			start, _ = textUnit(text, at-1, unit)
		}
		at = start
	}
	return at, moved
}

// find returns the first or last place of a text inside the span.
func (s textSpan) find(text, what []rune, backward, ignoreCase bool) (textSpan, bool) {
	same := func(a, b rune) bool {
		return a == b || ignoreCase && unicode.ToLower(a) == unicode.ToLower(b)
	}
	count := s.end - s.start - len(what) + 1
	if len(what) == 0 {
		return textSpan{}, false
	}
	for i := range max(count, 0) {
		at := s.start + i
		if backward {
			at = s.start + count - 1 - i
		}
		if slices.EqualFunc(text[at:at+len(what)], what, same) {
			return textSpan{at, at + len(what)}, true
		}
	}
	return textSpan{}, false
}
