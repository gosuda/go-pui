// Command menu opens a dropdown menu from a button, and a context menu where the
// right mouse button is pressed.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type menus struct {
	dropdown bool
	context  *gui.Point // nil if closed
	chosen   string
}

func (m *menus) close(cx *gui.Context[menus]) {
	m.dropdown, m.context = false, nil
	cx.Notify()
}

func (m *menus) menu(cx *gui.Context[menus], items ...string) *gui.DivElement {
	menu := gui.Div().Occlude().W(gui.Px(160)).P(gui.Px(4)).Rounded(8).Bg(gui.RGB(0xffffff)).
		Border(1).BorderColor(gui.RGB(0xd1d5db)).
		OnMouseDownOut(cx.Listener(func(m *menus, _ gui.MouseDownEvent, _ *gui.Window, cx *gui.Context[menus]) {
			m.close(cx)
			cx.StopPropagation() // so that the button does not open it again
		}))
	for _, item := range items {
		menu.Child(gui.Div().P(gui.Px(6)).Rounded(4).
			Hover(func(d *gui.DivElement) { d.Bg(gui.RGB(0xdbeafe)) }).
			OnClick(cx.Listener(func(m *menus, _ gui.ClickEvent, _ *gui.Window, cx *gui.Context[menus]) {
				m.chosen = item
				m.close(cx)
			})).
			Child(gui.Text(item)))
	}
	return menu
}

func (m *menus) Render(_ *gui.Window, cx *gui.Context[menus]) gui.Element {
	button := gui.Div().P(gui.Px(8)).Rounded(8).Bg(gui.RGB(0xe5e7eb)).
		OnClick(cx.Listener(func(m *menus, _ gui.ClickEvent, _ *gui.Window, cx *gui.Context[menus]) {
			m.dropdown = true
			cx.Notify()
		})).
		Child(gui.Text("File"))
	if m.dropdown {
		button.Child(gui.Deferred(gui.Anchored(m.menu(cx, "New", "Open", "Save")).
			Attach(gui.BottomLeft).Offset(gui.Point{Y: 4}).WindowMargin(8)))
	}
	root := gui.Div().Flex().FlexCol().ItemsStart().SizeFull().Gap(gui.Px(12)).P(gui.Px(16)).Bg(gui.RGB(0xf9fafb)).
		OnMouseDown(gui.RightButton, cx.Listener(func(m *menus, e gui.MouseDownEvent, _ *gui.Window, cx *gui.Context[menus]) {
			m.context = &e.Position
			cx.Notify()
		})).
		Child(button).
		Child(gui.Text("Right-click anywhere. Chosen: " + m.chosen))
	if m.context != nil {
		root.Child(gui.Deferred(gui.Anchored(m.menu(cx, "Cut", "Copy", "Paste")).Position(*m.context).WindowMargin(8)))
	}
	return root
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Menus", Size: gui.Size{Width: 420, Height: 280}},
			func(*gui.Context[menus]) *menus { return &menus{chosen: "nothing"} })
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
