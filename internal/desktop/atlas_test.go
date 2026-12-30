//go:build linux || windows

package desktop

import (
	"testing"

	"github.com/Zyko0/go-sdl3/sdl"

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
	check := func(at scene.Rect, bitmap text.Bitmap) {
		t.Helper()
		pixels := renderWith(t, r, &s)
		ink := 0
		for y := range bitmap.Height {
			for x := range bitmap.Width {
				coverage := int(bitmap.Pixels[y*bitmap.Width+x])
				ink += coverage
				expect(t, pixels, int(at.X)+x, int(at.Y)+y, pixel{G: coverage})
			}
		}
		if ink == 0 {
			t.Error("the glyph is blank")
		}
	}
	draw("m", 0, 0, red)
	beside, besideBitmap := draw("n", 0, 50, green)
	at, bitmap := draw("g", 50, 3, green)
	if n, g := s.Glyphs[1].Tile, s.Glyphs[2].Tile; n.X == 0 || g.Y == 0 {
		t.Fatalf("tiles %v and %v do not cover both directions", n, g)
	}
	heart, picture := draw("❤️", 40, 50, scene.Color{A: 0.5})
	check(at, bitmap)
	check(beside, besideBitmap)
	if len(s.Batches) != 2 {
		t.Errorf("batches = %v", s.Batches)
	}

	pixels := renderWith(t, r, &s)
	if len(picture.Pixels) != picture.Width*picture.Height*4 {
		t.Fatal("the heart is not a color picture")
	}
	x, y := picture.Width/2, picture.Height/2
	p := picture.Pixels[(y*picture.Width+x)*4:]
	if p[3] != 255 || p[2] < 150 || p[0] > 120 {
		t.Errorf("center of the heart = %v, want opaque red in BGRA", p[:4])
	}
	expect(t, pixels, int(heart.X)+x, int(heart.Y)+y, pixel{int(p[2]) / 2, int(p[1]) / 2, int(p[0]) / 2})

	// A new image must keep the others of its page, even if another frame still
	// uses the page.
	target, err := r.device.CreateTexture(&sdl.GPUTextureCreateInfo{
		Format: sdl.GPU_TEXTUREFORMAT_B8G8R8A8_UNORM, Usage: sdl.GPU_TEXTUREUSAGE_COLOR_TARGET,
		Width: side, Height: side, LayerCountOrDepth: 1, NumLevels: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.device.ReleaseTexture(target)
	unfinished, err := r.device.AcquireCommandBuffer()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.encode(unfinished, target, side, side, &s); err != nil {
		t.Fatal(err)
	}
	draw("한", 60, 60, red)
	check(at, bitmap)
	if err := unfinished.Submit(); err != nil {
		t.Fatal(err)
	}
}

func TestAtlasTrims(t *testing.T) {
	a := newTestRenderer(t).atlas
	big := text.Bitmap{Width: pageSize, Height: pageSize, Pixels: make([]byte, pageSize*pageSize)}
	for i := range maxPages + 1 {
		a.trim()
		tile, err := a.add(big, false)
		if err != nil || tile.Page != i {
			t.Fatalf("tile %d = %+v, %v", i, tile, err)
		}
	}
	a.tiles[text.Raster{}] = scene.Tile{}
	a.trim()
	if len(a.pages) != 0 || len(a.tiles) != 0 || len(a.pending) != 0 {
		t.Errorf("%d pages, %d tiles and %d new images remain", len(a.pages[false]), len(a.tiles), len(a.pending))
	}
	if _, err := a.add(text.Bitmap{Width: maxTextureSize + 1, Height: 1, Pixels: []byte{0}}, false); err == nil {
		t.Error("accepted a glyph larger than a texture")
	}
}
