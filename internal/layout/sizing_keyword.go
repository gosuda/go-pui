// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/common/sizing_keyword.rs

package layout

// resolveSizingKeyword resolves a sizing keyword to either an exact size or the
// space to measure the node in. stretch is the available space without the
// margins of the node. Both results are absent if l is not a keyword or cannot
// be resolved, and then it behaves as auto.
func resolveSizingKeyword(l Length, stretch, basis Float) (exact Float, measure Option[AvailableSpace]) {
	var limit Float
	switch l.kind {
	case kindMinContent:
		return Float{}, Some(MinContent)
	case kindMaxContent:
		return Float{}, Some(MaxContent)
	case kindStretch:
		return stretch, Option[AvailableSpace]{}
	case kindFitContent:
		limit = stretch
	case kindFitContentPx:
		limit = Some(l.value)
	case kindFitContentPercent:
		limit = mapFloat(basis, func(v float32) float32 { return v * l.value })
	}
	if limit.Valid {
		measure = Some(Definite(limit.Value))
	}
	return Float{}, measure
}

// resolveOOFKeywords sets the dimensions of an out-of-flow box that have a
// sizing keyword. It reports whether it measured the height, which is not
// definite then.
func (t *Tree) resolveOOFKeywords(
	node NodeID, known *Size[Float], area Size[float32], inset, margin Rect[Float],
) (heightIsMeasured bool) {
	style := t.style(node)
	zero := func(v Float) float32 { return v.UnwrapOr(0) }
	stretch := subSize(subSize(area, sumAxes(mapRect(inset, zero))), sumAxes(mapRect(margin, zero)))
	stretch = maxSizes(stretch, Size[float32]{})

	var exact Size[Float]
	var space Size[Option[AvailableSpace]]
	if !known.Width.Valid {
		exact.Width, space.Width = resolveSizingKeyword(style.Size.Width, Some(stretch.Width), Some(area.Width))
	}
	if !known.Height.Valid {
		exact.Height, space.Height = resolveSizingKeyword(style.Size.Height, Some(stretch.Height), Some(area.Height))
	}

	measure := func(axis RequestedAxis, available Size[AvailableSpace]) Size[float32] {
		return t.measureChild(node, &Input{
			SizingMode:      ContentSize,
			Axis:            axis,
			KnownDimensions: *known,
			ParentSize:      someSize(area),
			AvailableSpace:  available,
		})
	}
	if space.Width.Valid && space.Height.Valid {
		*known = someSize(measure(RequestBoth, Size[AvailableSpace]{space.Width.Value, space.Height.Value}))
		return true
	}
	known.Width = known.Width.Or(exact.Width)
	if space.Width.Valid {
		known.Width = Some(measure(RequestHorizontal, Size[AvailableSpace]{
			Width:  space.Width.Value,
			Height: Definite(stretch.Height),
		}).Width)
	}
	known.Height = known.Height.Or(exact.Height)
	if space.Height.Valid {
		known.Height = Some(measure(RequestVertical, Size[AvailableSpace]{
			Width:  Definite(known.Width.UnwrapOr(stretch.Width)),
			Height: space.Height.Value,
		}).Height)
	}
	return space.Height.Valid
}
