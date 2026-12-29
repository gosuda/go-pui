// Command window opens an empty window and exits when it is closed.
package main

import (
	"log"

	gpui "github.com/gosuda/go-pui"
)

type empty struct{}

func (*empty) Render(*gpui.Window, *gpui.Context[empty]) gpui.Element {
	return gpui.Div()
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{Title: "go-pui"}, func(*gpui.Context[empty]) *empty {
			return &empty{}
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
