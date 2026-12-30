// Command tooltip explains buttons when the pointer rests on them. The tooltip
// of the second one has a button of its own.
package main

import (
	"fmt"
	"log"

	"github.com/gosuda/go-pui/gui"
)

type page struct{ copies int }

func bubble() *gui.DivElement {
	return gui.Div().Flex().FlexCol().Gap(gui.Px(6)).P(gui.Px(8)).Rounded(6).Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xf9fafb))
}

func button(label string) *gui.DivElement {
	return gui.Div().P(gui.Px(8)).Rounded(8).Bg(gui.RGB(0xe5e7eb)).Child(gui.Text(label))
}

func (p *page) Render(_ *gui.Window, cx *gui.Context[page]) gui.Element {
	copyLink := cx.Listener(func(p *page, _ gui.ClickEvent, _ *gui.Window, cx *gui.Context[page]) {
		p.copies++
		cx.WriteClipboard("https://github.com/gosuda/go-pui")
		cx.Notify()
	})
	return gui.Div().Flex().FlexCol().ItemsStart().SizeFull().Gap(gui.Px(12)).P(gui.Px(16)).Bg(gui.RGB(0xf9fafb)).
		Child(button("Save").Tooltip(func(*gui.Window, *gui.App) gui.Element {
			return bubble().Child(gui.Text("Saves the document"))
		})).
		Child(button("Share").HoverableTooltip(func(*gui.Window, *gui.App) gui.Element {
			return bubble().Child(gui.Text("Anyone with the link can read it")).
				Child(gui.Div().P(gui.Px(4)).Rounded(4).Bg(gui.RGB(0x374151)).
					Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x4b5563)) }).
					OnClick(copyLink).Child(gui.Text("Copy link")))
		})).
		Child(gui.Text(fmt.Sprintf("Copied %d times", p.copies)))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Tooltips", Size: gui.Size{Width: 420, Height: 240}},
			func(*gui.Context[page]) *page { return &page{} })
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
