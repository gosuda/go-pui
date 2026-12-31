// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/scene.rs

// Package scene holds the primitives of one frame, in device pixels and paint order.
package scene

// The primitive types are copied to the GPU as they are, so their layout must
// match the structs in the shaders.

type Rect struct{ X, Y, Width, Height float32 }

type Corners struct{ TopLeft, TopRight, BottomRight, BottomLeft float32 }

type Edges struct{ Top, Right, Bottom, Left float32 }

// Color is sRGB with straight alpha.
type Color struct{ R, G, B, A float32 }

type Quad struct {
	Bounds       Rect
	CornerRadii  Corners
	BorderWidths Edges
	Background   Color
	BorderColor  Color
	ContentMask  Rect // nothing is drawn outside it
}

type Shadow struct {
	Bounds      Rect // the shape that casts the shadow, without the blur
	CornerRadii Corners
	Color       Color
	ContentMask Rect
	BlurRadius  float32 // standard deviation of the blur
	_           [3]float32
}

// InsetShadow covers Bounds except for a hole with a blurred edge.
type InsetShadow struct {
	Bounds      Rect
	CornerRadii Corners
	Hole        Rect // not empty
	HoleRadii   Corners
	Color       Color
	ContentMask Rect
	BlurRadius  float32 // standard deviation of the blur
	_           [3]float32
}

// Wave is a wavy line that starts in the middle of the left edge of Bounds.
type Wave struct {
	Bounds      Rect // a third of its height is the size of the wave
	Color       Color
	ContentMask Rect
	Thickness   float32
	_           [3]float32
}

// Gradient is a rectangle whose color changes along a line. The share of To at a
// point, relative to the origin of Bounds, is x*AxisX + y*AxisY + Offset,
// limited to 0 to 1.
type Gradient struct {
	Bounds       Rect
	CornerRadii  Corners
	From, To     Color // with premultiplied alpha, and in Oklab if that is set
	ContentMask  Rect
	AxisX, AxisY float32
	Offset       float32
	Oklab        float32 // 1 to mix in Oklab, or 0
}

// Glyph is a copy of a glyph's image in the atlas.
type Glyph struct {
	Bounds      Rect // aligned to whole pixels
	ContentMask Rect
	Tile        Rect  // the image within its page, the same size as Bounds
	Color       Color // only the alpha applies to color glyphs
}

// Image is a part of a texture.
type Image struct {
	Bounds      Rect
	CornerRadii Corners
	ContentMask Rect
	Source      Rect // the part, as fractions of the size of the texture
	Opacity     float32
	_           [3]float32
}

// Texture is the picture that images show. Do not change it: the renderer
// copies it to the GPU once, and keeps the copy as long as the Texture is in use.
type Texture struct {
	Width, Height int
	Pixels        []byte // RGBA with premultiplied alpha, without gaps between rows
}

// Vector is a drawing for icons. Do not change it: the renderer keeps images of
// it in the atlas.
type Vector struct{ SVG []byte }

// MaskKey identifies one image of a shape in the atlas. Large shapes have
// several, in columns and rows.
type MaskKey struct {
	Shape       uint64 // hash of everything that changes the image
	Column, Row int
}

// Tile locates the image of a glyph, an icon or a shape in the atlas. It is empty for glyphs that draw
// nothing.
type Tile struct {
	Page          int
	X, Y          int // position in the page
	Width, Height int
	Left, Top     int // offset from the glyph's origin to the image
}

type Kind int

const (
	Quads Kind = iota
	Shadows
	Glyphs
	ColorGlyphs // stored in Scene.Glyphs too
	Images
	Waves
	DashedQuads // stored in Scene.Quads too
	Gradients
	InsetShadows
)

// Batch is a run of consecutive primitives of one kind.
type Batch struct {
	Kind         Kind
	Page         int // atlas page for glyphs, index in Scene.Textures for images
	Start, Count int
}

type Scene struct {
	Quads        []Quad
	Shadows      []Shadow
	Glyphs       []Glyph
	Images       []Image
	Waves        []Wave
	Gradients    []Gradient
	InsetShadows []InsetShadow
	Textures     []*Texture
	Batches      []Batch
}

func (s *Scene) AddQuad(q Quad) {
	s.extend(Quads, 0, len(s.Quads))
	s.Quads = append(s.Quads, q)
}

// AddDashedQuad adds a quad with a dashed border.
func (s *Scene) AddDashedQuad(q Quad) {
	s.extend(DashedQuads, 0, len(s.Quads))
	s.Quads = append(s.Quads, q)
}

func (s *Scene) AddShadow(shadow Shadow) {
	s.extend(Shadows, 0, len(s.Shadows))
	s.Shadows = append(s.Shadows, shadow)
}

func (s *Scene) AddInsetShadow(shadow InsetShadow) {
	s.extend(InsetShadows, 0, len(s.InsetShadows))
	s.InsetShadows = append(s.InsetShadows, shadow)
}

func (s *Scene) AddWave(w Wave) {
	s.extend(Waves, 0, len(s.Waves))
	s.Waves = append(s.Waves, w)
}

func (s *Scene) AddGradient(g Gradient) {
	s.extend(Gradients, 0, len(s.Gradients))
	s.Gradients = append(s.Gradients, g)
}

// AddGlyph adds a glyph whose image is on the given page of the atlas for kind,
// which is Glyphs or ColorGlyphs.
func (s *Scene) AddGlyph(kind Kind, page int, g Glyph) {
	s.extend(kind, page, len(s.Glyphs))
	s.Glyphs = append(s.Glyphs, g)
}

func (s *Scene) AddImage(t *Texture, i Image) {
	if n := len(s.Textures); n == 0 || s.Textures[n-1] != t {
		s.Textures = append(s.Textures, t)
	}
	s.extend(Images, len(s.Textures)-1, len(s.Images))
	s.Images = append(s.Images, i)
}

func (s *Scene) extend(kind Kind, page, start int) {
	if n := len(s.Batches); n > 0 && s.Batches[n-1].Kind == kind && s.Batches[n-1].Page == page {
		s.Batches[n-1].Count++
		return
	}
	s.Batches = append(s.Batches, Batch{Kind: kind, Page: page, Start: start, Count: 1})
}
