package gui

import "testing"

func TestMovesWindow(t *testing.T) {
	menu := false
	focus := (&App{}).FocusHandle()
	m := newMouseTest(func(*mouseTest) Element {
		bar := Div().Flex().W(Px(100)).H(Px(20)).MoveWindow().
			Child(Div().W(Px(10)).H(Px(20)).OnClick(func(ClickEvent, *Window, *App) {})).
			Child(Div().W(Px(10)).H(Px(20)).Hover(func(d *DivElement) { d.Bg(RGB(0xffffff)) })).
			Child(Div().W(Px(10)).H(Px(20)).Occlude()).
			Child(Div().W(Px(10)).H(Px(20)).OnMouseDown(LeftButton, func(MouseDownEvent, *Window, *App) {})).
			Child(Div().W(Px(10)).H(Px(20)).OnDrag(1, nil)).
			Child(Div().W(Px(10)).H(Px(20)).TrackFocus(focus))
		if menu {
			bar.OnMouseDownOut(func(MouseDownEvent, *Window, *App) {})
		}
		return Div().SizeFull().Child(bar)
	})
	for _, test := range []struct {
		name string
		at   Point
		want bool
	}{
		{"button", Point{5, 10}, false},
		{"element that only has a hover style", Point{15, 10}, true},
		{"element that covers the bar", Point{25, 10}, false},
		{"element that handles presses", Point{35, 10}, false},
		{"element that can be dragged", Point{45, 10}, false},
		{"element that can have the focus", Point{55, 10}, false},
		{"bar", Point{80, 10}, true},
		{"below the bar", Point{80, 30}, false},
	} {
		if got := m.w.movesWindow(test.at); got != test.want {
			t.Errorf("%s: moves the window = %v", test.name, got)
		}
	}
	menu = true
	m.draw()
	if m.w.movesWindow(Point{80, 10}) {
		t.Error("the press moves the window instead of closing the menu")
	}
}
