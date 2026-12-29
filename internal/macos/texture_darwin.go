package macos

import (
	"fmt"
	"log/slog"
	"unsafe"
	"weak"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/scene"
)

const pixelFormatRGBA8Unorm = 70

// textures holds the copies on the GPU of the textures in use. A copy is zero
// if it could not be made.
type textures map[weak.Pointer[scene.Texture]]objc.ID

// trim releases the copies of textures that are no longer in use.
func (t textures) trim() {
	for key, texture := range t {
		if key.Value() == nil {
			texture.Send(sel("release")) // frames in flight keep their own reference
			delete(t, key)
		}
	}
}

// texture returns the copy of t, or zero if there is none.
func (r *renderer) texture(t *scene.Texture) objc.ID {
	key := weak.Make(t)
	texture, ok := r.textures[key]
	if !ok {
		var err error
		if texture, err = r.upload(t); err != nil {
			slog.Error("go-pui: draw image", "error", err)
		}
		r.textures[key] = texture
	}
	return texture
}

func (r *renderer) upload(t *scene.Texture) (objc.ID, error) {
	if max(t.Width, t.Height) > maxTextureSize {
		return 0, fmt.Errorf("image of %dx%d pixels is too large", t.Width, t.Height)
	}
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	descriptor := class("MTLTextureDescriptor").Send(sel("texture2DDescriptorWithPixelFormat:width:height:mipmapped:"),
		uint(pixelFormatRGBA8Unorm), uint(t.Width), uint(t.Height), true)
	texture := r.device.Send(sel("newTextureWithDescriptor:"), descriptor)
	if texture == 0 {
		return 0, fmt.Errorf("Metal could not create a %dx%d texture", t.Width, t.Height)
	}
	type region struct{ X, Y, Z, Width, Height, Depth uint }
	texture.Send(sel("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"),
		region{Width: uint(t.Width), Height: uint(t.Height), Depth: 1},
		uint(0), unsafe.Pointer(&t.Pixels[0]), uint(4*t.Width))
	if max(t.Width, t.Height) > 1 {
		// Smaller copies keep images smooth when they are scaled down. The
		// frame is committed later, so it finds them ready.
		commands := r.queue.Send(sel("commandBuffer"))
		blit := commands.Send(sel("blitCommandEncoder"))
		blit.Send(sel("generateMipmapsForTexture:"), texture)
		blit.Send(sel("endEncoding"))
		commands.Send(sel("commit"))
	}
	return texture, nil
}
