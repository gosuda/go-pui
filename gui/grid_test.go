package gui

import (
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
)

func TestGridFillsRows(t *testing.T) {
	cell := func() *DivElement { return Div().H(Px(20)).Bg(ink) }
	s := paint(1, Div().Grid().GridCols(2).Gap(Px(10)).W(Relative(1)).
		Children(cell().ColSpan(2), cell(), cell(), cell()))
	expectQuads(t, s,
		scene.Rect{Width: 100, Height: 20},
		scene.Rect{Y: 30, Width: 45, Height: 20}, scene.Rect{X: 55, Y: 30, Width: 45, Height: 20},
		scene.Rect{Y: 60, Width: 45, Height: 20})
}

func TestGridPlacement(t *testing.T) {
	tests := []struct {
		name string
		item *DivElement
		want scene.Rect
	}{
		{"auto", Div(), scene.Rect{Width: 25, Height: 20}},
		{"start", Div().ColStart(2).RowStart(3), scene.Rect{X: 25, Y: 40, Width: 25, Height: 20}},
		{"end", Div().ColEnd(-1).RowEnd(-2), scene.Rect{X: 75, Y: 60, Width: 25, Height: 20}},
		{"start and end", Div().ColStart(2).ColEnd(4).RowStart(1).RowEnd(4), scene.Rect{X: 25, Width: 50, Height: 60}},
		{"span", Div().ColSpan(3).RowSpan(2), scene.Rect{Width: 75, Height: 40}},
		{"span from a line", Div().ColSpan(2).ColStart(3).RowSpan(4).RowStart(2),
			scene.Rect{X: 50, Y: 20, Width: 50, Height: 80}},
		{"full", Div().ColSpanFull().RowSpanFull(), scene.Rect{Width: 100, Height: 100}},
		{"auto again", Div().ColStart(2).ColEnd(4).RowStart(2).RowEnd(4).
			ColStartAuto().ColEndAuto().RowStartAuto().RowEndAuto(), scene.Rect{Width: 25, Height: 20}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := paint(1, Div().Grid().GridCols(4).GridRows(5).SizeFull().Child(tt.item.Bg(ink)))
			expectQuads(t, s, tt.want)
		})
	}
}

func TestGridTrackSizes(t *testing.T) {
	tests := []struct {
		name        string
		cols, rows  func(*DivElement, int) *DivElement
		first, next float32
	}{
		{"equal", (*DivElement).GridCols, (*DivElement).GridRows, 50, 50},
		{"min content", (*DivElement).GridColsMinContent, (*DivElement).GridRowsMinContent, 70, 30},
		{"max content", (*DivElement).GridColsMaxContent, (*DivElement).GridRowsMaxContent, 70, 10},
	}
	// The items fill their tracks, and the boxes in them set the content size.
	item := func(size float32) Element { return Div().Bg(ink).Child(Div().Size(Px(size))) }
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := paint(1, tt.cols(Div().Grid().SizeFull(), 2).Children(item(70), item(10)))
			expectQuads(t, s,
				scene.Rect{Width: tt.first, Height: 100},
				scene.Rect{X: tt.first, Width: tt.next, Height: 100})
			s = paint(1, tt.rows(Div().Grid().SizeFull(), 2).Children(item(70), item(10)))
			expectQuads(t, s,
				scene.Rect{Width: 100, Height: tt.first},
				scene.Rect{Y: tt.first, Width: 100, Height: tt.next})
		})
	}
}

func TestGridWithoutColumns(t *testing.T) {
	s := paint(1, Div().Grid().GridCols(3).GridCols(0).W(Relative(1)).
		Children(Div().H(Px(10)).Bg(ink), Div().H(Px(10)).Bg(ink)))
	expectQuads(t, s, scene.Rect{Width: 100, Height: 10}, scene.Rect{Y: 10, Width: 100, Height: 10})
}

func TestGridPlacesAbsoluteChildren(t *testing.T) {
	s := paint(1, Div().Grid().GridCols(2).GridRows(2).SizeFull().Child(
		Div().Absolute().ColStart(2).RowStart(2).Right(Px(0)).Top(Px(5)).Size(Px(10)).Bg(ink)))
	expectQuads(t, s, scene.Rect{X: 90, Y: 55, Width: 10, Height: 10})
}

func TestHoverDoesNotChangeTheGridOfTheElement(t *testing.T) {
	// The same element is drawn in every frame.
	root := Div().Grid().GridCols(2).SizeFull().Hover(func(d *DivElement) { d.GridCols(4) }).
		Child(Div().Bg(ink))
	m := newMouseTest(func(*mouseTest) Element { return root })
	for _, step := range []struct {
		x    float64
		want float32
	}{{-10, 100}, {10, 50}, {-10, 100}} {
		m.move(step.x, 10)
		m.draw()
		if got := m.scene.Quads[0].Bounds.Width; got != step.want {
			t.Errorf("pointer at x=%v: width = %v, want %v", step.x, got, step.want)
		}
	}
}

func TestGridPlacementFarOutside(t *testing.T) {
	for _, n := range []int{1 << 40, -1 << 40, 1<<16 + 1} {
		paint(1, Div().Grid().GridCols(2).Child(Div().ColStart(n).RowEnd(n)))
		paint(1, Div().Grid().GridCols(2).Child(Div().ColSpan(n).RowSpan(n)))
	}
}
