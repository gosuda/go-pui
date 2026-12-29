// Command counter shows an entity that a goroutine updates and two views observe.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/gosuda/go-pui/gui"
)

type counter struct{ count int }

// milestone is emitted at every fifth count.
type milestone struct{ count int }

func (c *counter) increment(cx *gui.Context[counter]) {
	c.count++
	if c.count%5 == 0 {
		cx.Emit(milestone{c.count})
	}
	cx.Notify()
}

func (c *counter) Render(*gui.Window, *gui.Context[counter]) gui.Element {
	return gui.Div().P(gui.Px(16)).Rounded(8).Bg(gui.RGB(0x3b82f6)).
		Text3xl().Child(gui.Text(fmt.Sprint(c.count)))
}

type dashboard struct {
	counter gui.Entity[counter]
	last    int
}

func newDashboard(cx *gui.Context[dashboard]) *dashboard {
	c := cx.New(func(*gui.Context[counter]) *counter { return &counter{} })
	cx.Subscribe(c, func(d *dashboard, _ gui.Entity[counter], m milestone, cx *gui.Context[dashboard]) {
		d.last = m.count
		cx.Notify()
	})

	ctx, cancel := context.WithCancel(context.Background())
	cx.OnRelease(func(*dashboard, *gui.App) { cancel() })
	app := cx.App
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				app.Dispatch(func() { c.Update(app, (*counter).increment) })
			}
		}
	}()
	return &dashboard{counter: c}
}

func (d *dashboard) Render(*gui.Window, *gui.Context[dashboard]) gui.Element {
	return gui.Div().Flex().FlexCol().Gap(gui.Px(12)).SizeFull().JustifyCenter().ItemsCenter().
		Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).
		Child(gui.View(d.counter)).
		Child(gui.Text(fmt.Sprintf("Last milestone: %d", d.last)))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Counter", Size: gui.Size{Width: 320, Height: 240}}, newDashboard)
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
