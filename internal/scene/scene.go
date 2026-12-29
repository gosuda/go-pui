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

// Glyph is a copy of a glyph's image in the atlas.
type Glyph struct {
	Bounds      Rect // aligned to whole pixels
	ContentMask Rect
	Tile        Rect  // the image within its page, the same size as Bounds
	Color       Color // only the alpha applies to color glyphs
}

// Tile locates a glyph's image in the atlas. It is empty for glyphs that draw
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
)

// Batch is a run of consecutive primitives of one kind.
type Batch struct {
	Kind         Kind
	Page         int // atlas page, for glyphs
	Start, Count int
}

type Scene struct {
	Quads   []Quad
	Shadows []Shadow
	Glyphs  []Glyph
	Batches []Batch
}

func (s *Scene) AddQuad(q Quad) {
	s.extend(Quads, 0, len(s.Quads))
	s.Quads = append(s.Quads, q)
}

func (s *Scene) AddShadow(shadow Shadow) {
	s.extend(Shadows, 0, len(s.Shadows))
	s.Shadows = append(s.Shadows, shadow)
}

// AddGlyph adds a glyph whose image is on the given page of the atlas for kind,
// which is Glyphs or ColorGlyphs.
func (s *Scene) AddGlyph(kind Kind, page int, g Glyph) {
	s.extend(kind, page, len(s.Glyphs))
	s.Glyphs = append(s.Glyphs, g)
}

func (s *Scene) extend(kind Kind, page, start int) {
	if n := len(s.Batches); n > 0 && s.Batches[n-1].Kind == kind && s.Batches[n-1].Page == page {
		s.Batches[n-1].Count++
		return
	}
	s.Batches = append(s.Batches, Batch{Kind: kind, Page: page, Start: start, Count: 1})
}
