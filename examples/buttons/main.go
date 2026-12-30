// Command buttons changes a number with buttons that react to the mouse.
package main

import (
	"fmt"
	"log"

	"github.com/gosuda/go-pui/gui"
)

type stepper struct{ value int }

func (s *stepper) button(cx *gui.Context[stepper], label, name string, step int) gui.Element {
	return gui.Div().ID(label).Flex().JustifyCenter().ItemsCenter().Size(gui.Px(48)).
		Rounded(8).Bg(gui.RGB(0x2563eb)).Cursor(gui.CursorPointingHand).
		Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x3b82f6)) }).
		Active(func(d *gui.DivElement) { d.Bg(gui.RGB(0x1e40af)) }).
		OnClick(cx.Listener(func(s *stepper, _ gui.ClickEvent, _ *gui.Window, cx *gui.Context[stepper]) {
			s.value += step
			cx.Notify()
		})).
		Accessible(gui.Accessibility{Label: name}). // screen readers may not read "-"
		Child(gui.Text(label))
}

func (s *stepper) Render(_ *gui.Window, cx *gui.Context[stepper]) gui.Element {
	return gui.Div().Flex().Gap(gui.Px(16)).SizeFull().JustifyCenter().ItemsCenter().
		Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).TextXl().
		Child(s.button(cx, "-", "Decrease", -1)).
		Child(gui.Div().Flex().JustifyCenter().W(gui.Px(64)).Child(gui.Text(fmt.Sprint(s.value)))).
		Child(s.button(cx, "+", "Increase", 1))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Buttons", Size: gui.Size{Width: 320, Height: 200}},
			func(*gui.Context[stepper]) *stepper { return &stepper{} })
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
