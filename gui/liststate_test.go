package gui

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

// stateTest shows a List whose rows have the given heights. The color of a row
// is its height, and the canvas has 2 device pixels per pixel.
type stateTest struct {
	*mouseTest
	s       ListState
	heights []float32
	style   func(*DivElement)
	built   []int
}

func newStateTest(heights []float32, style func(*DivElement)) *stateTest {
	l := &stateTest{heights: heights, style: style}
	l.mouseTest = newMouseTest(func(*mouseTest) Element {
		l.built = nil
		list := List(&l.s, len(l.heights), func(i int) Element {
			l.built = append(l.built, i)
			return Div().H(Px(l.heights[i])).Bg(RGB(uint32(l.heights[i])))
		}).Size(Px(100))
		if l.style != nil {
			l.style(list)
		}
		return list
	})
	return l
}

func (l *stateTest) draw() {
	l.built = nil
	l.mouseTest.draw()
}

func (l *stateTest) wheel(y float64) {
	l.built = nil
	l.scroll(0, y, false)
}

// expectRows checks the position and height of the visible rows in pixels.
func (l *stateTest) expectRows(t *testing.T, step string, want ...[2]float32) {
	t.Helper()
	var got [][2]float32
	for _, q := range l.scene.Quads {
		got = append(got, [2]float32{q.Bounds.Y / 2, q.Bounds.Height / 2})
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: rows at %v, want %v", step, got, want)
	}
}

func TestListBuildsOnlyVisibleRows(t *testing.T) {
	heights := slices.Repeat([]float32{40, 20, 60}, 1000)
	l := newStateTest(heights, nil)
	l.draw()
	l.expectRows(t, "start", [2]float32{0, 40}, [2]float32{40, 20}, [2]float32{60, 60})
	if len(l.built) > 4 {
		t.Errorf("built %v", l.built)
	}
	l.wheel(50)
	l.expectRows(t, "scrolled", [2]float32{-10, 20}, [2]float32{10, 60}, [2]float32{70, 40})
	if len(l.built) > 5 {
		t.Errorf("built %v after scrolling", l.built)
	}
}

func TestListScrollsUpWithoutJumps(t *testing.T) {
	l := newStateTest([]float32{40, 30, 90, 20, 70, 50, 60, 80, 100, 100}, nil)
	l.s.ScrollToItem(8)
	l.draw()
	l.expectRows(t, "item", [2]float32{0, 100})
	l.wheel(-10)
	l.expectRows(t, "taller than the estimate", [2]float32{-70, 80}, [2]float32{10, 100})
	l.wheel(-75)
	l.expectRows(t, "two rows up", [2]float32{-55, 60}, [2]float32{5, 80}, [2]float32{85, 100})
}

func TestListScrollHandle(t *testing.T) {
	heights := []float32{10, 90, 30, 50, 20, 80, 150, 40, 25, 35}
	for _, tt := range []struct {
		name string
		do   func(s *ListState)
		want [][2]float32
	}{
		{"bottom", func(s *ListState) { s.ScrollToBottom() }, [][2]float32{{-150, 150}, {0, 40}, {40, 25}, {65, 35}}},
		{"item below", func(s *ListState) { s.ScrollToItem(4) }, [][2]float32{{-90, 90}, {0, 30}, {30, 50}, {80, 20}}},
		{"tall item", func(s *ListState) { s.ScrollToItem(6) }, [][2]float32{{0, 150}}},
		{"visible item", func(s *ListState) { s.ScrollToItem(0) }, [][2]float32{{0, 10}, {10, 90}}},
		{"missing item", func(s *ListState) { s.ScrollToItem(10) }, [][2]float32{{0, 10}, {10, 90}}},
		{"past the end", func(s *ListState) { s.ScrollTo(Point{0, 10_000}) }, [][2]float32{{0, 40}, {40, 25}, {65, 35}}},
	} {
		l := newStateTest(heights, nil)
		tt.do(&l.s)
		l.draw()
		want := slices.DeleteFunc(slices.Clone(tt.want), func(r [2]float32) bool { return r[0]+r[1] <= 0 })
		l.expectRows(t, tt.name, want...)
		l.draw()
		l.expectRows(t, tt.name+", next frame", want...)
	}
	l := newStateTest(heights, nil)
	l.s.ScrollToBottom()
	l.draw()
	l.s.ScrollToItem(2)
	l.draw()
	l.expectRows(t, "item above", [2]float32{0, 30}, [2]float32{30, 50}, [2]float32{80, 20})
}

func TestListPadding(t *testing.T) {
	l := newStateTest([]float32{30, 50, 70, 90}, func(d *DivElement) { d.Py(Px(10)) })
	l.expectRows(t, "start", [2]float32{10, 30}, [2]float32{40, 50}, [2]float32{90, 70})
	l.s.ScrollToBottom()
	l.draw()
	l.expectRows(t, "end", [2]float32{0, 90})
	expectOffset(t, "end", &l.s.ScrollHandle, 0, 160)
	if l.s.MaxOffset() != (Point{0, 160}) {
		t.Errorf("max offset %v", l.s.MaxOffset())
	}
	l.s.ScrollToItem(0)
	l.draw()
	expectOffset(t, "first item", &l.s.ScrollHandle, 0, 0)
}

func TestListRowsChangeHeight(t *testing.T) {
	l := newStateTest([]float32{50, 50, 50, 50, 50, 50}, nil)
	l.wheel(60)
	l.heights[2] = 30
	l.draw()
	l.expectRows(t, "visible row", [2]float32{-10, 50}, [2]float32{40, 30}, [2]float32{70, 50})
	l.heights[1] = 80
	l.draw()
	l.expectRows(t, "row at the top", [2]float32{-10, 80}, [2]float32{70, 30})
	l.heights = l.heights[:1]
	l.draw()
	l.expectRows(t, "fewer rows", [2]float32{0, 50})
	l.heights = []float32{50, 20, 90}
	l.draw()
	l.expectRows(t, "more rows", [2]float32{0, 50}, [2]float32{50, 20}, [2]float32{70, 90})
	l.heights = nil
	l.draw()
	l.expectRows(t, "no rows")
}

func TestListKeepsItsPlaceWhenTheWidthChanges(t *testing.T) {
	width := float32(100)
	var s ListState
	m := newMouseTest(func(*mouseTest) Element {
		return List(&s, 50, func(i int) Element {
			return Div().H(Px(float32(20+i) * 100 / width)).Bg(RGB(uint32(i)))
		}).H(Px(100)).W(Px(width))
	})
	s.ScrollToItem(20)
	m.draw()
	s.ScrollToItem(30)
	m.draw()
	first := m.background()
	width = 50
	m.draw()
	if got := m.background(); got != first {
		t.Errorf("first row changed from %v to %v", first, got)
	}
	total := s.start(50)
	s.ScrollToBottom()
	m.draw()
	last := m.scene.Quads[len(m.scene.Quads)-1].Bounds
	if last.Y+last.Height != 200 || last.Height != 276 || s.start(50) <= total {
		t.Errorf("last row at %v, height of all rows %v then %v", last, total, s.start(50))
	}
}

func TestListScaleChange(t *testing.T) {
	var s ListState
	content := func() Element {
		return List(&s, 20, func(i int) Element { return Div().H(Px(float32(30 + i))).Bg(RGB(uint32(i))) }).Size(Px(100))
	}
	w := newMouseTest(func(*mouseTest) Element { return content() })
	s.ScrollTo(Point{0, 70})
	w.draw()
	w.w.app.update(func() {
		w.w.drawFrame(newCanvas(&w.scene, Size{100, 100}, 1, fakeText{}), content())
	})
	expectOffset(t, "scale 1", &s.ScrollHandle, 0, 70)
	if got := w.scene.Quads[0].Bounds; got != (scene.Rect{Y: -9, Width: 100, Height: 32}) {
		t.Errorf("first row %v", got)
	}
}

func TestListSplice(t *testing.T) {
	heights := func() []float32 { return []float32{50, 40, 30, 60, 50, 80, 90} }
	for _, tt := range []struct {
		name                  string
		scroll                float64
		start, removed, added int
		want                  [][2]float32
	}{
		{"above", 100, 0, 1, 3, [][2]float32{{-10, 30}, {20, 60}, {80, 50}}},
		{"removed above", 100, 0, 2, 0, [][2]float32{{-10, 30}, {20, 60}, {80, 50}}},
		{"just above", 100, 2, 0, 1, [][2]float32{{-10, 30}, {20, 60}, {80, 50}}},
		{"below", 100, 3, 0, 1, [][2]float32{{-10, 30}, {20, 25}, {45, 60}}},
		{"first visible", 100, 2, 1, 1, [][2]float32{{0, 25}, {25, 60}, {85, 50}}},
		{"at the start", 0, 0, 0, 1, [][2]float32{{0, 25}, {25, 50}, {75, 40}}},
	} {
		l := newStateTest(heights(), nil)
		l.wheel(tt.scroll)
		l.heights = slices.Replace(l.heights, tt.start, tt.start+tt.removed, slices.Repeat([]float32{25}, tt.added)...)
		l.s.Splice(tt.start, tt.removed, tt.added)
		l.draw()
		l.expectRows(t, tt.name, tt.want...)
	}
	var s ListState
	s.Splice(-1, 5, 2) // before the first frame, and out of range
	s.Splice(9, -1, -1)
	if len(s.heights) != 2 || len(s.known) != 2 || s.offset.Y != 0 {
		t.Errorf("state %+v", s)
	}
}

// TestListAgainstAllRows compares the visible rows with a simple model while
// the list scrolls and changes at random.
func TestListAgainstAllRows(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	height := func() float32 { return float32(1+r.IntN(300)) / 2 }
	for range 40 {
		var heights []float32
		for range 1 + r.IntN(60) {
			heights = append(heights, height())
		}
		l := newStateTest(heights, nil)
		for step := range 60 {
			switch r.IntN(6) {
			case 0:
				l.s.ScrollToItem(r.IntN(len(l.heights)))
			case 1:
				l.s.ScrollToBottom()
			case 2:
				l.s.ScrollTo(Point{0, Pixels(r.IntN(3000))})
			case 3:
				start := r.IntN(len(l.heights))
				removed := r.IntN(min(3, len(l.heights)-start))
				l.heights = slices.Replace(l.heights, start, start+removed, height(), height())
				l.s.Splice(start, removed, 2)
			default:
				l.wheel(float64(r.IntN(400) - 200))
			}
			l.draw()
			total := 0.0
			for i, h := range l.heights {
				if l.s.known[i] && l.s.heights[i] != 2*h {
					t.Fatalf("step %d: row %d has height %v, want %v", step, i, l.s.heights[i], 2*h)
				}
				total += float64(l.s.heights[i])
			}
			if got := l.s.start(len(l.heights)); got != total {
				t.Fatalf("step %d: sum %v, want %v", step, got, total)
			}
			quads := l.scene.Quads
			y := quads[0].Bounds.Y
			if y > 0 {
				t.Fatalf("step %d: gap above the first row at %v", step, y)
			}
			for _, q := range quads {
				if q.Bounds.Y != y {
					t.Fatalf("step %d: row at %v, want %v", step, q.Bounds.Y, y)
				}
				y += q.Bounds.Height
			}
			if y < 200 && total > 200 {
				t.Fatalf("step %d: rows end at %v", step, y)
			}
		}
	}
}

func TestListMeasuresFewRows(t *testing.T) {
	heights := slices.Repeat([]float32{50}, 1000)
	heights[0] = 0
	l := newStateTest(heights, nil)
	if len(l.built) > 6 {
		t.Errorf("built %d rows after an empty first one", len(l.built))
	}
	heights[0] = 50
	l = newStateTest(heights, nil)
	l.s.ScrollToBottom()
	l.draw()
	if len(l.built) > 6 {
		t.Errorf("built %d rows at the end", len(l.built))
	}
}

func TestListOffsetBeforeTheStart(t *testing.T) {
	l := newStateTest([]float32{50, 50, 50}, nil)
	l.s.ScrollTo(Point{0, -1000})
	l.draw()
	l.expectRows(t, "start", [2]float32{0, 50}, [2]float32{50, 50})
}

func TestListLastRowShrinks(t *testing.T) {
	l := newStateTest([]float32{50, 50, 50, 50, 100}, nil)
	l.s.ScrollToBottom()
	l.draw()
	l.heights[4] = 10
	l.draw()
	l.expectRows(t, "end", [2]float32{-10, 50}, [2]float32{40, 50}, [2]float32{90, 10})
}

func TestListRowAboveChangesHeight(t *testing.T) {
	l := newStateTest([]float32{50, 50, 50, 50, 50, 50}, nil)
	l.wheel(100)
	l.heights[1] = 80
	l.s.ScrollToItem(2) // already visible
	l.draw()
	l.expectRows(t, "visible rows", [2]float32{0, 50}, [2]float32{50, 50})
}

func TestListSpliceAtTheTopEdge(t *testing.T) {
	l := newStateTest([]float32{50, 40, 30, 60, 50, 80}, nil)
	l.wheel(90)
	l.heights = slices.Insert(l.heights, 2, 25)
	l.s.Splice(2, 0, 1)
	l.draw()
	l.expectRows(t, "inserted above", [2]float32{0, 30}, [2]float32{30, 60}, [2]float32{90, 50})
}

func TestListSpliceAfterScrolling(t *testing.T) {
	l := newStateTest(slices.Repeat([]float32{50}, 20), func(d *DivElement) { d.Py(Px(10)) })
	l.wheel(100)
	l.s.ScrollTo(Point{0, 400})
	l.heights = append(l.heights, 50)
	l.s.Splice(0, 0, 1)
	l.draw()
	expectOffset(t, "scrolled down", &l.s.ScrollHandle, 0, 450)
	l.s.ScrollTo(Point{})
	l.heights = append(l.heights, 50)
	l.s.Splice(0, 0, 1)
	l.draw()
	expectOffset(t, "scrolled to the start", &l.s.ScrollHandle, 0, 0)
}

// TestListSpliceBetweenPixels inserts a row above the first visible one, at
// offsets that are not exact in pixels.
func TestListSpliceBetweenPixels(t *testing.T) {
	for _, scale := range []float32{1.1, 1.25, 1.5, 1.75, 3} {
		var s ListState
		count := 200
		content := func() Element {
			return List(&s, count, func(int) Element { return Div().H(Px(20)).Bg(RGB(0)) }).Size(Px(100))
		}
		m := newMouseTest(func(*mouseTest) Element { return content() })
		draw := func() {
			m.w.app.update(func() {
				m.w.drawFrame(newCanvas(&m.scene, Size{100, 100}, scale, fakeText{}), content())
			})
		}
		draw()
		for i := 1; i < 150; i++ {
			s.moveTo(s.start(i))
			draw()
			top := s.top
			s.Splice(i, 0, 1)
			count++
			if want := top + float64(s.heights[i]); math.Abs(s.top-want) > 0.01 {
				t.Fatalf("scale %v, row %d: top %v, want %v", scale, i, s.top, want)
			}
			draw()
		}
	}
}

func TestListSpliceEstimatesNewRows(t *testing.T) {
	l := newStateTest(slices.Repeat([]float32{50}, 10), nil)
	l.heights = slices.Repeat([]float32{50}, 30)
	l.s.Splice(10, 0, 20)
	l.draw()
	if got := l.s.MaxOffset().Y; got != 1400 {
		t.Errorf("max offset %v", got)
	}
}

// TestListCoversItsArea looks for gaps when rows and list end between pixels.
func TestListCoversItsArea(t *testing.T) {
	var s ListState
	m := newMouseTest(func(*mouseTest) Element {
		return Div().Size(Px(100)).Child(Div().H(Relative(0.0523))).
			Child(List(&s, 60, func(int) Element { return Div().Pt(Relative(0.0987)).Bg(RGB(0xffffff)) }).H(Relative(0.4871)))
	})
	view := float64(200) * 0.4871
	for step := range 4000 {
		offset := float64(step) * 0.26
		if step >= 2000 { // a row starts just below the visible area
			offset = s.start(6+step%50) - view - float64(step/50%40)*0.02
		}
		s.ScrollTo(Point{0, Pixels(offset / 2)})
		m.draw()
		quads := m.scene.Quads
		mask, last := quads[0].ContentMask, quads[len(quads)-1].Bounds
		if quads[0].Bounds.Y > mask.Y || last.Y+last.Height < mask.Y+mask.Height {
			t.Fatalf("step %d: rows from %v to %v in %v", step, quads[0].Bounds.Y, last.Y+last.Height, mask)
		}
	}
}

func TestListPaddingKeepsTheOffset(t *testing.T) {
	l := newStateTest(slices.Repeat([]float32{50}, 10), func(d *DivElement) { d.Py(Px(10)) })
	l.wheel(70)
	for range 3 {
		l.draw()
		expectOffset(t, "scrolled", &l.s.ScrollHandle, 0, 70)
	}
	l.expectRows(t, "scrolled", [2]float32{-10, 50}, [2]float32{40, 50}, [2]float32{90, 50})
}

func TestListFollowsItsEnd(t *testing.T) {
	l := newStateTest([]float32{50, 50, 50, 50}, nil)
	atEnd := func(step string, want bool) {
		t.Helper()
		l.draw()
		last := l.scene.Quads[len(l.scene.Quads)-1].Bounds
		rows := float32(0)
		for _, h := range l.heights {
			rows += h
		}
		got := last.Y+last.Height == 200 && l.s.offset.Y == l.s.max.Y && float32(l.s.max.Y) == rows-100
		if got != want {
			t.Errorf("%s: at the end = %v, want %v (offset %v of %v)", step, got, want, l.s.offset.Y, l.s.max.Y)
		}
	}
	l.heights = append(l.heights, 40)
	atEnd("not turned on", false)
	l.s.FollowEnd(true)
	atEnd("turned on", true)
	l.heights = append(l.heights, 30, 70)
	atEnd("rows added", true)
	l.heights[6] = 90
	atEnd("last row grows", true)
	l.heights[6] = 20
	atEnd("last row shrinks", true)
	l.heights = l.heights[2:]
	l.s.Splice(0, 2, 0)
	atEnd("rows removed above", true)
	l.heights = append(l.heights[:3], 60, 80)
	l.s.Splice(3, 2, 2)
	atEnd("last rows replaced", true)
	l.heights = append(l.heights[2:], 70, 30)
	l.s.Splice(0, 2, 0)
	atEnd("rows removed above and added below", true)

	l.wheel(-30)
	l.heights = append(l.heights, 40)
	atEnd("scrolled up", false)
	l.s.FollowEnd(true) // has no effect, as it is on
	atEnd("turned on again", false)
	l.wheel(1000)
	l.heights = append(l.heights, 40)
	atEnd("scrolled back", true)

	l.s.ScrollToItem(0)
	l.heights = append(l.heights, 40)
	atEnd("first item", false)
	l.heights = append(l.heights, 40)
	atEnd("after the first item", false)
	l.s.ScrollToItem(len(l.heights) - 1)
	atEnd("last item", true)
	l.heights = append(l.heights, 40)
	atEnd("after the last item", true)

	l.s.ScrollTo(Point{0, 10})
	l.s.Splice(0, 0, 0)
	atEnd("offset", false)
	l.s.ScrollToBottom()
	atEnd("bottom", true)
	l.s.FollowEnd(false)
	l.heights = append(l.heights, 40)
	atEnd("turned off", false)
}

func TestListFollowsFromTheFirstFrame(t *testing.T) {
	var s ListState
	count := 1
	s.FollowEnd(true)
	m := newMouseTest(func(*mouseTest) Element {
		return List(&s, count, func(int) Element { return Div().H(Px(30)).Bg(RGB(0)) }).Size(Px(100))
	})
	expectOffset(t, "rows that fit", &s.ScrollHandle, 0, 0)
	count = 10
	m.draw()
	expectOffset(t, "more rows", &s.ScrollHandle, 0, 200)

	s = ListState{}
	s.FollowEnd(true)
	s.ScrollTo(Point{0, 50})
	m.draw()
	expectOffset(t, "restored offset", &s.ScrollHandle, 0, 50)
}

func TestListFollowsAfterTheLastItemBetweenPixels(t *testing.T) {
	var s ListState
	count := 10
	s.FollowEnd(true)
	m := newMouseTest(func(*mouseTest) Element {
		return List(&s, count, func(int) Element { return Div().Pt(Relative(0.1533)).Bg(RGB(0)) }).Size(Px(100))
	})
	s.ScrollToItem(0)
	m.draw()
	s.ScrollToItem(count - 1)
	m.draw()
	count++
	m.draw()
	if s.offset.Y != s.max.Y {
		t.Errorf("offset %v, want the end at %v", s.offset.Y, s.max.Y)
	}
}
