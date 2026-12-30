package layout

import (
	"slices"
	"testing"
)

func gridStyle(edit func(*Style)) Style {
	style := DefaultStyle()
	style.Display = DisplayGrid
	if edit != nil {
		edit(&style)
	}
	return style
}

func fixedTrack(v float32) TrackSize { return TrackSize{Min: Px(v), Max: Px(v)} }

func fixedText(width, height float32, baseline Float) MeasureFunc {
	return func(known Size[Float], _ Size[AvailableSpace]) Measurement {
		return Measurement{Size: unwrapSize(known, Size[float32]{width, height}), Baseline: baseline}
	}
}

func TestGutterAdjustment(t *testing.T) {
	var tracks []gridTrack
	for i := range 7 {
		track := newGutter(Px(0))
		if i%2 == 1 {
			track = newTrack(fixedTrack(20))
			track.base = 20
		}
		tracks = append(tracks, track)
	}
	for _, tt := range []struct {
		name    string
		align   AlignKeyword
		inner   Float
		tracks  []gridTrack
		gutters float32
	}{
		{"between", SpaceBetween, Some[float32](120), tracks, 30},
		{"around", SpaceAround, Some[float32](120), tracks, 20},
		{"evenly", SpaceEvenly, Some[float32](120), tracks, 15},
		{"center", Center, Some[float32](120), tracks, 0},
		{"too small", SpaceBetween, Some[float32](40), tracks, 0},
		{"unknown size", SpaceBetween, Float{}, tracks, 0},
		{"one track", SpaceBetween, Some[float32](120), tracks[:3], 0},
		{"no tracks", SpaceEvenly, Some[float32](120), tracks[:1], 0},
	} {
		if got := gutterAdjustment(Align{Keyword: tt.align}, tt.inner, trackBase, tt.tracks); got != tt.gutters {
			t.Errorf("%s: adjustment = %v, want %v", tt.name, got, tt.gutters)
		}
	}
	unknown := func(*gridTrack, Float) Float { return Float{} }
	if got := gutterAdjustment(Align{Keyword: SpaceBetween}, Some[float32](120), unknown, tracks); got != 0 {
		t.Errorf("tracks of unknown size: adjustment = %v, want 0", got)
	}
}

func TestOccupiedCellsMerge(t *testing.T) {
	type lines = []Line[int]
	for _, tt := range []struct{ add, want lines }{
		{lines{{0, 2}, {4, 6}, {2, 4}}, lines{{0, 6}}},
		{lines{{5, 6}, {1, 2}, {3, 4}}, lines{{1, 2}, {3, 4}, {5, 6}}},
		{lines{{1, 2}, {3, 4}, {0, 10}}, lines{{0, 10}}},
		{lines{{2, 8}, {0, 4}}, lines{{0, 8}}},
		{lines{{0, 8}, {2, 4}}, lines{{0, 8}}},
	} {
		var cells trackCells
		for _, r := range tt.add {
			cells.occupy(r)
		}
		if !slices.Equal(cells.occupied, tt.want) {
			t.Errorf("occupied after %v = %v, want %v", tt.add, cells.occupied, tt.want)
		}
	}
}

func TestExplicitTracks(t *testing.T) {
	auto := TrackSize{Min: Auto, Max: Auto}
	repeat := func(count int, tracks ...TrackSize) TrackRepeat { return TrackRepeat{Count: count, Tracks: tracks} }
	mixed := []TrackRepeat{repeat(2, fixedTrack(10)), repeat(AutoFill, fixedTrack(20), fixedTrack(20))}
	for _, tt := range []struct {
		name                string
		template            []TrackRepeat
		container           Float
		fill                bool
		repetitions, tracks int
	}{
		// One repetition takes 75 pixels with gaps, and each further one 50.
		{"does not fit twice", mixed, Some[float32](124), false, 1, 4},
		{"fits twice", mixed, Some[float32](125), false, 2, 6},
		{"covers", mixed, Some[float32](76), true, 2, 6},
		{"at least once", mixed, Some[float32](10), false, 1, 4},
		{"unknown container", mixed, Float{}, false, 1, 4},
		{"no automatic part", mixed[:1], Some[float32](500), false, 0, 2},
		{"empty part", []TrackRepeat{repeat(3)}, Some[float32](500), false, 0, 0},
		{"two automatic parts", []TrackRepeat{repeat(AutoFill, fixedTrack(10)), repeat(AutoFit, fixedTrack(10))},
			Some[float32](500), false, 0, 0},
		{"content-sized track", []TrackRepeat{repeat(1, auto), repeat(AutoFill, fixedTrack(10))},
			Some[float32](500), false, 0, 0},
	} {
		repetitions, tracks := explicitTracks(tt.template, Px(5), tt.container, tt.fill)
		if repetitions != tt.repetitions || tracks != tt.tracks {
			t.Errorf("%s: %d repetitions and %d tracks, want %d and %d",
				tt.name, repetitions, tracks, tt.repetitions, tt.tracks)
		}
	}
}

func TestAutoFitCollapsesTheGapBeforeEmptyTracks(t *testing.T) {
	tree := NewTree()
	child := tree.NewLeaf(DefaultStyle(), nil)
	root := tree.NewNode(gridStyle(func(s *Style) {
		s.Size = Size[Length]{Px(200), Px(50)}
		s.Gap.Width = Px(10)
		s.JustifyContent = Align{Keyword: Center}
		s.EditGrid().Columns = []TrackRepeat{
			{Count: 1, Tracks: []TrackSize{fixedTrack(30)}},
			{Count: AutoFit, Tracks: []TrackSize{fixedTrack(30)}},
		}
	}), child)
	tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
	if got := tree.Layout(child).Location.X; got != 85 {
		t.Errorf("x = %v, want 85", got)
	}
}

func TestGridItemMargins(t *testing.T) {
	tree := NewTree()
	item := func(justify AlignKeyword) NodeID {
		style := DefaultStyle()
		style.Margin = Rect[Length]{Left: Px(4), Right: Px(10), Top: Px(3), Bottom: Px(6)}
		style.JustifySelf = Some(Align{Keyword: justify})
		return tree.NewLeaf(style, fixedText(20, 10, Float{}))
	}
	start, center, end, stretch := item(Start), item(Center), item(End), item(Stretch)
	root := tree.NewNode(gridStyle(func(s *Style) { s.Size.Width = Px(100) }), start, center, end, stretch)
	tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
	for _, tt := range []struct {
		name     string
		node     NodeID
		x, width float32
	}{{"start", start, 4, 20}, {"center", center, 37, 20}, {"end", end, 70, 20}, {"stretch", stretch, 4, 86}} {
		l := tree.Layout(tt.node)
		if l.Location.X != tt.x || l.Size.Width != tt.width {
			t.Errorf("%s: x = %v, width = %v, want %v and %v", tt.name, l.Location.X, l.Size.Width, tt.x, tt.width)
		}
		if want := (Rect[float32]{Left: 4, Right: 10, Top: 3, Bottom: 6}); l.Margin != want {
			t.Errorf("%s: margin = %v, want %v", tt.name, l.Margin, want)
		}
	}
}

func TestGridBaselineComesFromAlignedItemOfFirstRow(t *testing.T) {
	tree := NewTree()
	first := tree.NewLeaf(DefaultStyle(), fixedText(10, 50, Float{}))
	style := DefaultStyle()
	style.AlignSelf = Some(Align{Keyword: Baseline})
	aligned := tree.NewLeaf(style, fixedText(10, 10, Some[float32](8)))
	grid := tree.NewNode(gridStyle(func(s *Style) {
		s.EditGrid().Columns = []TrackRepeat{{Count: 2, Tracks: []TrackSize{fixedTrack(20)}}}
	}), first, aligned)
	style = DefaultStyle()
	style.Size = Size[Length]{Px(10), Px(80)}
	tall := tree.NewLeaf(style, nil)
	style = DefaultStyle()
	style.AlignItems = Align{Keyword: Baseline}
	root := tree.NewNode(style, tall, grid)
	tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
	if got := tree.Layout(grid).Location.Y; got != 72 {
		t.Errorf("y = %v, want 72", got)
	}
}

func TestFlexibleTracksKeepContentSizeAboveMinimum(t *testing.T) {
	tree := NewTree()
	narrow := tree.NewLeaf(DefaultStyle(), fixedText(10, 10, Float{}))
	wide := tree.NewLeaf(DefaultStyle(), fixedText(40, 10, Float{}))
	root := tree.NewNode(gridStyle(func(s *Style) {
		s.MinSize.Width = Px(60)
		s.EditGrid().Columns = []TrackRepeat{{Count: 2, Tracks: []TrackSize{{Min: Auto, Max: Fr(1)}}}}
	}), narrow, wide)
	tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
	if root, x := tree.Layout(root).Size.Width, tree.Layout(wide).Location.X; root != 80 || x != 40 {
		t.Errorf("width = %v, second column at %v, want 80 and 40", root, x)
	}
}

func TestGridPlacement(t *testing.T) {
	type edges = Line[GridPlacement]
	type placed = [2]Line[int] // columns and rows, counted from 0
	auto := edges{}
	at := func(line int) edges { return edges{Start: GridLine(line)} }
	span := func(n int) edges { return edges{Start: GridSpan(n)} }
	for _, tt := range []struct {
		name    string
		columns int
		flow    GridAutoFlow
		items   [][2]edges
		want    []placed
	}{
		{"wraps", 2, FlowRow, [][2]edges{{}, {}, {}},
			[]placed{{{0, 1}, {0, 1}}, {{1, 2}, {0, 1}}, {{0, 1}, {1, 2}}}},
		{"span wider than the grid adds columns first", 2, FlowRow, [][2]edges{{}, {}, {}, {span(3), auto}},
			[]placed{{{0, 1}, {0, 1}}, {{1, 2}, {0, 1}}, {{2, 3}, {0, 1}}, {{0, 3}, {1, 2}}}},
		{"sparse row keeps its gap", 5, FlowRow, [][2]edges{{at(2), at(1)}, {span(2), at(1)}, {auto, at(1)}},
			[]placed{{{1, 2}, {0, 1}}, {{2, 4}, {0, 1}}, {{4, 5}, {0, 1}}}},
		{"sparse row keeps the gap before a wide item", 6, FlowRow,
			[][2]edges{{at(3), at(1)}, {auto, at(1)}, {span(2), at(1)}, {auto, at(1)}},
			[]placed{{{2, 3}, {0, 1}}, {{0, 1}, {0, 1}}, {{3, 5}, {0, 1}}, {{5, 6}, {0, 1}}}},
		{"dense row fills its gap", 5, FlowRowDense, [][2]edges{{at(2), at(1)}, {span(2), at(1)}, {auto, at(1)}},
			[]placed{{{1, 2}, {0, 1}}, {{2, 4}, {0, 1}}, {{0, 1}, {0, 1}}}},
		{"full width goes below occupied rows", 2, FlowRow, [][2]edges{{at(1), at(2)}, {span(2), span(3)}},
			[]placed{{{0, 1}, {1, 2}}, {{0, 2}, {2, 5}}}},
		{"earlier column starts a new row", 3, FlowRow, [][2]edges{{at(3), auto}, {at(1), auto}},
			[]placed{{{2, 3}, {0, 1}}, {{0, 1}, {1, 2}}}},
		{"equal lines cover one track", 3, FlowRow, [][2]edges{{{GridLine(2), GridLine(2)}, at(1)}},
			[]placed{{{1, 2}, {0, 1}}}},
		{"line 0 is auto", 3, FlowRow, [][2]edges{{at(0), auto}}, []placed{{{0, 1}, {0, 1}}}},
		{"lines from the end", 3, FlowRow, [][2]edges{{at(-2), auto}, {at(-6), auto}},
			[]placed{{{2, 3}, {0, 1}}, {{-2, -1}, {1, 2}}}},
	} {
		items := make([]gridItem, len(tt.items))
		var placements []itemPlacement
		for _, it := range tt.items {
			placements = append(placements, itemPlacement{
				column: resolvePlacement(it[0], tt.columns),
				row:    resolvePlacement(it[1], 0),
			})
		}
		placeItems(newGridCells(estimateGridSize(tt.columns, 0, placements)), items, placements, tt.flow)
		for i, want := range tt.want {
			if got := (placed{items[i].column, items[i].row}); got != want {
				t.Errorf("%s: item %d at %v, want %v", tt.name, i, got, want)
			}
		}
	}
}

func TestAutoRepeatStopsAtTrackLimit(t *testing.T) {
	track := fixedTrack(1)
	repetitions, tracks := explicitTracks([]TrackRepeat{
		{Count: maxGridTracks - 9, Tracks: []TrackSize{track}},
		{Count: AutoFill, Tracks: []TrackSize{track, track, track}},
	}, Px(0), Some[float32](1e6), false)
	if repetitions != 3 || tracks != maxGridTracks {
		t.Errorf("%d repetitions and %d tracks, want 3 and %d", repetitions, tracks, maxGridTracks)
	}
}

func TestAlignInArea(t *testing.T) {
	area := Line[float32]{10, 110}
	fixed := Line[Float]{Some[float32](4), Some[float32](10)}
	for _, tt := range []struct {
		name    string
		size    float32
		align   Align
		margin  Line[Float]
		start   float32
		margins Line[float32]
	}{
		{"auto start", 20, Align{Keyword: Start}, Line[Float]{End: Some[float32](10)}, 80, Line[float32]{70, 10}},
		{"auto end", 20, Align{Keyword: Start}, Line[Float]{Start: Some[float32](4)}, 19, Line[float32]{9, 71}},
		{"end", 84, Align{Keyword: End}, fixed, 16, Line[float32]{9, 10}},
		{"safe end that overflows", 84, Align{Keyword: End, Safety: Safe}, fixed, 19, Line[float32]{9, 10}},
		{"safe end that fits", 70, Align{Keyword: End, Safety: Safe}, fixed, 30, Line[float32]{9, 10}},
	} {
		start, margins := alignInArea(area, tt.size, tt.align, tt.margin, 5, false)
		if start != tt.start || margins != tt.margins {
			t.Errorf("%s: start %v, margins %v, want %v and %v", tt.name, start, margins, tt.start, tt.margins)
		}
	}
}

func TestAbsoluteEdgeSkipsCollapsedTracks(t *testing.T) {
	// sizes holds the track sizes. A collapsed track has the size 0.
	edge := func(sizes []float32, line int, start bool) float32 {
		tracks := []gridTrack{newGutter(Px(0))}
		offset := float32(0)
		for _, size := range sizes {
			track := newTrack(fixedTrack(size))
			track.base, track.offset, track.collapsed = size, offset, size == 0
			offset += size + 5
			tracks = append(tracks, track, newGutter(Px(5)))
		}
		return absoluteEdge(tracks, line, start, false)
	}
	for _, tt := range []struct {
		name  string
		sizes []float32
		line  int
		start bool
		want  float32
	}{
		{"start", []float32{20, 0, 30}, 1, true, 30},
		{"end", []float32{20, 0, 30}, 2, false, 20},
		{"no track after", []float32{20, 30, 0}, 2, true, 60},
		{"no track before", []float32{0, 20, 30}, 1, false, 0},
	} {
		if got := edge(tt.sizes, tt.line, tt.start); got != tt.want {
			t.Errorf("%s: edge = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestStretchedGridItemDimensions(t *testing.T) {
	area := someSize(Size[float32]{100, 50})
	for _, tt := range []struct {
		name string
		edit func(*Style)
		want Size[Float]
	}{
		{"normal", func(*Style) {}, area},
		{"auto margin", func(s *Style) { s.Margin.Left = Auto }, Size[Float]{Height: area.Height}},
		{"start", func(s *Style) { s.JustifySelf = Some(Align{Keyword: Start}) }, Size[Float]{Height: area.Height}},
		{"stretch", func(s *Style) { s.AlignSelf = Some(Align{Keyword: Stretch}) }, area},
	} {
		style := DefaultStyle()
		tt.edit(&style)
		it := newGridItem(NodeID(0), 0, &style, Align{}, Align{})
		if got := it.computeKnownDimensions(area); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestScaleFlexible(t *testing.T) {
	fixed, flexible := newTrack(fixedTrack(30)), newTrack(TrackSize{Min: Auto, Max: Fr(0.25)})
	fixed.base = 30
	if got := scaleFlexible(80, []gridTrack{fixed, flexible, flexible}); got != 55 {
		t.Errorf("space = %v, want 55", got)
	}
}

func TestGridBaselineAlignsItemsThatStartInTheSameRow(t *testing.T) {
	tree := NewTree()
	style := DefaultStyle()
	style.GridRow = Line[GridPlacement]{GridLine(1), GridSpan(2)}
	tall := tree.NewLeaf(style, fixedText(10, 10, Some[float32](8)))
	style.GridRow = Line[GridPlacement]{Start: GridLine(1)}
	short := tree.NewLeaf(style, fixedText(10, 20, Some[float32](15)))
	root := tree.NewNode(gridStyle(func(s *Style) { s.AlignItems = Align{Keyword: Baseline} }), tall, short)
	tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
	if a, b := tree.Layout(tall).Location.Y, tree.Layout(short).Location.Y; a != 7 || b != 0 {
		t.Errorf("y = %v and %v, want 7 and 0", a, b)
	}
}

func TestGridBaselineIgnoresDocumentOrder(t *testing.T) {
	tree := NewTree()
	item := func(row int, baseline float32) NodeID {
		style := DefaultStyle()
		style.GridRow.Start = GridLine(row)
		return tree.NewLeaf(style, fixedText(10, 20, Some(baseline)))
	}
	grid := tree.NewNode(gridStyle(nil), item(2, 5), item(1, 12))
	style := DefaultStyle()
	style.Size = Size[Length]{Px(10), Px(80)}
	tall := tree.NewLeaf(style, nil)
	style = DefaultStyle()
	style.AlignItems = Align{Keyword: Baseline}
	root := tree.NewNode(style, tall, grid)
	tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
	if got := tree.Layout(grid).Location.Y; got != 68 {
		t.Errorf("y = %v, want 68", got)
	}
}

func TestGridPaddingReducesSpaceForTracks(t *testing.T) {
	tree := NewTree()
	text := func(known Size[Float], available Size[AvailableSpace]) Measurement {
		width := float32(200)
		if available.Width == MinContent {
			width = 10
		}
		return Measurement{Size: unwrapSize(known, Size[float32]{width, 10})}
	}
	child := tree.NewLeaf(DefaultStyle(), text)
	grid := tree.NewNode(gridStyle(func(s *Style) {
		s.Padding.Left, s.Padding.Right = Px(10), Px(10)
	}), child)
	// The flex container shrinks the grid to the space that it has.
	style := DefaultStyle()
	style.Size.Width = Px(100)
	style.FlexDirection = Column
	style.AlignItems = Align{Keyword: Start}
	root := tree.NewNode(style, grid)
	tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
	if g, c := tree.Layout(grid).Size.Width, tree.Layout(child).Size.Width; g != 100 || c != 80 {
		t.Errorf("widths = %v and %v, want 100 and 80", g, c)
	}
}

func TestGridColumnSizes(t *testing.T) {
	auto := TrackSize{Min: Auto, Max: Auto}
	fit := TrackSize{Min: Auto, Max: FitContentPx(50)}
	columns := func(from, n int) Line[GridPlacement] { return Line[GridPlacement]{GridLine(from), GridSpan(n)} }
	text := func(known Size[Float], available Size[AvailableSpace]) Measurement {
		width := float32(200)
		if available.Width == MinContent {
			width = 80
		}
		return Measurement{Size: unwrapSize(known, Size[float32]{width, 10})}
	}
	type item struct {
		columns Line[GridPlacement]
		edit    func(*Style)
		measure MeasureFunc
	}
	for _, tt := range []struct {
		name    string
		columns []TrackSize
		edit    func(*Style)
		items   []item
		// last is the position of an item in the last column.
		last float32
	}{
		{"row gaps from alignment count for the width", []TrackSize{auto, fixedTrack(10)},
			func(s *Style) {
				s.Size.Height = Px(100)
				s.AlignContent = Align{Keyword: SpaceBetween}
				s.EditGrid().Rows = []TrackRepeat{{Count: 2, Tracks: []TrackSize{fixedTrack(20)}}}
			},
			[]item{{columns(1, 1), func(s *Style) {
				s.GridRow = Line[GridPlacement]{GridLine(1), GridSpan(2)}
				s.AspectRatio = Some[float32](1)
			}, nil}}, 100},
		{"fit-content with a scroll container", []TrackSize{fit, fixedTrack(10)}, func(*Style) {},
			[]item{{columns(1, 1), func(s *Style) { s.Overflow.X = Hidden }, text}}, 50},
		{"fit-content with a scroll container over two columns", []TrackSize{fit, fixedTrack(10), fixedTrack(10)},
			func(*Style) {},
			[]item{{columns(1, 2), func(s *Style) { s.Overflow.X, s.MinSize.Width = Hidden, Px(100) }, text}}, 60},
		{"smaller spans first", []TrackSize{auto, auto, auto}, func(*Style) {},
			[]item{
				{columns(1, 3), func(*Style) {}, fixedText(100, 10, Float{})},
				{columns(1, 2), func(*Style) {}, fixedText(40, 10, Float{})},
			}, 80},
		{"smaller spans first in document order", []TrackSize{auto, auto, auto}, func(*Style) {},
			[]item{
				{columns(1, 2), func(*Style) {}, fixedText(40, 10, Float{})},
				{columns(1, 3), func(*Style) {}, fixedText(100, 10, Float{})},
			}, 80},
		{"fit-content with a scroll container in a container without a size", []TrackSize{fit, fixedTrack(10)},
			func(s *Style) { s.Size.Width = Auto },
			[]item{{columns(1, 1), func(s *Style) { s.Overflow.X = Hidden }, text}}, 50},
	} {
		tree := NewTree()
		var children []NodeID
		for _, it := range tt.items {
			style := DefaultStyle()
			style.GridColumn = it.columns
			it.edit(&style)
			children = append(children, tree.NewLeaf(style, it.measure))
		}
		style := DefaultStyle()
		style.GridColumn = columns(len(tt.columns), 1)
		last := tree.NewLeaf(style, nil)
		root := tree.NewNode(gridStyle(func(s *Style) {
			s.Size.Width = Px(300)
			s.JustifyContent = Align{Keyword: Start}
			s.EditGrid().Columns = []TrackRepeat{{Count: 1, Tracks: tt.columns}}
			tt.edit(s)
		}), append(children, last)...)
		tree.Compute(root, Size[AvailableSpace]{MaxContent, MaxContent})
		if got := tree.Layout(last).Location.X; got != tt.last {
			t.Errorf("%s: last column at %v, want %v", tt.name, got, tt.last)
		}
	}
}

// wrappingText is 80 wide with all possible line breaks, and 200 without any.
func wrappingText(known Size[Float], available Size[AvailableSpace]) Measurement {
	width := float32(200)
	if available.Width == MinContent {
		width = 80
	}
	return Measurement{Size: unwrapSize(known, Size[float32]{width, 10})}
}

func TestGridContentSizedColumns(t *testing.T) {
	auto := TrackSize{Min: Auto, Max: Auto}
	type item struct {
		column, span int
		measure      MeasureFunc
		edit         func(*Style)
	}
	for _, tt := range []struct {
		name      string
		columns   []TrackSize
		size      Size[Length]
		available AvailableSpace
		items     []item
		// last is the position of the last column.
		last float32
	}{
		{"automatic minimum over two columns", []TrackSize{auto, auto, fixedTrack(10)}, Size[Length]{Px(50), Auto},
			MaxContent, []item{{1, 2, wrappingText, nil}}, 80},
		{"percentage minimum in a spanned column", []TrackSize{{Min: Percent(0.1), Max: Auto}, auto},
			Size[Length]{Px(300), Auto}, MaxContent, []item{{1, 2, fixedText(200, 10, Float{}), nil}}, 30},
		{"scroll container under a min-content constraint", []TrackSize{auto, fixedTrack(10)}, Size[Length]{Auto, Auto},
			MinContent, []item{{1, 1, wrappingText, func(s *Style) { s.Overflow.X = Hidden }}}, 0},
		{"minimum above the limit of the column", []TrackSize{{Min: Auto, Max: Px(20)}, fixedTrack(10)},
			Size[Length]{Auto, Auto}, MinContent,
			[]item{{1, 1, wrappingText, func(s *Style) { s.MinSize.Width = Px(50) }}}, 50},
		{"min-content maximums under a max-content constraint",
			[]TrackSize{{Min: Auto, Max: MinContentLength}, {Min: Auto, Max: MinContentLength}, fixedTrack(10)},
			Size[Length]{Auto, Auto}, MaxContent, []item{{1, 2, wrappingText, nil}}, 80},
		{"only the unlimited column grows", []TrackSize{auto, auto}, Size[Length]{Px(300), Auto}, MaxContent,
			[]item{{1, 1, fixedText(10, 10, Float{}), nil}, {1, 2, wrappingText, nil}}, 10},
		{"a column is unlimited for one span size", []TrackSize{auto, auto, auto}, Size[Length]{Px(300), Auto}, MaxContent,
			[]item{
				{1, 2, wrappingText, nil},
				{1, 3, fixedText(240, 10, Float{}), func(s *Style) { s.MinSize.Width = Px(0) }},
			}, 200},
	} {
		tree := NewTree()
		var children []NodeID
		for _, it := range tt.items {
			style := DefaultStyle()
			style.GridColumn = Line[GridPlacement]{GridLine(it.column), GridSpan(it.span)}
			if it.edit != nil {
				it.edit(&style)
			}
			children = append(children, tree.NewLeaf(style, it.measure))
		}
		style := DefaultStyle()
		style.GridColumn.Start = GridLine(len(tt.columns))
		last := tree.NewLeaf(style, nil)
		root := tree.NewNode(gridStyle(func(s *Style) {
			s.Size = tt.size
			s.JustifyContent = Align{Keyword: Start}
			s.EditGrid().Columns = []TrackRepeat{{Count: 1, Tracks: tt.columns}}
		}), append(children, last)...)
		tree.Compute(root, Size[AvailableSpace]{tt.available, MaxContent})
		if got := tree.Layout(last).Location.X; got != tt.last {
			t.Errorf("%s: last column at %v, want %v", tt.name, got, tt.last)
		}
	}
}

func TestGridPercentageLimitNeedsTheWidth(t *testing.T) {
	tree := NewTree()
	style := DefaultStyle()
	style.MinSize.Width = Px(0)
	root := tree.NewNode(gridStyle(func(s *Style) {
		s.Size.Height = Px(100)
		s.EditGrid().Columns = []TrackRepeat{{Count: 1, Tracks: []TrackSize{{Min: Auto, Max: FitContentPercent(0.5)}}}}
	}), tree.NewLeaf(style, wrappingText))
	tree.Compute(root, Size[AvailableSpace]{MinContent, MaxContent})
	if got := tree.Layout(root).Size.Width; got != 80 {
		t.Errorf("width = %v, want 80", got)
	}
}

func TestGridItemMeasuringSpace(t *testing.T) {
	area := someSize(Size[float32]{100, 20})
	for _, tt := range []struct {
		name   string
		inline bool
		edit   func(*Style)
		want   Size[AvailableSpace]
	}{
		{"margins", true, func(s *Style) { s.Margin.Top, s.Margin.Left = Px(5), Px(30) },
			Size[AvailableSpace]{MinContent, Definite(15)}},
		{"height keyword", true, func(s *Style) { s.Size.Height = MaxContentLength },
			Size[AvailableSpace]{MinContent, MaxContent}},
		{"width keyword", false, func(s *Style) { s.Size.Width = MaxContentLength },
			Size[AvailableSpace]{MaxContent, MinContent}},
	} {
		tree := NewTree()
		style := DefaultStyle()
		tt.edit(&style)
		var got Size[AvailableSpace]
		node := tree.NewLeaf(style, func(known Size[Float], available Size[AvailableSpace]) Measurement {
			got = available
			return Measurement{Size: unwrapSize(known, Size[float32]{10, 10})}
		})
		start := Align{Keyword: Start}
		it := newGridItem(node, 0, &style, start, start)
		it.contentSize(tree, tt.inline, area, area.withMain(tt.inline, Float{}), MinContent)
		if got != tt.want {
			t.Errorf("%s: measured in %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestPercentageHeightPreventsBaselineAlignment(t *testing.T) {
	style := DefaultStyle()
	style.Size.Height = Percent(0.5)
	baseline := Align{Keyword: Baseline}
	for _, tt := range []struct{ intrinsic, flexible, want bool }{
		{false, false, true}, {true, false, false}, {false, true, false}, {true, true, false},
	} {
		it := newGridItem(NodeID(0), 0, &style, baseline, baseline)
		it.crossesIntrinsic.Height, it.crossesFlexible.Height = tt.intrinsic, tt.flexible
		if got := it.baselineAligned(); got != tt.want {
			t.Errorf("intrinsic %v, flexible %v: aligned = %v, want %v", tt.intrinsic, tt.flexible, got, tt.want)
		}
	}
}
