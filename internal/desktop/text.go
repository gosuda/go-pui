//go:build linux || windows

package desktop

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"math"
	"slices"
	"strings"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"github.com/rivo/uniseg"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// sizedFace is what a FontID stands for.
type sizedFace struct {
	face *font.Face
	size float32
}

// TextSystem shapes and draws text with the fonts of the system. Use it on one
// goroutine.
type TextSystem struct {
	fontMap    *fontscan.FontMap
	query      fontscan.Query // the selected font
	language   language.Language
	segmenter  shaping.Segmenter
	shaper     shaping.HarfbuzzShaper
	rasterizer vector.Rasterizer
	fonts      []sizedFace // by FontID
	ids        map[sizedFace]text.FontID
	atlas      *atlas
	added      int // fonts that do not come from the system
}

func NewTextSystem() (*TextSystem, error) {
	// The font map logs every character that no font has.
	fontMap := fontscan.NewFontMap(log.New(io.Discard, "", 0))
	if err := fontMap.UseSystemFonts(""); err != nil {
		return nil, fmt.Errorf("find fonts: %w", err)
	}
	t := &TextSystem{fontMap: fontMap, language: language.DefaultLanguage(), ids: map[sizedFace]text.FontID{}}
	t.selectFont(text.Font{Weight: 400})
	if fontMap.ResolveFace(' ') == nil {
		return nil, fmt.Errorf("the system has no fonts")
	}
	return t, nil
}

func (t *TextSystem) selectFont(f text.Font) {
	query := fontscan.Query{Families: systemFamilies, Aspect: font.Aspect{Weight: font.Weight(f.Weight)}}
	if f.Family != "" {
		names := strings.Split(f.Family, "\n")
		for i, name := range names {
			if name == "" {
				names[i] = systemFamilies[0]
			}
		}
		query.Families = append(names, systemFamilies...)
	}
	if f.Italic {
		query.Aspect.Style = font.StyleItalic
	}
	t.setQuery(query)
}

func (t *TextSystem) setQuery(query fontscan.Query) {
	t.query = query
	t.fontMap.SetQuery(query)
}

// noFaces lets the segmenter split text by direction and script only.
type noFaces struct{}

func (noFaces) ResolveFace(rune) *font.Face { return nil }

// Shape turns s, which must not contain line breaks, into glyphs. An unknown
// font family falls back to the system font. The changes are in text order, and
// do not affect the ascent and descent of the line.
func (t *TextSystem) Shape(s string, f text.Font, size float32, changes ...text.FontChange) *text.Line {
	t.selectFont(f)
	t.fontMap.SetScript(language.Latin)
	main := t.fontMap.ResolveFace(' ')
	extents, _ := main.FontHExtents()
	scale := size / float32(main.Upem())
	line := &text.Line{Ascent: extents.Ascender * scale, Descent: -extents.Descender * scale}
	if s == "" {
		return line
	}
	space, _ := main.NominalGlyph(' ')
	tab := 4 * main.HorizontalAdvance(space) * scale

	runes := make([]rune, 0, len(s))
	offsets := make([]int, 0, len(s)) // of the runes in s
	for i, r := range s {
		runes, offsets = append(runes, r), append(offsets, i)
	}
	runs := t.segmenter.Split(shaping.Input{
		Text: runes, RunEnd: len(runes), Direction: di.DirectionLTR,
		Size: fixed.Int26_6(math.Round(float64(size) * 64)), Language: t.language,
	}, noFaces{})
	runs = t.chooseFaces(s, runs, offsets, append([]text.FontChange{{Font: f}}, changes...))
	toVisualOrder(runs)

	x := float32(0)
	for _, input := range runs {
		output := t.shaper.Shape(input)
		run := text.Run{Font: t.id(sizedFace{input.Face, size}), Color: hasPictures(input.Face, output.Glyphs), Glyphs: make([]text.Glyph, 0, len(output.Glyphs))}
		for _, g := range output.Glyphs {
			index := g.TextIndex()
			if runes[index] == '\t' {
				id, _ := input.Face.NominalGlyph(' ')
				run.Glyphs = append(run.Glyphs, text.Glyph{ID: uint16(id), X: x, Index: offsets[index]})
				if tab > 0 {
					x = (float32(math.Floor(float64(x/tab))) + 1) * tab
				}
				continue
			}
			run.Glyphs = append(run.Glyphs, text.Glyph{
				ID: uint16(g.GlyphID), X: x + toFloat(g.XOffset), Y: -toFloat(g.YOffset), Index: offsets[index],
			})
			x += toFloat(g.Advance)
		}
		if len(run.Glyphs) > 0 {
			line.Runs = append(line.Runs, run)
		}
	}
	line.Width = x
	return line
}

func toFloat(v fixed.Int26_6) float32 { return float32(v) / 64 }

// chooseFaces splits runs, which are in text order, where the font changes. The
// characters of a grapheme cluster get the same font.
func (t *TextSystem) chooseFaces(s string, runs []shaping.Input, offsets []int, fonts []text.FontChange) []shaping.Input {
	var split []shaping.Input
	at, state := 0, -1 // the next rune, and the state of the search for clusters
	rest := s
	clusterEnd, emoji := 0, false
	var features []shaping.FontFeature
	for _, run := range runs {
		t.fontMap.SetScript(run.Script)
		var current *font.Face
		start := run.RunStart
		for ; at < run.RunEnd; at++ {
			first := at == clusterEnd
			if first {
				var cluster string
				cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
				clusterEnd += len([]rune(cluster))
				emoji = isEmoji(cluster)
			}
			changed := false
			for len(fonts) > 0 && fonts[0].Start <= offsets[at] {
				t.selectFont(fonts[0].Font)
				features = nil
				fonts[0].Font.EachFeature(func(tag string, value int) {
					features = append(features, shaping.FontFeature{Tag: opentype.MustNewTag(tag), Value: uint32(value)})
				})
				fonts, changed = fonts[1:], true
			}
			r := run.Text[at]
			if current != nil && !changed && (!first || r == ' ' || r == '\t') {
				continue
			}
			var face *font.Face
			if emoji {
				face = t.emojiFace(r)
			}
			if face == nil {
				face = t.fontMap.ResolveFace(r)
			}
			if current != nil && (face != current || !slices.Equal(features, run.FontFeatures)) {
				split = append(split, part(run, start, at, current))
				start = at
			}
			current, run.FontFeatures = face, features
		}
		split = append(split, part(run, start, run.RunEnd, current))
	}
	return split
}

func part(run shaping.Input, start, end int, face *font.Face) shaping.Input {
	run.RunStart, run.RunEnd, run.Face = start, end, face
	return run
}

// isEmoji reports whether a grapheme cluster is shown as a color picture unless
// it asks for something else.
func isEmoji(cluster string) bool {
	first := rune(0)
	for i, r := range cluster {
		if i == 0 {
			first = r
		}
		if r == '\ufe0f' {
			return true
		}
	}
	// In these blocks, the characters that are emoji by default are wide. So are a
	// few others, but emoji fonts do not have them.
	symbol := first >= 0x2300 && first < 0x2c00 || first >= 0x1f000 && first < 0x20000
	return symbol && uniseg.StringWidth(cluster) == 2
}

// emojiFace returns a font with a color picture of r, or nil. It keeps the
// selected font.
func (t *TextSystem) emojiFace(r rune) *font.Face {
	selected := t.query
	defer t.setQuery(selected)
	t.setQuery(fontscan.Query{Families: []string{fontscan.Emoji}, Aspect: font.Aspect{Weight: font.WeightNormal}})
	face := t.fontMap.ResolveFace(r)
	if face == nil {
		return nil
	}
	if _, ok := face.NominalGlyph(r); !ok || !hasBitmaps(face) && face.COLR == nil {
		return nil
	}
	return face
}

// toVisualOrder sorts runs from left to right, by rule L2 of the Unicode
// bidirectional algorithm.
func toVisualOrder(runs []shaping.Input) {
	if len(runs) == 0 {
		return
	}
	highest := slices.MaxFunc(runs, func(a, b shaping.Input) int { return cmp.Compare(a.Level, b.Level) }).Level
	for level := highest; level > 0; level-- {
		for start := 0; start < len(runs); start++ {
			end := start
			for end < len(runs) && runs[end].Level >= level {
				end++
			}
			slices.Reverse(runs[start:end])
			start = end
		}
	}
}

func (t *TextSystem) id(f sizedFace) text.FontID {
	id, ok := t.ids[f]
	if !ok {
		id = text.FontID(len(t.fonts))
		t.fonts = append(t.fonts, f)
		t.ids[f] = id
	}
	return id
}

// Dilation returns 0, as only macOS thickens glyphs.
func (t *TextSystem) Dilation(r, g, b float32) uint8 { return 0 }

// Glyph returns the image of a glyph in the atlas, which is valid for one frame.
func (t *TextSystem) Glyph(p text.Raster) (scene.Tile, error) {
	if tile, ok := t.atlas.tiles[p]; ok {
		return tile, nil
	}
	bitmap, err := t.Rasterize(p)
	if err != nil {
		return scene.Tile{}, err
	}
	tile, err := t.atlas.add(bitmap, p.Color)
	if err != nil {
		return scene.Tile{}, err
	}
	t.atlas.tiles[p] = tile
	return tile, nil
}

// Rasterize draws a glyph. The bitmap is empty if the glyph has no outline.
func (t *TextSystem) Rasterize(p text.Raster) (text.Bitmap, error) {
	f := t.fonts[p.Font]
	scale := f.size * p.Scale / float32(f.face.Upem())
	if p.Color {
		if c, ok := f.face.GlyphDataColor(font.GID(p.Glyph)); ok {
			return t.rasterizeColor(f.face, c.Paint, scale, float32(p.Shift)/4), nil
		}
		return rasterizePicture(f.face, font.GID(p.Glyph), scale, float32(p.Shift)/4)
	}
	outline, _ := f.face.GlyphDataOutline(font.GID(p.Glyph))
	if len(outline.Segments) == 0 {
		return text.Bitmap{}, nil
	}
	shift := float32(p.Shift) / 4
	low, high := [2]float32{math.MaxFloat32, math.MaxFloat32}, [2]float32{-math.MaxFloat32, -math.MaxFloat32}
	for i := range outline.Segments {
		for _, q := range outline.Segments[i].ArgsSlice() {
			x, y := q.X*scale+shift, -q.Y*scale
			low = [2]float32{min(low[0], x), min(low[1], y)}
			high = [2]float32{max(high[0], x), max(high[1], y)}
		}
	}
	b := newBitmap(low, high)
	b.Pixels = t.fillOutline(outline, affine{scale, 0, 0, -scale, shift - float32(b.X), -float32(b.Y)}, b.Width, b.Height)
	return b, nil
}

// newBitmap returns a bitmap without pixels around the given corners. It leaves
// a pixel on each side.
func newBitmap(low, high [2]float32) text.Bitmap {
	left, top := int(math.Floor(float64(low[0])))-1, int(math.Floor(float64(low[1])))-1
	right, bottom := int(math.Ceil(float64(high[0])))+1, int(math.Ceil(float64(high[1])))+1
	return text.Bitmap{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// hasPictures reports whether a font draws the glyphs in its own colors. Fonts
// for text can have a few such glyphs, so a COLR table is not enough.
func hasPictures(face *font.Face, glyphs []shaping.Glyph) bool {
	return hasBitmaps(face) || face.COLR != nil && slices.ContainsFunc(glyphs, func(g shaping.Glyph) bool {
		_, ok := face.GlyphDataColor(g.GlyphID)
		return ok
	})
}

func hasBitmaps(face *font.Face) bool { return len(face.BitmapSizes()) > 0 }

func rasterizePicture(face *font.Face, glyph font.GID, scale, shift float32) (text.Bitmap, error) {
	data, ok := face.GlyphDataBitmap(glyph)
	extents, hasExtents := face.GlyphExtents(glyph)
	if !ok || !hasExtents || len(data.Data) == 0 {
		return text.Bitmap{}, nil
	}
	picture, _, err := image.Decode(bytes.NewReader(data.Data))
	if err != nil {
		return text.Bitmap{}, fmt.Errorf("decode the picture of glyph %d: %w", glyph, err)
	}
	// The y axis of fonts points up, so the height is negative.
	low := [2]float32{extents.XBearing*scale + shift, -extents.YBearing * scale}
	high := [2]float32{low[0] + extents.Width*scale, low[1] - extents.Height*scale}
	b := newBitmap(low, high)
	scaled := image.NewRGBA(image.Rect(0, 0, b.Width, b.Height))
	to := image.Rect(round(low[0])-b.X, round(low[1])-b.Y, round(high[0])-b.X, round(high[1])-b.Y)
	draw.CatmullRom.Scale(scaled, to, picture, picture.Bounds(), draw.Src, nil)
	for i := 0; i < len(scaled.Pix); i += 4 {
		toStraightBGRA(scaled.Pix[i : i+4])
	}
	b.Pixels = scaled.Pix
	return b, nil
}

func round(v float32) int { return int(math.Round(float64(v))) }

// toStraightBGRA converts a pixel from RGBA with premultiplied alpha.
func toStraightBGRA(p []byte) {
	p[0], p[2] = p[2], p[0]
	if p[3] == 0 || p[3] == 255 {
		return
	}
	for i := range 3 {
		p[i] = byte(min(255, float32(p[i])*255/float32(p[3])+0.5))
	}
}
