//go:build linux || windows

package desktop

import (
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

func TestTextUnits(t *testing.T) {
	text := []rune("한글 ab  c\nnext")
	for _, tt := range []struct {
		offset, unit int
		want         string
	}{
		{0, unitCharacter, "한"}, {14, unitCharacter, ""}, {-1, unitCharacter, "한"},
		{0, unitWord, "한글 "}, {1, unitWord, "한글 "}, {2, unitWord, "한글 "}, {3, unitWord, "ab  "}, {6, unitWord, "ab  "},
		{7, unitWord, "c\n"}, {8, unitWord, "c\n"}, {9, unitWord, "next"}, {99, unitWord, "next"},
		{0, unitLine, "한글 ab  c\n"}, {8, unitLine, "한글 ab  c\n"}, {9, unitLine, "next"}, {13, unitLine, "next"},
		{3, unitDocument, "한글 ab  c\nnext"},
	} {
		start, end := textUnit(text, tt.offset, tt.unit)
		if got := string(text[start:end]); got != tt.want {
			t.Errorf("unit %d at %d = %q, want %q", tt.unit, tt.offset, got, tt.want)
		}
	}
	if start, end := textUnit(nil, 0, unitWord); start != 0 || end != 0 {
		t.Errorf("unit of no text = %d, %d", start, end)
	}
}

func TestTextPositions(t *testing.T) {
	text := []rune("a😀한b") // 1, 2, 1 and 1 code units
	for units, want := range []int{0, 1, 2, 2, 3, 4, 4} {
		if got := characterIndex(text, units); got != want {
			t.Errorf("character at unit %d = %d, want %d", units, got, want)
		}
	}
	if got, want := unitRange(text, 1, 3), (platform.Range{Start: 1, End: 4}); got != want {
		t.Errorf("units %v, want %v", got, want)
	}
	if got, want := unitRange(text, -1, 9), (platform.Range{End: 5}); got != want {
		t.Errorf("units %v, want %v", got, want)
	}
}

func TestMoveTextSpan(t *testing.T) {
	const text = "ab c\nd\n"
	for _, tt := range []struct {
		from        textSpan
		unit, count int
		want        textSpan
		moved       int
	}{
		{textSpan{0, 1}, unitCharacter, 2, textSpan{2, 3}, 2},
		{textSpan{0, 1}, unitCharacter, 99, textSpan{6, 7}, 6},
		{textSpan{3, 7}, unitCharacter, -2, textSpan{1, 2}, -2},
		{textSpan{1, 2}, unitCharacter, 0, textSpan{1, 2}, 0},
		{textSpan{1, 2}, unitWord, 1, textSpan{3, 5}, 1}, // from the start of the word
		{textSpan{1, 2}, unitWord, 9, textSpan{5, 7}, 2},
		{textSpan{5, 6}, unitWord, -9, textSpan{0, 3}, -2},
		{textSpan{0, 3}, unitWord, -1, textSpan{0, 3}, 0},
		{textSpan{4, 5}, unitWord, -1, textSpan{0, 3}, -1}, // also from the start of the word
		{textSpan{1, 2}, unitLine, 1, textSpan{5, 7}, 1},
		{textSpan{1, 2}, unitLine, 9, textSpan{7, 7}, 2}, // the empty line at the end
		{textSpan{1, 2}, unitDocument, 1, textSpan{1, 2}, 0},
		{textSpan{1, 1}, unitWord, 1, textSpan{3, 3}, 1}, // an empty span stays empty
		{textSpan{4, 4}, unitWord, -1, textSpan{3, 3}, -1},
		{textSpan{1, 1}, unitCharacter, 99, textSpan{7, 7}, 6},
		{textSpan{7, 7}, unitLine, -1, textSpan{5, 5}, -1},
		{textSpan{1, 1}, unitDocument, 5, textSpan{7, 7}, 1},
	} {
		got := tt.from
		if moved := got.move([]rune(text), tt.unit, tt.count); got != tt.want || moved != tt.moved {
			t.Errorf("%v by %d of unit %d = %v (%d), want %v (%d)", tt.from, tt.count, tt.unit, got, moved, tt.want, tt.moved)
		}
	}
	var none textSpan
	if moved := none.move(nil, unitLine, 1); moved != 0 || none != (textSpan{}) {
		t.Errorf("moved %d to %v without a text", moved, none)
	}
}

func TestTextSpanEnds(t *testing.T) {
	for _, tt := range []struct {
		change func(s *textSpan)
		want   textSpan
	}{
		{func(s *textSpan) { s.setStart(1) }, textSpan{1, 4}},
		{func(s *textSpan) { s.setStart(6) }, textSpan{6, 6}},
		{func(s *textSpan) { s.setEnd(6) }, textSpan{2, 6}},
		{func(s *textSpan) { s.setEnd(1) }, textSpan{1, 1}},
		{func(s *textSpan) { s.clamp(3) }, textSpan{2, 3}},
		{func(s *textSpan) { s.clamp(1) }, textSpan{1, 1}},
	} {
		s := textSpan{2, 4}
		if tt.change(&s); s != tt.want {
			t.Errorf("got %v, want %v", s, tt.want)
		}
	}
}

func TestFindInTextSpan(t *testing.T) {
	text := []rune("한ab AB ab")
	for _, tt := range []struct {
		in                   textSpan
		what                 string
		backward, ignoreCase bool
		want                 textSpan
		ok                   bool
	}{
		{textSpan{0, 10}, "ab", false, false, textSpan{1, 3}, true},
		{textSpan{0, 10}, "ab", true, false, textSpan{7, 9}, true},
		{textSpan{2, 9}, "ab", false, true, textSpan{4, 6}, true},
		{textSpan{2, 9}, "ab", true, false, textSpan{7, 9}, true},
		{textSpan{2, 8}, "ab", false, false, textSpan{}, false}, // only a part is inside
		{textSpan{0, 2}, "ab AB", false, false, textSpan{}, false},
		{textSpan{0, 9}, "", false, false, textSpan{}, false},
	} {
		tt.in.clamp(len(text))
		if got, ok := tt.in.find(text, []rune(tt.what), tt.backward, tt.ignoreCase); got != tt.want || ok != tt.ok {
			t.Errorf("%q in %v = %v, %v, want %v, %v", tt.what, tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
