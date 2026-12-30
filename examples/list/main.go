// Command list shows messages of different lengths. Older ones can be added
// above without moving the visible ones.
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/gosuda/go-pui/gui"
)

type messages struct {
	list        gui.ListState
	first, last int // the numbers of the messages shown
}

func (m *messages) button(cx *gui.Context[messages], label string, act func()) gui.Element {
	return gui.Div().ID(label).Px(gui.Px(12)).Py(gui.Px(6)).Rounded(6).Bg(gui.RGB(0x2563eb)).
		Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0x3b82f6)) }).
		OnClick(cx.Listener(func(_ *messages, _ gui.ClickEvent, _ *gui.Window, cx *gui.Context[messages]) {
			act()
			cx.Notify()
		})).
		Child(gui.Text(label))
}

func (m *messages) Render(_ *gui.Window, cx *gui.Context[messages]) gui.Element {
	rows := gui.List(&m.list, m.last-m.first+1, func(i int) gui.Element {
		n := m.first + i
		words := strings.Repeat("some more words ", (n%7+7)%7*3)
		return gui.Div().Px(gui.Px(12)).Py(gui.Px(4)).
			Child(gui.Div().P(gui.Px(8)).Rounded(8).Bg(gui.RGB(0x374151)).
				Child(gui.Text(fmt.Sprintf("Message %d %s", n, words))))
	}).Flex1().MinH(gui.Px(0))
	return gui.Div().Flex().FlexCol().SizeFull().Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).
		Child(gui.Div().Flex().Gap(gui.Px(8)).P(gui.Px(12)).
			Child(m.button(cx, "Add 10 above", func() {
				m.first -= 10
				m.list.Splice(0, 0, 10)
			})).
			Child(m.button(cx, "Add below", func() {
				m.last++
				m.list.ScrollToBottom()
			}))).
		Child(rows)
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "List", Size: gui.Size{Width: 360, Height: 480}},
			func(*gui.Context[messages]) *messages {
				m := &messages{first: 1, last: 10_000}
				m.list.ScrollToBottom()
				return m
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
