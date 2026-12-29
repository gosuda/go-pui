package macos

import (
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

func TestGlyphsAreCopiedFromTheAtlas(t *testing.T) {
	system := newTestText(t)
	r := newTestRenderer(t)
	system.atlas = r.atlas
	var s scene.Scene
	draw := func(str string, x, y float32, color scene.Color) (scene.Rect, text.Bitmap) {
		run := system.Shape(str, regular, 32).Runs[0]
		p := text.Raster{Font: run.Font, Glyph: run.Glyphs[0].ID, Color: run.Color, Scale: 1}
		tile, err := system.Glyph(p)
		if err != nil {
			t.Fatal(err)
		}
		if again, _ := system.Glyph(p); again != tile {
			t.Errorf("second tile = %v, want %v", again, tile)
		}
		bitmap, err := system.Rasterize(p)
		if err != nil {
			t.Fatal(err)
		}
		kind := scene.Glyphs
		if run.Color {
			kind = scene.ColorGlyphs
		}
		size := scene.Rect{Width: float32(tile.Width), Height: float32(tile.Height)}
		bounds, source := size, size
		bounds.X, bounds.Y = x, y
		source.X, source.Y = float32(tile.X), float32(tile.Y)
		s.AddGlyph(kind, tile.Page, scene.Glyph{Bounds: bounds, Tile: source, Color: color,
			ContentMask: scene.Rect{Width: side, Height: side}})
		return bounds, bitmap
	}
	draw("m", 0, 0, red) // moves the next glyph away from the page's corner
	at, bitmap := draw("g", 50, 3, green)
	heart, _ := draw("❤️", 40, 50, scene.Color{A: 0.5})
	pixels := renderWith(t, r, &s)
	for y := range bitmap.Height {
		for x := range bitmap.Width {
			expect(t, pixels, int(at.X)+x, int(at.Y)+y, pixel{G: int(bitmap.Pixels[y*bitmap.Width+x])})
		}
	}
	center := pixels(int(heart.X+heart.Width/2), int(heart.Y+heart.Height/2))
	if center.R < 75 || center.R > 128 || center.B > 50 {
		t.Errorf("half transparent heart = %v", center)
	}
	if len(s.Batches) != 2 {
		t.Errorf("batches = %v", s.Batches)
	}
}

func TestPagePlacesImagesWithoutOverlap(t *testing.T) {
	const size = 400
	p := page{size: size}
	var used [size][size]bool
	filled := 0
	for i := 0; ; i++ {
		w, h := 5+i*7%20, 5+i*11%30
		x, y, ok := p.place(w, h)
		if !ok {
			break
		}
		filled += w * h
		for dy := range h {
			for dx := range w {
				if used[y+dy][x+dx] {
					t.Fatalf("image %d overlaps at %d,%d", i, x+dx, y+dy)
				}
				used[y+dy][x+dx] = true
			}
		}
	}
	if share := float64(filled) / (size * size); share < 0.5 {
		t.Errorf("filled only %.2f of the page", share)
	}
	if _, _, ok := (&page{size: 10}).place(11, 1); ok {
		t.Error("placed an image wider than the page")
	}
}

func TestAtlasTrims(t *testing.T) {
	newTestText(t)
	a := newTestRenderer(t).atlas
	big := text.Bitmap{Width: pageSize, Height: pageSize, Pixels: make([]byte, pageSize*pageSize)}
	for i := range maxPages + 1 {
		a.trim()
		tile, err := a.add(big, false)
		if err != nil || tile.Page != i {
			t.Fatalf("tile %d = %+v, %v", i, tile, err)
		}
	}
	a.trim()
	if len(a.pages) != 0 {
		t.Errorf("%d pages remain", len(a.pages[false]))
	}
	if _, err := a.add(text.Bitmap{Width: maxTextureSize + 1, Height: 1, Pixels: []byte{0}}, false); err == nil {
		t.Error("accepted a glyph larger than a texture")
	}
}
