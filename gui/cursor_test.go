package gui

import (
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

func TestCursor(t *testing.T) {
	covered := false
	m := newMouseTest(func(*mouseTest) Element {
		root := Div().Size(Px(100)).
			Child(Div().Size(Px(50)).Cursor(CursorPointingHand).
				Child(Div().Size(Px(20)).Cursor(CursorArrow)).
				Child(Div().Size(Px(20)).OnClick(func(ClickEvent, *Window, *App) {}))).
			Child(Div().Size(Px(20)).Hover(func(d *DivElement) { d.Cursor(CursorText) }))
		if covered {
			root.Child(Div().Absolute().Top(Px(0)).Left(Px(0)).Size(Px(100)).Occlude())
		}
		return root
	})
	expect := func(name string, want CursorStyle) {
		t.Helper()
		if got := CursorStyle(m.w.native.Cursor()); got != want {
			t.Errorf("%s: cursor = %d, want %d", name, got, want)
		}
	}
	m.move(45, 45)
	expect("element", CursorPointingHand)
	m.move(10, 10)
	expect("child that sets the arrow", CursorArrow)
	m.move(10, 30)
	expect("child without a cursor", CursorPointingHand)
	m.move(90, 90)
	expect("outside the elements", CursorArrow)
	m.move(10, 60)
	m.draw()
	expect("hover style", CursorText)

	m.move(45, 45)
	covered = true
	m.draw()
	expect("covered under a still pointer", CursorArrow)
	covered = false
	m.draw()
	expect("uncovered", CursorPointingHand)
	m.send(platform.MouseExit, 45, 45, -1)
	expect("outside the window", CursorArrow)
}
