//go:build linux || windows

package desktop

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

func newSVG(attributes, body string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" ` + attributes + `>` + body + `</svg>`)
}

func TestSVGSize(t *testing.T) {
	for _, tt := range []struct {
		attributes    string
		width, height float64
	}{
		{`width="48" height="24"`, 48, 24},
		{`viewBox="0 0 24 12"`, 24, 12},
	} {
		w, h, err := SVGSize(newSVG(tt.attributes, ""))
		if err != nil || w != tt.width || h != tt.height {
			t.Errorf("%s: %v, %v, %v, want %v, %v", tt.attributes, w, h, err, tt.width, tt.height)
		}
	}
	for _, bad := range [][]byte{newSVG("", ""), []byte(`<svg xmlns="http://www.w3.org/2000/svg"><path`)} {
		if _, _, err := SVGSize(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestRasterizeSVG(t *testing.T) {
	// The top left quarter is blue, and the bottom right one half transparent red.
	quarters := newSVG(`viewBox="0 0 2 2"`, `<path fill="#336699" d="M0 0h1v1H0z"/><path fill="#f00" fill-opacity=".5" d="M1 1h1v1H1z"/>`)
	const w, h = 64, 32 // stretched
	pixels, err := RasterizeSVG(quarters, w, h)
	if err != nil {
		t.Fatal(err)
	}
	for y := range h {
		for x := range w {
			var want [4]int
			switch {
			case x < w/2 && y < h/2:
				want = [4]int{0x33, 0x66, 0x99, 255}
			case x >= w/2 && y >= h/2:
				want = [4]int{128, 0, 0, 128}
			}
			for i := range want {
				if got := int(pixels[4*(y*w+x)+i]); got < want[i]-2 || got > want[i]+2 {
					t.Fatalf("pixel %d,%d = %v, want %v", x, y, pixels[4*(y*w+x):][:4], want)
				}
			}
		}
	}
	for _, size := range [][2]int{{0, 1}, {1, 0}, {-1, 1}, {maxTextureSize + 1, 1}, {1, maxTextureSize + 1}} {
		if _, err := RasterizeSVG(quarters, size[0], size[1]); err == nil {
			t.Errorf("drew %v pixels", size)
		}
	}
}

func TestSVGFeatures(t *testing.T) {
	for name, tt := range map[string]struct {
		body string
		area float64 // covered part of 24x24
	}{
		"even-odd":     {`<path fill-rule="evenodd" d="M2 2h20v20H2z M7 7h10v10H7z"/>`, 300},
		"clip path":    {`<clipPath id="c"><rect width="12" height="24"/></clipPath><rect clip-path="url(#c)" x="2" y="2" width="20" height="20"/>`, 200},
		"style sheet":  {`<style>.a{fill:none;stroke:#000;stroke-width:2}</style><path class="a" d="M4 4h16v16H4z"/>`, 128},
		"currentColor": {`<path fill="none" stroke="currentColor" stroke-width="2" d="M4 4h16v16H4z"/>`, 128},
		"transform":    {`<g transform="translate(12 12) rotate(45) scale(.5)"><rect x="-10" y="-10" width="20" height="20"/></g>`, 100},
	} {
		pixels, err := RasterizeSVG(newSVG(`viewBox="0 0 24 24"`, tt.body), 48, 48)
		if err != nil {
			t.Fatal(name, err)
		}
		sum := 0
		for i := 3; i < len(pixels); i += 4 {
			sum += int(pixels[i])
		}
		if area := float64(sum) / 255 / 4; math.Abs(area-tt.area) > 3 {
			t.Errorf("%s covers %.1f, want %.1f", name, area, tt.area)
		}
	}
}

func TestRasterizeSVGInGoroutines(t *testing.T) {
	circle := newSVG(`viewBox="0 0 2 2"`, `<circle cx="1" cy="1" r="1"/>`)
	want, err := RasterizeSVG(circle, 32, 32)
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for range 20 {
				if got, err := RasterizeSVG(circle, 32, 32); err != nil || !bytes.Equal(got, want) {
					t.Errorf("another result, error %v", err)
				}
			}
		})
	}
	group.Wait()
}

func TestIconsAreCopiedFromTheAtlas(t *testing.T) {
	system := newTestText(t)
	r := newTestRenderer(t)
	system.atlas = r.atlas
	v := &scene.Vector{SVG: newSVG(`viewBox="0 0 2 2"`, `<path fill="#00f" d="M0 0h1v1H0z"/>`)}
	icon := func(width, height int) scene.Tile {
		tile, err := system.Icon(v, width, height)
		if err != nil || tile.Width != width || tile.Height != height {
			t.Fatalf("tile = %+v, %v", tile, err)
		}
		return tile
	}
	small, tile := icon(4, 4), icon(20, 10)
	if small == tile || icon(20, 10) != tile || icon(20, 12) == tile || len(r.atlas.icons) != 3 {
		t.Errorf("tiles %v and %v, %d in the atlas", small, tile, len(r.atlas.icons))
	}
	var s scene.Scene
	s.AddGlyph(scene.Glyphs, tile.Page, scene.Glyph{Bounds: scene.Rect{X: 5, Y: 6, Width: 20, Height: 10}, Color: green,
		Tile: scene.Rect{X: float32(tile.X), Y: float32(tile.Y), Width: 20, Height: 10}, ContentMask: scene.Rect{Width: side, Height: side}})
	pixels := renderWith(t, r, &s)
	expect(t, pixels, 5, 6, pixel{G: 255})
	expect(t, pixels, 14, 10, pixel{G: 255})
	expect(t, pixels, 15, 10, pixel{})
	expect(t, pixels, 14, 11, pixel{})

	broken := &scene.Vector{SVG: []byte("<svg")}
	if _, err := system.Icon(broken, 4, 4); err == nil {
		t.Error("drew a broken SVG")
	}
	if tile, err := system.Icon(broken, 4, 4); err != nil || tile != (scene.Tile{}) {
		t.Errorf("second try = %+v, %v, want an empty tile", tile, err)
	}
	runtime.KeepAlive(broken)
	r.atlas.pages[false] = append(r.atlas.pages[false], make([]*page, maxPages)...)
	for i, p := range r.atlas.pages[false] {
		if p == nil {
			r.atlas.pages[false][i] = &page{}
		}
	}
	r.atlas.trim()
	if len(r.atlas.icons) != 0 {
		t.Errorf("%d icons remain without their pages", len(r.atlas.icons))
	}
	runtime.KeepAlive(v)
}

func TestSVGDoesNotReadFiles(t *testing.T) {
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "picture.png")
	if err := os.WriteFile(path, file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	embedded := "data:image/png;base64," + base64.StdEncoding.EncodeToString(file.Bytes())
	for href, want := range map[string]byte{path: 0, embedded: 255} {
		pixels, err := RasterizeSVG(newSVG(`viewBox="0 0 8 8"`, `<image width="8" height="8" href="`+href+`"/>`), 8, 8)
		if err != nil {
			t.Fatal(err)
		}
		if got := pixels[4*(4*8+4)+3]; got != want {
			t.Errorf("alpha of %.20s = %d, want %d", href, got, want)
		}
	}
}
