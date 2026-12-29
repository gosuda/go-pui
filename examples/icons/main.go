// Command icons shows SVG icons in several sizes and colors.
package main

import (
	"fmt"
	"log"

	"github.com/gosuda/go-pui/gui"
)

func icon(body string) *gui.SVG {
	s, err := gui.NewSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + body + `</svg>`))
	if err != nil {
		log.Fatal(err)
	}
	return s
}

type icons struct {
	shapes []*gui.SVG
	flag   *gui.Image
}

func (v *icons) Render(*gui.Window, *gui.Context[icons]) gui.Element {
	column := gui.Div().Flex().FlexCol().Gap(gui.Px(16)).SizeFull().JustifyCenter().ItemsCenter().
		Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xd1d5db))
	for _, size := range []float32{16, 32, 64} {
		row := gui.Div().Flex().ItemsCenter().Gap(gui.Px(24))
		for i, shape := range v.shapes {
			row.Child(gui.Icon(shape).ID(fmt.Sprint(i)).Size(gui.Px(size)).
				Hover(func(d *gui.DivElement) { d.TextColor(gui.RGB(0xfbbf24)) }))
		}
		column.Child(row)
	}
	return column.Child(gui.Img(v.flag).W(gui.Px(96)))
}

func main() {
	v := &icons{shapes: []*gui.SVG{
		icon(`<path d="M4 12h16M12 4v16" stroke="#000" stroke-width="3" stroke-linecap="round"/>`),
		icon(`<circle cx="10" cy="10" r="6" fill="none" stroke="#000" stroke-width="2"/><path d="M15 15l6 6" stroke="#000" stroke-width="2"/>`),
		icon(`<path fill-rule="evenodd" d="M2 2h20v20H2zM8 8h8v8H8z"/>`),
	}}
	// An SVG in its own colors is an image.
	flag, err := gui.NewSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 3 2">
		<path fill="#2563eb" d="M0 0h1v2H0z"/><path fill="#fff" d="M1 0h1v2H1z"/><path fill="#dc2626" d="M2 0h1v2H2z"/></svg>`))
	if err != nil {
		log.Fatal(err)
	}
	if v.flag, err = flag.Image(192, 128); err != nil {
		log.Fatal(err)
	}
	err = gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Icons", Size: gui.Size{Width: 480, Height: 360}},
			func(*gui.Context[icons]) *icons { return v })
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
