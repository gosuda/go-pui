// Command scroll shows a list of 100,000 rows with buttons that jump to its
// ends.
package main

import (
	"fmt"
	"log"

	"github.com/gosuda/go-pui/gui"
)

type list struct{ scroll gui.ScrollHandle }

func (l *list) button(cx *gui.Context[list], label string, jump func()) gui.Element {
	return gui.Div().ID(label).Px(gui.Px(12)).Py(gui.Px(6)).Rounded(6).Bg(gui.RGB(0x2563eb)).
		Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x3b82f6)) }).
		OnClick(cx.Listener(func(_ *list, _ gui.ClickEvent, _ *gui.Window, cx *gui.Context[list]) {
			jump()
			cx.Notify()
		})).
		Child(gui.Text(label))
}

func (l *list) Render(_ *gui.Window, cx *gui.Context[list]) gui.Element {
	rows := gui.UniformList(100_000, func(i int) gui.Element {
		return gui.Div().Px(gui.Px(12)).Py(gui.Px(6)).
			Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x374151)) }).
			Child(gui.Text(fmt.Sprintf("Row %d", i+1)))
	}).Flex1().MinH(gui.Px(0)).TrackScroll(&l.scroll).Scrollbar(gui.RGBA(0xffffff80))
	return gui.Div().Flex().FlexCol().SizeFull().Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).
		Child(gui.Div().Flex().Gap(gui.Px(8)).P(gui.Px(12)).
			Child(l.button(cx, "Top", func() { l.scroll.ScrollTo(gui.Point{}) })).
			Child(l.button(cx, "Row 50000", func() { l.scroll.ScrollToItem(49_999) })).
			Child(l.button(cx, "Bottom", l.scroll.ScrollToBottom))).
		Child(rows)
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Scroll", Size: gui.Size{Width: 360, Height: 480}},
			func(*gui.Context[list]) *list { return &list{} })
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
