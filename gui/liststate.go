package gui

import (
	"math"
	"slices"

	"github.com/gosuda/go-pui/internal/layout"
)

// ListState keeps the scroll position of a List and the heights of the rows
// that have been shown. Keep one in the view's state for each list. The zero
// value is ready to use.
//
// The height of the first row stands in for rows that have not been shown yet,
// so ScrollHandle.MaxOffset is an estimate until all of them have been.
type ListState struct {
	ScrollHandle

	// In device pixels.
	heights []float32
	known   []bool    // whether the row has been measured
	sums    []float64 // a Fenwick tree of heights
	width   float32
	top     float64 // of the visible area, from the start of the first row
	padding float64 // above the first row

	scale  float64 // 0 before the first frame
	follow bool
}

// List returns a box that scrolls vertically through count rows, which can have
// different heights. It calls row only for rows that are visible or needed to
// find the scroll position, and for the first one. UniformList is faster to
// scroll to distant rows of the same height.
//
// Set the height of the list, or let a flex parent limit it. Do not add
// children to the list or call TrackScroll.
func List(state *ListState, count int, row func(index int) Element) *DivElement {
	return Div().OverflowYScroll().TrackScroll(&state.ScrollHandle).Child(stateRows{uniformRows{count, row}, state})
}

// FollowEnd keeps the end of the list in view as rows are added or change their
// height, and scrolls there when it is turned on. It pauses when the user or the
// app scrolls away from the end, and goes on when the end is reached again.
func (s *ListState) FollowEnd(follow bool) {
	if follow && !s.follow {
		s.ScrollToBottom()
	}
	s.follow = follow
}

// following reports whether the list stays at its end, where the last frame or
// the user left it.
func (s *ListState) following() bool {
	return s.follow && s.scale != 0 && s.offset.Y >= s.max.Y
}

// Splice tells the list that added rows replace the removed ones from index
// start on, so that the visible rows stay in place. It is not needed for rows
// added or removed at the end.
func (s *ListState) Splice(start, removed, added int) {
	n := len(s.heights)
	start = min(max(0, start), n)
	removed = min(max(0, removed), n-start)
	added = max(0, added)
	if s.following() { // the offset can change below
		s.bottom = true
	}
	s.readOffset()
	first := s.at(s.top)
	inside := s.top - s.start(first)

	s.heights = slices.Replace(s.heights, start, start+removed, slices.Repeat([]float32{s.estimate()}, added)...)
	s.known = slices.Replace(s.known, start, start+removed, make([]bool, added)...)
	s.sum()
	if s.top <= 0 || first < start { // at the start, show rows added there
		return
	}
	if first < start+removed {
		first, inside = start, 0
	} else {
		first += added - removed
	}
	s.moveTo(s.start(first) + inside)
}

// estimate returns a height for rows that are not measured.
func (s *ListState) estimate() float32 {
	if len(s.heights) == 0 {
		return 1
	}
	return max(1, s.heights[0])
}

func (s *ListState) moveTo(top float64) {
	s.top = top
	s.offset.Y = (top + s.padding) / s.scale
}

// readOffset updates top if the offset has changed. Converting an offset that has
// not changed could round to the row above.
func (s *ListState) readOffset() {
	if s.offset.Y != (s.top+s.padding)/s.scale {
		s.top = s.offset.Y*s.scale - s.padding
	}
}

// sum builds the tree of heights.
func (s *ListState) sum() {
	s.sums = slices.Grow(s.sums[:0], len(s.heights)+1)[:len(s.heights)+1]
	clear(s.sums)
	for i, h := range s.heights {
		s.sums[i+1] += float64(h)
		if parent := i + 1 + (i+1)&-(i+1); parent < len(s.sums) {
			s.sums[parent] += s.sums[i+1]
		}
	}
}

// start returns where row i starts, or the end of the last row.
func (s *ListState) start(i int) float64 {
	sum := 0.0
	for ; i > 0; i &= i - 1 {
		sum += s.sums[i]
	}
	return sum
}

// at returns the first row that ends after y, or the number of rows.
func (s *ListState) at(y float64) int {
	i, bit := 0, 1
	for bit*2 < len(s.sums) {
		bit *= 2
	}
	for ; bit > 0; bit /= 2 {
		if next := i + bit; next < len(s.sums) && s.sums[next] <= y {
			i = next
			y -= s.sums[next]
		}
	}
	return i
}

// setHeight changes the height of row i and keeps the visible rows in place.
func (s *ListState) setHeight(i int, height float32) {
	old, start := s.heights[i], s.start(i)
	if change := float64(height) - float64(old); change != 0 {
		if start+float64(old) <= s.top || !s.known[i] && start < s.top {
			s.top += change
		}
		s.heights[i] = height
		for n := i + 1; n < len(s.sums); n += n & -n {
			s.sums[n] += change
		}
	}
	s.known[i] = true
}

// prepare adapts the state to the number of rows, their width and the scale.
func (s *ListState) prepare(count int, width float32, estimate float32, scale float64) {
	changed := len(s.heights) != count
	if s.scale != scale {
		if s.scale != 0 {
			for i := range s.heights {
				s.heights[i] *= float32(scale / s.scale)
			}
		}
		s.scale, changed = scale, true
	}
	s.width = width
	if len(s.heights) > count {
		s.heights, s.known = s.heights[:count], s.known[:count]
	}
	for len(s.heights) < count {
		s.heights = append(s.heights, max(1, estimate))
		s.known = append(s.known, false)
	}
	if changed {
		s.sum()
	}
}

type stateRows struct {
	uniformRows
	state *ListState
}

func (r stateRows) build(b builder) box {
	built := r.uniformRows.build(b)
	built.rows.state = r.state
	built.rows.items = make(map[int]listRow)
	return built
}

// item builds and measures row i, once in a frame. It reports whether it did.
func (r *rows) item(i int) bool {
	if _, ok := r.items[i]; ok {
		return false
	}
	row := r.first
	if i > 0 {
		row = r.add(layout.NewTree(), i, layout.Auto)
	}
	height := row.compute(layout.Definite(r.state.width)).Height
	r.items[i] = row
	r.state.setHeight(i, height)
	return true
}

// place applies the pending changes of the state, measures the visible rows and
// returns the height of all rows. View is the height of the list with its
// padding.
func (r *rows) place(width float32, scale, padding, bottom, view float64) float64 {
	s, count := r.state, max(0, r.count)
	if s.following() {
		s.bottom = true
	}
	s.prepare(count, width, r.measure(layout.Definite(width)).Height, scale)
	s.padding = padding
	s.readOffset()

	// Rows above the one to show must be measured to place it at the bottom.
	above := func(last int) {
		for i, height := last, 0.0; i >= 0 && height < view; i-- {
			r.item(i)
			height += float64(s.heights[i])
		}
	}
	if i := s.ScrollHandle.item - 1; i >= 0 && i < count {
		above(i)
		offset := reveal((s.top+padding)/scale, scale, padding+s.start(i), float64(s.heights[i]), float32(padding), float32(view-bottom))
		s.top = offset*scale - padding
		// The largest offset is rounded, so go there if this is the end.
		s.bottom = math.Abs(s.top-(s.start(count)+bottom-view)) < 1
	} else if s.ScrollHandle.bottom || s.top > s.start(count)+bottom-view+1 {
		// The estimated end is not the real one. The largest offset is rounded,
		// so allow a pixel before taking an offset as past the end.
		above(count - 1)
		s.top = s.start(count) + bottom - view
	}

	// Measuring can move the end of the list or bring other rows into view. One
	// pixel more on both sides allows for rounding.
	for again := true; again; {
		again = false
		s.top = max(-padding, min(s.top, s.start(count)+bottom-view))
		for i := s.at(s.top - 1); i < count && s.start(i) < s.top+view+1; i++ {
			again = r.item(i) || again
		}
	}
	s.moveTo(s.top)
	return s.start(count)
}

// paintItems is paint for rows of different heights.
func (r *rows) paintItems(c *Canvas, origin layout.Point[float64]) {
	s := r.state
	bottom := float64(c.mask.Y+c.mask.Height) - origin.Y
	for i := s.at(float64(c.mask.Y) - origin.Y); i < len(s.heights) && s.start(i) < bottom; i++ {
		if row, ok := r.items[i]; ok {
			c.paintBox(row.tree, row.box, layout.Point[float64]{X: origin.X, Y: origin.Y + s.start(i)})
		}
	}
}
