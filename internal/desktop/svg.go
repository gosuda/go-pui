//go:build linux || windows

package desktop

import (
	"fmt"
	"weak"

	"github.com/xo/okage"
	"github.com/xo/okage/path"
	"github.com/xo/okage/svg"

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
func SVGSize(data []byte) (width, height float64, err error) {
	tree, err := parseSVG(data)
	if err != nil {
		return 0, 0, err
	}
	size := tree.Size()
	return float64(size.Width()), float64(size.Height()), nil
}

// RasterizeSVG draws an SVG stretched to the given size. The pixels are RGBA
// with premultiplied alpha.
func RasterizeSVG(data []byte, width, height int) ([]byte, error) {
	if min(width, height) <= 0 || max(width, height) > maxTextureSize {
		return nil, fmt.Errorf("cannot draw an SVG with %dx%d pixels", width, height)
	}
	tree, err := parseSVG(data)
	if err != nil {
		return nil, err
	}
	pixels := make([]byte, 4*width*height)
	target, ok := okage.PixmapMutFromBytes(pixels, uint32(width), uint32(height))
	if !ok {
		return nil, fmt.Errorf("could not create a %dx%d bitmap", width, height)
	}
	size := tree.Size()
	svg.Render(tree, path.TransformFromScale(float32(width)/size.Width(), float32(height)/size.Height()), &target)
	return pixels, nil
}

func parseSVG(data []byte) (*svg.Tree, error) {
	return svg.FromData(data,
		// Without a size of its own, an SVG is an error instead of 100x100.
		svg.WithDefaultSize(svg.Size{}),
		svg.WithFontResolver(systemSVGFonts),
		// An SVG must not read other files.
		svg.WithImageHrefResolver(svg.ImageHrefResolver{
			ResolveString: func(string) (svg.ImageKind, bool) { return nil, false },
		}))
}
