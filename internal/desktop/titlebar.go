//go:build linux || windows

package desktop

import (
	"math"

	"github.com/Zyko0/go-sdl3/sdl"
)

const (
	resizeEdge   = 5  // points at the edge of a window without a title bar that resize it
	resizeCorner = 12 // points along the edge that resize both sides

	doubleClickTime     = 500e6 // nanoseconds
	doubleClickDistance = 4
)

// OnMoveArea sets the function that reports whether a press of the left button
// at a position, in points, moves the window.
func (w *Window) OnMoveArea(fn func(x, y float64) bool) { w.onMoveArea = fn }

// lastHit is what SDL last learned about the position of the mouse.
var lastHit sdl.HitTestResult

// hitTest tells SDL what a press at a position of a window does.
func (a *App) hitTest(native *sdl.Window, at *sdl.Point) sdl.HitTestResult {
	lastHit = a.hitAt(native, at)
	return lastHit
}

func (a *App) hitAt(native *sdl.Window, at *sdl.Point) sdl.HitTestResult {
	id, err := native.ID()
	if err != nil {
		return sdl.HITTEST_NORMAL
	}
	w := a.windows[id]
	if w == nil || w.has(sdl.WINDOW_FULLSCREEN) {
		return sdl.HITTEST_NORMAL
	}
	x, y := w.toPoints(float32(at.X), float32(at.Y))
	if w.has(sdl.WINDOW_BORDERLESS) && !w.has(sdl.WINDOW_MAXIMIZED) {
		if width, height, err := native.SizeInPixels(); err == nil {
			scale := float64(w.scale())
			if edge := edgeAt(x, y, float64(width)/scale, float64(height)/scale); edge != sdl.HITTEST_NORMAL {
				return edge
			}
		}
	}
	if w.onMoveArea != nil && w.onMoveArea(x, y) {
		return sdl.HITTEST_DRAGGABLE
	}
	return sdl.HITTEST_NORMAL
}

// edgeAt returns which sides of a window a press resizes.
func edgeAt(x, y, width, height float64) sdl.HitTestResult {
	if min(x, y, width-x, height-y) >= resizeEdge {
		return sdl.HITTEST_NORMAL
	}
	left, right := x < resizeCorner, width-x <= resizeCorner
	top, bottom := y < resizeCorner, height-y <= resizeCorner
	switch {
	case top && left:
		return sdl.HITTEST_RESIZE_TOPLEFT
	case top && right:
		return sdl.HITTEST_RESIZE_TOPRIGHT
	case bottom && left:
		return sdl.HITTEST_RESIZE_BOTTOMLEFT
	case bottom && right:
		return sdl.HITTEST_RESIZE_BOTTOMRIGHT
	case top:
		return sdl.HITTEST_RESIZE_TOP
	case bottom:
		return sdl.HITTEST_RESIZE_BOTTOM
	case left:
		return sdl.HITTEST_RESIZE_LEFT
	default:
		return sdl.HITTEST_RESIZE_RIGHT
	}
}

// press is a press of the left button that SDL did not report as one.
type press struct {
	time uint64 // in nanoseconds, or zero
	x, y float32
}

// again records a press and reports whether it is the second one of a double click.
func (p *press) again(next press) bool {
	double := p.time != 0 && next.time-p.time <= doubleClickTime &&
		math.Abs(float64(next.x-p.x)) <= doubleClickDistance && math.Abs(float64(next.y-p.y)) <= doubleClickDistance
	*p = next
	if double {
		p.time = 0
	}
	return double
}

// titlePressed maximizes or restores the window at a double click on the area
// that moves it. Windows does that itself, and sends the event for every
// movement of the mouse. On Wayland, SDL does not report the press.
func (w *Window) titlePressed(time uint64) {
	if sdl.GetCurrentVideoDriver() != "x11" {
		return
	}
	_, x, y := sdl.GetMouseState()
	if px, py := w.toPoints(x, y); w.onMoveArea == nil || !w.onMoveArea(px, py) {
		return
	}
	// The window may have moved with the mouse.
	_, x, y = sdl.GetGlobalMouseState()
	if w.titlePress.again(press{time, x, y}) {
		w.SetMaximized(!w.IsMaximized())
	}
}
