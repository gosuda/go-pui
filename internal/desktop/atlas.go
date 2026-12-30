//go:build linux || windows

package desktop

import (
	"fmt"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/shelf"
	"github.com/gosuda/go-pui/internal/text"
)

const (
	pageSize       = 1024
	maxTextureSize = 16384
	maxPages       = 16
	maxMasks       = 1 << 16 // empty ones take no room in the pages
)

// atlas keeps the images of glyphs and icons on the GPU.
type atlas struct {
	device  *sdl.GPUDevice
	tiles   map[text.Raster]scene.Tile
	icons   map[iconKey]scene.Tile
	masks   map[scene.MaskKey]scene.Tile
	pages   map[bool][]*page // by whether glyphs have their own colors
	pending []pendingImage

	transfer     *sdl.GPUTransferBuffer
	transferSize uint32
}

type page struct {
	texture *sdl.GPUTexture
	shelves shelf.Page
}

// pendingImage waits for the next frame, as only its commands can copy to the GPU.
type pendingImage struct {
	texture *sdl.GPUTexture
	x, y    int
	bitmap  text.Bitmap
}

func newAtlas(device *sdl.GPUDevice) *atlas {
	return &atlas{device: device, tiles: map[text.Raster]scene.Tile{}, icons: map[iconKey]scene.Tile{}, masks: map[scene.MaskKey]scene.Tile{}, pages: map[bool][]*page{}}
}

// trim empties an atlas that has grown too large. Call it between frames,
// because it invalidates all tiles.
func (a *atlas) trim() {
	if len(a.pages[false])+len(a.pages[true]) > maxPages || len(a.masks) > maxMasks {
		a.clear()
	}
}

func (a *atlas) clear() {
	for _, pages := range a.pages {
		for _, p := range pages {
			a.device.ReleaseTexture(p.texture) // SDL waits until the GPU is done with it
		}
	}
	clear(a.pages)
	clear(a.tiles)
	clear(a.icons)
	clear(a.masks)
	a.pending = nil
}

func (a *atlas) release() {
	a.clear()
	if a.transfer != nil {
		a.device.ReleaseTransferBuffer(a.transfer)
		a.transfer, a.transferSize = nil, 0
	}
}

// add finds a place for b, whose pixels must not change afterwards.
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
	a.pending = append(a.pending, pendingImage{a.pages[color][tile.Page].texture, tile.X, tile.Y, b})
	return tile, nil
}

func (a *atlas) newPage(size int, color bool) (*page, error) {
	if size > maxTextureSize {
		return nil, fmt.Errorf("image of %d pixels is too large", size)
	}
	format := sdl.GPU_TEXTUREFORMAT_R8_UNORM
	if color {
		format = sdl.GPU_TEXTUREFORMAT_B8G8R8A8_UNORM
	}
	texture, err := a.device.CreateTexture(&sdl.GPUTextureCreateInfo{
		Format: format, Usage: sdl.GPU_TEXTUREUSAGE_SAMPLER,
		Width: uint32(size), Height: uint32(size), LayerCountOrDepth: 1, NumLevels: 1,
	})
	if err != nil {
		return nil, fmt.Errorf("create a %dx%d texture: %w", size, size, err)
	}
	return &page{texture: texture, shelves: shelf.Page{Size: size}}, nil
}

// upload copies the new images to the GPU. Call it outside of other passes.
func (a *atlas) upload(commands *sdl.GPUCommandBuffer) error {
	if len(a.pending) == 0 {
		return nil
	}
	size := 0
	for _, p := range a.pending {
		size += aligned(len(p.bitmap.Pixels))
	}
	if uint32(size) > a.transferSize {
		transfer, err := a.device.CreateTransferBuffer(&sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD, Size: uint32(size)})
		if err != nil {
			return fmt.Errorf("allocate %d bytes: %w", size, err)
		}
		if a.transfer != nil {
			a.device.ReleaseTransferBuffer(a.transfer)
		}
		a.transfer, a.transferSize = transfer, uint32(size)
	}
	// Cycling leaves the data alone that earlier frames still use.
	address, err := a.device.MapTransferBuffer(a.transfer, true)
	if err != nil {
		return err
	}
	data := unsafe.Slice(*(**byte)(unsafe.Pointer(&address)), size)
	at := 0
	for _, p := range a.pending {
		copy(data[at:], p.bitmap.Pixels)
		at += aligned(len(p.bitmap.Pixels))
	}
	a.device.UnmapTransferBuffer(a.transfer)

	pass := commands.BeginCopyPass()
	defer pass.End()
	at = 0
	for _, p := range a.pending {
		w, h := uint32(p.bitmap.Width), uint32(p.bitmap.Height)
		// Cycling would lose the other images of the page.
		pass.UploadToGPUTexture(
			&sdl.GPUTextureTransferInfo{TransferBuffer: a.transfer, Offset: uint32(at), PixelsPerRow: w, RowsPerLayer: h},
			&sdl.GPUTextureRegion{Texture: p.texture, X: uint32(p.x), Y: uint32(p.y), W: w, H: h, D: 1}, false)
		at += aligned(len(p.bitmap.Pixels))
	}
	clear(a.pending) // drop the pixels
	a.pending = a.pending[:0]
	return nil
}

// aligned rounds the size of an image up, as Vulkan needs offsets that are
// multiples of four.
func aligned(size int) int { return (size + 3) &^ 3 }
