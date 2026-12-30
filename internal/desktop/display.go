//go:build linux || windows

package desktop

import (
	"log/slog"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

// Displays returns the connected screens.
func (a *App) Displays() []platform.Display {
	ids, err := sdl.GetDisplays()
	if err != nil {
		slog.Error("go-pui: list the screens", "error", err)
		return nil
	}
	primary := sdl.GetPrimaryDisplay()
	var displays []platform.Display
	for _, id := range ids {
		bounds, err := id.Bounds()
		if err != nil { // it was just disconnected
			continue
		}
		work, err := id.UsableBounds()
		if err != nil {
			work = bounds
		}
		scale, err := id.ContentScale()
		if err != nil || scale <= 0 {
			scale = 1
		}
		name, _ := id.Name()
		displays = append(displays, platform.Display{
			Name: name, Bounds: toRect(bounds), Work: toRect(work), Scale: float64(scale), Primary: id == primary,
		})
	}
	return displays
}

func toRect(r *sdl.Rect) platform.Rect {
	return platform.Rect{X: float64(r.X), Y: float64(r.Y), Width: float64(r.W), Height: float64(r.H)}
}

// keepNormal remembers the position and size if the window is neither
// maximized, minimized nor in full screen.
func (w *Window) keepNormal() {
	if w.native == nil || w.has(sdl.WINDOW_MAXIMIZED|sdl.WINDOW_FULLSCREEN|sdl.WINDOW_MINIMIZED) {
		return
	}
	x, y, err := w.native.Position()
	if err != nil {
		return
	}
	width, height, err := w.native.SizeInPixels()
	if err != nil {
		return
	}
	scale := float64(w.scale())
	w.normal = platform.Placement{X: float64(x), Y: float64(y), Width: float64(width) / scale, Height: float64(height) / scale}
}

// Placement returns the position, size and state, or the last ones once the
// window has closed.
func (w *Window) Placement() platform.Placement {
	if w.native == nil {
		return w.last
	}
	w.keepNormal()
	p := w.normal
	p.Fullscreen = w.IsFullscreen()
	p.Maximized = !p.Fullscreen && w.IsMaximized()
	return p
}
