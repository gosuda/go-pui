// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/util/math.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/style/available_space.rs

package layout

// Option is a value that may be absent. The zero value is absent.
type Option[T any] struct {
	Value T
	Valid bool
}

func Some[T any](v T) Option[T] { return Option[T]{Value: v, Valid: true} }

func (o Option[T]) Or(other Option[T]) Option[T] {
	if o.Valid {
		return o
	}
	return other
}

func (o Option[T]) UnwrapOr(v T) T {
	if o.Valid {
		return o.Value
	}
	return v
}

// Float is an optional length. An absent operand on the right of the maybe
// functions leaves the left value unchanged; an absent left value stays absent.
type Float = Option[float32]

// fmin and fmax return the other operand when one is NaN, unlike the built-in
// min and max.
func fmin(a, b float32) float32 {
	if a != a {
		return b
	}
	if b < a {
		return b
	}
	return a
}

func fmax(a, b float32) float32 {
	if a != a {
		return b
	}
	if b > a {
		return b
	}
	return a
}

func maybeMin(v float32, limit Float) float32 {
	if limit.Valid {
		return fmin(v, limit.Value)
	}
	return v
}

func maybeMax(v float32, limit Float) float32 {
	if limit.Valid {
		return fmax(v, limit.Value)
	}
	return v
}

// maybeClamp lets lo win when the limits conflict.
func maybeClamp(v float32, lo, hi Float) float32 {
	return maybeMax(maybeMin(v, hi), lo)
}

func mapFloat(o Float, f func(float32) float32) Float {
	if o.Valid {
		o.Value = f(o.Value)
	}
	return o
}

func optMin(o, limit Float) Float {
	return mapFloat(o, func(v float32) float32 { return maybeMin(v, limit) })
}

func optMax(o, limit Float) Float {
	return mapFloat(o, func(v float32) float32 { return maybeMax(v, limit) })
}

func optClamp(o, lo, hi Float) Float {
	return mapFloat(o, func(v float32) float32 { return maybeClamp(v, lo, hi) })
}

func optAdd(o Float, n float32) Float {
	return mapFloat(o, func(v float32) float32 { return v + n })
}

func optSub(o Float, n float32) Float { return optAdd(o, -n) }

type spaceKind uint8

const (
	definite spaceKind = iota
	minContent
	maxContent
)

// AvailableSpace is the space a node may lay itself out in: a definite length,
// or a request for its min-content or max-content size.
type AvailableSpace struct {
	kind  spaceKind
	value float32
}

var (
	MinContent = AvailableSpace{kind: minContent}
	MaxContent = AvailableSpace{kind: maxContent}
)

func Definite(v float32) AvailableSpace { return AvailableSpace{value: v} }

// Definite returns the length, which is absent for content sizes.
func (a AvailableSpace) Definite() Float {
	return Float{Value: a.value, Valid: a.kind == definite}
}

func (a AvailableSpace) mapDefinite(f func(float32) float32) AvailableSpace {
	if a.kind == definite {
		a.value = f(a.value)
	}
	return a
}

// or returns the known length v, or a when v is absent.
func (a AvailableSpace) or(v Float) AvailableSpace {
	if v.Valid {
		return Definite(v.Value)
	}
	return a
}

// maybeMin turns a content size into the limit.
func (a AvailableSpace) maybeMin(limit Float) AvailableSpace {
	if !limit.Valid {
		return a
	}
	if a.kind != definite {
		return Definite(limit.Value)
	}
	return Definite(fmin(a.value, limit.Value))
}

// maybeMax and maybeClamp leave content sizes unchanged.
func (a AvailableSpace) maybeMax(limit Float) AvailableSpace {
	return a.mapDefinite(func(v float32) float32 { return maybeMax(v, limit) })
}

func (a AvailableSpace) maybeClamp(lo, hi Float) AvailableSpace {
	return a.mapDefinite(func(v float32) float32 { return maybeClamp(v, lo, hi) })
}

func (a AvailableSpace) sub(n float32) AvailableSpace {
	return a.mapDefinite(func(v float32) float32 { return v - n })
}
