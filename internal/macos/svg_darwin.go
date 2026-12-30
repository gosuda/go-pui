package macos

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"
	"weak"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// iconKey identifies the image of an icon in the atlas.
type iconKey struct {
	vector        weak.Pointer[scene.Vector]
	width, height int
}

// Icon returns the coverage of v in the atlas, which is valid for one frame. It
// is empty if v cannot be drawn.
func (t *TextSystem) Icon(v *scene.Vector, width, height int) (scene.Tile, error) {
	key := iconKey{weak.Make(v), width, height}
	if tile, ok := t.atlas.icons[key]; ok {
		return tile, nil
	}
	tile, err := t.addIcon(v, width, height)
	t.atlas.icons[key] = tile // do not try again after an error
	return tile, err
}

func (t *TextSystem) addIcon(v *scene.Vector, width, height int) (scene.Tile, error) {
	pixels, err := RasterizeSVG(v.SVG, width, height)
	if err != nil {
		return scene.Tile{}, err
	}
	coverage := make([]byte, width*height)
	for i := range coverage {
		coverage[i] = pixels[4*i+3]
	}
	return t.atlas.add(text.Bitmap{Width: width, Height: height, Pixels: coverage}, false)
}

// Mask returns the image that AddMask added for key, which is valid for one frame.
func (t *TextSystem) Mask(key scene.MaskKey) (scene.Tile, bool) {
	tile, ok := t.atlas.masks[key]
	return tile, ok
}

// AddMask adds the coverage of a shape to the atlas. Its pixels must not change
// afterwards.
func (t *TextSystem) AddMask(key scene.MaskKey, b text.Bitmap) (scene.Tile, error) {
	tile, err := t.atlas.add(b, false)
	t.atlas.masks[key] = tile // do not try again after an error
	return tile, err
}

// SVGSize returns the size of an SVG in its own units. Like RasterizeSVG, it can
// be called from any goroutine.
func SVGSize(svg []byte) (width, height float64, err error) {
	err = withSVG(svg, func(image objc.ID) error {
		s := objc.Send[size](image, sel("size"))
		if width, height = s.Width, s.Height; !(width > 0 && height > 0) {
			return errors.New("the SVG has no size")
		}
		return nil
	})
	return width, height, err
}

// RasterizeSVG draws an SVG stretched to the given size. The pixels are RGBA
// with premultiplied alpha.
func RasterizeSVG(svg []byte, width, height int) ([]byte, error) {
	if min(width, height) <= 0 || max(width, height) > maxTextureSize {
		return nil, fmt.Errorf("cannot draw an SVG with %dx%d pixels", width, height)
	}
	pixels := make([]byte, 4*width*height)
	err := withSVG(svg, func(image objc.ID) error {
		var pinner runtime.Pinner // the context keeps a pointer to the pixels
		defer pinner.Unpin()
		pinner.Pin(&pixels[0])
		space := cgColorSpaceCreateRGB()
		defer cgColorSpaceRelease(space)
		context := cgBitmapContextCreate(&pixels[0], uint(width), uint(height), 8, uint(4*width), space, imageAlphaPremultipliedLast)
		if context == 0 {
			return fmt.Errorf("Core Graphics could not create a %dx%d bitmap", width, height)
		}
		defer cgContextRelease(context)
		graphics := class("NSGraphicsContext")
		graphics.Send(sel("saveGraphicsState"))
		defer graphics.Send(sel("restoreGraphicsState"))
		graphics.Send(sel("setCurrentContext:"), graphics.Send(sel("graphicsContextWithCGContext:flipped:"), context, false))
		image.Send(sel("drawInRect:"), rect{Size: size{float64(width), float64(height)}})
		return nil
	})
	return pixels, err
}

// withSVG calls use with an NSImage of svg, which must not be empty.
func withSVG(svg []byte, use func(image objc.ID) error) error {
	if err := loadAppKit(); err != nil {
		return err
	}
	// Autorelease pools and the current graphics context belong to a thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	if err := loadCoreText(); err != nil {
		return err
	}
	data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&svg[0]), uint(len(svg)))
	image := class("NSImage").Send(sel("alloc")).Send(sel("initWithData:"), data)
	if image == 0 {
		return errors.New("AppKit could not read the SVG")
	}
	defer image.Send(sel("release"))
	return use(image)
}
