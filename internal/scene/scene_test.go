package scene

import (
	"reflect"
	"testing"
)

func TestBatchesSplitByKindAndPage(t *testing.T) {
	var s Scene
	s.AddGlyph(Glyphs, 0, Glyph{})
	s.AddGlyph(Glyphs, 0, Glyph{})
	s.AddGlyph(Glyphs, 1, Glyph{})
	s.AddGlyph(ColorGlyphs, 1, Glyph{})
	s.AddQuad(Quad{})
	want := []Batch{
		{Kind: Glyphs, Count: 2},
		{Kind: Glyphs, Page: 1, Start: 2, Count: 1},
		{Kind: ColorGlyphs, Page: 1, Start: 3, Count: 1},
		{Kind: Quads, Count: 1},
	}
	if !reflect.DeepEqual(s.Batches, want) {
		t.Errorf("batches = %v, want %v", s.Batches, want)
	}
}
