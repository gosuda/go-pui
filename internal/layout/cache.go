// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/tree/cache.rs

package layout

import (
	"math"
	"slices"
)

const cacheSize = 9

// A key packs two lengths into a uint64. Lengths in parentSize are never
// negative, so their sign bits hold the requested axis.
const (
	signBit1  uint64 = 1 << 63
	signBit2  uint64 = 1 << 31
	signBits         = signBit1 | signBit2
	xAxisMask uint64 = math.MaxUint32 << 32
)

var (
	infBits    = math.Float32bits(float32(math.Inf(1)))
	negInfBits = math.Float32bits(float32(math.Inf(-1)))
)

func floatKey(v Float) uint32 {
	if v.Valid {
		return math.Float32bits(v.Value)
	}
	return infBits
}

// spaceKey negates definite space so that it differs from a known dimension.
func spaceKey(known Float, space AvailableSpace) uint32 {
	switch {
	case known.Valid:
		return math.Float32bits(known.Value)
	case space.kind == minContent:
		return negInfBits
	case space.kind == maxContent:
		return infBits
	}
	return math.Float32bits(space.value) ^ 1<<31
}

type cacheKey struct {
	space      uint64
	parentSize uint64
	definite   Size[bool]
}

func newCacheKey(in *Input) cacheKey {
	var axis uint64
	switch in.Axis {
	case RequestHorizontal:
		axis = signBit1
	case RequestVertical:
		axis = signBit2
	case RequestBoth:
		axis = signBits
	}
	known, parent := in.KnownDimensions, in.ParentSize
	return cacheKey{
		space: uint64(spaceKey(known.Width, in.AvailableSpace.Width))<<32 |
			uint64(spaceKey(known.Height, in.AvailableSpace.Height)),
		parentSize: (uint64(floatKey(parent.Width))<<32|uint64(floatKey(parent.Height)))&^signBits | axis,
		definite: Size[bool]{
			Width:  in.KnownDimensionsAreDefinite.Width || !known.Width.Valid,
			Height: in.KnownDimensionsAreDefinite.Height || !known.Height.Valid,
		},
	}
}

// measures reports whether a size stored under k answers a request for other.
// The height of the parent is ignored, and a size computed for one axis may
// hold garbage in the other.
func (k cacheKey) measures(other cacheKey) bool {
	const parentWidth = xAxisMask &^ signBits
	axis := k.parentSize & signBits
	return k.space == other.space &&
		k.definite == other.definite &&
		k.parentSize&parentWidth == other.parentSize&parentWidth &&
		(axis == signBits || axis == other.parentSize&signBits)
}

// cacheMode holds the inputs that rarely change for a node. All entries of a
// cache share one mode instead of repeating it in every key.
type cacheMode struct {
	sizing      SizingMode
	collapsible Line[bool]
}

type measureEntry struct {
	key  cacheKey
	size Size[float32]
}

type cache struct {
	final    Option[finalEntry]
	measured [cacheSize]Option[measureEntry]
	// used marks the entries hit since next last passed them.
	used uint16
	// next is the entry to consider replacing first.
	next  int
	empty bool
	mode  cacheMode
}

type finalEntry struct {
	key    cacheKey
	output Output
}

func newCache() cache { return cache{empty: true} }

func (c *cache) get(in *Input) (Output, bool) {
	if c.mode != (cacheMode{in.SizingMode, in.VerticalMarginsAreCollapsible}) {
		return Output{}, false
	}
	key := newCacheKey(in)
	switch in.RunMode {
	case PerformLayout:
		if c.final.Valid && c.final.Value.key == key {
			return c.final.Value.output.clone(), true
		}
	case ComputeSize:
		for i := range c.measured {
			if e := &c.measured[i]; e.Valid && e.Value.key.measures(key) {
				c.used |= 1 << i
				return Output{Size: e.Value.size}, true
			}
		}
	}
	return Output{}, false
}

func (c *cache) store(in *Input, out Output) {
	if in.RunMode == PerformHiddenLayout {
		return
	}
	if mode := (cacheMode{in.SizingMode, in.VerticalMarginsAreCollapsible}); c.mode != mode {
		c.clear()
		c.mode = mode
	}
	key := newCacheKey(in)
	if in.RunMode == PerformLayout {
		c.empty = false
		c.final = Some(finalEntry{key, out.clone()})
		return
	}

	// Measure entries hold only the size, so a result with margins to collapse
	// could not be restored from one.
	if out.MarginsCanCollapseThrough || out.TopMargin != (MarginSet{}) || out.BottomMargin != (MarginSet{}) {
		return
	}
	c.empty = false
	entry := Some(measureEntry{key, out.Size})
	for i := range c.measured {
		if c.measured[i].Valid && c.measured[i].Value.key == key {
			c.measured[i] = entry
			c.used |= 1 << i
			return
		}
	}
	for c.used&(1<<c.next) != 0 {
		c.used &^= 1 << c.next
		c.next = (c.next + 1) % cacheSize
	}
	c.measured[c.next] = entry
	c.used |= 1 << c.next
	c.next = (c.next + 1) % cacheSize
}

// clear reports whether there was anything to clear.
func (c *cache) clear() bool {
	if c.empty {
		return false
	}
	*c = cache{empty: true, mode: c.mode}
	return true
}

// clone copies the candidates, which ancestors translate in place.
func (o Output) clone() Output {
	o.OOFCandidates = slices.Clone(o.OOFCandidates)
	return o
}
