//go:build linux || windows

package desktop

import (
	"fmt"
	"log/slog"
	"math/bits"
	"unsafe"
	"weak"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/scene"
)

// textures holds the copies on the GPU of the textures in use. A copy is nil if
// it could not be made.
type textures map[weak.Pointer[scene.Texture]]*sdl.GPUTexture

// trim releases the copies of textures that are no longer in use.
func (t textures) trim(device *sdl.GPUDevice) {
	for key, texture := range t {
		if key.Value() == nil {
			t.remove(device, key, texture)
		}
	}
}

func (t textures) release(device *sdl.GPUDevice) {
	for key, texture := range t {
		t.remove(device, key, texture)
	}
}

func (t textures) remove(device *sdl.GPUDevice, key weak.Pointer[scene.Texture], texture *sdl.GPUTexture) {
	if texture != nil {
		device.ReleaseTexture(texture) // SDL waits until the GPU is done with it
	}
	delete(t, key)
}

// add copies the textures that are not on the GPU yet. Call it outside of passes.
func (t textures) add(device *sdl.GPUDevice, commands *sdl.GPUCommandBuffer, used []*scene.Texture) {
	for _, u := range used {
		key := weak.Make(u)
		if _, ok := t[key]; ok {
			continue
		}
		texture, err := uploadTexture(device, commands, u)
		if err != nil {
			slog.Error("go-pui: draw image", "error", err)
		}
		t[key] = texture // do not try again after an error
	}
}

func uploadTexture(device *sdl.GPUDevice, commands *sdl.GPUCommandBuffer, t *scene.Texture) (*sdl.GPUTexture, error) {
	if max(t.Width, t.Height) > maxTextureSize {
		return nil, fmt.Errorf("image of %dx%d pixels is too large", t.Width, t.Height)
	}
	size := 4 * t.Width * t.Height
	transfer, err := device.CreateTransferBuffer(&sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD, Size: uint32(size)})
	if err != nil {
		return nil, fmt.Errorf("allocate %d bytes: %w", size, err)
	}
	defer device.ReleaseTransferBuffer(transfer) // SDL waits until the GPU is done with it
	address, err := device.MapTransferBuffer(transfer, false)
	if err != nil {
		return nil, err
	}
	copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&address)), size), t.Pixels)
	device.UnmapTransferBuffer(transfer)

	levels := bits.Len(uint(max(t.Width, t.Height)))
	texture, err := device.CreateTexture(&sdl.GPUTextureCreateInfo{
		Format: sdl.GPU_TEXTUREFORMAT_R8G8B8A8_UNORM,
		Usage:  sdl.GPU_TEXTUREUSAGE_SAMPLER | sdl.GPU_TEXTUREUSAGE_COLOR_TARGET, // SDL draws the smaller copies
		Width:  uint32(t.Width), Height: uint32(t.Height), LayerCountOrDepth: 1, NumLevels: uint32(levels),
	})
	if err != nil {
		return nil, fmt.Errorf("create a %dx%d texture: %w", t.Width, t.Height, err)
	}
	w, h := uint32(t.Width), uint32(t.Height)
	pass := commands.BeginCopyPass()
	pass.UploadToGPUTexture(&sdl.GPUTextureTransferInfo{TransferBuffer: transfer, PixelsPerRow: w, RowsPerLayer: h},
		&sdl.GPUTextureRegion{Texture: texture, W: w, H: h, D: 1}, false)
	pass.End()
	if levels > 1 {
		// Smaller copies keep images smooth when they are scaled down.
		commands.GenerateMipmapsForGPUTexture(texture)
	}
	return texture, nil
}
