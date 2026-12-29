package gpui

import (
	"fmt"
	"testing"
)

// BenchmarkFrame builds, lays out and paints a list in which each row has three
// elements and two texts. It leaves out Core Text and the GPU.
func BenchmarkFrame(b *testing.B) {
	for _, rows := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			m := newMouseTest(func(m *mouseTest) Element {
				list := Div().Flex().FlexCol().SizeFull()
				for range rows {
					list.Child(Div().Flex().ItemsCenter().Gap(Px(8)).P(Px(4)).
						Hover(func(d *DivElement) { d.Bg(RGB(0x333333)) }).
						Child(Div().Size(Px(16)).Rounded(4).Bg(RGB(0x3366ff))).
						Child(Div().Flex().FlexCol().Child(Text("title")).Child(Text("some detail"))))
				}
				return list
			})
			b.ReportAllocs()
			for b.Loop() {
				m.draw()
			}
		})
	}
}
