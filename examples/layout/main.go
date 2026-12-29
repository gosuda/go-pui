// Command layout arranges boxes that follow the size of the window.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gpui"
)

type boxes struct{}

func (*boxes) Render(*gpui.Window, *gpui.Context[boxes]) gpui.Element {
	swatches := gpui.Div().Flex().FlexWrap().Gap(gpui.Px(12))
	for _, color := range []uint32{0xef4444, 0xf97316, 0xeab308, 0x22c55e, 0x3b82f6, 0x8b5cf6} {
		swatches.Child(gpui.Div().Size(gpui.Px(56)).Rounded(12).Bg(gpui.RGB(color)))
	}
	border := gpui.RGB(0xd1d5db)
	sidebar := gpui.Div().Flex().FlexCol().Gap(gpui.Px(8)).W(gpui.Px(140)).P(gpui.Px(12)).
		Bg(gpui.RGB(0xf9fafb)).BorderR(1).BorderColor(border)
	for range 4 {
		sidebar.Child(gpui.Div().H(gpui.Px(24)).Rounded(6).Bg(gpui.RGB(0xe5e7eb)))
	}
	card := gpui.Div().Flex().SizeFull().OverflowHidden().
		Bg(gpui.RGB(0xffffff)).Border(1).BorderColor(border).
		Child(sidebar).
		Child(gpui.Div().Flex1().P(gpui.Px(20)).Child(swatches))
	return gpui.Div().SizeFull().P(gpui.Px(32)).Bg(gpui.RGB(0xf3f4f6)).
		Child(gpui.Div().SizeFull().
			Shadow(gpui.BoxShadow{Color: gpui.RGBA(0x00000040), Offset: gpui.Point{Y: 8}, BlurRadius: 12}).
			Child(card))
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{Title: "Layout", Size: gpui.Size{Width: 560, Height: 360}}, func(*gpui.Context[boxes]) *boxes {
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
