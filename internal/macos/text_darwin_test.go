package macos

import (
	"math"
	"reflect"
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/text"
)

func newTestText(t *testing.T) *TextSystem {
	t.Helper()
	runtime.LockOSThread() // autorelease pools belong to a thread
	t.Cleanup(runtime.UnlockOSThread)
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

func TestShapeFonts(t *testing.T) {
	system := newTestText(t)
	width := func(s string, font text.Font, size float32) float32 { return system.Shape(s, font, size).Width }
	base := width("mill", regular, 16)
	if got := width("mill", text.Font{Weight: 700}, 16); got <= base {
		t.Errorf("bold width = %v, regular = %v", got, base)
	}
	if got := width("mill", regular, 32); got < 1.5*base {
		t.Errorf("width at 32 = %v, at 16 = %v", got, base)
	}
	menlo := text.Font{Family: "Menlo", Weight: 400}
	if i, m := width("iiii", menlo, 16), width("mmmm", menlo, 16); i != m {
		t.Errorf("Menlo widths = %v and %v", i, m)
	}
	if got := width("mill", text.Font{Family: "No Such Font", Weight: 400}, 16); got != base {
		t.Errorf("unknown family width = %v, want %v", got, base)
	}
	if got, want := width("\t", menlo, 16), 4*width(" ", menlo, 16); math.Abs(float64(got-want)) > 0.01 {
		t.Errorf("tab width = %v, want %v", got, want)
	}
	if line := system.Shape("", regular, 16); line.Width != 0 || line.Ascent == 0 || line.Runs != nil {
		t.Errorf("empty line = %+v", line)
	}
}

func TestShapeFallbackFonts(t *testing.T) {
	system := newTestText(t)
	for _, test := range []struct {
		family        string
		italic        bool
		latin, hangul string
	}{
		{"Menlo\nAppleMyungjo", false, "Menlo-Regular", "AppleMyungjo"},
		{"No Such Font\nMenlo\nAppleMyungjo", false, "Menlo-Regular", "AppleMyungjo"},
		{"Menlo\nNo Such Font\nAppleMyungjo", false, "Menlo-Regular", "AppleMyungjo"},
		{"Menlo\nAppleMyungjo", true, "Menlo-Italic", "AppleMyungjo"},
		{"\nAppleMyungjo", false, ".SFNS-Regular", "AppleMyungjo"},
		{"No Such Font\n\nAppleMyungjo", false, ".SFNS-Regular", "AppleMyungjo"},
		{"AppleMyungjo\nMenlo", false, "AppleMyungjo", "AppleMyungjo"},
		{"Zapf Dingbats\n\nAppleMyungjo", false, ".SFNS-Regular", "AppleMyungjo"},
	} {
		line := system.Shape("a한", text.Font{Family: test.family, Weight: 400, Italic: test.italic}, 16)
		var names []string
		for _, run := range line.Runs {
			names = append(names, objc.Send[string](system.fonts[run.Font].Send(sel("fontName")), sel("UTF8String")))
		}
		want := []string{test.latin, test.hangul}
		if test.latin == test.hangul {
			want = want[:1]
		}
		if !reflect.DeepEqual(names, want) {
			t.Errorf("%q: fonts = %q, want %q", test.family, names, want)
		}
	}
}

func TestShapeFontFeatures(t *testing.T) {
	system := newTestText(t)
	tabular := regular
	tabular.SetFeature("tnum", 1)
	width := func(s string, f text.Font) float32 { return system.Shape(s, f, 16).Width }
	if one, zero := width("1", regular), width("0", regular); one >= zero {
		t.Fatalf("1 is %v wide and 0 is %v, want a narrow 1", one, zero)
	}
	if one, zero := width("1", tabular), width("0", tabular); one != zero {
		t.Errorf("tabular widths = %v and %v", one, zero)
	}
	want := width("1", regular) + width("1", tabular)
	if got := system.Shape("11", regular, 16, text.FontChange{Start: 1, Font: tabular}).Width; math.Abs(float64(got-want)) > 0.01 {
		t.Errorf("mixed width = %v, want %v", got, want)
	}
	joined := text.Font{Family: "Helvetica Neue", Weight: 400}
	apart := joined
	apart.SetFeature("liga", 0)
	apart.SetFeature("tnum", 1)
	count := func(f text.Font) int { return len(system.Shape("fi", f, 16).Runs[0].Glyphs) }
	if a, b := count(joined), count(apart); a != 1 || b != 2 {
		t.Errorf("fi has %d glyphs, and %d without ligatures, want 1 and 2", a, b)
	}
	fallback := text.Font{Family: "No Such Font\nMenlo\nAppleMyungjo", Weight: 400, Italic: true}
	fallback.SetFeature("liga", 0)
	var names []string
	for _, run := range system.Shape("a한", fallback, 16).Runs {
		names = append(names, objc.Send[string](system.fonts[run.Font].Send(sel("fontName")), sel("UTF8String")))
	}
	if want := []string{"Menlo-Italic", "AppleMyungjo"}; !reflect.DeepEqual(names, want) {
		t.Errorf("fonts with a feature = %q, want %q", names, want)
	}
}

func rasterize(t *testing.T, system *TextSystem, s string, edit func(*text.Raster)) text.Bitmap {
	t.Helper()
	run := system.Shape(s, regular, 32).Runs[0]
	p := text.Raster{Font: run.Font, Glyph: run.Glyphs[0].ID, Color: run.Color, Scale: 2}
	if edit != nil {
		edit(&p)
	}
	b, err := system.Rasterize(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ink(b text.Bitmap) (sum int) {
	for _, p := range b.Pixels {
		sum += int(p)
	}
	return sum
}

func TestRasterize(t *testing.T) {
	system := newTestText(t)
	b := rasterize(t, system, "L", nil)
	if len(b.Pixels) != b.Width*b.Height || b.Y+b.Height < 0 || b.Y+b.Height > 2 {
		t.Fatalf("bitmap = %d,%d %dx%d", b.X, b.Y, b.Width, b.Height)
	}
	at := func(x, y int) byte { return b.Pixels[y*b.Width+x] }
	if low, high := at(b.Width/2, b.Height-4), at(b.Width/2, 4); low != 255 || high != 0 {
		t.Errorf("L has coverage %d at the bottom and %d at the top", low, high)
	}
	for x := range b.Width {
		if at(x, 0) != 0 || at(x, b.Height-1) != 0 {
			t.Fatal("ink touches the edge of the bitmap")
		}
	}
	shifted := rasterize(t, system, "L", func(p *text.Raster) { p.Shift = 2 })
	if shifted.Width != b.Width+1 || reflect.DeepEqual(shifted.Pixels, b.Pixels) {
		t.Error("shift did not change the bitmap")
	}
	// Core Graphics does not thicken large glyphs, so compare them at a scale of 1.
	thin := rasterize(t, system, "L", func(p *text.Raster) { p.Scale = 1 })
	thick := rasterize(t, system, "L", func(p *text.Raster) { p.Scale, p.Dilation = 1, 4 })
	if ink(thick) <= ink(thin) {
		t.Errorf("dilated ink = %d, plain = %d", ink(thick), ink(thin))
	}
	if space := rasterize(t, system, " ", nil); space.Pixels != nil {
		t.Errorf("space = %+v", space)
	}
	heart := rasterize(t, system, "❤️", nil)
	if len(heart.Pixels) != heart.Width*heart.Height*4 {
		t.Fatalf("heart has %d bytes for %dx%d", len(heart.Pixels), heart.Width, heart.Height)
	}
	center := heart.Pixels[(heart.Height/2*heart.Width+heart.Width/2)*4:]
	if center[2] < 150 || center[0] > 100 || center[3] != 255 {
		t.Errorf("heart center = %v, want red in BGRA", center[:4])
	}
}

func TestToStraightBGRA(t *testing.T) {
	p := []byte{64, 32, 0, 128}
	toStraightBGRA(p)
	if want := []byte{0, 64, 128, 128}; !reflect.DeepEqual(p, want) {
		t.Errorf("got %v, want %v", p, want)
	}
}

func TestItalicFonts(t *testing.T) {
	system := newTestText(t)
	const bold = 1 << 1
	for _, family := range []string{"", "Menlo", "Helvetica Neue"} {
		for _, weight := range []float32{400, 700} {
			upright := text.Font{Family: family, Weight: weight}
			italic := upright
			italic.Italic = true
			traits := func(f text.Font) uint32 {
				return ctFontGetTraits(system.fonts[system.Shape("mill", f, 16).Runs[0].Font])
			}
			before, after := traits(upright), traits(italic)
			if before&fontTraitItalic != 0 || after&fontTraitItalic == 0 || before&bold != after&bold {
				t.Errorf("%q at %v: traits %b, italic %b", family, weight, before, after)
			}
		}
	}
	width := func(weight float32) float32 {
		return system.Shape("mill", text.Font{Weight: weight, Italic: true}, 16).Width
	}
	if light, regular, semibold := width(300), width(400), width(600); light == regular || semibold <= regular {
		t.Errorf("italic widths: light %v, regular %v, semibold %v", light, regular, semibold)
	}
}

func TestShapeChangesFonts(t *testing.T) {
	system := newTestText(t)
	bold, menlo := text.Font{Weight: 700}, text.Font{Family: "Menlo", Weight: 400}
	font := func(f text.Font) text.FontID { return system.Shape("m", f, 16).Runs[0].Font }
	// The emoji takes two UTF-16 units and four bytes.
	line := system.Shape("m😀mmm", regular, 16, text.FontChange{Start: 5, Font: bold}, text.FontChange{Start: 6, Font: menlo}, text.FontChange{Start: 7, Font: regular})
	got := map[int]text.FontID{}
	for _, run := range line.Runs {
		for _, g := range run.Glyphs {
			got[g.Index] = run.Font
		}
	}
	delete(got, 1)
	if want := map[int]text.FontID{0: font(regular), 5: font(bold), 6: font(menlo), 7: font(regular)}; !reflect.DeepEqual(got, want) {
		t.Errorf("fonts = %v, want %v", got, want)
	}
	plain := system.Shape("m", regular, 16)
	if line.Ascent != plain.Ascent || line.Descent != plain.Descent {
		t.Errorf("ascent %v and descent %v, want %v and %v", line.Ascent, line.Descent, plain.Ascent, plain.Descent)
	}
}
