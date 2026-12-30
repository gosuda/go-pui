package gui

import (
	"log/slog"

	"github.com/gosuda/go-pui/internal/path"
	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// Path is a shape made of lines and curves for Canvas.FillPath and
// Canvas.StrokePath. The zero value is empty. Do not use copies of a path.
type Path struct{ path path.Path }

// MoveTo starts a new part of the path.
func (p *Path) MoveTo(to Point) { p.path.MoveTo(pathPoint(to)) }

// LineTo adds a straight line. Without a call to MoveTo, a path starts at the
// zero point.
func (p *Path) LineTo(to Point) { p.path.LineTo(pathPoint(to)) }

// QuadTo adds a quadratic Bézier curve.
func (p *Path) QuadTo(control, to Point) { p.path.QuadTo(pathPoint(control), pathPoint(to)) }

// CubicTo adds a cubic Bézier curve.
func (p *Path) CubicTo(control1, control2, to Point) {
	p.path.CubicTo(pathPoint(control1), pathPoint(control2), pathPoint(to))
}

// Close adds a line back to the last MoveTo, and joins both ends.
func (p *Path) Close() { p.path.Close() }

func pathPoint(p Point) path.Point { return path.Point{X: float32(p.X), Y: float32(p.Y)} }

// LineCap is the shape of the ends of a line and its dashes.
type LineCap uint8

const (
	ButtCap   LineCap = LineCap(path.ButtCap)   // ends at the last point
	RoundCap  LineCap = LineCap(path.RoundCap)  // adds half a circle
	SquareCap LineCap = LineCap(path.SquareCap) // adds half a square
)

// LineJoin is the shape of the corners of a line.
type LineJoin uint8

const (
	MiterJoin LineJoin = LineJoin(path.MiterJoin) // sharp, or cut off if the angle is very small
	RoundJoin LineJoin = LineJoin(path.RoundJoin)
	BevelJoin LineJoin = LineJoin(path.BevelJoin) // cut off
)

// Stroke describes a line along a path.
type Stroke struct {
	Width Pixels
	Cap   LineCap
	Join  LineJoin
	Dash  []Pixels // lengths of dashes and gaps in turn, or nothing for a solid line
}

// FillPath draws the inside of p, with its zero point at origin. Parts that are
// not closed are filled as if they were.
//
// The image of a path is kept while its points stay the same, also if the path is
// built again for every frame. Moving the origin does not change the image.
func (c *Canvas) FillPath(p *Path, origin Point, color Color) {
	c.paintShape(path.NewShape(&p.path, nil, c.scale), origin, color)
}

// StrokePath draws a line along p, with its zero point at origin. Like the image
// of FillPath, that of the line is kept.
func (c *Canvas) StrokePath(p *Path, origin Point, stroke Stroke, color Color) {
	line := path.Stroke{Width: float32(stroke.Width), Cap: path.Cap(stroke.Cap), Join: path.Join(stroke.Join)}
	for _, length := range stroke.Dash {
		line.Dash = append(line.Dash, float32(length))
	}
	c.paintShape(path.NewShape(&p.path, &line, c.scale), origin, color)
}

// maskSize is the largest width and height of an image of a shape. Larger shapes
// have several, and only those in sight are drawn.
const maskSize = 256

func (c *Canvas) paintShape(shape path.Shape, origin Point, color Color) {
	tint := c.color(color)
	low, high, ok := shape.Bounds()
	if !ok || tint.A <= 0 {
		return
	}
	// Whole pixels, so that the images can be used again after scrolling.
	x, y := round(float32(origin.X)*c.scale), round(float32(origin.Y)*c.scale)
	left, top := floor(low.X), floor(low.Y)
	area := scene.Rect{X: left, Y: top, Width: -floor(-high.X) - left, Height: -floor(-high.Y) - top}
	visible := intersect(area, scene.Rect{X: c.mask.X - x, Y: c.mask.Y - y, Width: c.mask.Width, Height: c.mask.Height})
	if empty(visible) {
		return
	}
	hash := shape.Hash()
	firstX, firstY := int((visible.X-left)/maskSize), int((visible.Y-top)/maskSize)
	for row := firstY; float32(row*maskSize) < visible.Y+visible.Height-top; row++ {
		for column := firstX; float32(column*maskSize) < visible.X+visible.Width-left; column++ {
			bounds := intersect(area, scene.Rect{
				X: left + float32(column*maskSize), Y: top + float32(row*maskSize), Width: maskSize, Height: maskSize,
			})
			key := scene.MaskKey{Shape: hash, Column: column, Row: row}
			tile, ok := c.text.Mask(key)
			if !ok {
				var image text.Bitmap
				width, height := int(bounds.Width), int(bounds.Height)
				if pixels := shape.Draw(int(bounds.X), int(bounds.Y), width, height); pixels != nil {
					image = text.Bitmap{Width: width, Height: height, Pixels: pixels}
				}
				var err error
				if tile, err = c.text.AddMask(key, image); err != nil {
					slog.Error("go-pui: draw path", "error", err)
				}
			}
			if tile.Width == 0 {
				continue
			}
			bounds.X += x
			bounds.Y += y
			c.scene.AddGlyph(scene.Glyphs, tile.Page, scene.Glyph{
				Bounds:      bounds,
				ContentMask: c.mask,
				Tile:        scene.Rect{X: float32(tile.X), Y: float32(tile.Y), Width: bounds.Width, Height: bounds.Height},
				Color:       tint,
			})
		}
	}
}
