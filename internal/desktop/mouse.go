//go:build linux || windows

package desktop

import (
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

// linesPerTick is how far a step of the mouse wheel scrolls.
const linesPerTick = 3

// buttons are the numbers in package platform of SDL's buttons, which count from 1.
var buttons = [...]int{1: 0, 2: 2, 3: 1, 4: 3, 5: 4}

// OnMouse sets the function that receives the window's mouse events.
func (w *Window) OnMouse(fn func(platform.MouseEvent)) { w.onMouse = fn }

// toPoints converts a position that SDL reports.
func (w *Window) toPoints(x, y float32) (float64, float64) {
	density, err := w.native.PixelDensity()
	if err != nil || density <= 0 {
		density = 1
	}
	ratio := float64(density / w.scale())
	return float64(x) * ratio, float64(y) * ratio
}

func (w *Window) sendMouse(e platform.MouseEvent, x, y float32) {
	if w.onMouse == nil || w.app.drag != nil {
		return
	}
	e.X, e.Y = w.toPoints(x, y)
	e.Modifiers = newModifiers(sdl.GetModState())
	w.onMouse(e)
}

func (w *Window) mouseMoved(e *sdl.MouseMotionEvent) {
	w.sendMouse(platform.MouseEvent{Kind: platform.MouseMove, Button: pressedButton(e.State)}, e.X, e.Y)
}

// pressedButton returns the button that a drag uses, or -1.
func pressedButton(state sdl.MouseButtonFlags) int {
	for _, button := range []int{1, 3, 2, 4, 5} {
		if state&(1<<(button-1)) != 0 {
			return buttons[button]
		}
	}
	return -1
}

func (w *Window) mouseButton(e *sdl.MouseButtonEvent) {
	if e.Button == 0 || int(e.Button) >= len(buttons) {
		return
	}
	kind := platform.MouseUp
	if e.Down {
		kind = platform.MouseDown
		w.endComposition()
	}
	if e.Button == 1 {
		w.leftButton(e.Down)
	}
	w.sendMouse(platform.MouseEvent{Kind: kind, Button: buttons[e.Button], Clicks: int(e.Clicks)}, e.X, e.Y)
}

func (w *Window) mouseWheel(e *sdl.MouseWheelEvent) {
	w.sendMouse(platform.MouseEvent{
		Kind: platform.MouseScroll, Button: -1, Lines: true,
		// SDL counts up as positive.
		ScrollX: float64(e.X) * linesPerTick, ScrollY: -float64(e.Y) * linesPerTick,
	}, e.MouseX, e.MouseY)
}

func (w *Window) mouseLeft() {
	_, x, y := sdl.GetMouseState()
	w.sendMouse(platform.MouseEvent{Kind: platform.MouseExit, Button: -1}, x, y)
}

func pinchEvent(e *sdl.Event) *sdl.PinchFingerEvent {
	return (*sdl.PinchFingerEvent)(unsafe.Pointer(e))
}

func (w *Window) pinch(kind sdl.EventType, scale float32) {
	e := w.pinched.next(kind, scale)
	_, x, y := sdl.GetMouseState()
	w.sendMouse(e, x, y)
}

// pinchScale is the size since the start of a pinch gesture.
type pinchScale float64

// next returns the change since the last event. On Linux, SDL reports the scale
// since the start of the gesture, although its documentation says otherwise.
func (p *pinchScale) next(kind sdl.EventType, scale float32) platform.MouseEvent {
	e := platform.MouseEvent{Kind: platform.MousePinch, Button: -1}
	switch kind {
	case sdl.EVENT_PINCH_BEGIN:
		e.Phase, *p = platform.PhaseStarted, 1
	case sdl.EVENT_PINCH_END:
		e.Phase = platform.PhaseEnded
	default:
		if scale > 0 && *p > 0 {
			e.Zoom = float64(scale)/float64(*p) - 1
			*p = pinchScale(scale)
		}
	}
	return e
}
