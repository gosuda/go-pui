package gui

import (
	"fmt"
	"testing"
)

// benchmarkRow has three elements and two texts.
func benchmarkRow(int) Element {
	return Div().Flex().ItemsCenter().Gap(Px(8)).P(Px(4)).
		Hover(func(d *DivElement) { d.Bg(RGB(0x333333)) }).
		Child(Div().Size(Px(16)).Rounded(4).Bg(RGB(0x3366ff))).
		Child(Div().Flex().FlexCol().Child(Text("title")).Child(Text("some detail")))
}

// BenchmarkFrame builds, lays out and paints a list. It leaves out Core Text
// and the GPU.
func BenchmarkFrame(b *testing.B) {
	for _, rows := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			benchmarkFrames(b, func(*mouseTest) Element {
				list := Div().Flex().FlexCol().SizeFull()
				for i := range rows {
					list.Child(benchmarkRow(i))
				}
				return list
			})
		})
	}
}

// BenchmarkGrid is a frame with cells in ten columns.
func BenchmarkGrid(b *testing.B) {
	for _, cells := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("cells=%d", cells), func(b *testing.B) {
			benchmarkFrames(b, func(*mouseTest) Element {
				grid := Div().Grid().GridCols(10).Gap(Px(4)).SizeFull()
				for range cells {
					grid.Child(Div().Bg(RGB(0x3366ff)).Child(Text("cell")))
				}
				return grid
			})
		})
	}
}

// BenchmarkUniformList is BenchmarkFrame with a UniformList, which only builds
// the rows that fit in the window.
func BenchmarkUniformList(b *testing.B) {
	for _, rows := range []int{10, 1000, 1_000_000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			benchmarkFrames(b, func(*mouseTest) Element {
				return UniformList(rows, benchmarkRow).SizeFull()
			})
		})
	}
}

// BenchmarkList is BenchmarkUniformList with a List, scrolled to its end.
func BenchmarkList(b *testing.B) {
	for _, rows := range []int{10, 1000, 1_000_000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			var s ListState
			s.ScrollToBottom()
			benchmarkFrames(b, func(*mouseTest) Element {
				return List(&s, rows, benchmarkRow).SizeFull()
			})
		})
	}
}

func benchmarkFrames(b *testing.B, render func(*mouseTest) Element) {
	m := newMouseTest(render)
	b.ReportAllocs()
	for b.Loop() {
		m.draw()
	}
}

// BenchmarkSpans draws 100 texts, each in one style or in five.
func BenchmarkSpans(b *testing.B) {
	for name, row := range map[string]func() Element{
		"plain": func() Element { return Text("func main() {}") },
		"mixed": func() Element {
			return Spans(Span("func").TextColor(RGB(0xff0000)), Span(" "), Span("main").FontWeight(Bold), Span("()"), Span(" {}").Italic())
		},
	} {
		b.Run(name, func(b *testing.B) {
			benchmarkFrames(b, func(*mouseTest) Element {
				list := Div()
				for range 100 {
					list.Child(row())
				}
				return list
			})
		})
	}
}
