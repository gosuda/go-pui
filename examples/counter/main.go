// Command counter shows an entity that a goroutine updates and two views observe.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/gosuda/go-pui/gpui"
)

type counter struct{ count int }

// milestone is emitted at every fifth count.
type milestone struct{ count int }

func (c *counter) increment(cx *gpui.Context[counter]) {
	c.count++
	if c.count%5 == 0 {
		cx.Emit(milestone{c.count})
	}
	cx.Notify()
}

func (c *counter) Render(*gpui.Window, *gpui.Context[counter]) gpui.Element {
	return gpui.Div().P(gpui.Px(16)).Rounded(8).Bg(gpui.RGB(0x3b82f6)).
		Text3xl().Child(gpui.Text(fmt.Sprint(c.count)))
}

type dashboard struct {
	counter gpui.Entity[counter]
	last    int
}

func newDashboard(cx *gpui.Context[dashboard]) *dashboard {
	c := cx.New(func(*gpui.Context[counter]) *counter { return &counter{} })
	cx.Subscribe(c, func(d *dashboard, _ gpui.Entity[counter], m milestone, cx *gpui.Context[dashboard]) {
		d.last = m.count
		cx.Notify()
	})

	ctx, cancel := context.WithCancel(context.Background())
	cx.OnRelease(func(*dashboard, *gpui.App) { cancel() })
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

func (d *dashboard) Render(*gpui.Window, *gpui.Context[dashboard]) gpui.Element {
	return gpui.Div().Flex().FlexCol().Gap(gpui.Px(12)).SizeFull().JustifyCenter().ItemsCenter().
		Bg(gpui.RGB(0x1f2937)).TextColor(gpui.RGB(0xffffff)).
		Child(gpui.View(d.counter)).
		Child(gpui.Text(fmt.Sprintf("Last milestone: %d", d.last)))
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{Title: "Counter", Size: gpui.Size{Width: 320, Height: 240}}, newDashboard)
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
