package gui

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/system"
)

// SVG is a drawing that stays sharp at any size. Keep it in the state of a view
// or in a variable, and use it for every frame.
type SVG struct {
	vector *scene.Vector
	size   Size
}

// NewSVG reads an SVG document. It can be called from any goroutine.
func NewSVG(data []byte) (*SVG, error) {
	if err := checkSVG(data); err != nil {
		return nil, fmt.Errorf("read SVG: %w", err)
	}
	width, height, err := system.SVGSize(data)
	if err != nil {
		return nil, fmt.Errorf("read SVG: %w", err)
	}
	return &SVG{&scene.Vector{SVG: bytes.Clone(data)}, Size{Pixels(width), Pixels(height)}}, nil
}

// checkSVG looks at the first element, as the platform also reads other formats.
func checkSVG(data []byte) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		token, err := d.Token()
		if err == io.EOF {
			return errors.New("there is no svg element")
		}
		if err != nil {
			return err
		}
		if start, ok := token.(xml.StartElement); ok {
			if start.Name.Local != "svg" {
				return fmt.Errorf("the first element is %q", start.Name.Local)
			}
			return nil
		}
	}
}

// Size returns the size that the document asks for.
func (s *SVG) Size() Size { return s.size }

// Image draws the SVG in its own colors, stretched to a size in pixels. Show it
// with Img. It can be called from any goroutine.
func (s *SVG) Image(width, height int) (*Image, error) {
	pixels, err := system.RasterizeSVG(s.vector.SVG, width, height)
	if err != nil {
		return nil, err
	}
	return &Image{texture: &scene.Texture{Width: width, Height: height, Pixels: pixels}}, nil
}

// Icon returns a box that shows the shape of an SVG in the text color, below its
// children. The box is sized like an Img, and the shape is as large as fits.
func Icon(s *SVG) *DivElement {
	d := Div()
	d.icon = s
	d.natural = s.size
	return d
}

// PaintIcon draws the shape of an SVG in one color, as large as fits in bounds.
func (c *Canvas) PaintIcon(s *SVG, bounds Bounds, color Color) {
	area := c.scaleBounds(FitContain.place(bounds, s.size.Width, s.size.Height), round)
	tint := c.color(color)
	if empty(intersect(area, c.mask)) || tint.A <= 0 {
		return
	}
	tile, err := c.text.Icon(s.vector, int(area.Width), int(area.Height))
	if err != nil {
		slog.Error("go-pui: draw icon", "error", err)
	}
	if tile.Width == 0 {
		return
	}
	c.scene.AddGlyph(scene.Glyphs, tile.Page, scene.Glyph{
		Bounds:      area,
		ContentMask: c.mask,
		Tile:        scene.Rect{X: float32(tile.X), Y: float32(tile.Y), Width: area.Width, Height: area.Height},
		Color:       tint,
	})
}
