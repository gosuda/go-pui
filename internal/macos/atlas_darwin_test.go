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

func TestMasksAreCopiedFromTheAtlas(t *testing.T) {
	system := newTestText(t)
	r := newTestRenderer(t)
	system.atlas = r.atlas
	key := scene.MaskKey{Shape: 1, Column: 2, Row: 3}
	if _, ok := system.Mask(key); ok {
		t.Error("found an image that was not added")
	}
	tile, err := system.AddMask(key, text.Bitmap{Width: 2, Height: 2, Pixels: []byte{255, 0, 0, 255}})
	if err != nil || tile.Width != 2 || tile.Height != 2 {
		t.Fatalf("tile = %+v, %v", tile, err)
	}
	if got, ok := system.Mask(key); !ok || got != tile {
		t.Errorf("tile = %+v, %v, want %+v", got, ok, tile)
	}
	if _, ok := system.Mask(scene.MaskKey{Shape: 1, Column: 3, Row: 2}); ok {
		t.Error("found the image of another part")
	}
	var s scene.Scene
	s.AddGlyph(scene.Glyphs, tile.Page, scene.Glyph{Bounds: scene.Rect{X: 5, Y: 6, Width: 2, Height: 2}, Color: green,
		Tile: scene.Rect{X: float32(tile.X), Y: float32(tile.Y), Width: 2, Height: 2}, ContentMask: scene.Rect{Width: side, Height: side}})
	pixels := renderWith(t, r, &s)
	expect(t, pixels, 5, 6, pixel{G: 255})
	expect(t, pixels, 6, 6, pixel{})
	expect(t, pixels, 6, 7, pixel{G: 255})

	empty := scene.MaskKey{Shape: 2}
	if tile, err := system.AddMask(empty, text.Bitmap{}); err != nil || tile != (scene.Tile{}) {
		t.Errorf("tile = %+v, %v, want an empty one", tile, err)
	}
	if _, ok := system.Mask(empty); !ok {
		t.Error("an empty image was not kept")
	}
	big := scene.MaskKey{Shape: 3}
	if _, err := system.AddMask(big, text.Bitmap{Width: maxTextureSize + 1, Height: 1, Pixels: []byte{0}}); err == nil {
		t.Error("accepted an image larger than a texture")
	}
	if tile, ok := system.Mask(big); !ok || tile != (scene.Tile{}) {
		t.Errorf("tile = %+v, %v after an error, want an empty one", tile, ok)
	}
	r.atlas.pages[false] = append(r.atlas.pages[false], make([]*page, maxPages)...)
	for i, p := range r.atlas.pages[false] {
		if p == nil {
			r.atlas.pages[false][i] = &page{}
		}
	}
	r.atlas.trim()
	if len(r.atlas.masks) != 0 {
		t.Errorf("%d images remain without their pages", len(r.atlas.masks))
	}
	for i := range maxMasks + 1 {
		if r.atlas.trim(); len(r.atlas.masks) != i {
			t.Fatalf("%d empty images, want %d", len(r.atlas.masks), i)
		}
		if _, err := system.AddMask(scene.MaskKey{Shape: uint64(i)}, text.Bitmap{}); err != nil {
			t.Fatal(err)
		}
	}
	if r.atlas.trim(); len(r.atlas.masks) != 0 {
		t.Errorf("%d empty images remain", len(r.atlas.masks))
	}
}
