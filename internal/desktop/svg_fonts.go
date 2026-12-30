//go:build linux || windows

package desktop

import (
	"slices"
	"sync"

	"github.com/xo/okage/svg"
)

// svgFonts finds the fonts for text in SVGs. The fonts of the system are only
// listed once an SVG has text, as most icons have none. It can be used from any
// goroutine.
type svgFonts struct{ load func() *svg.FontDatabase }

var systemSVGFonts = svgFonts{sync.OnceValue(func() *svg.FontDatabase {
	db := svg.NewFontDatabase()
	db.LoadOSFonts()
	chooseGenericFamilies(db)
	return db
})}

func (f svgFonts) SelectFont(font *svg.Font) (svg.FontKey, bool) { return f.load().SelectFont(font) }

// SelectFallback returns the font with c that looks most like the first one in
// used. The database alone returns any font, so that Korean in regular text
// could be bold.
func (f svgFonts) SelectFallback(c rune, font *svg.Font, used []svg.FontKey) (best svg.FontKey, found bool) {
	db := f.load()
	if len(used) == 0 {
		return 0, false
	}
	base, ok := db.Face(used[0])
	if !ok {
		return 0, false
	}
	least := 0
	tried := slices.Clone(used)
	for {
		key, ok := db.SelectFallback(c, font, tried)
		if !ok {
			return best, found
		}
		face, _ := db.Face(key)
		difference := max(int(face.Weight), int(base.Weight)) - min(int(face.Weight), int(base.Weight))
		if face.Style != base.Style {
			difference += 1000 // more than any weight
		}
		if !found || difference < least {
			best, least, found = key, difference, true
		}
		if least == 0 {
			return best, true
		}
		tried = append(tried, key)
	}
}

func (f svgFonts) Load(key svg.FontKey) (svg.FontData, bool) { return f.load().Load(key) }

// chooseGenericFamilies sets families such as sans-serif to fonts that exist.
// Text whose own font is missing gets the serif one, so that is never left out.
func chooseGenericFamilies(db *svg.FontDatabase) {
	installed := map[string]bool{}
	first := ""
	for face := range db.Faces() {
		for _, family := range face.Families {
			installed[family.Name] = true
			if first == "" {
				first = family.Name
			}
		}
	}
	for _, generic := range []struct {
		candidates []string
		set        func(string)
	}{
		{svg.SerifCandidates, db.SetSerifFamily},
		{svg.SansSerifCandidates, db.SetSansSerifFamily},
		{svg.MonospaceCandidates, db.SetMonospaceFamily},
		{svg.CursiveCandidates, db.SetCursiveFamily},
		{svg.FantasyCandidates, db.SetFantasyFamily},
	} {
		name := first
		for _, candidate := range generic.candidates {
			if installed[candidate] {
				name = candidate
				break
			}
		}
		generic.set(name)
	}
}
