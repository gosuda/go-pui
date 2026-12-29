package layout

import "testing"

func blockStyle(edit func(*Style)) Style {
	style := DefaultStyle()
	style.Display = DisplayBlock
	if edit != nil {
		edit(&style)
	}
	return style
}

func TestBlockRootFillsAvailableWidth(t *testing.T) {
	tree := NewTree()
	child := tree.NewLeaf(blockStyle(func(s *Style) { s.Size.Height = Px(10) }), nil)
	root := tree.NewNode(blockStyle(func(s *Style) { s.Margin.Left = Px(10) }), child)
	tree.Compute(root, Size[AvailableSpace]{Definite(200), MaxContent})

	if got, want := tree.Layout(root).Size, (Size[float32]{190, 10}); got != want {
		t.Errorf("root size = %v, want %v", got, want)
	}
	if got, want := tree.Layout(child).Size, (Size[float32]{190, 10}); got != want {
		t.Errorf("child size = %v, want %v", got, want)
	}
}

func TestBlockAlignContentMovesStaticPosition(t *testing.T) {
	tree := NewTree()
	child := tree.NewLeaf(blockStyle(func(s *Style) { s.Size.Height = Px(20) }), nil)
	absolute := tree.NewLeaf(blockStyle(func(s *Style) {
		s.Position = Absolute
		s.Size = Size[Length]{Px(10), Px(10)}
	}), nil)
	root := tree.NewNode(blockStyle(func(s *Style) {
		s.Size = Size[Length]{Px(100), Px(100)}
		s.AlignContent = Align{Keyword: Center}
	}), child, absolute)
	tree.Compute(root, Size[AvailableSpace]{Definite(100), Definite(100)})

	if got := tree.Layout(child).Location.Y; got != 40 {
		t.Errorf("child y = %v, want 40", got)
	}
	if got := tree.Layout(absolute).Location.Y; got != 60 {
		t.Errorf("absolute y = %v, want 60", got)
	}
}

func TestBlockMinHeightKeepsBottomMarginInside(t *testing.T) {
	tree := NewTree()
	inner := tree.NewLeaf(blockStyle(func(s *Style) {
		s.Size.Height = Px(10)
		s.Margin.Bottom = Px(20)
	}), nil)
	first := tree.NewNode(blockStyle(func(s *Style) { s.MinSize.Height = Px(50) }), inner)
	second := tree.NewLeaf(blockStyle(func(s *Style) { s.Size.Height = Px(10) }), nil)
	root := tree.NewNode(blockStyle(nil), first, second)
	tree.Compute(root, Size[AvailableSpace]{Definite(100), MaxContent})

	if got := tree.Layout(second).Location.Y; got != 50 {
		t.Errorf("second y = %v, want 50", got)
	}
}

// A flex container measures its items before it places them, and margins have to
// collapse through an empty leaf in both passes.
func TestBlockMeasuresCollapsedLeaf(t *testing.T) {
	tree := NewTree()
	leaf := func(height, top, bottom float32) NodeID {
		return tree.NewLeaf(blockStyle(func(s *Style) {
			s.Size.Height = Px(height)
			s.Margin.Top, s.Margin.Bottom = Px(top), Px(bottom)
		}), nil)
	}
	item := tree.NewNode(blockStyle(nil), leaf(10, 0, 10), leaf(0, 20, 30), leaf(10, 0, 0))
	style := DefaultStyle()
	style.FlexDirection = Column
	root := tree.NewNode(style, item)
	tree.Compute(root, Size[AvailableSpace]{Definite(100), MaxContent})

	if got := tree.Layout(item).Size.Height; got != 50 {
		t.Errorf("item height = %v, want 50", got)
	}
}
