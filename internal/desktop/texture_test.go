//go:build linux || windows

package desktop

import (
	"runtime"
	"testing"
	"weak"

	"github.com/gosuda/go-pui/internal/scene"
)

var everything = scene.Rect{Width: side, Height: side}

// picture returns a texture with the colors that at returns.
func picture(width, height int, at func(x, y int) [4]byte) *scene.Texture {
	t := &scene.Texture{Width: width, Height: height}
	for y := range height {
		for x := range width {
			c := at(x, y)
			t.Pixels = append(t.Pixels, c[:]...)
		}
	}
	return t
}

func plain(c [4]byte) func(x, y int) [4]byte { return func(int, int) [4]byte { return c } }

func TestImage(t *testing.T) {
	quarters := picture(20, 20, func(x, y int) [4]byte {
		switch {
		case y >= 10:
			return [4]byte{2: 200, 3: 255}
		case x >= 10:
			return [4]byte{1: 200, 3: 255}
		}
		return [4]byte{0: 200, 3: 255}
	})
	r, g, b := pixel{R: 200}, pixel{G: 200}, pixel{B: 200}
	var s scene.Scene
	s.AddImage(quarters, scene.Image{Bounds: scene.Rect{X: 10, Y: 10, Width: 20, Height: 20}, ContentMask: everything,
		Source: scene.Rect{Width: 1, Height: 1}, Opacity: 1})
	// The right half of the upper half, enlarged.
	s.AddImage(quarters, scene.Image{Bounds: scene.Rect{X: 50, Y: 10, Width: 40, Height: 40}, ContentMask: everything,
		Source: scene.Rect{X: 0.5, Width: 0.5, Height: 0.5}, Opacity: 1})
	s.AddImage(quarters, scene.Image{Bounds: scene.Rect{X: 10, Y: 60, Width: 30, Height: 30}, CornerRadii: scene.Corners{TopLeft: 15},
		ContentMask: scene.Rect{X: 10, Y: 60, Width: 25, Height: 40}, Source: scene.Rect{Y: 0.75, Width: 1, Height: 0.1}, Opacity: 0.5})
	if len(s.Batches) != 1 || len(s.Textures) != 1 {
		t.Errorf("%d batches and %d textures, want 1 of each", len(s.Batches), len(s.Textures))
	}
	at := render(t, &s)
	for _, c := range []struct {
		x, y int
		want pixel
	}{
		{9, 15, black}, {10, 10, r}, {19, 19, r}, {20, 19, g}, {29, 10, g}, {30, 15, black}, {10, 20, b}, {29, 29, b}, {15, 30, black},
		{55, 15, g}, {88, 30, g}, {90, 30, black},
		{10, 60, black}, {34, 60, pixel{B: 100}}, {35, 75, black}, {11, 88, pixel{B: 100}},
	} {
		expect(t, at, c.x, c.y, c.want)
	}
}

func TestImageAlphaIsPremultiplied(t *testing.T) {
	// A red pixel next to a clear one: the pixels between them stay red.
	edge := picture(2, 1, func(x, _ int) [4]byte { return [4]byte{0: byte(255 * (1 - x)), 3: byte(255 * (1 - x))} })
	var s scene.Scene
	s.AddQuad(scene.Quad{Bounds: everything, Background: white})
	s.AddImage(edge, scene.Image{Bounds: everything, ContentMask: everything, Source: scene.Rect{Width: 1, Height: 1}, Opacity: 1})
	at := render(t, &s)
	expect(t, at, 5, 50, pixel{R: 255})
	expect(t, at, 95, 50, pixel{255, 255, 255})
	for x := range side {
		if c := at(x, 50); c.R < 254 {
			t.Fatalf("pixel %d = %v, want full red", x, c)
		}
	}
	if c := at(50, 50); c.G < 100 || c.G > 155 {
		t.Errorf("middle = %v, want half of the white background", c)
	}
}

func TestImageIsSmoothWhenScaledDown(t *testing.T) {
	stripes := picture(64, 64, func(x, _ int) [4]byte {
		if x%8 == 0 {
			return [4]byte{240, 240, 240, 255}
		}
		return [4]byte{3: 255}
	})
	var s scene.Scene
	s.AddImage(stripes, scene.Image{Bounds: scene.Rect{Width: 8, Height: 8}, ContentMask: everything, Source: scene.Rect{Width: 1, Height: 1}, Opacity: 1})
	expect(t, render(t, &s), 4, 4, pixel{30, 30, 30})
}

func TestImagesThatCannotBeDrawnAreSkipped(t *testing.T) {
	var s scene.Scene
	whole := scene.Rect{Width: 1, Height: 1}
	s.AddImage(&scene.Texture{Width: maxTextureSize + 1, Height: 1}, scene.Image{Bounds: everything, ContentMask: everything, Source: whole, Opacity: 1})
	s.AddImage(picture(1, 1, plain([4]byte{0: 255, 3: 255})), scene.Image{Bounds: scene.Rect{Width: 50, Height: side}, ContentMask: everything, Source: whole, Opacity: 1})
	at := render(t, &s)
	expect(t, at, 25, 50, pixel{R: 255})
	expect(t, at, 75, 50, black)
}

func TestTexturesLiveAsLongAsTheirImage(t *testing.T) {
	r := newTestRenderer(t)
	kept := picture(1, 1, plain([4]byte{0: 255, 3: 255}))
	func() {
		var s scene.Scene
		for _, p := range []*scene.Texture{kept, picture(2, 2, plain([4]byte{3: 255}))} {
			s.AddImage(p, scene.Image{Bounds: everything, ContentMask: everything, Source: scene.Rect{Width: 1, Height: 1}, Opacity: 1})
		}
		renderWith(t, r, &s)
	}()
	if len(r.textures) != 2 {
		t.Fatalf("%d textures, want 2", len(r.textures))
	}
	before := r.textures[weak.Make(kept)]
	runtime.GC()
	r.textures.trim(r.device)
	if len(r.textures) != 1 || before == nil || r.textures[weak.Make(kept)] != before {
		t.Errorf("%d textures after the image is gone, want only the other one", len(r.textures))
	}
	var s scene.Scene
	s.AddImage(kept, scene.Image{Bounds: everything, ContentMask: everything, Source: scene.Rect{Width: 1, Height: 1}, Opacity: 1})
	renderWith(t, r, &s)
	if r.textures[weak.Make(kept)] != before {
		t.Error("the image was copied to the GPU again")
	}
	runtime.KeepAlive(kept)
}
