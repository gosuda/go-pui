//go:build linux || windows

package desktop

import (
	"bytes"
	"sync"
	"testing"

	"github.com/xo/okage/svg"
)

// textPixels draws text and returns the pixels and how many are not empty.
func textPixels(t *testing.T, attributes, s string) (pixels []byte, count int) {
	t.Helper()
	pixels, err := RasterizeSVG(newSVG(`viewBox="0 0 100 40"`, `<text x="5" y="30" font-size="24" `+attributes+`>`+s+`</text>`), 100, 40)
	if err != nil {
		t.Fatal(err)
	}
	for i := 3; i < len(pixels); i += 4 {
		if pixels[i] != 0 {
			count++
		}
	}
	return pixels, count
}

func TestSVGText(t *testing.T) {
	for name, tt := range map[string]struct{ attributes, text string }{
		"no family":            {``, "Text"},
		"sans-serif":           {`font-family="sans-serif"`, "Text"},
		"family not installed": {`font-family="No Such Font"`, "Text"},
		"Korean":               {`font-family="sans-serif"`, "한글"},
		"Korean, not found":    {`font-family="No Such Font"`, "한글"},
	} {
		if _, count := textPixels(t, tt.attributes, tt.text); count < 100 {
			t.Errorf("%s: %d pixels, want text", name, count)
		}
	}
	// Fonts that stand in for others keep the weight.
	_, regular := textPixels(t, `font-family="No Such Font"`, "한글")
	_, bold := textPixels(t, `font-family="No Such Font" font-weight="bold"`, "한글")
	if regular >= bold {
		t.Errorf("%d pixels in regular text and %d in bold text", regular, bold)
	}
	first, _ := textPixels(t, `font-family="sans-serif"`, "한")
	second, _ := textPixels(t, `font-family="sans-serif"`, "글")
	if bytes.Equal(first, second) {
		t.Error("two Korean characters look the same")
	}
}

func TestSVGTextInGoroutines(t *testing.T) {
	want, _ := textPixels(t, ``, "a한")
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for range 10 {
				if got, _ := textPixels(t, ``, "a한"); !bytes.Equal(got, want) {
					t.Error("another result")
				}
			}
		})
	}
	group.Wait()
}

func TestSVGFontsAreLoadedForTextOnly(t *testing.T) {
	loads := 0
	old := systemSVGFonts
	defer func() { systemSVGFonts = old }()
	systemSVGFonts = svgFonts{func() *svg.FontDatabase { loads++; return old.load() }}
	if _, err := RasterizeSVG(newSVG(`viewBox="0 0 2 2"`, `<path d="M0 0h1v1H0z"/>`), 8, 8); err != nil || loads != 0 {
		t.Errorf("fonts loaded %d times for a shape, error %v", loads, err)
	}
	if textPixels(t, ``, "a"); loads == 0 {
		t.Error("fonts not loaded for text")
	}
}

func TestGenericFamilies(t *testing.T) {
	db := svg.NewFontDatabase()
	add := func(names ...string) {
		var families []svg.FontFamilyName
		for _, name := range names {
			families = append(families, svg.FontFamilyName{Name: name})
		}
		db.PushFaceInfo(svg.FaceInfo{Families: families})
	}
	add("First", "Second")
	add(svg.MonospaceCandidates[1])
	add(svg.MonospaceCandidates[0])
	chooseGenericFamilies(db)
	for kind, want := range map[svg.FontFamilyKind]string{
		svg.FontFamilyMonospace: svg.MonospaceCandidates[0],
		svg.FontFamilySerif:     "First",
		svg.FontFamilyCursive:   "First",
	} {
		if got := db.FamilyName(svg.FontFamily{Kind: kind}); got != want {
			t.Errorf("family %d = %q, want %q", kind, got, want)
		}
	}
}

func TestSVGFallbackLooksLikeTheFirstFont(t *testing.T) {
	system := systemSVGFonts.load()
	var korean *svg.FaceInfo
	for face := range system.Faces() {
		if _, ok := system.NominalGlyph(face.ID, '한'); ok {
			korean = face
			break
		}
	}
	if korean == nil {
		t.Skip("no Korean font")
	}
	db := svg.NewFontDatabase()
	add := func(weight uint16, style svg.FontStyle) svg.FontKey {
		face := *korean
		face.Weight, face.Style = weight, style
		return db.PushFaceInfo(face)
	}
	base := add(400, svg.FontStyleNormal)
	italic := add(400, svg.FontStyleItalic)
	bold := add(700, svg.FontStyleNormal)
	medium := add(500, svg.FontStyleNormal)
	fonts := svgFonts{func() *svg.FontDatabase { return db }}
	used := []svg.FontKey{base}
	for _, want := range []svg.FontKey{medium, bold, italic} {
		got, ok := fonts.SelectFallback('한', nil, used)
		if !ok || got != want {
			t.Fatalf("after %v: font %d, %v, want %d", used, got, ok, want)
		}
		used = append(used, got)
	}
	if got, ok := fonts.SelectFallback('한', nil, used); ok {
		t.Errorf("font %d although all were used", got)
	}
	if _, ok := fonts.SelectFallback('한', nil, nil); ok {
		t.Error("a font without a first one")
	}
}
