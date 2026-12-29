package text

import (
	"reflect"
	"testing"
)

// shape gives every character a width of 10.
func shape(s string) *Line {
	if s == "" {
		return &Line{} // runs are never empty
	}
	l := &Line{Runs: []Run{{}}}
	for i := range s {
		l.Runs[0].Glyphs = append(l.Runs[0].Glyphs, Glyph{X: l.Width, Index: i})
		l.Width += 10
	}
	return l
}

func rows(l *Line, s string, width float32) []string {
	var starts []int
	for _, row := range l.Wrap(s, width) {
		start := len(s)
		if len(row.Runs) > 0 {
			start = row.Runs[0].Glyphs[0].Index
		}
		starts = append(starts, start)
	}
	var out []string
	for i, start := range starts {
		end := len(s)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		out = append(out, s[start:end])
	}
	return out
}

func TestWrap(t *testing.T) {
	for _, tt := range []struct {
		text  string
		width float32
		want  []string
	}{
		{"", 50, []string{""}},
		{"one two", 70, []string{"one two"}},
		{"one two", 69, []string{"one ", "two"}},
		{"one two three", 40, []string{"one ", "two ", "thre", "e"}},
		{" abcdef", 30, []string{" ab", "cde", "f"}},
		{"abcdef", 25, []string{"ab", "cd", "ef"}},
		{"abc", 5, []string{"a", "b", "c"}},
		{"a bcdefgh", 30, []string{"a ", "bcd", "efg", "h"}},
		{"안녕하세요 세계", 30, []string{"안녕하", "세요 ", "세계"}},
		{"e\u0301e\u0301", 20, []string{"e\u0301", "e\u0301"}},
	} {
		if got := rows(shape(tt.text), tt.text, tt.width); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("wrap %q at %v = %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
}

func TestCharacterPositions(t *testing.T) {
	s := "a한b" // starts at bytes 0, 1 and 4
	l := shape(s)
	for index, want := range []float32{0, 10, 20, 20, 20, 30} {
		if got := l.XForIndex(index); got != want {
			t.Errorf("x for index %v = %v, want %v", index, got, want)
		}
	}
	for _, tt := range []struct {
		x           float32
		at, closest int // at is -1 past the end
	}{
		{-5, 0, 0}, {0, 0, 0}, {5, 0, 0}, {6, 0, 1}, {10, 1, 1}, {16, 1, 4}, {25, 4, 4}, {26, 4, 5}, {30, -1, 5}, {99, -1, 5},
	} {
		at, ok := l.IndexForX(tt.x)
		if !ok {
			at = -1
		}
		if at != tt.at {
			t.Errorf("index for x %v = %v, want %v", tt.x, at, tt.at)
		}
		if got := l.ClosestIndexForX(s, tt.x); got != tt.closest {
			t.Errorf("closest index for x %v = %v, want %v", tt.x, got, tt.closest)
		}
	}
	if got := shape("").ClosestIndexForX("", 5); got != 0 {
		t.Errorf("closest index in an empty line = %v", got)
	}
}

func TestWrapAcrossRuns(t *testing.T) {
	l := shape("one two")
	glyphs := l.Runs[0].Glyphs
	l.Runs = []Run{{Font: 1, Glyphs: glyphs[:5]}, {Font: 2, Glyphs: glyphs[5:]}}
	got := l.Wrap("one two", 40)
	want := []Row{
		{Runs: []Run{{Font: 1, Glyphs: glyphs[:4]}}, Width: 40},
		{Runs: []Run{{Font: 1, Glyphs: glyphs[4:5]}, {Font: 2, Glyphs: glyphs[5:]}}, X: 40, Width: 30},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
}
