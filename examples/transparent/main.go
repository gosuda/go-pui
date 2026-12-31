// Command transparent shows a round window with a soft shadow. Drag it to move
// it, and click the button to close it.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type badge struct{}

func (b *badge) Render(w *gui.Window, cx *gui.Context[badge]) gui.Element {
	return gui.Div().Flex().SizeFull().ItemsCenter().JustifyCenter().TextColor(gui.RGB(0xffffff)).
		Child(gui.Div().Flex().FlexCol().ItemsCenter().JustifyCenter().Gap(gui.Px(16)).
			Size(gui.Px(240)).Rounded(120).Bg(gui.RGBA(0x7c3aedcc)).MoveWindow().
			Shadow(gui.BoxShadow{Color: gui.RGBA(0x00000080), Offset: gui.Point{Y: 6}, BlurRadius: 24}).
			Child(gui.Text("See-through")).
			Child(gui.Div().ID("close").Px(gui.Px(16)).Py(gui.Px(8)).Rounded(8).
				Bg(gui.RGB(0x111827)).Cursor(gui.CursorPointingHand).
				OnClick(cx.Listener(func(_ *badge, _ gui.ClickEvent, w *gui.Window, _ *gui.Context[badge]) { w.Close() })).
				Child(gui.Text("Close"))))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{
			Title:        "Transparent",
			Size:         gui.Size{Width: 400, Height: 400},
			HideTitleBar: true,
			Transparent:  true,
		}, func(*gui.Context[badge]) *badge { return &badge{} })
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
