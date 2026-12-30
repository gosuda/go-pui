package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/macos"
)

func (m *mouseTest) gesture(e macos.MouseEvent) {
	e.X, e.Y, e.Button = 10, 10, -1
	m.w.app.update(func() { m.w.handleMouse(e) })
}

func TestPinch(t *testing.T) {
	stop := false
	m := newMouseTest(func(m *mouseTest) Element {
		listen := func(name string) func(PinchEvent, *Window, *App) {
			return func(e PinchEvent, _ *Window, cx *App) {
				m.log = append(m.log, fmt.Sprint(name, e.Position, e.Delta, e.Phase, e.Modifiers.Shift))
				if stop {
					cx.StopPropagation()
				}
			}
		}
		return Div().Size(Px(100)).OnPinch(listen("outer")).
			Child(Div().Size(Px(50)).OnPinch(listen("inner"))).
			Child(Div().Size(Px(50)).OnPinch(listen("beside")))
	})
	m.gesture(macos.MouseEvent{Kind: macos.MousePinch, Phase: macos.PhaseStarted})
	stop = true
	m.gesture(macos.MouseEvent{Kind: macos.MousePinch, Zoom: -0.25, Modifiers: macos.Modifiers{Shift: true}})
	m.gesture(macos.MouseEvent{Kind: macos.MousePinch, Phase: macos.PhaseEnded})
	expectLog(t, m.log,
		fmt.Sprint("inner", Point{10, 10}, 0, GestureStarted, false),
		fmt.Sprint("outer", Point{10, 10}, 0, GestureStarted, false),
		fmt.Sprint("inner", Point{10, 10}, -0.25, GestureMoved, true),
		fmt.Sprint("inner", Point{10, 10}, 0, GestureEnded, false))
}

func TestScrollPhases(t *testing.T) {
	var h ScrollHandle
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().Size(Px(100)).OverflowYScroll().TrackScroll(&h).Child(square(300)).
			OnScrollWheel(func(e ScrollWheelEvent, _ *Window, _ *App) {
				m.log = append(m.log, fmt.Sprint(e.Phase, e.Delta.Y))
			})
	})
	m.gesture(macos.MouseEvent{Kind: macos.MouseScroll, Phase: macos.PhaseStarted})
	m.gesture(macos.MouseEvent{Kind: macos.MouseScroll, ScrollY: 7})
	m.gesture(macos.MouseEvent{Kind: macos.MouseScroll, Phase: macos.PhaseEnded})
	expectOffset(t, "after the scroll", &h, 0, 7)
	expectLog(t, m.log, fmt.Sprint(GestureStarted, 0), fmt.Sprint(GestureMoved, 7), fmt.Sprint(GestureEnded, 0))
}
