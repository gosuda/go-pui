//go:build linux || windows

package desktop

import (
	"math"
	"reflect"
	"runtime"
	"testing"

	"github.com/gosuda/go-pui/internal/text"
)

func newTestText(t *testing.T) *TextSystem {
	t.Helper()
	system, err := NewTextSystem()
	if err != nil {
		t.Fatal(err)
	}
	return system
}

var regular = text.Font{Weight: 400}

func TestShapeMapsGlyphsToBytes(t *testing.T) {
	system := newTestText(t)
	line := system.Shape("a안😀b", regular, 16)
	var indices []int
	var colors []bool
	x := float32(-1)
	for _, run := range line.Runs {
		for _, g := range run.Glyphs {
			indices, colors = append(indices, g.Index), append(colors, run.Color)
			if g.X <= x || g.ID == 0 {
				t.Errorf("glyph %+v after x = %v", g, x)
			}
			x = g.X
		}
	}
	if want := []int{0, 1, 4, 8}; !reflect.DeepEqual(indices, want) {
		t.Errorf("indices = %v, want %v", indices, want)
	}
	if want := []bool{false, false, true, false}; !reflect.DeepEqual(colors, want) {
		t.Errorf("colors = %v, want %v", colors, want)
	}
	if line.Width <= x || line.Ascent <= line.Descent || line.Descent <= 0 {
		t.Errorf("metrics = %v, %v, %v", line.Width, line.Ascent, line.Descent)
	}
}

func TestShapeOrdersMixedDirections(t *testing.T) {
	system := newTestText(t)
	for s, want := range map[string][]int{
		"ab שלום cd":         {0, 1, 2, 9, 7, 5, 3, 11, 12, 13},
		"ab שלום 12 שלום cd": {0, 1, 2, 21, 19, 17, 15, 14, 12, 13, 11, 9, 7, 5, 3, 23, 24, 25},
	} {
		var indices []int
		for _, run := range system.Shape(s, regular, 16).Runs {
			for _, g := range run.Glyphs {
				indices = append(indices, g.Index)
			}
		}
		if !reflect.DeepEqual(indices, want) {
			t.Errorf("%q: indices = %v, want %v", s, indices, want)
		}
	}
}

func TestEmojiPresentation(t *testing.T) {
	system := newTestText(t)
	for s, want := range map[string]bool{"😀": true, "⚡": true, "❤️": true, "❤": false, "👨‍👩‍👧": true, "🇰🇷": true, "1️⃣": true, "1": false, "한": false} {
		if s == "🇰🇷" && runtime.GOOS == "windows" {
			continue // its emoji font has no flags
		}
		line := system.Shape(s, regular, 16)
		if len(line.Runs) != 1 || line.Runs[0].Color != want {
			t.Errorf("%q: runs = %+v, want one with color = %v", s, line.Runs, want)
		}
	}
}

func TestShapeStopsAtTabs(t *testing.T) {
	system := newTestText(t)
	tab := 4 * system.Shape(" ", regular, 16).Width
	for s, want := range map[string]float32{"\tb": tab, "i\tb": tab, "\t\tb": 2 * tab, "wwwwww\tb": 0} {
		line := system.Shape(s, regular, 16)
		last := line.Runs[len(line.Runs)-1]
		x := last.Glyphs[len(last.Glyphs)-1].X
		stops := float64(x / tab)
		if math.Abs(stops-math.Round(stops)) > 0.01 || want != 0 && math.Abs(float64(x-want)) > 0.1 {
			t.Errorf("%q: b is at %v, want %v, with stops every %v", s, x, want, tab)
		}
	}
}

func TestShapeEmptyLine(t *testing.T) {
	system := newTestText(t)
	empty, full := system.Shape("", regular, 16), system.Shape("a", regular, 16)
	if len(empty.Runs) != 0 || empty.Width != 0 || empty.Ascent != full.Ascent || empty.Descent != full.Descent {
		t.Errorf("empty line = %+v, want the height of %+v", empty, full)
	}
}

func TestShapeChangesFonts(t *testing.T) {
	system := newTestText(t)
	bold := text.Font{Weight: 700}
	line := system.Shape("abc", regular, 16, text.FontChange{Start: 1, Font: bold}, text.FontChange{Start: 2, Font: regular})
	if len(line.Runs) != 3 {
		t.Fatalf("runs = %+v, want 3", line.Runs)
	}
	thin, thick := system.Shape("a", regular, 16).Runs[0].Font, system.Shape("a", bold, 16).Runs[0].Font
	if thin == thick {
		t.Fatal("bold text has the regular font")
	}
	for i, want := range []text.FontID{thin, thick, thin} {
		if line.Runs[i].Font != want {
			t.Errorf("font of run %d = %v, want %v", i, line.Runs[i].Font, want)
		}
	}

	line = system.Shape("a b", regular, 16, text.FontChange{Start: 1, Font: bold})
	if len(line.Runs) != 2 || line.Runs[1].Font != thick || line.Runs[1].Glyphs[0].Index != 1 {
		t.Errorf("runs = %+v, want bold from the space on", line.Runs)
	}
	line = system.Shape("🎉b", bold, 16)
	if len(line.Runs) != 2 || line.Runs[1].Font != thick {
		t.Errorf("runs = %+v, want bold after the emoji", line.Runs)
	}
}

func TestShapeFallbackFonts(t *testing.T) {
	system := newTestText(t)
	// The first font does not have the character, unlike the second one.
	mono, serif, s := "DejaVu Sans Mono", "Noto Serif CJK KR", "한"
	if runtime.GOOS == "windows" {
		mono, serif, s = "Consolas", "Times New Roman", "ש"
	}
	face := func(s, family string) string {
		runs := system.Shape(s, text.Font{Family: family, Weight: 400}, 16).Runs
		name, _ := system.fontMap.FontMetadata(system.fonts[runs[0].Font].face.Font)
		return name
	}
	first, second, standard := face("a", mono), face(s, serif), face("a", "")
	if first == standard || second == face(s, "") || first == second {
		t.Fatalf("fonts %q, %q and %q are not installed or not different", first, second, standard)
	}
	for _, test := range []struct{ family, latin, other string }{
		{mono + "\n" + serif, first, second},
		{"No Such Font\n" + mono + "\nNo Such Font\n" + serif, first, second},
		{"\n" + mono, standard, face(s, "")},
		{serif + "\n" + mono, face("a", serif), second},
	} {
		if latin, other := face("a", test.family), face(s, test.family); latin != test.latin || other != test.other {
			t.Errorf("%q: fonts = %q and %q, want %q and %q", test.family, latin, other, test.latin, test.other)
		}
	}
	if runtime.GOOS == "linux" { // the system font of Windows has the character
		if got := face(s, "\n"+serif); got != second {
			t.Errorf("font after the system font = %q, want %q", got, second)
		}
		if got, want := face(s, "DejaVu Serif"), face(s, ""); got != want {
			t.Errorf("font after the last name = %q, want the system font %q", got, want)
		}
	}
}

func TestShapeFontFeatures(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs DejaVu Sans, which has ligatures")
	}
	system := newTestText(t)
	joined := text.Font{Family: "DejaVu Sans", Weight: 400}
	apart := joined
	apart.SetFeature("liga", 0)
	for _, test := range []struct {
		s       string
		font    text.Font
		changes []text.FontChange
		want    []int // the first byte of each glyph
		runs    int
	}{
		{"fi", joined, nil, []int{0}, 1},
		{"fi", apart, nil, []int{0, 1}, 1},
		{"fifi", joined, []text.FontChange{{Start: 2, Font: apart}}, []int{0, 2, 3}, 2},
		{"fifi", apart, []text.FontChange{{Start: 2, Font: joined}}, []int{0, 1, 2}, 2},
		{"שfi", apart, nil, []int{0, 2, 3}, 2},
	} {
		var got []int
		runs := system.Shape(test.s, test.font, 16, test.changes...).Runs
		for _, run := range runs {
			for _, g := range run.Glyphs {
				got = append(got, g.Index)
			}
		}
		if !reflect.DeepEqual(got, test.want) || len(runs) != test.runs {
			t.Errorf("%q with %q and %v: %d runs with glyphs at %v, want %d and %v", test.s, test.font.Features, test.changes, len(runs), got, test.runs, test.want)
		}
	}
}

func TestRasterizeScalesAndShifts(t *testing.T) {
	system := newTestText(t)
	// measure returns the size of the ink and its center, from the glyph's origin.
	measure := func(s string, scale float32, shift uint8) (width, height int, center float64) {
		run := system.Shape(s, regular, 32).Runs[0]
		b, err := system.Rasterize(text.Raster{Font: run.Font, Glyph: run.Glyphs[0].ID, Color: run.Color, Scale: scale, Shift: shift})
		if err != nil {
			t.Fatal(err)
		}
		depth := len(b.Pixels) / (b.Width * b.Height)
		sum, left, top, right, bottom := 0.0, b.Width, b.Height, 0, 0
		for i := depth - 1; i < len(b.Pixels); i += depth {
			if v := float64(b.Pixels[i]); v > 0 {
				x, y := i/depth%b.Width, i/depth/b.Width
				left, top, right, bottom = min(left, x), min(top, y), max(right, x+1), max(bottom, y+1)
				sum, center = sum+v, center+v*(float64(b.X+x)+0.5)
			}
		}
		if left == 0 || top == 0 || right == b.Width || bottom == b.Height {
			t.Errorf("%q touches the edge of its bitmap", s)
		}
		return right - left, bottom - top, center / sum
	}
	for _, s := range []string{"g", "한", "🎉"} {
		w1, h1, c1 := measure(s, 1, 0)
		w2, h2, c2 := measure(s, 2, 0)
		if d := w2 - 2*w1; d < -3 || d > 3 {
			t.Errorf("%q: width %d at scale 1 and %d at scale 2", s, w1, w2)
		}
		if d := h2 - 2*h1; d < -3 || d > 3 {
			t.Errorf("%q: height %d at scale 1 and %d at scale 2", s, h1, h2)
		}
		if math.Abs(c2-2*c1) > 1 {
			t.Errorf("%q: center %v at scale 1 and %v at scale 2", s, c1, c2)
		}
	}
	for _, s := range []string{"g", "한"} {
		_, _, from := measure(s, 1, 0)
		if _, _, to := measure(s, 1, 2); math.Abs(to-from-0.5) > 0.05 {
			t.Errorf("%q moved by %v, want 0.5", s, to-from)
		}
	}
	if b, err := system.Rasterize(text.Raster{Font: system.Shape(" ", regular, 32).Runs[0].Font, Glyph: system.Shape(" ", regular, 32).Runs[0].Glyphs[0].ID, Scale: 1}); err != nil || len(b.Pixels) != 0 {
		t.Errorf("space = %+v, %v", b, err)
	}
}
