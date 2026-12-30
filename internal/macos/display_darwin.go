package macos

import (
	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

// Displays returns the connected screens, the primary one first.
func (a *App) Displays() []platform.Display {
	screens := class("NSScreen").Send(sel("screens"))
	displays := make([]platform.Display, objc.Send[int](screens, sel("count")))
	for i := range displays {
		s := screens.Send(sel("objectAtIndex:"), i)
		displays[i] = platform.Display{
			Name:    objc.Send[string](s.Send(sel("localizedName")), sel("UTF8String")),
			Bounds:  flip(objc.Send[rect](s, sel("frame"))),
			Work:    flip(objc.Send[rect](s, sel("visibleFrame"))),
			Scale:   objc.Send[float64](s, sel("backingScaleFactor")),
			Primary: i == 0,
		}
	}
	return displays
}

// primaryHeight is the height of the screen at whose bottom left corner the
// coordinates of AppKit start.
func primaryHeight() float64 {
	screen := class("NSScreen").Send(sel("screens")).Send(sel("firstObject"))
	if screen == 0 {
		return 0
	}
	return objc.Send[rect](screen, sel("frame")).Size.Height
}

// flip converts an area from AppKit, where Y grows up.
func flip(r rect) platform.Rect {
	return platform.Rect{
		X: r.Origin.X, Y: primaryHeight() - r.Origin.Y - r.Size.Height, Width: r.Size.Width, Height: r.Size.Height,
	}
}

// contentRect returns the content area in screen coordinates.
func (w *Window) contentRect() platform.Rect {
	return flip(objc.Send[rect](w.native, sel("contentRectForFrameRect:"), objc.Send[rect](w.native, sel("frame"))))
}

// moveTo puts the top left corner of the content area at a position on the screen.
func (w *Window) moveTo(x, y float64) {
	content := w.contentRect()
	frame := flip(objc.Send[rect](w.native, sel("frame")))
	top := frame.Y - content.Y + y
	w.native.Send(sel("setFrameTopLeftPoint:"), point{x + frame.X - content.X, primaryHeight() - top})
}

// keepNormal remembers the content area if the window is neither maximized nor
// in full screen.
func (w *Window) keepNormal() {
	if !w.IsMaximized() && !w.IsFullscreen() {
		w.normal = w.contentRect()
	}
}

func windowShouldZoom(_ objc.ID, _ objc.SEL, native objc.ID, _ rect) bool {
	if w := current.windows[native]; w != nil {
		w.keepNormal()
	}
	return true
}

// Placement returns the position, size and state, or the last ones once the
// window has closed.
func (w *Window) Placement() platform.Placement {
	if w.native == 0 {
		return w.last
	}
	if !w.full.changing {
		w.keepNormal()
	}
	n, full := w.normal, w.IsFullscreen()
	return platform.Placement{
		X: n.X, Y: n.Y, Width: n.Width, Height: n.Height, Maximized: !full && w.IsMaximized(), Fullscreen: full,
	}
}
