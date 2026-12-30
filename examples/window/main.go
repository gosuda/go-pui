// Command window changes the size and state of its window with buttons, and
// opens it where it was the last time.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/gosuda/go-pui/gui"
)

type controls struct{ renamed int }

func (c *controls) button(cx *gui.Context[controls], label string, click func(c *controls, w *gui.Window)) gui.Element {
	return gui.Div().ID(label).Px(gui.Px(16)).Py(gui.Px(8)).Rounded(8).
		Bg(gui.RGB(0x2563eb)).Cursor(gui.CursorPointingHand).
		Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x3b82f6)) }).
		OnClick(cx.Listener(func(c *controls, _ gui.ClickEvent, w *gui.Window, _ *gui.Context[controls]) { click(c, w) })).
		Child(gui.Text(label))
}

func (c *controls) Render(w *gui.Window, cx *gui.Context[controls]) gui.Element {
	return gui.Div().Flex().FlexWrap().Gap(gui.Px(12)).P(gui.Px(24)).SizeFull().
		JustifyCenter().ItemsCenter().ContentCenter().
		Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).
		Child(c.button(cx, "Rename", func(c *controls, w *gui.Window) {
			c.renamed++
			w.SetTitle(fmt.Sprint("Window ", c.renamed))
		})).
		Child(c.button(cx, "480 x 360", func(_ *controls, w *gui.Window) { w.SetSize(gui.Size{Width: 480, Height: 360}) })).
		Child(c.button(cx, "Minimize", func(_ *controls, w *gui.Window) { w.Minimize() })).
		Child(c.button(cx, state(w.IsMaximized(), "Restore", "Maximize"), func(_ *controls, w *gui.Window) {
			w.SetMaximized(!w.IsMaximized())
		})).
		Child(c.button(cx, state(w.IsFullscreen(), "Leave full screen", "Full screen"), func(_ *controls, w *gui.Window) {
			w.SetFullscreen(!w.IsFullscreen())
		}))
}

func state(on bool, yes, no string) string {
	if on {
		return yes
	}
	return no
}

func stateFile() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "go-pui-example", "window.json"), err
}

// load returns the state that save stored, or nil the first time.
func load() (*gui.WindowState, error) {
	file, err := stateFile()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	state := &gui.WindowState{}
	return state, json.Unmarshal(data, state)
}

func save(state gui.WindowState) error {
	file, err := stateFile()
	if err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

func main() {
	saved, err := load()
	if err != nil {
		log.Print("open the window in the middle: ", err)
		saved = nil
	}
	err = gui.Run(func(cx *gui.App) error {
		options := gui.WindowOptions{
			Title:   "Window",
			Size:    gui.Size{Width: 640, Height: 400},
			MinSize: gui.Size{Width: 360, Height: 240},
			Restore: saved,
		}
		w, err := gui.OpenWindow(cx, options, func(*gui.Context[controls]) *controls { return &controls{} })
		if err != nil {
			return err
		}
		w.OnClose(func() {
			if err := save(w.State()); err != nil {
				log.Print("save the window: ", err)
			}
			cx.Quit()
		})
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
