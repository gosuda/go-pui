// Command layout arranges boxes that follow the size of the window.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type boxes struct{}

func (*boxes) Render(*gui.Window, *gui.Context[boxes]) gui.Element {
	swatches := gui.Div().Flex().FlexWrap().Gap(gui.Px(12))
	for _, color := range []uint32{0xef4444, 0xf97316, 0xeab308, 0x22c55e, 0x3b82f6, 0x8b5cf6} {
		swatches.Child(gui.Div().Size(gui.Px(56)).Rounded(12).Bg(gui.RGB(color)))
	}
	border := gui.RGB(0xd1d5db)
	sidebar := gui.Div().Flex().FlexCol().Gap(gui.Px(8)).W(gui.Px(140)).P(gui.Px(12)).
		Bg(gui.RGB(0xf9fafb)).BorderR(1).BorderColor(border)
	for range 4 {
		sidebar.Child(gui.Div().H(gui.Px(24)).Rounded(6).Bg(gui.RGB(0xe5e7eb)))
	}
	card := gui.Div().Flex().SizeFull().OverflowHidden().
		Bg(gui.RGB(0xffffff)).Border(1).BorderColor(border).
		Child(sidebar).
		Child(gui.Div().Flex1().P(gui.Px(20)).Child(swatches))
	return gui.Div().SizeFull().P(gui.Px(32)).Bg(gui.RGB(0xf3f4f6)).
		Child(gui.Div().SizeFull().
			Shadow(gui.BoxShadow{Color: gui.RGBA(0x00000040), Offset: gui.Point{Y: 8}, BlurRadius: 12}).
			Child(card))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Layout", Size: gui.Size{Width: 560, Height: 360}}, func(*gui.Context[boxes]) *boxes {
			return &boxes{}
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
