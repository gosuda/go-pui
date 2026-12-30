package macos

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/shelf"
	"github.com/gosuda/go-pui/internal/text"
)

const (
	pixelFormatR8Unorm = 10

	pageSize       = 1024
	maxTextureSize = 16384
	maxPages       = 16
	maxMasks       = 1 << 16 // empty ones take no room in the pages
)

// atlas keeps the images of glyphs and icons on the GPU.
type atlas struct {
	device objc.ID
	tiles  map[text.Raster]scene.Tile
	icons  map[iconKey]scene.Tile
	masks  map[scene.MaskKey]scene.Tile
	pages  map[bool][]*page // by whether glyphs have their own colors
}

type page struct {
	texture objc.ID
	shelves shelf.Page
}

func newAtlas(device objc.ID) *atlas {
	return &atlas{device: device, tiles: map[text.Raster]scene.Tile{}, icons: map[iconKey]scene.Tile{}, masks: map[scene.MaskKey]scene.Tile{}, pages: map[bool][]*page{}}
}

// trim empties an atlas that has grown too large. Call it between frames,
// because it invalidates all tiles.
func (a *atlas) trim() {
	if len(a.pages[false])+len(a.pages[true]) <= maxPages && len(a.masks) <= maxMasks {
		return
	}
	for _, pages := range a.pages {
		for _, p := range pages {
			p.texture.Send(sel("release")) // frames in flight keep their own reference
		}
	}
	clear(a.pages)
	clear(a.tiles)
	clear(a.icons)
	clear(a.masks)
}

func (a *atlas) add(b text.Bitmap, color bool) (scene.Tile, error) {
	tile := scene.Tile{Width: b.Width, Height: b.Height, Left: b.X, Top: b.Y}
	if len(b.Pixels) == 0 {
		return tile, nil
	}
	pages := a.pages[color]
	placed := false
	for i, p := range pages {
		if tile.X, tile.Y, placed = p.shelves.Place(b.Width, b.Height); placed {
			tile.Page = i
			break
		}
	}
	if !placed {
		p, err := a.newPage(max(pageSize, b.Width, b.Height), color)
		if err != nil {
			return scene.Tile{}, err
		}
		tile.Page = len(pages)
		a.pages[color] = append(pages, p)
		tile.X, tile.Y, _ = p.shelves.Place(b.Width, b.Height)
	}
	type region struct{ X, Y, Z, Width, Height, Depth uint }
	a.pages[color][tile.Page].texture.Send(sel("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"),
		region{X: uint(tile.X), Y: uint(tile.Y), Width: uint(b.Width), Height: uint(b.Height), Depth: 1},
		uint(0), unsafe.Pointer(&b.Pixels[0]), uint(len(b.Pixels)/b.Height))
	return tile, nil
}

func (a *atlas) newPage(size int, color bool) (*page, error) {
	if size > maxTextureSize {
		return nil, fmt.Errorf("image of %d pixels is too large", size)
	}
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	format := uint(pixelFormatR8Unorm)
	if color {
		format = pixelFormatBGRA8Unorm
	}
	descriptor := class("MTLTextureDescriptor").Send(sel("texture2DDescriptorWithPixelFormat:width:height:mipmapped:"),
		format, uint(size), uint(size), false)
	texture := a.device.Send(sel("newTextureWithDescriptor:"), descriptor)
	if texture == 0 {
		return nil, fmt.Errorf("Metal could not create a %dx%d texture", size, size)
	}
	return &page{texture: texture, shelves: shelf.Page{Size: size}}, nil
}
