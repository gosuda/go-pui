// Command animation shows a box that slides in and one that pulses. A click
// runs the first animation again.
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/gosuda/go-pui/gui"
)

type page struct{ runs int }

func (p *page) Render(_ *gui.Window, cx *gui.Context[page]) gui.Element {
	slide := gui.Animation{Duration: 600 * time.Millisecond, Easing: gui.EaseOut}
	pulse := gui.Animation{Duration: 2 * time.Second, Repeat: true, Easing: gui.ThereAndBack(gui.EaseInOut)}
	return gui.Div().Flex().FlexCol().Gap(gui.Px(24)).SizeFull().P(gui.Px(24)).
		Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).
		OnClick(cx.Listener(func(p *page, _ gui.ClickEvent, _ *gui.Window, cx *gui.Context[page]) {
			p.runs++
			cx.Notify()
		})).
		Child(gui.Text("Click to slide again.")).
		Child(gui.Animate(fmt.Sprint("slide ", p.runs), slide, func(t float32) gui.Element {
			return gui.Div().Left(gui.Px(240 * t)).Size(gui.Px(60)).Rounded(8).Bg(gui.RGB(0x3b82f6))
		})).
		Child(gui.Animate("pulse", pulse, func(t float32) gui.Element {
			return gui.Div().Size(gui.Px(60)).Rounded(30).Bg(gui.RGB(0xf59e0b)).Opacity(1 - 0.8*t)
		}))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Animation", Size: gui.Size{Width: 360, Height: 260}},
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
