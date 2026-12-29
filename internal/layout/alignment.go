// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/common/alignment.rs

package layout

// childFirstBaseline clamps the baseline of a scroll container to its border
// box, and uses the bottom edge if it has none.
func childFirstBaseline(baseline Float, height float32, overflowY Overflow) Float {
	if overflowY.scrollContainer() {
		return Some(fmax(fmin(baseline.UnwrapOr(height), height), 0))
	}
	return baseline
}

func resolveSelfSafety(a Align, overflows bool) AlignKeyword {
	if a.Safety == Safe && overflows {
		return Start
	}
	return a.Keyword
}

// alignmentFallback replaces keywords that cannot apply to the free space. The
// caller must have resolved Normal.
// See https://github.com/w3c/csswg-drafts/issues/10154.
func alignmentFallback(freeSpace float32, items int, a Align) AlignKeyword {
	keyword, safe := a.Keyword, a.Safety == Safe
	if items <= 1 || freeSpace <= 0 {
		switch keyword {
		case Stretch:
			keyword = FlexStart
		case SpaceBetween:
			keyword, safe = FlexStart, true
		case SpaceAround, SpaceEvenly:
			keyword, safe = Center, true
		}
	}
	if freeSpace <= 0 && safe {
		return Start
	}
	return keyword
}

// alignmentOffset returns the space before an item or line: from the edge of
// the container for the first one, and from the previous one otherwise.
func alignmentOffset(freeSpace float32, items int, gap float32, keyword AlignKeyword, reversed, first bool) float32 {
	n := float32(items)
	if !first {
		freeSpace = fmax(freeSpace, 0)
		switch keyword {
		case SpaceBetween:
			return gap + freeSpace/(n-1)
		case SpaceAround:
			return gap + freeSpace/n
		case SpaceEvenly:
			return gap + freeSpace/(n+1)
		}
		return gap
	}

	switch keyword {
	case FlexStart:
		if reversed {
			return freeSpace
		}
	case End:
		return freeSpace
	case FlexEnd:
		if !reversed {
			return freeSpace
		}
	case Center:
		return freeSpace / 2
	case SpaceAround:
		if freeSpace >= 0 {
			return freeSpace / n / 2
		}
		return freeSpace / 2
	case SpaceEvenly:
		if freeSpace >= 0 {
			return freeSpace / (n + 1)
		}
		return freeSpace / 2
	}
	return 0
}
