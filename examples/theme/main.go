// Command theme shows two windows that share a theme. It follows the dark mode of
// the system, and a click in either of them switches both.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type theme struct {
	name             string
	background, text gui.Color
}

var (
	light = theme{"Light", gui.RGB(0xf9fafb), gui.RGB(0x111827)}
	dark  = theme{"Dark", gui.RGB(0x111827), gui.RGB(0xf9fafb)}
)

func systemTheme(cx *gui.App) theme {
	if cx.DarkMode() {
		return dark
	}
	return light
}

type page struct{}

func (*page) Render(_ *gui.Window, cx *gui.Context[page]) gui.Element {
	t := cx.Global[theme]()
	return gui.Div().Flex().SizeFull().JustifyCenter().ItemsCenter().
		Bg(t.background).TextColor(t.text).
		OnClick(func(_ gui.ClickEvent, _ *gui.Window, cx *gui.App) {
			cx.UpdateGlobal(func(t *theme) {
				if *t == light {
					*t = dark
				} else {
					*t = light
				}
			})
		}).
		Child(gui.Text(t.name + " theme. Click to switch."))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		cx.SetGlobal(systemTheme(cx))
		cx.OnDarkModeChange(func(_ bool, cx *gui.App) { cx.SetGlobal(systemTheme(cx)) })
		open := 0
		for _, title := range []string{"Theme 1", "Theme 2"} {
			w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: title, Size: gui.Size{Width: 320, Height: 200}},
				func(*gui.Context[page]) *page { return &page{} })
			if err != nil {
				return err
			}
			open++
			w.OnClose(func() {
				if open--; open == 0 {
					cx.Quit()
				}
			})
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
