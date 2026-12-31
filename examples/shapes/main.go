// Command shapes draws rectangles, borders, shadows and gradients.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type shapes struct{}

func (*shapes) Render(*gui.Window, *gui.Context[shapes]) gui.Element {
	return gui.PaintFunc(draw)
}

func draw(c *gui.Canvas, bounds gui.Bounds) {
	size := bounds.Size
	c.PaintQuad(gui.Quad{Bounds: gui.Bounds{Size: size}, Background: gui.RGB(0xf3f4f6)})

	card := gui.Bounds{
		Origin: gui.Point{X: 40, Y: 40},
		Size:   gui.Size{Width: size.Width - 80, Height: size.Height - 80},
	}
	radii := gui.AllCorners(16)
	c.PaintShadow(card, radii, gui.BoxShadow{Color: gui.RGBA(0x00000040), Offset: gui.Point{Y: 8}, BlurRadius: 12})
	c.PaintQuad(gui.Quad{
		Bounds:       card,
		Background:   gui.RGB(0xffffff),
		CornerRadii:  radii,
		BorderWidths: gui.AllEdges(1),
		BorderColor:  gui.RGB(0xd1d5db),
	})

	for i, color := range []uint32{0xef4444, 0x22c55e, 0x3b82f6, 0xeab308} {
		c.PaintQuad(gui.Quad{
			Bounds: gui.Bounds{
				Origin: gui.Point{X: 72 + gui.Pixels(i)*96, Y: 72},
				Size:   gui.Size{Width: 72, Height: 72},
			},
			Background:   gui.RGB(color),
			CornerRadii:  gui.AllCorners(gui.Pixels(i) * 12),
			BorderWidths: gui.AllEdges(gui.Pixels(i) * 2),
			BorderColor:  gui.RGBA(0x00000060),
		})
	}

	// The same colors, mixed in sRGB and in Oklab.
	for i, oklab := range []bool{false, true} {
		c.PaintGradient(gui.Bounds{
			Origin: gui.Point{X: 72, Y: 168 + gui.Pixels(i)*40},
			Size:   gui.Size{Width: 360, Height: 32},
		}, gui.AllCorners(8), gui.LinearGradient{
			Angle: 90,
			From:  gui.ColorStop{Color: gui.RGB(0x2563eb), Position: 0},
			To:    gui.ColorStop{Color: gui.RGB(0xfacc15), Position: 1},
			Oklab: oklab,
		})
	}

	well := gui.Bounds{Origin: gui.Point{X: 72, Y: 248}, Size: gui.Size{Width: 360, Height: 32}}
	c.PaintQuad(gui.Quad{Bounds: well, Background: gui.RGB(0xe5e7eb), CornerRadii: gui.AllCorners(8)})
	c.PaintShadow(well, gui.AllCorners(8), gui.BoxShadow{Color: gui.RGBA(0x00000060), Offset: gui.Point{Y: 2}, BlurRadius: 3, Inset: true})
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Shapes", Size: gui.Size{Width: 520, Height: 352}}, func(*gui.Context[shapes]) *shapes {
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
