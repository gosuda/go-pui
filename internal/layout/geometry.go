// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/geometry.rs

package layout

type Size[T any] struct{ Width, Height T }

type Point[T any] struct{ X, Y T }

// Line is a pair of values at the start and end of one axis.
type Line[T any] struct{ Start, End T }

// Rect holds one value for each side of a box.
type Rect[T any] struct{ Left, Right, Top, Bottom T }

// The main and cross accessors take whether the main axis is horizontal.

func (s Size[T]) main(row bool) T {
	if row {
		return s.Width
	}
	return s.Height
}

func (s Size[T]) cross(row bool) T { return s.main(!row) }

func (s *Size[T]) setMain(row bool, v T) {
	if row {
		s.Width = v
	} else {
		s.Height = v
	}
}

func (s *Size[T]) setCross(row bool, v T) { s.setMain(!row, v) }

func (s Size[T]) withMain(row bool, v T) Size[T] {
	s.setMain(row, v)
	return s
}

func (s Size[T]) withCross(row bool, v T) Size[T] { return s.withMain(!row, v) }

func (p Point[T]) main(row bool) T {
	if row {
		return p.X
	}
	return p.Y
}

func (p Point[T]) cross(row bool) T { return p.main(!row) }

func (r Rect[T]) mainStart(row bool) T {
	if row {
		return r.Left
	}
	return r.Top
}

func (r Rect[T]) mainEnd(row bool) T {
	if row {
		return r.Right
	}
	return r.Bottom
}

func (r Rect[T]) crossStart(row bool) T { return r.mainStart(!row) }

func (r Rect[T]) crossEnd(row bool) T { return r.mainEnd(!row) }

func mapSize[T, R any](s Size[T], f func(T) R) Size[R] {
	return Size[R]{f(s.Width), f(s.Height)}
}

func mapRect[T, R any](r Rect[T], f func(T) R) Rect[R] {
	return Rect[R]{f(r.Left), f(r.Right), f(r.Top), f(r.Bottom)}
}

func addSize(a, b Size[float32]) Size[float32] {
	return Size[float32]{a.Width + b.Width, a.Height + b.Height}
}

func subSize(a, b Size[float32]) Size[float32] {
	return Size[float32]{a.Width - b.Width, a.Height - b.Height}
}

func addRect(a, b Rect[float32]) Rect[float32] {
	return Rect[float32]{a.Left + b.Left, a.Right + b.Right, a.Top + b.Top, a.Bottom + b.Bottom}
}

// sumAxes returns the total of the opposite sides of r in each axis.
func sumAxes(r Rect[float32]) Size[float32] {
	return Size[float32]{r.Left + r.Right, r.Top + r.Bottom}
}

func someSize(s Size[float32]) Size[Float] { return mapSize(s, Some[float32]) }

func orSize(a, b Size[Float]) Size[Float] {
	return Size[Float]{a.Width.Or(b.Width), a.Height.Or(b.Height)}
}

func unwrapSize(s Size[Float], v Size[float32]) Size[float32] {
	return Size[float32]{s.Width.UnwrapOr(v.Width), s.Height.UnwrapOr(v.Height)}
}

func bothValid(s Size[Float]) bool { return s.Width.Valid && s.Height.Valid }

func addOptSize(s Size[Float], n Size[float32]) Size[Float] {
	return Size[Float]{optAdd(s.Width, n.Width), optAdd(s.Height, n.Height)}
}

func maxSizes(a, b Size[float32]) Size[float32] {
	return Size[float32]{fmax(a.Width, b.Width), fmax(a.Height, b.Height)}
}

func clampSize(s Size[float32], lo, hi Size[Float]) Size[float32] {
	return Size[float32]{maybeClamp(s.Width, lo.Width, hi.Width), maybeClamp(s.Height, lo.Height, hi.Height)}
}

func clampOptSize(s, lo, hi Size[Float]) Size[Float] {
	return Size[Float]{optClamp(s.Width, lo.Width, hi.Width), optClamp(s.Height, lo.Height, hi.Height)}
}

// applyAspectRatio derives a missing dimension from the other one.
func applyAspectRatio(s Size[Float], ratio Float) Size[Float] {
	if !ratio.Valid {
		return s
	}
	switch {
	case s.Width.Valid && !s.Height.Valid:
		s.Height = Some(s.Width.Value / ratio.Value)
	case s.Height.Valid && !s.Width.Valid:
		s.Width = Some(s.Height.Value * ratio.Value)
	}
	return s
}
