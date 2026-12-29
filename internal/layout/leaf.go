// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/leaf.rs

package layout

// Measurement describes the content of a leaf.
type Measurement struct {
	Size Size[float32]
	// Baseline is the offset of the first baseline from the top of the content.
	Baseline Float
}

// MeasureFunc measures the content of a leaf. The available space does not
// include the padding, border and scrollbars of the leaf.
type MeasureFunc func(known Size[Float], available Size[AvailableSpace]) Measurement

func computeLeaf(in *Input, style *Style, measure MeasureFunc) Output {
	// Percentages of padding and border resolve against the width in both axes.
	padding := resolveRect(style.Padding, in.ParentSize.Width)
	border := resolveRect(style.Border, in.ParentSize.Width)
	inset := addRect(padding, border)
	paddingBorder := sumAxes(inset)

	nodeSize := in.KnownDimensions
	var minSize, maxSize Size[Float]
	var ratio Float
	if in.SizingMode == InherentSize {
		ratio = style.AspectRatio
		adjustment := style.sizeAdjustment(paddingBorder)
		size := applyAspectRatio(resolveSize(style.Size, in.ParentSize), ratio)
		nodeSize = orSize(nodeSize, addOptSize(size, adjustment))
		minSize = addOptSize(applyAspectRatio(resolveSize(style.MinSize, in.ParentSize), ratio), adjustment)
		maxSize = addOptSize(resolveSize(style.MaxSize, in.ParentSize), adjustment)
	}

	positive := func(v Float) bool { return v.Valid && v.Value > 0 }
	canCollapseThrough := style.Display == DisplayBlock &&
		!style.Overflow.X.scrollContainer() && !style.Overflow.Y.scrollContainer() &&
		!style.Position.outOfFlow() && style.Contain == 0 && paddingBorder.Height == 0 &&
		!positive(nodeSize.Height) && !positive(minSize.Height)

	if in.RunMode == ComputeSize && !canCollapseThrough && bothValid(nodeSize) {
		size := clampSize(unwrapSize(nodeSize, Size[float32]{}), minSize, maxSize)
		return Output{Size: maxSizes(size, paddingBorder)}
	}

	gutter := style.scrollbarGutter()
	inset.Right += gutter.X
	inset.Bottom += gutter.Y
	insets := sumAxes(inset)

	available := Size[AvailableSpace]{
		Width: in.AvailableSpace.Width.or(nodeSize.Width).
			maybeClamp(minSize.Width, maxSize.Width).sub(insets.Width),
		Height: in.AvailableSpace.Height.or(nodeSize.Height).
			maybeClamp(minSize.Height, maxSize.Height).sub(insets.Height),
	}

	var measured Measurement
	if measure != nil {
		var known Size[Float]
		if in.RunMode == ComputeSize {
			known = in.KnownDimensions
		}
		measured = measure(known, available)
	}

	size := clampSize(unwrapSize(nodeSize, addSize(measured.Size, insets)), minSize, maxSize)
	if ratio.Valid {
		size.Height = fmax(size.Height, size.Width/ratio.Value)
	}
	size = maxSizes(size, paddingBorder)
	return Output{
		Size:                      size,
		Baselines:                 Baselines{First: optAdd(measured.Baseline, padding.Top+border.Top)},
		MarginsCanCollapseThrough: canCollapseThrough && size.Height == 0 && measured.Size.Height == 0,
	}
}
