package gui

import (
	"math"

	"github.com/gosuda/go-pui/internal/layout"
)

// UniformList returns a box that scrolls vertically through count rows of the
// same height. It calls row only for the rows that are visible and for the
// first one, whose height is used for all of them.
//
// Set the height of the list, or let a flex parent limit it. Use TrackScroll to
// control the position; ScrollHandle.ScrollToItem takes the index of a row. Do
// not add children to the list.
func UniformList(count int, row func(index int) Element) *DivElement {
	return Div().OverflowYScroll().Child(uniformRows{count, row})
}

type uniformRows struct {
	count int
	row   func(index int) Element
}

func (u uniformRows) build(b builder) box {
	r := &rows{uniformRows: u, builder: b}
	if u.count > 0 {
		r.first = r.add(layout.NewTree(), 0, layout.Auto)
	}
	style := layout.DefaultStyle()
	style.Position = layout.Relative
	measure := func(_ layout.Size[layout.Float], available layout.Size[layout.AvailableSpace]) layout.Measurement {
		size := r.measure(available.Width) // the known width, if there is one
		size.Height *= float32(u.count)
		return layout.Measurement{Size: size}
	}
	return box{node: b.tree.NewLeaf(style, measure), rows: r}
}

// rows are the rows of a UniformList or List in one frame. Each is laid out on
// its own, because the visible ones are not known before the list has its size.
type rows struct {
	uniformRows
	builder builder
	first   listRow

	// Only for a List.
	state *ListState
	items map[int]listRow // the rows measured in this frame
}

type listRow struct {
	tree *layout.Tree
	node layout.NodeID // holds the row
	box  box
}

// add builds a row inside a node that treats it like the child of a Div.
func (r *rows) add(tree *layout.Tree, index int, height layout.Length) listRow {
	b := r.builder
	b.tree, b.index = tree, index
	built := r.row(index).build(b)
	style := layout.DefaultStyle()
	style.Display = layout.DisplayBlock
	style.Position = layout.Relative
	style.Size.Height = height
	return listRow{tree, tree.NewNode(style, built.node), built}
}

func (r listRow) compute(width layout.AvailableSpace) layout.Size[float32] {
	r.tree.Compute(r.node, layout.Size[layout.AvailableSpace]{Width: width, Height: layout.MaxContent})
	return r.tree.Layout(r.node).Size
}

// measure returns the size of the first row in device pixels.
func (r *rows) measure(width layout.AvailableSpace) layout.Size[float32] {
	if r.count <= 0 {
		return layout.Size[float32]{}
	}
	return r.first.compute(width)
}

// paint draws the rows that are inside the mask of c. Origin is the unrounded
// position of the first row.
func (r *rows) paint(c *Canvas, origin layout.Point[float64], width float32) {
	if r.state != nil {
		r.paintItems(c, origin)
		return
	}
	space := layout.Definite(width)
	height := r.measure(space).Height
	if height <= 0 || empty(c.mask) {
		return
	}
	top := (float64(c.mask.Y) - origin.Y) / float64(height)
	bottom := (float64(c.mask.Y+c.mask.Height) - origin.Y) / float64(height)
	start := int(max(0, math.Floor(top)))
	end := int(min(float64(r.count), math.Ceil(bottom)))
	tree := layout.NewTree()
	for i := start; i < end; i++ {
		row := r.first
		if i > 0 {
			row = r.add(tree, i, layout.Px(height))
			row.compute(space)
		}
		c.paintBox(row.tree, row.box, layout.Point[float64]{X: origin.X, Y: origin.Y + float64(i)*float64(height)})
	}
}
