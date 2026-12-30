//go:build linux || windows

package desktop

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/go-text/typesetting/shaping"

	"github.com/gosuda/go-pui/internal/text"
)

const side10 = 10

// paintColors draws a paint on 10x10 pixels, with the y axis pointing down. The
// palette has red, green and blue.
func paintColors(paint tables.PaintTable) []premultiplied {
	face := &font.Face{Font: &font.Font{CPAL: font.CPAL{{{Red: 255, Alpha: 255}, {Green: 255, Alpha: 255}, {Blue: 255, Alpha: 255}}}}}
	p := colorPainter{face: face, width: side10, height: side10}
	pixels := make([]premultiplied, side10*side10)
	p.paint(paint, affine{1, 0, 0, 1, 0, 0}, nil, pixels, 0)
	return pixels
}

func fixed214(v float64) tables.Fixed214 { return tables.NewCoord(v) }

func solid(color uint16, alpha float64) tables.PaintSolid {
	return tables.PaintSolid{PaletteIndex: color, Alpha: fixed214(alpha)}
}

func redToGreen(extend tables.Extend) tables.ColorLine {
	return tables.ColorLine{Extend: extend, ColorStops: []tables.ColorStop{
		{StopOffset: fixed214(1), PaletteIndex: 1, Alpha: fixed214(1)}, // out of order
		{StopOffset: 0, PaletteIndex: 0, Alpha: fixed214(1)},
	}}
}

func TestColorPaints(t *testing.T) {
	line := func(e tables.Extend) tables.PaintLinearGradient {
		return tables.PaintLinearGradient{ColorLine: redToGreen(e), X1: 5, Y2: 5}
	}
	red, green := premultiplied{1, 0, 0, 1}, premultiplied{0, 1, 0, 1}
	at := func(f float32) premultiplied { return premultiplied{1 - f, f, 0, 1} }
	// Its color changes at x = 5, to show where a transformation moves it.
	edge := tables.PaintLinearGradient{X0: 4, X1: 6, X2: 4, Y2: 5, ColorLine: tables.ColorLine{ColorStops: []tables.ColorStop{
		{StopOffset: fixed214(0.5), PaletteIndex: 0, Alpha: fixed214(1)}, {StopOffset: fixed214(0.5), PaletteIndex: 1, Alpha: fixed214(1)},
	}}}
	circle := tables.PaintRadialGradient{ColorLine: redToGreen(tables.ExtendPad), X0: 5, Y0: 5, X1: 5, Y1: 5, Radius1: 4}
	type point struct {
		x, y int
		want premultiplied
	}
	for name, tt := range map[string]struct {
		paint  tables.PaintTable
		points []point
	}{
		"solid":         {solid(0, 0.5), []point{{3, 3, premultiplied{0.5, 0, 0, 0.5}}}},
		"missing color": {solid(9, 1), []point{{3, 3, premultiplied{0, 0, 0, 1}}}},
		"pad":           {line(tables.ExtendPad), []point{{1, 0, at(0.3)}, {4, 9, at(0.9)}, {8, 3, green}}},
		"repeat":        {line(tables.ExtendRepeat), []point{{1, 0, at(0.3)}, {6, 0, at(0.3)}}},
		"reflect":       {line(tables.ExtendReflect), []point{{1, 0, at(0.3)}, {6, 0, at(0.7)}}},
		// The third point tilts the lines of equal color to the diagonal.
		"tilted": {tables.PaintLinearGradient{ColorLine: redToGreen(tables.ExtendPad), X1: 10, X2: 10, Y2: 10}, []point{
			{7, 2, at(0.5)}, {5, 5, red}, {9, 1, at(0.8)}}},
		"radial": {circle, []point{{5, 5, at(float32(math.Sqrt2 / 8))}, {0, 0, green}}},
		"cone": {tables.PaintRadialGradient{ColorLine: redToGreen(tables.ExtendPad), X0: 2, Y0: 5, X1: 8, Y1: 5, Radius0: 1, Radius1: 1}, []point{
			{5, 0, premultiplied{}}, {9, 5, green}}},
		// Behind the tip of the cone, the circles would have a negative radius.
		"tip": {tables.PaintRadialGradient{ColorLine: redToGreen(tables.ExtendPad), X0: 2, Y0: 5, X1: 8, Y1: 5, Radius1: 3}, []point{{0, 4, premultiplied{}}}},
		"sweep": {tables.PaintSweepGradient{ColorLine: redToGreen(tables.ExtendPad), CenterX: 5, CenterY: 5, StartAngle: fixed214(-1), EndAngle: fixed214(1)}, []point{
			{4, 5, at(float32(math.Atan2(0.5, -0.5) / math.Pi / 2))}, {5, 4, at(0.875)}}},

		"edge":         {edge, []point{{4, 5, red}, {5, 5, green}}},
		"translate":    {tables.PaintTranslate{Paint: edge, Dx: 2}, []point{{6, 5, red}, {7, 5, green}}},
		"transform":    {tables.PaintTransform{Paint: edge, Transform: tables.Affine2x3{Yx: 1, Xy: 1}}, []point{{8, 4, red}, {1, 5, green}}},
		"scale":        {tables.PaintScale{Paint: edge, ScaleX: fixed214(1.5), ScaleY: fixed214(1)}, []point{{6, 5, red}, {8, 5, green}}},
		"scale center": {tables.PaintScaleAroundCenter{Paint: edge, ScaleX: fixed214(0.5), ScaleY: fixed214(1), CenterX: 9}, []point{{6, 5, red}, {7, 5, green}}},
		"uniform":      {tables.PaintScaleUniform{Paint: edge, Scale: fixed214(0.5)}, []point{{1, 5, red}, {3, 5, green}}},
		"uniform center": {tables.PaintScaleUniformAroundCenter{Paint: edge, Scale: fixed214(-1), CenterX: 4}, []point{
			{2, 5, green}, {3, 5, red}}},
		"rotate":        {tables.PaintRotate{Paint: edge, Angle: fixed214(0.5)}, []point{{5, 4, red}, {5, 5, green}}},
		"rotate 45":     {tables.PaintRotate{Paint: edge, Angle: fixed214(-0.25)}, []point{{8, 1, red}, {9, 0, green}, {1, 1, red}}},
		"rotate center": {tables.PaintRotateAroundCenter{Paint: edge, Angle: fixed214(1), CenterX: 4, CenterY: 5}, []point{{2, 5, green}, {3, 5, red}}},
		// At 45 degrees, x moves back by y.
		"skew":        {tables.PaintSkew{Paint: edge, XSkewAngle: fixed214(0.25)}, []point{{4, 0, red}, {2, 3, green}, {0, 3, red}}},
		"skew center": {tables.PaintSkewAroundCenter{Paint: edge, XSkewAngle: fixed214(0.25), CenterY: 5}, []point{{5, 5, green}, {7, 2, red}, {3, 7, green}}},
	} {
		pixels := paintColors(tt.paint)
		for _, p := range tt.points {
			got := pixels[p.y*side10+p.x]
			for i := range got {
				if math.Abs(float64(got[i]-p.want[i])) > 0.01 {
					t.Errorf("%s: pixel %d,%d = %v, want %v", name, p.x, p.y, got, p.want)
					break
				}
			}
		}
	}
}

func TestColorComposites(t *testing.T) {
	// Half red over half green.
	for mode, want := range map[tables.CompositeMode]premultiplied{
		tables.CompositeClear:    {},
		tables.CompositeSrc:      {0.5, 0, 0, 0.5},
		tables.CompositeDest:     {0, 0.5, 0, 0.5},
		tables.CompositeSrcOver:  {0.5, 0.25, 0, 0.75},
		tables.CompositeDestOver: {0.25, 0.5, 0, 0.75},
		tables.CompositeSrcIn:    {0.25, 0, 0, 0.25},
		tables.CompositeDestIn:   {0, 0.25, 0, 0.25},
		tables.CompositeSrcOut:   {0.25, 0, 0, 0.25},
		tables.CompositeDestOut:  {0, 0.25, 0, 0.25},
		tables.CompositeSrcAtop:  {0.25, 0.25, 0, 0.5},
		tables.CompositeDestAtop: {0.25, 0.25, 0, 0.5},
		tables.CompositeXor:      {0.25, 0.25, 0, 0.5},
		tables.CompositePlus:     {0.5, 0.5, 0, 1},
	} {
		got := paintColors(tables.PaintComposite{SourcePaint: solid(0, 0.5), BackdropPaint: solid(1, 0.5), CompositeMode: mode})[0]
		if got != want {
			t.Errorf("mode %d = %v, want %v", mode, got, want)
		}
	}
}

func TestColorGlyphFillsOutlines(t *testing.T) {
	system := newTestText(t)
	line := system.Shape("l", regular, 40)
	face, glyph := system.fonts[line.Runs[0].Font].face, line.Runs[0].Glyphs[0].ID
	scale := 40 / float32(face.Upem())
	plain, err := system.Rasterize(text.Raster{Font: line.Runs[0].Font, Glyph: glyph, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	// A layer without its own color is black, and the outline masks it.
	b := system.rasterizeColor(face, tables.PaintGlyph{GlyphID: glyph, Paint: solid(0xffff, 1)}, scale, 0)
	if b.X != plain.X || b.Y != plain.Y || b.Width != plain.Width || b.Height != plain.Height {
		t.Fatalf("bounds %d,%d %dx%d, want %d,%d %dx%d", b.X, b.Y, b.Width, b.Height, plain.X, plain.Y, plain.Width, plain.Height)
	}
	for i, coverage := range plain.Pixels {
		if p := b.Pixels[i*4 : i*4+4]; p[3] != coverage || p[0]|p[1]|p[2] != 0 {
			t.Fatalf("pixel %d = %v, want black with alpha %d", i, p, coverage)
		}
	}
	if b := system.rasterizeColor(face, solid(0, 1), scale, 0); len(b.Pixels) != 0 {
		t.Errorf("a glyph without outlines has %d bytes", len(b.Pixels))
	}
}

// colorFace returns the font of the letter l with other color tables.
func colorFace(t *testing.T, system *TextSystem, table func(glyph uint16) []byte) (*font.Face, uint16) {
	t.Helper()
	line := system.Shape("l", regular, 40)
	glyph := line.Runs[0].Glyphs[0].ID
	f := *system.fonts[line.Runs[0].Font].face.Font
	colr, err := tables.ParseCOLR(table(glyph))
	if err != nil {
		t.Fatal(err)
	}
	f.COLR = &colr
	f.CPAL = font.CPAL{{{Red: 255, Alpha: 255}, {Green: 255, Alpha: 255}}}
	return font.NewFace(&f), glyph
}

// layersTable is a version 0 table that draws the glyph in red, then in green.
func layersTable(glyph uint16) []byte {
	var b []byte
	b = binary.BigEndian.AppendUint16(b, 0) // version
	b = binary.BigEndian.AppendUint16(b, 1) // glyphs
	b = binary.BigEndian.AppendUint32(b, 14)
	b = binary.BigEndian.AppendUint32(b, 20)
	for _, v := range []uint16{2, glyph, 0, 2, glyph, 0, glyph, 1} { // layers, glyph record, layer records
		b = binary.BigEndian.AppendUint16(b, v)
	}
	return b
}

// loopTable is a version 1 table with a glyph that draws itself.
func loopTable(glyph uint16) []byte {
	b := make([]byte, 34)
	b[1], b[17] = 1, 34 // version, and the offset of the glyph list
	b = binary.BigEndian.AppendUint32(b, 1)
	b = binary.BigEndian.AppendUint16(b, glyph)
	b = binary.BigEndian.AppendUint32(b, 10)
	b = append(b, 11) // PaintColrGlyph
	return binary.BigEndian.AppendUint16(b, glyph)
}

func TestColorTables(t *testing.T) {
	system := newTestText(t)
	face, glyph := colorFace(t, system, layersTable)
	if !hasPictures(face, []shaping.Glyph{{GlyphID: 0xfff0}, {GlyphID: font.GID(glyph)}}) || hasPictures(face, []shaping.Glyph{{GlyphID: 0xfff0}}) {
		t.Error("only a glyph of the color table is a picture")
	}
	color, _ := face.GlyphDataColor(font.GID(glyph))
	b := system.rasterizeColor(face, color.Paint, 40/float32(face.Upem()), 0)
	solid := 0
	for i := 0; i < len(b.Pixels); i += 4 {
		if p := b.Pixels[i : i+4]; p[3] == 255 {
			solid++
			if p[1] != 255 || p[2] != 0 {
				t.Fatalf("pixel = %v, want the green of the last layer", p)
			}
		}
	}
	if solid == 0 {
		t.Error("the layers are blank")
	}

	face, glyph = colorFace(t, system, loopTable)
	color, ok := face.GlyphDataColor(font.GID(glyph))
	if b := system.rasterizeColor(face, color.Paint, 1, 0); !ok || len(b.Pixels) != 0 {
		t.Errorf("a glyph that draws itself: found %v, %d bytes", ok, len(b.Pixels))
	}
}

func TestOutlinesMaskPaints(t *testing.T) {
	system := newTestText(t)
	face, glyph := colorFace(t, system, layersTable)
	scale := 40 / float32(face.Upem())
	plain := system.rasterizeColor(face, tables.PaintGlyph{GlyphID: glyph, Paint: solid(0, 1)}, scale, 0)
	halfRed := tables.PaintComposite{SourcePaint: solid(0, 0.5), BackdropPaint: solid(1, 1), CompositeMode: tables.CompositeSrc}
	composite := system.rasterizeColor(face, tables.PaintGlyph{GlyphID: glyph, Paint: halfRed}, scale, 0)
	twice := system.rasterizeColor(face, tables.PaintGlyph{GlyphID: glyph, Paint: tables.PaintGlyph{GlyphID: glyph, Paint: solid(0, 1)}}, scale, 0)
	partial := 0
	for i := 3; i < len(plain.Pixels); i += 4 {
		a := int(plain.Pixels[i])
		if got := int(composite.Pixels[i]); got < a/2-1 || got > a/2+1 {
			t.Fatalf("half red has alpha %d where the outline has %d", got, a)
		}
		if a > 0 && composite.Pixels[i] > 1 && composite.Pixels[i-1] < 254 {
			t.Fatalf("half red = %v, want full red with alpha", composite.Pixels[i-3:i+1])
		}
		if got, want := int(twice.Pixels[i]), a*a/255; got < want-1 || got > want+1 {
			t.Fatalf("two outlines have alpha %d, want %d", got, want)
		}
		if a > 50 && a < 200 {
			partial++
		}
	}
	if partial == 0 {
		t.Error("the outline has no partly covered pixels, so this tests nothing")
	}
}
