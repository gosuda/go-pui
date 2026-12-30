//go:build linux || windows

package desktop

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"

	"github.com/gosuda/go-pui/internal/text"
)

// maxPaintDepth stops glyphs that contain themselves.
const maxPaintDepth = 32

// premultiplied is a color with red, green, blue and alpha from 0 to 1.
type premultiplied [4]float32

// colorPainter draws a glyph of a COLR table, which combines the outlines of
// other glyphs. Paints of variable fonts are left out.
type colorPainter struct {
	system        *TextSystem
	face          *font.Face
	width, height int

	// measuring only grows low and high to the corners of all outlines.
	measuring bool
	low, high [2]float32
}

func (t *TextSystem) rasterizeColor(face *font.Face, paint tables.PaintTable, scale, shift float32) text.Bitmap {
	p := colorPainter{system: t, face: face, measuring: true,
		low: [2]float32{math.MaxFloat32, math.MaxFloat32}, high: [2]float32{-math.MaxFloat32, -math.MaxFloat32}}
	m := affine{scale, 0, 0, -scale, shift, 0} // the y axis of fonts points up
	p.paint(paint, m, nil, nil, 0)
	if p.low[0] > p.high[0] {
		return text.Bitmap{}
	}
	b := newBitmap(p.low, p.high)
	p.measuring, p.width, p.height = false, b.Width, b.Height
	m[4], m[5] = m[4]-float32(b.X), m[5]-float32(b.Y)
	pixels := make([]premultiplied, b.Width*b.Height)
	p.paint(paint, m, nil, pixels, 0)
	b.Pixels = make([]byte, 0, len(pixels)*4)
	for _, c := range pixels {
		a := max(c[3], 1e-6)
		b.Pixels = append(b.Pixels, toByte(c[2]/a), toByte(c[1]/a), toByte(c[0]/a), toByte(c[3]))
	}
	return b
}

func toByte(v float32) byte { return byte(min(max(v, 0), 1)*255 + 0.5) }

// paint draws a paint over pixels. The matrix leads from its units to pixels.
// Mask has the coverage of each pixel, or is nil to cover all.
func (p *colorPainter) paint(paint tables.PaintTable, m affine, mask []byte, pixels []premultiplied, depth int) {
	if depth++; depth > maxPaintDepth {
		return
	}
	around := func(x, y int16, t affine) affine {
		cx, cy := float32(x), float32(y)
		return m.then(affine{1, 0, 0, 1, cx, cy}).then(t).then(affine{1, 0, 0, 1, -cx, -cy})
	}
	switch v := paint.(type) {
	case tables.PaintColrLayers:
		layers, err := p.face.COLR.LayerList.Resolve(v)
		if err != nil {
			return
		}
		for _, layer := range layers {
			p.paint(layer, m, mask, pixels, depth)
		}
	case tables.PaintColrLayersResolved:
		for _, layer := range v {
			solid := tables.PaintSolid{PaletteIndex: layer.PaletteIndex, Alpha: tables.NewCoord(1)}
			p.paint(tables.PaintGlyph{GlyphID: uint16(layer.GlyphID), Paint: solid}, m, mask, pixels, depth)
		}
	case tables.PaintColrGlyph:
		if c, ok := p.face.GlyphDataColor(font.GID(v.GlyphID)); ok {
			p.paint(c.Paint, m, mask, pixels, depth)
		}
	case tables.PaintGlyph:
		p.paintGlyph(v, m, mask, pixels, depth)
	case tables.PaintComposite:
		p.paintComposite(v, m, mask, pixels, depth)

	case tables.PaintSolid:
		c := p.color(v.PaletteIndex, v.Alpha)
		p.fill(m, mask, pixels, func(x, y float32) (premultiplied, bool) { return c, true })
	case tables.PaintLinearGradient:
		p.fill(m, mask, pixels, p.linear(v))
	case tables.PaintRadialGradient:
		p.fill(m, mask, pixels, p.radial(v))
	case tables.PaintSweepGradient:
		p.fill(m, mask, pixels, p.sweep(v))

	case tables.PaintTransform:
		t := v.Transform
		p.paint(v.Paint, m.then(affine{t.Xx, t.Yx, t.Xy, t.Yy, t.Dx, t.Dy}), mask, pixels, depth)
	case tables.PaintTranslate:
		p.paint(v.Paint, m.then(affine{1, 0, 0, 1, float32(v.Dx), float32(v.Dy)}), mask, pixels, depth)
	case tables.PaintScale:
		p.paint(v.Paint, m.then(scaling(v.ScaleX, v.ScaleY)), mask, pixels, depth)
	case tables.PaintScaleAroundCenter:
		p.paint(v.Paint, around(v.CenterX, v.CenterY, scaling(v.ScaleX, v.ScaleY)), mask, pixels, depth)
	case tables.PaintScaleUniform:
		p.paint(v.Paint, m.then(scaling(v.Scale, v.Scale)), mask, pixels, depth)
	case tables.PaintScaleUniformAroundCenter:
		p.paint(v.Paint, around(v.CenterX, v.CenterY, scaling(v.Scale, v.Scale)), mask, pixels, depth)
	case tables.PaintRotate:
		p.paint(v.Paint, m.then(rotation(v.Angle)), mask, pixels, depth)
	case tables.PaintRotateAroundCenter:
		p.paint(v.Paint, around(v.CenterX, v.CenterY, rotation(v.Angle)), mask, pixels, depth)
	case tables.PaintSkew:
		p.paint(v.Paint, m.then(skew(v.XSkewAngle, v.YSkewAngle)), mask, pixels, depth)
	case tables.PaintSkewAroundCenter:
		p.paint(v.Paint, around(v.CenterX, v.CenterY, skew(v.XSkewAngle, v.YSkewAngle)), mask, pixels, depth)
	}
}

// paintGlyph draws a paint inside of an outline.
func (p *colorPainter) paintGlyph(v tables.PaintGlyph, m affine, mask []byte, pixels []premultiplied, depth int) {
	outline, _ := p.face.GlyphDataOutline(font.GID(v.GlyphID))
	if len(outline.Segments) == 0 {
		return
	}
	if p.measuring {
		for i := range outline.Segments {
			for _, q := range outline.Segments[i].ArgsSlice() {
				x, y := m.apply(q.X, q.Y)
				p.low = [2]float32{min(p.low[0], x), min(p.low[1], y)}
				p.high = [2]float32{max(p.high[0], x), max(p.high[1], y)}
			}
		}
		return
	}
	coverage := p.system.fillOutline(outline, m, p.width, p.height)
	for i, c := range mask {
		coverage[i] = byte(int(coverage[i]) * int(c) / 255)
	}
	p.paint(v.Paint, m, coverage, pixels, depth)
}

// paintComposite combines two pictures. The modes that blend colors are drawn
// as source over.
func (p *colorPainter) paintComposite(v tables.PaintComposite, m affine, mask []byte, pixels []premultiplied, depth int) {
	source, backdrop := make([]premultiplied, len(pixels)), make([]premultiplied, len(pixels))
	p.paint(v.BackdropPaint, m, nil, backdrop, depth)
	p.paint(v.SourcePaint, m, nil, source, depth)
	for i := range pixels {
		s, b := source[i], backdrop[i]
		ofSource, ofBackdrop := float32(1), 1-s[3]
		switch v.CompositeMode {
		case tables.CompositeClear:
			ofSource, ofBackdrop = 0, 0
		case tables.CompositeSrc:
			ofBackdrop = 0
		case tables.CompositeDest:
			ofSource, ofBackdrop = 0, 1
		case tables.CompositeDestOver:
			ofSource, ofBackdrop = 1-b[3], 1
		case tables.CompositeSrcIn:
			ofSource, ofBackdrop = b[3], 0
		case tables.CompositeDestIn:
			ofSource, ofBackdrop = 0, s[3]
		case tables.CompositeSrcOut:
			ofSource, ofBackdrop = 1-b[3], 0
		case tables.CompositeDestOut:
			ofSource = 0
		case tables.CompositeSrcAtop:
			ofSource = b[3]
		case tables.CompositeDestAtop:
			ofSource, ofBackdrop = 1-b[3], s[3]
		case tables.CompositeXor:
			ofSource = 1 - b[3]
		case tables.CompositePlus:
			ofBackdrop = 1
		}
		var c premultiplied
		for j := range c {
			c[j] = min(s[j]*ofSource+b[j]*ofBackdrop, 1)
		}
		pixels[i].cover(c, coverageAt(mask, i))
	}
}

// cover draws c over the pixel.
func (p *premultiplied) cover(c premultiplied, coverage float32) {
	rest := 1 - c[3]*coverage
	for i := range p {
		p[i] = c[i]*coverage + p[i]*rest
	}
}

func coverageAt(mask []byte, i int) float32 {
	if mask == nil {
		return 1
	}
	return float32(mask[i]) / 255
}

// fill draws the color at each pixel, whose position is in the units of m. A
// nil function draws nothing.
func (p *colorPainter) fill(m affine, mask []byte, pixels []premultiplied, color func(x, y float32) (premultiplied, bool)) {
	inverse, ok := m.inverse()
	if !ok || color == nil {
		return
	}
	for i := range pixels {
		coverage := coverageAt(mask, i)
		if coverage == 0 {
			continue
		}
		if c, ok := color(inverse.apply(float32(i%p.width)+0.5, float32(i/p.width)+0.5)); ok {
			pixels[i].cover(c, coverage)
		}
	}
}

// color returns a color of the default palette. The color of the text, which
// is not known here, and missing colors are black.
func (p *colorPainter) color(index uint16, alpha tables.Fixed214) premultiplied {
	c := tables.ColorRecord{Alpha: 255}
	if len(p.face.CPAL) > 0 && int(index) < len(p.face.CPAL[0]) {
		c = p.face.CPAL[0][index]
	}
	a := float32(c.Alpha) / 255 * min(max(fraction(alpha), 0), 1)
	return premultiplied{float32(c.Red) / 255 * a, float32(c.Green) / 255 * a, float32(c.Blue) / 255 * a, a}
}

type colorStop struct {
	at    float32
	color premultiplied
}

// colorLine returns the colors of a gradient by position, or nil without colors.
func (p *colorPainter) colorLine(line tables.ColorLine) func(t float32) premultiplied {
	stops := make([]colorStop, len(line.ColorStops))
	for i, s := range line.ColorStops {
		stops[i] = colorStop{fraction(s.StopOffset), p.color(s.PaletteIndex, s.Alpha)}
	}
	if len(stops) == 0 {
		return nil
	}
	slices.SortStableFunc(stops, func(a, b colorStop) int { return cmp.Compare(a.at, b.at) })
	first, last := stops[0], stops[len(stops)-1]
	length := last.at - first.at
	return func(t float32) premultiplied {
		if length > 0 && line.Extend != tables.ExtendPad {
			turns := (t - first.at) / length
			whole := float32(math.Floor(float64(turns)))
			turns -= whole
			if line.Extend == tables.ExtendReflect && int(whole)&1 != 0 {
				turns = 1 - turns
			}
			t = first.at + turns*length
		}
		if t <= first.at {
			return first.color
		}
		for i, b := range stops[1:] {
			if a := stops[i]; t < b.at {
				f := (t - a.at) / (b.at - a.at)
				var c premultiplied
				for j := range c {
					c[j] = a.color[j] + (b.color[j]-a.color[j])*f
				}
				return c
			}
		}
		return last.color
	}
}

func (p *colorPainter) linear(v tables.PaintLinearGradient) func(x, y float32) (premultiplied, bool) {
	colors := p.colorLine(v.ColorLine)
	x0, y0 := float32(v.X0), float32(v.Y0)
	dx, dy := float32(v.X1)-x0, float32(v.Y1)-y0
	// The colors are constant along the line from the first to the third point,
	// so only the part of the direction that crosses this line counts.
	nx, ny := float32(v.Y2)-y0, x0-float32(v.X2)
	across := dx*nx + dy*ny
	if colors == nil || across == 0 {
		return nil
	}
	return func(x, y float32) (premultiplied, bool) {
		return colors(((x-x0)*nx + (y-y0)*ny) / across), true
	}
}

// radial returns the colors between two circles. Each point has the color of
// the last circle through it.
func (p *colorPainter) radial(v tables.PaintRadialGradient) func(x, y float32) (premultiplied, bool) {
	colors := p.colorLine(v.ColorLine)
	if colors == nil {
		return nil
	}
	x0, y0, r0 := float64(v.X0), float64(v.Y0), float64(v.Radius0)
	dx, dy, dr := float64(v.X1)-x0, float64(v.Y1)-y0, float64(v.Radius1)-r0
	a := dx*dx + dy*dy - dr*dr
	return func(x, y float32) (premultiplied, bool) {
		px, py := float64(x)-x0, float64(y)-y0
		b, c := px*dx+py*dy+r0*dr, px*px+py*py-r0*r0
		var roots [2]float64
		if a == 0 {
			if b == 0 {
				return premultiplied{}, false
			}
			roots[0] = c / (2 * b)
			roots[1] = roots[0]
		} else {
			square := b*b - a*c
			if square < 0 {
				return premultiplied{}, false
			}
			root := math.Sqrt(square)
			roots[0], roots[1] = (b+root)/a, (b-root)/a
		}
		for _, t := range roots {
			if r0+t*dr >= 0 {
				return colors(float32(t)), true
			}
		}
		return premultiplied{}, false
	}
}

func (p *colorPainter) sweep(v tables.PaintSweepGradient) func(x, y float32) (premultiplied, bool) {
	colors := p.colorLine(v.ColorLine)
	// Angles are half turns, stored with an offset of one.
	start, end := fraction(v.StartAngle)+1, fraction(v.EndAngle)+1
	if colors == nil || start == end {
		return nil
	}
	return func(x, y float32) (premultiplied, bool) {
		angle := float32(math.Atan2(float64(y)-float64(v.CenterY), float64(x)-float64(v.CenterX)) / math.Pi)
		if angle < 0 {
			angle += 2
		}
		return colors((angle - start) / (end - start)), true
	}
}

func fraction(v tables.Fixed214) float32 { return float32(v) / (1 << 14) }

// affine is a transformation with the x axis, the y axis and the origin.
type affine [6]float32

func (m affine) apply(x, y float32) (float32, float32) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

// then returns a transformation that applies t first, then m.
func (m affine) then(t affine) affine {
	x, y := m.apply(t[4], t[5])
	return affine{
		m[0]*t[0] + m[2]*t[1], m[1]*t[0] + m[3]*t[1],
		m[0]*t[2] + m[2]*t[3], m[1]*t[2] + m[3]*t[3], x, y,
	}
}

func (m affine) inverse() (affine, bool) {
	d := m[0]*m[3] - m[1]*m[2]
	if d == 0 {
		return affine{}, false
	}
	i := affine{m[3] / d, -m[1] / d, -m[2] / d, m[0] / d, 0, 0}
	x, y := i.apply(m[4], m[5])
	i[4], i[5] = -x, -y
	return i, true
}

func scaling(x, y tables.Fixed214) affine { return affine{fraction(x), 0, 0, fraction(y), 0, 0} }

func rotation(angle tables.Fixed214) affine {
	sin, cos := math.Sincos(float64(fraction(angle)) * math.Pi)
	return affine{float32(cos), float32(sin), -float32(sin), float32(cos), 0, 0}
}

func skew(x, y tables.Fixed214) affine {
	tan := func(angle tables.Fixed214) float32 { return float32(math.Tan(float64(fraction(angle)) * math.Pi)) }
	return affine{1, tan(y), -tan(x), 1, 0, 0}
}

// fillOutline returns the coverage of each pixel by an outline.
func (t *TextSystem) fillOutline(outline font.GlyphOutline, m affine, width, height int) []byte {
	z := &t.rasterizer
	z.Reset(width, height)
	for i, s := range outline.Segments {
		ax, ay := m.apply(s.Args[0].X, s.Args[0].Y)
		bx, by := m.apply(s.Args[1].X, s.Args[1].Y)
		cx, cy := m.apply(s.Args[2].X, s.Args[2].Y)
		switch s.Op {
		case opentype.SegmentOpMoveTo:
			if i > 0 {
				z.ClosePath()
			}
			z.MoveTo(ax, ay)
		case opentype.SegmentOpLineTo:
			z.LineTo(ax, ay)
		case opentype.SegmentOpQuadTo:
			z.QuadTo(ax, ay, bx, by)
		case opentype.SegmentOpCubeTo:
			z.CubeTo(ax, ay, bx, by, cx, cy)
		}
	}
	z.ClosePath()
	coverage := image.NewAlpha(image.Rect(0, 0, width, height))
	z.Draw(coverage, coverage.Rect, image.Opaque, image.Point{})
	return coverage.Pix
}
