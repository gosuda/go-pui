package gui

import "github.com/gosuda/go-pui/internal/platform"

// Display is a screen. Its areas are in screen coordinates, which start at the
// top left corner of the primary display. They are measured in pixels of the
// device on Windows and X11, and in logical pixels elsewhere.
type Display struct {
	Name   string
	Bounds Bounds
	// WorkArea is the part of Bounds next to the menu bar, Dock and taskbar.
	WorkArea Bounds
	// Scale is the number of device pixels per logical pixel.
	Scale   float32
	Primary bool
}

// Displays returns the screens that are connected.
func (cx *App) Displays() []Display {
	native := cx.native.Displays()
	displays := make([]Display, len(native))
	for i, d := range native {
		displays[i] = Display{
			Name: d.Name, Bounds: screenBounds(d.Bounds), WorkArea: screenBounds(d.Work),
			Scale: float32(d.Scale), Primary: d.Primary,
		}
	}
	return displays
}

func screenBounds(r platform.Rect) Bounds {
	return Bounds{Point{Pixels(r.X), Pixels(r.Y)}, Size{Pixels(r.Width), Pixels(r.Height)}}
}

// WindowState is the position, size and state of a window. An app can save it,
// for example as JSON, and pass it to WindowOptions.Restore the next time.
type WindowState struct {
	// Position is the top left corner of the content area in the coordinates
	// of Display. It is not known on Wayland.
	Position Point
	// Size is the size of the content area. Like Position, it is the one that
	// the window returns to after being maximized or in full screen.
	Size       Size
	Maximized  bool
	Fullscreen bool
}

// State returns the position, size and state of the window. After the window
// has closed, it returns the last ones, so OnClose can save them.
func (w *Window) State() WindowState {
	p := w.native.Placement()
	return WindowState{
		Position: Point{Pixels(p.X), Pixels(p.Y)}, Size: Size{Pixels(p.Width), Pixels(p.Height)},
		Maximized: p.Maximized, Fullscreen: p.Fullscreen,
	}
}

// grabbable is how much of a window must be on a screen to move it from there.
const grabbable = 50

// reachable reports whether the user can see and move a window whose content
// area has its top left corner at p. Its title bar is above that.
func reachable(p Point, size Size, displays []Display) bool {
	for _, d := range displays {
		a := d.WorkArea
		width := size.Width * Pixels(d.Scale) // no less than in screen coordinates
		left, right := max(p.X, a.Origin.X), min(p.X+width, a.Origin.X+a.Size.Width)
		if right-left >= grabbable && p.Y >= a.Origin.Y && p.Y <= a.Origin.Y+a.Size.Height-grabbable {
			return true
		}
	}
	return false
}
