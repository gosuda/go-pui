// Command images shows the ways an image fits into a box. It takes the path of
// a PNG, JPEG or GIF file, and draws its own image without one.
package main

import (
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"

	"github.com/gosuda/go-pui/gui"
)

type gallery struct{ image *gui.Image }

func (g *gallery) Render(*gui.Window, *gui.Context[gallery]) gui.Element {
	row := gui.Div().Flex().Gap(gui.Px(16)).SizeFull().JustifyCenter().ItemsCenter().Bg(gui.RGB(0xf3f4f6))
	for _, fit := range []struct {
		name string
		fit  gui.ObjectFit
	}{{"Contain", gui.FitContain}, {"Cover", gui.FitCover}, {"Fill", gui.FitFill}, {"Scale down", gui.FitScaleDown}, {"None", gui.FitNone}} {
		row.Child(gui.Div().Flex().FlexCol().ItemsCenter().Gap(gui.Px(8)).
			Child(gui.Img(g.image).ObjectFit(fit.fit).Size(gui.Px(120)).Rounded(16).Bg(gui.RGB(0xd1d5db))).
			Child(gui.Text(fit.name)))
	}
	return row
}

func load() (image.Image, error) {
	if len(os.Args) > 1 {
		file, err := os.Open(os.Args[1])
		if err != nil {
			return nil, err
		}
		defer file.Close()
		m, _, err := image.Decode(file)
		return m, err
	}
	m := image.NewNRGBA(image.Rect(0, 0, 240, 135))
	for y := range 135 {
		for x := range 240 {
			c := color.NRGBA{uint8(x), uint8(y), 180, 255}
			if dx, dy := x-120, y-67; dx*dx+dy*dy < 40*40 {
				c = color.NRGBA{255, 220, 90, 255}
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m, nil
}

func main() {
	m, err := load()
	if err != nil {
		log.Fatal(err)
	}
	err = gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Images", Size: gui.Size{Width: 760, Height: 240}},
			func(*gui.Context[gallery]) *gallery { return &gallery{gui.NewImage(m)} })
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
