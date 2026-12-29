// Command buttons changes a number with buttons that react to the mouse.
package main

import (
	"fmt"
	"log"

	"github.com/gosuda/go-pui/gpui"
)

type stepper struct{ value int }

func (s *stepper) button(cx *gpui.Context[stepper], label string, step int) gpui.Element {
	return gpui.Div().ID(label).Flex().JustifyCenter().ItemsCenter().Size(gpui.Px(48)).
		Rounded(8).Bg(gpui.RGB(0x2563eb)).
		Hover(func(d *gpui.DivElement) { d.Bg(gpui.RGB(0x3b82f6)) }).
		Active(func(d *gpui.DivElement) { d.Bg(gpui.RGB(0x1e40af)) }).
		OnClick(cx.Listener(func(s *stepper, _ gpui.ClickEvent, _ *gpui.Window, cx *gpui.Context[stepper]) {
			s.value += step
			cx.Notify()
		})).
		Child(gpui.Text(label))
}

func (s *stepper) Render(_ *gpui.Window, cx *gpui.Context[stepper]) gpui.Element {
	return gpui.Div().Flex().Gap(gpui.Px(16)).SizeFull().JustifyCenter().ItemsCenter().
		Bg(gpui.RGB(0x1f2937)).TextColor(gpui.RGB(0xffffff)).TextXl().
		Child(s.button(cx, "-", -1)).
		Child(gpui.Div().Flex().JustifyCenter().W(gpui.Px(64)).Child(gpui.Text(fmt.Sprint(s.value)))).
		Child(s.button(cx, "+", 1))
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{Title: "Buttons", Size: gpui.Size{Width: 320, Height: 200}},
			func(*gpui.Context[stepper]) *stepper { return &stepper{} })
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
