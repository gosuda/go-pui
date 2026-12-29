package layout

import "testing"

// The tests in this file cover what the fixtures of Taffy do not reach.

func TestCacheSeparatesIndefiniteDimensions(t *testing.T) {
	c := newCache()
	in := Input{
		RunMode:                    ComputeSize,
		Axis:                       RequestBoth,
		KnownDimensions:            Size[Float]{Height: Some[float32](10)},
		KnownDimensionsAreDefinite: Size[bool]{Width: true, Height: false},
	}
	c.store(&in, Output{Size: Size[float32]{1, 10}})
	if _, ok := c.get(&in); !ok {
		t.Error("the same input missed the cache")
	}
	// Without a known width, its definiteness has no meaning.
	in.KnownDimensionsAreDefinite.Width = false
	if _, ok := c.get(&in); !ok {
		t.Error("the definiteness of an unknown width caused a miss")
	}
	in.KnownDimensionsAreDefinite.Height = true
	if _, ok := c.get(&in); ok {
		t.Error("a definite height got the result of an indefinite one")
	}
}

func TestOutOfFlowRoot(t *testing.T) {
	available := Size[AvailableSpace]{Definite(200), Definite(100)}
	for _, c := range []struct {
		name      string
		direction Direction
		inset     Rect[Length]
		want      Point[float32]
	}{
		{"inset", LTR, Rect[Length]{Right: Px(10), Bottom: Px(20)}, Point[float32]{160, 40}},
		{"static", LTR, Rect[Length]{}, Point[float32]{0, 0}},
		{"static rtl", RTL, Rect[Length]{}, Point[float32]{170, 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			tree := NewTree()
			style := sized(5, 5)
			style.Position = Fixed
			style.Inset.Left, style.Inset.Top = Px(0), Px(0)
			child := tree.NewLeaf(style, nil)

			style = sized(30, 40)
			style.Position, style.Direction, style.Inset = Absolute, c.direction, c.inset
			root := tree.NewNode(style, child)
			tree.Compute(root, available)

			if got := tree.Layout(root).Location; got != c.want {
				t.Errorf("root is at %v, want %v", got, c.want)
			}
			// The child is at the origin of the available space.
			if got := tree.Layout(child).Location; got != (Point[float32]{-c.want.X, -c.want.Y}) {
				t.Errorf("child is at %v relative to a root at %v", got, c.want)
			}
		})
	}
}

func TestFitContentLimit(t *testing.T) {
	// 50 wide at least, and 100 on one line.
	text := ahemText("aaaaa\u200bbbbbb", false)
	for _, c := range []struct {
		width Length
		want  float32
	}{
		{FitContentPx(20), 50},
		{FitContentPx(70), 70},
		{FitContentPx(150), 100},
		{FitContentPercent(0.1), 50},
		{FitContentPercent(0.35), 70},
		{FitContentPercent(0.75), 100},
	} {
		for _, position := range []Position{Static, Absolute} {
			tree := NewTree()
			style := DefaultStyle()
			style.Position = position
			style.Size.Width = c.width
			leaf := tree.NewLeaf(style, text)
			root := tree.NewNode(sized(200, 100), leaf)
			tree.Compute(root, unlimited)
			if got := tree.Layout(leaf).Size.Width; got != c.want {
				t.Errorf("%+v with position %d: got width %v, want %v", c.width, position, got, c.want)
			}
		}
	}
}
