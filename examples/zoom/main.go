// Command zoom changes the size of a square with a pinch on the trackpad.
package main

import (
	"fmt"
	"log"

	"github.com/gosuda/go-pui/gui"
)

type zoom struct{ scale float32 }

func (z *zoom) Render(_ *gui.Window, cx *gui.Context[zoom]) gui.Element {
	set := func(scale float32) {
		z.scale = min(max(scale, 0.25), 4)
		cx.Notify()
	}
	return gui.Div().Flex().FlexCol().SizeFull().JustifyCenter().ItemsCenter().Gap(gui.Px(16)).Bg(gui.RGB(0xf3f4f6)).
		OnPinch(func(e gui.PinchEvent, _ *gui.Window, _ *gui.App) { set(z.scale * (1 + e.Delta)) }).
		OnMouseDown(gui.BackButton, func(gui.MouseDownEvent, *gui.Window, *gui.App) { set(1) }).
		Child(gui.Div().Size(gui.Px(100 * z.scale)).Rounded(12).Bg(gui.RGB(0x2563eb))).
		Child(gui.Text(fmt.Sprintf("%.0f%%: pinch to zoom, back button to reset", 100*z.scale)))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Zoom", Size: gui.Size{Width: 560, Height: 520}},
			func(*gui.Context[zoom]) *zoom { return &zoom{1} })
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
