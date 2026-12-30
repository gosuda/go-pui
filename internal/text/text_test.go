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
	for i := range got {
		got[i].start = cluster{}
	}
	want := []Row{
		{Runs: []Run{{Font: 1, Glyphs: glyphs[:4]}}, Width: 40},
		{Runs: []Run{{Font: 1, Glyphs: glyphs[4:5]}, {Font: 2, Glyphs: glyphs[5:]}}, X: 40, Width: 30},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
}

func TestElide(t *testing.T) {
	const mark = -1
	for _, tt := range []struct {
		text        string
		width, tail float32
		want        []int // indexes of the glyphs
	}{
		{"abcdef", 45, 1, []int{mark, 3, 4, 5}},
		{"abcdef", 40, 1, []int{mark, 3, 4, 5}},
		{"abcdef", 39, 1, []int{mark, 4, 5}},
		{"abcdef", 5, 1, []int{mark}},
		{"abcdef", 45, 1. / 3, []int{0, 1, mark, 5}},
		{"abcdef", 52, 1. / 3, []int{0, 1, mark, 4, 5}}, // the end gets the space left over
		{"abcdef", 50, 0.5, []int{0, 1, mark, 4, 5}},
		{"abcdef", 5, 1. / 3, []int{mark}},
		{"e\u0301e\u0301e\u0301", 45, 1, []int{mark, 6, 7}},
		{"e\u0301e\u0301e\u0301", 55, 0.5, []int{0, 1, mark, 6, 7}},
	} {
		l := shape(tt.text)
		glyphs := l.Runs[0].Glyphs
		l.Runs = []Run{{Font: 1, Glyphs: glyphs[:4]}, {Font: 2, Glyphs: glyphs[4:]}}
		row := l.Elide(tt.text, tt.width, tt.tail, &Line{Runs: []Run{{Font: 7, Glyphs: []Glyph{{}}}}, Width: 10})
		var got []int
		x := float32(0)
		for _, run := range row.Runs {
			for _, g := range run.Glyphs {
				if got = append(got, g.Index); g.X != x {
					t.Errorf("%q: glyph %d at %v, want %v", tt.text, g.Index, g.X, x)
				}
				x += 10
			}
		}
		if !reflect.DeepEqual(got, tt.want) || row.X != 0 || row.Width != x {
			t.Errorf("%q in %v: glyphs %v at %v, width %v", tt.text, tt.width, got, row.X, row.Width)
		}
		for i, g := range glyphs {
			if g.X != float32(10*i) {
				t.Error("the line was changed")
			}
		}
	}
}

func TestTruncate(t *testing.T) {
	const mark = -1
	for _, tt := range []struct {
		text       string
		wrap       float32 // the width used by Wrap
		row        int
		width      float32
		want       []int // indexes of the glyphs
		start, end float32
	}{
		{"abcdef", 1000, 0, 45, []int{0, 1, 2, mark}, 0, 40},
		{"abcdef", 1000, 0, 40, []int{0, 1, 2, mark}, 0, 40},
		{"abcdef", 1000, 0, 5, []int{mark}, 0, 10},
		{"abc", 1000, 0, 40, []int{0, 1, 2, mark}, 0, 40},
		{"abc", 1000, 0, 39, []int{0, 1, mark}, 0, 30},
		{"ab cd ef", 35, 1, 35, []int{3, 4, mark}, 30, 30},
		{"ab cd", 35, 1, 35, []int{3, 4, mark}, 30, 30},
		{"ab cd", 35, 1, 5, []int{mark}, 30, 10},
		{"ab cdefgh", 35, 1, 35, []int{3, 4, mark}, 30, 30},
		{"e\u0301e\u0301e\u0301", 1000, 0, 45, []int{0, 1, mark}, 0, 30},
	} {
		l := shape(tt.text)
		m := &Line{Runs: []Run{{Font: 7, Glyphs: []Glyph{{}}}}, Width: 10}
		row := l.Truncate(tt.text, l.Wrap(tt.text, tt.wrap)[tt.row], tt.width, m)
		var got []int
		x := row.X
		for _, run := range row.Runs {
			for _, g := range run.Glyphs {
				if got = append(got, g.Index); g.X != x {
					t.Errorf("%q: glyph %d at %v, want %v", tt.text, g.Index, g.X, x)
				}
				x += 10
			}
		}
		if !reflect.DeepEqual(got, tt.want) || row.X != tt.start || row.Width != tt.end {
			t.Errorf("%q in %v: glyphs %v at %v, width %v", tt.text, tt.width, got, row.X, row.Width)
		}
		if m.Runs[0].Glyphs[0].X != 0 {
			t.Error("the mark was changed")
		}
	}
}

func TestSetFeature(t *testing.T) {
	var f Font
	for _, step := range []struct {
		tag   string
		value int
		want  string
	}{
		{"tnum", 1, "tnum=1"},
		{"liga", 0, "liga=0,tnum=1"},
		{"ss01", 12, "liga=0,ss01=12,tnum=1"},
		{"tnum", 0, "liga=0,ss01=12,tnum=0"},
		{"abc", 1, "liga=0,ss01=12,tnum=0"},
		{"abcde", 1, "liga=0,ss01=12,tnum=0"},
		{"ab,d", 1, "liga=0,ss01=12,tnum=0"},
		{"zero", -1, "liga=0,ss01=12,tnum=0"},
	} {
		if f.SetFeature(step.tag, step.value); f.Features != step.want {
			t.Errorf("after %q = %d: features = %q, want %q", step.tag, step.value, f.Features, step.want)
		}
	}
	got := map[string]int{}
	f.EachFeature(func(tag string, value int) { got[tag] = value })
	if len(got) != 3 || got["ss01"] != 12 || got["liga"] != 0 || got["tnum"] != 0 {
		t.Errorf("features = %v", got)
	}
	Font{}.EachFeature(func(tag string, _ int) { t.Errorf("font without features has %q", tag) })
}
