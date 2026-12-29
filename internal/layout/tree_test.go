// Copyright (c) 2018 Visly Inc.
// Copyright (c) 2026 Taffy Authors
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0 AND MIT
//
// Ported from Taffy and modified for Go:
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/tree/taffy_tree.rs
// https://github.com/DioxusLabs/taffy/blob/d0ab9cf7344d702d2d24774d31e5237bde989c14/src/compute/mod.rs

package layout

import "testing"

var unlimited = Size[AvailableSpace]{MaxContent, MaxContent}

func sized(width, height float32) Style {
	style := DefaultStyle()
	style.Size = Size[Length]{Px(width), Px(height)}
	return style
}

func TestMarkDirty(t *testing.T) {
	tree := NewTree()
	a, b := tree.NewLeaf(DefaultStyle(), nil), tree.NewLeaf(DefaultStyle(), nil)
	root := tree.NewNode(DefaultStyle(), a, b)
	check := func(wantA, wantB, wantRoot bool) {
		t.Helper()
		if tree.Dirty(a) != wantA || tree.Dirty(b) != wantB || tree.Dirty(root) != wantRoot {
			t.Errorf("dirty: got %v %v %v, want %v %v %v",
				tree.Dirty(a), tree.Dirty(b), tree.Dirty(root), wantA, wantB, wantRoot)
		}
	}
	tree.Compute(root, unlimited)
	check(false, false, false)
	tree.MarkDirty(root)
	check(false, false, true)
	tree.Compute(root, unlimited)
	tree.MarkDirty(a)
	check(true, false, true)
}

func TestSetChildrenTakesChildFromPreviousParent(t *testing.T) {
	tree := NewTree()
	child := tree.NewLeaf(sized(10, 10), nil)
	old := tree.NewNode(DefaultStyle(), child)
	tree.Compute(old, unlimited)

	parent := tree.NewNode(DefaultStyle(), child)
	if n := len(tree.children(old)); n != 0 {
		t.Errorf("old parent has %d children", n)
	}
	if tree.Parent(child) != parent {
		t.Error("child does not have the new parent")
	}
	tree.Compute(old, unlimited)
	if size := tree.Layout(old).Size; size != (Size[float32]{}) {
		t.Errorf("old parent has size %v", size)
	}
}

func TestSetChildrenReorders(t *testing.T) {
	tree := NewTree()
	a, b := tree.NewLeaf(sized(10, 10), nil), tree.NewLeaf(sized(20, 10), nil)
	root := tree.NewNode(DefaultStyle(), a, b)
	tree.Compute(root, unlimited)
	tree.SetChildren(root, []NodeID{b, a})
	tree.Compute(root, unlimited)
	if x := tree.Layout(a).Location.X; x != 20 {
		t.Errorf("a is at %v, want 20", x)
	}
	if tree.Parent(a) != root || tree.Parent(b) != root {
		t.Error("children lost their parent")
	}
}

func TestRemove(t *testing.T) {
	tree := NewTree()
	grandchild := tree.NewLeaf(sized(10, 10), nil)
	child := tree.NewNode(DefaultStyle(), grandchild)
	root := tree.NewNode(DefaultStyle(), child)
	tree.Compute(root, unlimited)
	tree.Remove(child)
	if tree.Parent(grandchild) != 0 {
		t.Error("grandchild still has a parent")
	}
	tree.Compute(root, unlimited)
	if size := tree.Layout(root).Size; size != (Size[float32]{}) {
		t.Errorf("root has size %v", size)
	}
}

func TestHiddenNodeHidesDescendants(t *testing.T) {
	tree := NewTree()
	absolute := sized(50, 50)
	absolute.Position = Absolute
	nodes := []NodeID{tree.NewLeaf(sized(50, 50), nil), tree.NewLeaf(absolute, nil)}
	child := tree.NewNode(sized(50, 50), nodes...)
	root := tree.NewNode(sized(50, 50), child)
	tree.Compute(root, unlimited)

	hidden := sized(50, 50)
	hidden.Display = DisplayNone
	tree.SetStyle(child, hidden)
	tree.Compute(root, unlimited)
	for _, node := range append(nodes, child) {
		if layout := tree.Layout(node); layout != (Layout{}) {
			t.Errorf("node %d has layout %+v", node, layout)
		}
	}
}

func TestContainingBlock(t *testing.T) {
	tree := NewTree()
	positioned := func(p Position) Style {
		style := sized(10, 10)
		style.Position = p
		style.Inset.Left, style.Inset.Top = Px(5), Px(5)
		return style
	}
	absolute, fixed := tree.NewLeaf(positioned(Absolute), nil), tree.NewLeaf(positioned(Fixed), nil)
	// Not positioned, so it contains neither box.
	inner := tree.NewNode(DefaultStyle(), absolute, fixed)
	style := DefaultStyle()
	style.Position = Relative
	style.Margin.Left = Px(30)
	outer := tree.NewNode(style, inner)
	root := tree.NewNode(sized(100, 100), outer)

	// The second pass takes the layout of the root from the cache.
	for range 2 {
		tree.Compute(root, Size[AvailableSpace]{Definite(100), Definite(100)})
		for _, c := range []struct{ node, want NodeID }{
			{absolute, outer}, {fixed, root}, {inner, outer}, {root, 0},
		} {
			if got := tree.ContainingBlock(c.node); got != c.want {
				t.Errorf("containing block of %d: got %d, want %d", c.node, got, c.want)
			}
		}
		for _, node := range []NodeID{absolute, fixed} {
			if got := tree.Layout(node).Location; got != (Point[float32]{5, 5}) {
				t.Errorf("node %d is at %v, want 5, 5", node, got)
			}
		}
	}
}
