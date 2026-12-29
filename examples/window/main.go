// Command window opens an empty window and exits when it is closed.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type empty struct{}

func (*empty) Render(*gui.Window, *gui.Context[empty]) gui.Element {
	return gui.Div()
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "go-pui"}, func(*gui.Context[empty]) *empty {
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
