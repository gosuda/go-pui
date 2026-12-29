// Command shapes draws rectangles, borders and shadows.
package main

import (
	"log"

	gpui "github.com/gosuda/go-pui"
)

type shapes struct{}

func (*shapes) Render(*gpui.Window, *gpui.Context[shapes]) gpui.Element {
	return gpui.PaintFunc(draw)
}

func draw(c *gpui.Canvas, bounds gpui.Bounds) {
	size := bounds.Size
	c.PaintQuad(gpui.Quad{Bounds: gpui.Bounds{Size: size}, Background: gpui.RGB(0xf3f4f6)})

	card := gpui.Bounds{
		Origin: gpui.Point{X: 40, Y: 40},
		Size:   gpui.Size{Width: size.Width - 80, Height: size.Height - 80},
	}
	radii := gpui.AllCorners(16)
	c.PaintShadow(card, radii, gpui.BoxShadow{Color: gpui.RGBA(0x00000040), Offset: gpui.Point{Y: 8}, BlurRadius: 12})
	c.PaintQuad(gpui.Quad{
		Bounds:       card,
		Background:   gpui.RGB(0xffffff),
		CornerRadii:  radii,
		BorderWidths: gpui.AllEdges(1),
		BorderColor:  gpui.RGB(0xd1d5db),
	})

	for i, color := range []uint32{0xef4444, 0x22c55e, 0x3b82f6, 0xeab308} {
		c.PaintQuad(gpui.Quad{
			Bounds: gpui.Bounds{
				Origin: gpui.Point{X: 72 + gpui.Pixels(i)*96, Y: 72},
				Size:   gpui.Size{Width: 72, Height: 72},
			},
			Background:   gpui.RGB(color),
			CornerRadii:  gpui.AllCorners(gpui.Pixels(i) * 12),
			BorderWidths: gpui.AllEdges(gpui.Pixels(i) * 2),
			BorderColor:  gpui.RGBA(0x00000060),
		})
	}
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{Title: "Shapes", Size: gpui.Size{Width: 520, Height: 320}}, func(*gpui.Context[shapes]) *shapes {
			return &shapes{}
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
