// Command paths draws a chart, curves between boxes and the styles of lines.
package main

import (
	"log"
	"math"

	"github.com/gosuda/go-pui/gui"
)

var (
	background = gui.RGB(0x111827)
	panel      = gui.RGB(0x1f2937)
	muted      = gui.RGB(0x6b7280)
	blue       = gui.RGB(0x60a5fa)
	green      = gui.RGB(0x34d399)
	orange     = gui.RGB(0xfb923c)
)

type page struct{}

func (*page) Render(*gui.Window, *gui.Context[page]) gui.Element {
	return gui.Div().Flex().FlexCol().Gap(gui.Px(16)).P(gui.Px(16)).SizeFull().Bg(background).TextColor(gui.RGB(0xf9fafb)).Children(
		drawing("Chart", paintChart),
		drawing("Connections", paintConnections),
		drawing("Lines", paintLines),
	)
}

func drawing(title string, paint gui.PaintFunc) gui.Element {
	return gui.Div().Flex().FlexCol().Flex1().Gap(gui.Px(8)).Children(
		gui.Text(title),
		gui.Div().Flex1().Bg(panel).OverflowHidden().Child(paint),
	)
}

func paintChart(c *gui.Canvas, bounds gui.Bounds) {
	const points = 120
	var line, area gui.Path
	area.MoveTo(gui.Point{Y: bounds.Size.Height})
	for i := range points + 1 {
		x := float64(i) / points
		y := 0.5 - 0.25*math.Sin(9*x) - 0.12*math.Sin(31*x)
		to := gui.Point{X: bounds.Size.Width * gui.Pixels(x), Y: bounds.Size.Height * gui.Pixels(y)}
		if i == 0 {
			line.MoveTo(to)
		} else {
			line.LineTo(to)
		}
		area.LineTo(to)
	}
	area.LineTo(gui.Point{X: bounds.Size.Width, Y: bounds.Size.Height})
	fill := blue
	fill.A = 0.2
	c.FillPath(&area, bounds.Origin, fill)
	c.StrokePath(&line, bounds.Origin, gui.Stroke{Width: 2, Join: gui.RoundJoin}, blue)
}

func paintConnections(c *gui.Canvas, bounds gui.Bounds) {
	const width, height = 90, 24
	from := gui.Point{X: 24, Y: (bounds.Size.Height - height) / 2}
	box := func(at gui.Point, color gui.Color) {
		at.X += bounds.Origin.X
		at.Y += bounds.Origin.Y
		c.PaintQuad(gui.Quad{Bounds: gui.Bounds{Origin: at, Size: gui.Size{Width: width, Height: height}}, Background: color,
			CornerRadii: gui.Corners{TopLeft: 6, TopRight: 6, BottomRight: 6, BottomLeft: 6}})
	}
	for i, color := range []gui.Color{blue, green, orange} {
		to := gui.Point{X: bounds.Size.Width - width - 24, Y: (bounds.Size.Height - height) * gui.Pixels(i+1) / 4}
		start, end := gui.Point{X: from.X + width, Y: from.Y + height/2}, gui.Point{X: to.X, Y: to.Y + height/2}
		middle := (start.X + end.X) / 2
		var curve gui.Path
		curve.MoveTo(start)
		curve.CubicTo(gui.Point{X: middle, Y: start.Y}, gui.Point{X: middle, Y: end.Y}, end)
		c.StrokePath(&curve, bounds.Origin, gui.Stroke{Width: 2}, color)
		box(to, color)
	}
	box(from, muted)
}

func paintLines(c *gui.Canvas, bounds gui.Bounds) {
	for i, stroke := range []gui.Stroke{
		{Width: 10},
		{Width: 10, Cap: gui.RoundCap, Join: gui.RoundJoin},
		{Width: 10, Cap: gui.SquareCap, Join: gui.BevelJoin},
		{Width: 3, Dash: []gui.Pixels{9, 6}},
		{Width: 4, Cap: gui.RoundCap, Dash: []gui.Pixels{0.01, 8}},
	} {
		step := bounds.Size.Width / 5
		var corner gui.Path
		corner.MoveTo(gui.Point{X: step * 0.2, Y: bounds.Size.Height * 0.75})
		corner.LineTo(gui.Point{X: step * 0.5, Y: bounds.Size.Height * 0.25})
		corner.LineTo(gui.Point{X: step * 0.8, Y: bounds.Size.Height * 0.75})
		c.StrokePath(&corner, gui.Point{X: bounds.Origin.X + step*gui.Pixels(i), Y: bounds.Origin.Y}, stroke, orange)
	}
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Paths", Size: gui.Size{Width: 640, Height: 560}},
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
