// Command window opens an empty window and exits when it is closed.
package main

import (
	"log"

	gpui "github.com/gosuda/go-pui"
)

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := cx.OpenWindow(gpui.WindowOptions{Title: "go-pui"})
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
