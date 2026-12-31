// Command dialogs asks for files and folders with the dialogs of the system, asks
// a question, opens a web page, shows a file in the file manager, and asks for
// attention.
package main

import (
	"log"
	"strings"
	"time"

	"github.com/gosuda/go-pui/gui"
)

type page struct {
	result string
}

func button(label string, click func(w *gui.Window, cx *gui.App)) gui.Element {
	return gui.Div().ID(label).Px(gui.Px(16)).Py(gui.Px(8)).Rounded(8).
		Bg(gui.RGB(0x2563eb)).TextColor(gui.RGB(0xffffff)).Cursor(gui.CursorPointingHand).
		Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x3b82f6)) }).
		OnClick(func(_ gui.ClickEvent, w *gui.Window, cx *gui.App) { click(w, cx) }).
		Child(gui.Text(label))
}

func (p *page) Render(_ *gui.Window, cx *gui.Context[page]) gui.Element {
	this := cx.Entity()
	show := func(cx *gui.App, err error, paths ...string) {
		this.Update(cx, func(p *page, cx *gui.Context[page]) {
			p.result = strings.Join(paths, "\n")
			if err != nil {
				p.result = err.Error()
			} else if p.result == "" {
				p.result = "Canceled"
			}
			cx.Notify()
		})
	}
	open := func(options gui.OpenFilesOptions) func(*gui.Window, *gui.App) {
		return func(w *gui.Window, _ *gui.App) {
			w.OpenFiles(options, func(paths []string, err error, cx *gui.App) { show(cx, err, paths...) })
		}
	}
	buttons := gui.Div().Flex().FlexWrap().Gap(gui.Px(12)).
		Child(button("Open files", open(gui.OpenFilesOptions{Multiple: true}))).
		Child(button("Open a folder", open(gui.OpenFilesOptions{Folders: true}))).
		Child(button("Save", func(w *gui.Window, _ *gui.App) {
			w.SaveFile(gui.SaveFileOptions{Name: "notes.txt"}, func(path string, err error, cx *gui.App) {
				if err == nil && path != "" {
					w.SetDocumentPath(path)
					w.SetEdited(false)
				}
				show(cx, err, path)
			})
		})).
		Child(button("Mark as edited", func(w *gui.Window, _ *gui.App) { w.SetEdited(true) })).
		Child(button("Ask", func(w *gui.Window, _ *gui.App) {
			answers := []gui.PromptButton{{Label: "Save"}, {Label: "Don't save"}, {Label: "Cancel", Cancel: true}}
			w.Prompt(gui.PromptOptions{
				Level:   gui.PromptWarning,
				Message: "Save the changes?",
				Detail:  "They are lost otherwise.",
				Buttons: answers,
			}, func(button int, cx *gui.App) {
				if button >= 0 { // the window is still open
					show(cx, nil, answers[button].Label)
				}
			})
		})).
		Child(button("Open the website", func(_ *gui.Window, cx *gui.App) {
			if err := cx.OpenURL("https://github.com/gosuda/go-pui"); err != nil {
				show(cx, err)
			}
		})).
		Child(button("Show a file", func(w *gui.Window, _ *gui.App) {
			w.OpenFiles(gui.OpenFilesOptions{}, func(paths []string, err error, cx *gui.App) {
				if err == nil && len(paths) > 0 {
					err = cx.RevealFile(paths[0])
				}
				show(cx, err, paths...)
			})
		})).
		Child(button("Ask for attention in 3 s", func(w *gui.Window, cx *gui.App) {
			time.AfterFunc(3*time.Second, func() { cx.Dispatch(w.RequestAttention) })
		}))
	return gui.Div().Flex().FlexCol().SizeFull().Gap(gui.Px(16)).P(gui.Px(24)).Bg(gui.RGB(0xf9fafb)).
		Child(buttons).
		Child(gui.Text(p.result))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Dialogs", Size: gui.Size{Width: 600, Height: 320}},
			func(*gui.Context[page]) *page { return &page{result: "Choose something"} })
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
