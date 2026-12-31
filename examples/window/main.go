// Command window draws its own title bar, changes the size and state of its
// window with buttons, and opens it where it was the last time.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/gosuda/go-pui/gui"
)

type controls struct {
	title   string
	renamed int
}

// titleBar moves the window and is dimmed while another window has the keyboard.
// macOS shows its own buttons on the left of it.
func (c *controls) titleBar(w *gui.Window, cx *gui.Context[controls]) gui.Element {
	bar := gui.Div().Flex().ItemsCenter().JustifyCenter().Gap(gui.Px(12)).H(gui.Px(36)).Px(gui.Px(12)).
		Bg(gui.RGB(0x111827)).MoveWindow().
		Child(gui.Text(c.title))
	if !w.IsActive() {
		bar.TextColor(gui.RGB(0x9ca3af))
	}
	if runtime.GOOS != "darwin" {
		bar.Child(c.button(cx, "Close", func(_ *controls, w *gui.Window) { w.Close() }))
	}
	return bar
}

func (c *controls) button(cx *gui.Context[controls], label string, click func(c *controls, w *gui.Window)) gui.Element {
	return gui.Div().ID(label).Px(gui.Px(16)).Py(gui.Px(8)).Rounded(8).
		Bg(gui.RGB(0x2563eb)).Cursor(gui.CursorPointingHand).
		Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x3b82f6)) }).
		OnClick(cx.Listener(func(c *controls, _ gui.ClickEvent, w *gui.Window, _ *gui.Context[controls]) { click(c, w) })).
		Child(gui.Text(label))
}

func (c *controls) Render(w *gui.Window, cx *gui.Context[controls]) gui.Element {
	buttons := gui.Div().Flex().FlexWrap().FlexGrow(1).Gap(gui.Px(12)).P(gui.Px(24)).
		JustifyCenter().ItemsCenter().ContentCenter().
		Child(c.button(cx, "Rename", func(c *controls, w *gui.Window) {
			c.renamed++
			c.title = fmt.Sprint("Window ", c.renamed)
			w.SetTitle(c.title)
		})).
		Child(c.button(cx, "480 x 360", func(_ *controls, w *gui.Window) { w.SetSize(gui.Size{Width: 480, Height: 360}) })).
		Child(c.button(cx, "Minimize", func(_ *controls, w *gui.Window) { w.Minimize() })).
		Child(c.button(cx, state(w.IsMaximized(), "Restore", "Maximize"), func(_ *controls, w *gui.Window) {
			w.SetMaximized(!w.IsMaximized())
		})).
		Child(c.button(cx, state(w.IsFullscreen(), "Leave full screen", "Full screen"), func(_ *controls, w *gui.Window) {
			w.SetFullscreen(!w.IsFullscreen())
		}))
	return gui.Div().Flex().FlexCol().SizeFull().Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).
		Child(c.titleBar(w, cx)).
		Child(buttons)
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

			HideTitleBar: true,
		}
		w, err := gui.OpenWindow(cx, options, func(*gui.Context[controls]) *controls { return &controls{title: "Window"} })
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
