//go:build linux || windows

package desktop

import (
	"log/slog"
	"math"

	"github.com/Zyko0/go-sdl3/sdl"
)

// change logs the error of a change that the system refused.
func (w *Window) change(what string, change func() error) {
	if w.native == nil {
		return
	}
	if err := change(); err != nil {
		slog.Error("go-pui: "+what, "error", err)
	}
}

// toNative converts a size in points to the units of SDL, which are pixels on
// X11 and Windows, whatever the scale of the display is.
func (w *Window) toNative(width, height float64) (int32, int32, error) {
	density, err := w.native.PixelDensity()
	if err != nil {
		return 0, 0, err
	}
	ratio := float64(w.scale() / density)
	return int32(math.Round(width * ratio)), int32(math.Round(height * ratio)), nil
}

// SetTitle changes the title.
func (w *Window) SetTitle(title string) {
	w.change("set the window title", func() error { return w.native.SetTitle(title) })
	w.updateAccessible()
}

// SetEdited does nothing, as only macOS marks windows with unsaved changes.
func (w *Window) SetEdited(bool) {}

// SetDocumentPath does nothing, as only macOS shows the file of a window.
func (w *Window) SetDocumentPath(string) {}

// SetSize changes the size of the content area, in points.
func (w *Window) SetSize(width, height float64) {
	w.change("resize the window", func() error {
		x, y, err := w.toNative(width, height)
		if err != nil {
			return err
		}
		return w.native.SetSize(x, y)
	})
}

// SetMinSize sets the smallest size of the content area, in points.
func (w *Window) SetMinSize(width, height float64) {
	w.minWidth, w.minHeight = width, height
	w.change("limit the window size", func() error {
		x, y, err := w.toNative(width, height)
		if err != nil {
			return err
		}
		return w.native.SetMinimumSize(x, y)
	})
}

// scaleChanged keeps the smallest size in points on a display with another scale.
func (w *Window) scaleChanged() {
	if w.minWidth > 0 || w.minHeight > 0 {
		w.SetMinSize(w.minWidth, w.minHeight)
	}
}

// Minimize hides the window in the taskbar.
func (w *Window) Minimize() {
	w.change("minimize the window", func() error { return w.native.Minimize() })
}

// SetMaximized maximizes the window or restores its size.
func (w *Window) SetMaximized(maximized bool) {
	w.change("maximize the window", func() error {
		if maximized {
			return w.native.Maximize()
		}
		if !w.IsMaximized() { // Restore would also show a minimized window
			return nil
		}
		return w.native.Restore()
	})
}

// IsMaximized reports whether the window is maximized.
func (w *Window) IsMaximized() bool { return w.has(sdl.WINDOW_MAXIMIZED) }

// SetFullscreen starts or ends full screen.
func (w *Window) SetFullscreen(fullscreen bool) {
	w.change("change full screen", func() error { return w.native.SetFullscreen(fullscreen) })
}

// IsFullscreen reports whether the window covers the whole screen.
func (w *Window) IsFullscreen() bool { return w.has(sdl.WINDOW_FULLSCREEN) }

func (w *Window) has(flag sdl.WindowFlags) bool {
	return w.native != nil && w.native.Flags()&flag != 0
}

// IsActive reports whether the window has the keyboard.
func (w *Window) IsActive() bool { return w.has(sdl.WINDOW_INPUT_FOCUS) }

// OnActiveChange sets the function called when the window may have got or lost
// the keyboard.
func (w *Window) OnActiveChange(fn func()) { w.onActive = fn }

func (w *Window) activeChanged() {
	w.focusAccessible()
	if w.onActive != nil {
		w.onActive()
	}
}

// RequestAttention marks the window until it gets the keyboard.
func (w *Window) RequestAttention() {
	if !w.IsActive() {
		w.change("ask for attention", func() error { return w.native.Flash(sdl.FLASH_UNTIL_FOCUSED) })
	}
}

// Activate shows the window if it is minimized and brings it to the front.
func (w *Window) Activate() {
	w.change("activate the window", func() error {
		if w.has(sdl.WINDOW_MINIMIZED) {
			if err := w.native.Restore(); err != nil {
				return err
			}
		}
		return w.native.Raise()
	})
}
