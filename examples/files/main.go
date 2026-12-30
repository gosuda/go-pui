// Command files lists the files that are dropped on its window. Drag a row to
// another app, such as Finder, to copy the file there.
package main

import (
	"log"
	"path/filepath"

	"github.com/gosuda/go-pui/gui"
)

type fileList struct {
	files gui.FilePaths
}

// row is the path of a file dragged from the list. It is not a FilePaths, so the
// list does not take it back.
type row string

func (l *fileList) Render(_ *gui.Window, cx *gui.Context[fileList]) gui.Element {
	box := gui.Div().ID("files").Flex().FlexCol().Gap(gui.Px(4)).SizeFull().P(gui.Px(16)).OverflowYScroll().
		Rounded(12).Border(gui.Px(2)).BorderDashed().BorderColor(gui.RGB(0xd1d5db)).Bg(gui.RGB(0xffffff)).
		DragOver(func(d *gui.DivElement, _ gui.FilePaths) { d.BorderColor(gui.RGB(0x3b82f6)).Bg(gui.RGB(0xeff6ff)) }).
		OnDrop(cx.Listener(func(l *fileList, files gui.FilePaths, _ *gui.Window, cx *gui.Context[fileList]) {
			l.files = append(l.files, files...)
			cx.Notify()
		}))
	if len(l.files) == 0 {
		box.Child(gui.Text("Drop files here"))
	}
	for _, file := range l.files {
		box.Child(gui.Div().ID(file).FlexNone().Child(gui.Text(file)).
			OnDrag(row(file), func(r row) gui.Element {
				return gui.Div().P(gui.Px(6)).Rounded(6).Bg(gui.RGB(0xdbeafe)).Child(gui.Text(filepath.Base(string(r))))
			}).
			DragFiles(func(r row) gui.FilePaths { return gui.FilePaths{string(r)} }))
	}
	return gui.Div().SizeFull().P(gui.Px(16)).Bg(gui.RGB(0xf3f4f6)).Child(box)
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Files", Size: gui.Size{Width: 520, Height: 320}},
			func(*gui.Context[fileList]) *fileList { return &fileList{} })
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
