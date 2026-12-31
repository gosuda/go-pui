package platform

// Rect is an area in screen coordinates: Y grows down from the top of the
// primary display.
type Rect struct{ X, Y, Width, Height float64 }

// Display is a screen.
type Display struct {
	Name         string
	Bounds, Work Rect // Work leaves out the menu bar, Dock and taskbar
	Scale        float64
	Primary      bool
}

// WindowOptions describes a new window.
type WindowOptions struct {
	Title string
	Placement
	Center       bool // instead of the position in Placement
	HideTitleBar bool // the content area fills the window
	Transparent  bool // where the content does not cover it
}

// Placement is where a window is and how it is shown. X and Y are the top left
// corner of the content area in screen coordinates, and the size is in points.
// Both are those of the window when it is neither maximized nor in full screen.
type Placement struct {
	X, Y, Width, Height   float64
	Maximized, Fullscreen bool
}
