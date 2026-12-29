// Command drag moves cards between columns, and resizes the first column.
package main

import (
	"log"
	"slices"

	"github.com/gosuda/go-pui/gui"
)

type card string

// divider is dragged to resize the first column.
type divider struct{}

type board struct {
	columns [2][]card
	width   gui.Pixels // of the first column
}

func cardBox(c card) *gui.DivElement {
	return gui.Div().P(gui.Px(12)).Rounded(8).Bg(gui.RGB(0xffffff)).Child(gui.Text(string(c)))
}

func (b *board) column(cx *gui.Context[board], i int) *gui.DivElement {
	column := gui.Div().Flex().FlexCol().Gap(gui.Px(8)).P(gui.Px(12)).Rounded(12).Bg(gui.RGB(0xe5e7eb)).
		CanDrop(func(c card) bool { return !slices.Contains(b.columns[i], c) }).
		DragOver(func(d *gui.DivElement, _ card) { d.Bg(gui.RGB(0xbfdbfe)) }).
		OnDrop(cx.Listener(func(b *board, c card, _ *gui.Window, cx *gui.Context[board]) {
			other := &b.columns[1-i]
			*other = slices.DeleteFunc(*other, func(o card) bool { return o == c })
			b.columns[i] = append(b.columns[i], c)
			cx.Notify()
		}))
	for _, c := range b.columns[i] {
		column.Child(cardBox(c).ID(string(c)).
			Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0xf3f4f6)) }).
			OnDrag(c, func(c card) gui.Element { return cardBox(c).Opacity(0.8) }))
	}
	return column
}

func (b *board) Render(_ *gui.Window, cx *gui.Context[board]) gui.Element {
	return gui.Div().Flex().SizeFull().P(gui.Px(16)).Bg(gui.RGB(0xf9fafb)).
		OnDragMove(cx.Listener(func(b *board, e gui.DragMoveEvent[divider], _ *gui.Window, cx *gui.Context[board]) {
			b.width = min(max(e.Position.X-e.Bounds.Origin.X-20, 120), 360)
			cx.Notify()
		})).
		Child(b.column(cx, 0).W(gui.Px(float32(b.width))).FlexNone()).
		Child(gui.Div().W(gui.Px(8)).FlexNone().Cursor(gui.CursorResizeLeftRight).OnDrag(divider{}, nil)).
		Child(b.column(cx, 1).Flex1())
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Drag and drop", Size: gui.Size{Width: 520, Height: 320}},
			func(*gui.Context[board]) *board {
				return &board{columns: [2][]card{{"Write", "Review", "Test"}, {"Release"}}, width: 240}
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
