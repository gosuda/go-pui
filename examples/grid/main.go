// Command grid lays out a page with a header, two sidebars and a footer.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type page struct{}

func (*page) Render(*gui.Window, *gui.Context[page]) gui.Element {
	block := func(name string, color uint32) *gui.DivElement {
		return gui.Div().Flex().JustifyCenter().ItemsCenter().Rounded(8).Bg(gui.RGB(color)).Child(gui.Text(name))
	}
	return gui.Div().Grid().GridCols(5).GridRows(5).Gap(gui.Px(8)).SizeFull().P(gui.Px(16)).
		Bg(gui.RGB(0xf3f4f6)).TextColor(gui.RGB(0xffffff)).
		Child(block("Header", 0x374151).ColSpanFull()).
		Child(block("Contents", 0xef4444).RowSpan(3)).
		Child(block("Article", 0x22c55e).ColSpan(3).RowSpan(3)).
		Child(block("Links", 0x3b82f6).RowSpan(3)).
		Child(block("Footer", 0x374151).ColSpanFull())
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Grid", Size: gui.Size{Width: 640, Height: 480}}, func(*gui.Context[page]) *page {
			return &page{}
		})
		if err != nil {
			return err
		}
		w.OnClose(cx.Quit)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
