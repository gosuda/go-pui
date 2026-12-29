// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/style/mod.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/style/alignment.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/style/dimension.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/style/flex.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/util/resolve.rs

package layout

type lengthKind uint8

const (
	kindAuto lengthKind = iota
	kindPx
	kindPercent
	kindMinContent
	kindMaxContent
	kindFitContent
	kindFitContentPx
	kindFitContentPercent
	kindStretch
	kindContent
	kindFr
)

// Length is a style length. The zero value is auto.
//
// Sizing keywords (min-content, max-content, fit-content and stretch) have a
// meaning only for Style.Size and Style.FlexBasis, and Content only for
// Style.FlexBasis.
type Length struct {
	kind  lengthKind
	value float32
}

var (
	Auto             = Length{}
	MinContentLength = Length{kind: kindMinContent}
	MaxContentLength = Length{kind: kindMaxContent}
	FitContent       = Length{kind: kindFitContent}
	StretchLength    = Length{kind: kindStretch}
	Content          = Length{kind: kindContent}
)

func Px(v float32) Length { return Length{kindPx, v} }

// Percent takes a fraction: 0.5 is 50%.
func Percent(v float32) Length { return Length{kindPercent, v} }

func FitContentPx(limit float32) Length { return Length{kindFitContentPx, limit} }

// FitContentPercent takes a fraction, like Percent.
func FitContentPercent(limit float32) Length { return Length{kindFitContentPercent, limit} }

// Fr is a share of the free space of a grid. It has a meaning only for
// TrackSize.Max.
func Fr(v float32) Length { return Length{kindFr, v} }

// sizingKeyword reports whether l is a keyword of Style.Size other than auto.
func (l Length) sizingKeyword() bool { return l.kind >= kindMinContent && l.kind <= kindStretch }

// resolve returns the length in pixels. It is absent for keywords, and for a
// percentage of an absent basis.
func (l Length) resolve(basis Float) Float {
	switch l.kind {
	case kindPx:
		return Some(l.value)
	case kindPercent:
		return mapFloat(basis, func(v float32) float32 { return v * l.value })
	}
	return Float{}
}

func (l Length) resolveOrZero(basis Float) float32 { return l.resolve(basis).UnwrapOr(0) }

func resolveSize(s Size[Length], basis Size[Float]) Size[Float] {
	return Size[Float]{s.Width.resolve(basis.Width), s.Height.resolve(basis.Height)}
}

// resolveRect resolves all sides against one basis, as CSS does for margins,
// padding and borders.
func resolveRect(r Rect[Length], basis Float) Rect[float32] {
	return mapRect(r, func(l Length) float32 { return l.resolveOrZero(basis) })
}

type Display uint8

const (
	DisplayFlex Display = iota
	// DisplayBlock stacks the children vertically and collapses their margins.
	DisplayBlock
	// DisplayGrid places the children in rows and columns.
	DisplayGrid
	// DisplayNone hides the node and its descendants.
	DisplayNone
)

type Position uint8

const (
	Static Position = iota
	Relative
	Absolute
	Fixed
	// Sticky is laid out like Static. The caller applies the sticky offset.
	Sticky
)

func (p Position) outOfFlow() bool { return p == Absolute || p == Fixed }

type BoxSizing uint8

const (
	BorderBox BoxSizing = iota
	ContentBox
)

type Overflow uint8

const (
	Visible Overflow = iota
	Clip
	Hidden
	// Scroll reserves space for a scrollbar of Style.ScrollbarWidth.
	Scroll
)

func (o Overflow) scrollContainer() bool { return o == Hidden || o == Scroll }

// Contain is a set of containment flags.
type Contain uint8

const (
	// ContainLayout hides the baselines of the node from its parent.
	ContainLayout Contain = 1 << iota
	ContainPaint
)

type Direction uint8

const (
	LTR Direction = iota
	RTL
)

type FlexDirection uint8

const (
	Row FlexDirection = iota
	Column
	RowReverse
	ColumnReverse
)

func (d FlexDirection) row() bool { return d == Row || d == RowReverse }

func (d FlexDirection) reverse() bool { return d == RowReverse || d == ColumnReverse }

type FlexWrap uint8

const (
	NoWrap FlexWrap = iota
	Wrap
	WrapReverse
)

// AlignKeyword is a position for items or content. SelfStart, SelfEnd and
// Baseline apply only to items, and the Space keywords only to content.
type AlignKeyword uint8

const (
	// Normal is the default of the layout mode.
	Normal AlignKeyword = iota
	Start
	End
	// FlexStart and FlexEnd follow the direction of the flex container.
	FlexStart
	FlexEnd
	// SelfStart and SelfEnd follow the text direction of the item.
	SelfStart
	SelfEnd
	Center
	Baseline
	Stretch
	SpaceBetween
	SpaceEvenly
	SpaceAround
)

// Safety selects what happens when the aligned box overflows its container.
type Safety uint8

const (
	// DefaultSafety behaves as Unsafe, except that out-of-flow boxes move to
	// overflow as little as possible.
	DefaultSafety Safety = iota
	Unsafe
	// Safe aligns to the start instead.
	Safe
)

type Align struct {
	Keyword AlignKeyword
	Safety  Safety
}

// resolveSelf replaces SelfStart and SelfEnd with Start and End.
func (a Align) resolveSelf(item, container Direction, inlineAxis bool) Align {
	flip := inlineAxis && item != container
	switch {
	case a.Keyword == SelfStart && !flip, a.Keyword == SelfEnd && flip:
		a.Keyword = Start
	case a.Keyword == SelfStart, a.Keyword == SelfEnd:
		a.Keyword = End
	}
	return a
}

// Style holds the CSS properties that affect layout. Start from DefaultStyle:
// the zero value has auto margins and does not shrink.
type Style struct {
	Display        Display
	BoxSizing      BoxSizing
	Direction      Direction
	Overflow       Point[Overflow]
	ScrollbarWidth float32
	Contain        Contain

	Position Position
	Inset    Rect[Length]

	Size, MinSize, MaxSize Size[Length]
	// AspectRatio is the width divided by the height.
	AspectRatio Float

	Margin, Padding, Border Rect[Length]
	Gap                     Size[Length]

	AlignItems Align
	// AlignSelf falls back to AlignItems of the parent.
	AlignSelf      Option[Align]
	JustifySelf    Option[Align]
	AlignContent   Align
	JustifyContent Align

	FlexDirection FlexDirection
	FlexWrap      FlexWrap
	FlexBasis     Length
	FlexGrow      float32
	FlexShrink    float32

	// JustifyItems is the default of JustifySelf for the items of a grid.
	JustifyItems Align
	// Grid is nil for a grid without a template. It is a pointer to keep the
	// styles of all other nodes small.
	Grid *GridTemplate
	// GridRow and GridColumn place the node in its parent.
	GridRow, GridColumn Line[GridPlacement]
}

func DefaultStyle() Style {
	zero := Rect[Length]{Px(0), Px(0), Px(0), Px(0)}
	return Style{
		Margin:     zero,
		Padding:    zero,
		Border:     zero,
		Gap:        Size[Length]{Px(0), Px(0)},
		FlexShrink: 1,
	}
}

// sizeAdjustment returns what the size properties leave out of the border box.
func (s *Style) sizeAdjustment(paddingBorder Size[float32]) Size[float32] {
	if s.BoxSizing == ContentBox {
		return paddingBorder
	}
	return Size[float32]{}
}

// scrollbarGutter returns the space reserved in each axis. A box that scrolls
// vertically needs horizontal space for its scrollbar, and vice versa.
func (s *Style) scrollbarGutter() Point[float32] {
	var gutter Point[float32]
	if s.Overflow.Y == Scroll {
		gutter.X = s.ScrollbarWidth
	}
	if s.Overflow.X == Scroll {
		gutter.Y = s.ScrollbarWidth
	}
	return gutter
}
