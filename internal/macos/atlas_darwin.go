package macos

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

const (
	pixelFormatR8Unorm = 10

	pageSize       = 1024
	maxTextureSize = 16384
	maxPages       = 16
)

// atlas keeps the images of glyphs and icons on the GPU.
type atlas struct {
	device objc.ID
	tiles  map[text.Raster]scene.Tile
	icons  map[iconKey]scene.Tile
	pages  map[bool][]*page // by whether glyphs have their own colors
}

// page is a texture filled with rows of images, called shelves.
type page struct {
	texture objc.ID
	size    int
	shelves []shelf
}

type shelf struct{ y, height, used int }

func newAtlas(device objc.ID) *atlas {
	return &atlas{device: device, tiles: map[text.Raster]scene.Tile{}, icons: map[iconKey]scene.Tile{}, pages: map[bool][]*page{}}
}

// trim empties an atlas that has grown too large. Call it between frames,
// because it invalidates all tiles.
func (a *atlas) trim() {
	if len(a.pages[false])+len(a.pages[true]) <= maxPages {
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
}

func (a *atlas) add(b text.Bitmap, color bool) (scene.Tile, error) {
	tile := scene.Tile{Width: b.Width, Height: b.Height, Left: b.X, Top: b.Y}
	if len(b.Pixels) == 0 {
		return tile, nil
	}
	pages := a.pages[color]
	placed := false
	for i, p := range pages {
		if tile.X, tile.Y, placed = p.place(b.Width, b.Height); placed {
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
		tile.X, tile.Y, _ = p.place(b.Width, b.Height)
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
	return &page{texture: texture, size: size}, nil
}

// place finds room for an image on the shelf that fits it best. It opens a new
// shelf rather than waste more than half of an existing one.
func (p *page) place(width, height int) (x, y int, ok bool) {
	best, top := -1, 0
	for i, s := range p.shelves {
		top = s.y + s.height
		if s.height >= height && s.used+width <= p.size && (best < 0 || s.height < p.shelves[best].height) {
			best = i
		}
	}
	hasRoom := top+height <= p.size && width <= p.size
	if hasRoom && (best < 0 || p.shelves[best].height > 2*height) {
		best = len(p.shelves)
		p.shelves = append(p.shelves, shelf{y: top, height: height})
	}
	if best < 0 {
		return 0, 0, false
	}
	s := &p.shelves[best]
	x = s.used
	s.used += width
	return x, s.y, true
}
