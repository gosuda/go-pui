// Package gpui is a Go port of GPUI, Zed's GPU-accelerated UI framework.
//
// It currently opens native windows on macOS, lays out Div elements in them with
// flexbox and block layout, and draws text, rectangles, borders and shadows.
// Call Run from the main goroutine, and use App, Window and Canvas only from
// callbacks that Run invokes.
package gpui

import (
	"github.com/gosuda/go-pui/internal/macos"
	"github.com/gosuda/go-pui/internal/scene"
)

// Pixels is a length in logical pixels, independent of display scale.
type Pixels float32

// Px returns v as Pixels.
func Px(v float32) Pixels { return Pixels(v) }

// Size is a width and height.
type Size struct{ Width, Height Pixels }

// App is the running application.
type App struct{ native *macos.App }

// Run starts the application, calls start once it has launched, and blocks
// until App.Quit. If start fails, Run stops and returns its error. Run can be
// called once per process.
func Run(start func(cx *App) error) error {
	return macos.Run(func(native *macos.App) error {
		return start(&App{native: native})
	})
}

// Quit stops the event loop, which makes Run return. Closing the last window
// does not quit on its own.
func (cx *App) Quit() { cx.native.Quit() }

// WindowOptions configures a new window.
type WindowOptions struct {
	Title string
	// Size is the size of the content area. The zero value means 800 by 600.
	Size Size
}

// Window is an open window.
type Window struct {
	app    *macos.App
	native *macos.Window
}

// OpenWindow opens a centered window and brings it to the front.
func (cx *App) OpenWindow(options WindowOptions) (*Window, error) {
	if options.Size == (Size{}) {
		options.Size = Size{Width: 800, Height: 600}
	}
	native, err := cx.native.OpenWindow(options.Title, float64(options.Size.Width), float64(options.Size.Height))
	if err != nil {
		return nil, err
	}
	return &Window{app: cx.native, native: native}, nil
}

// OnClose sets the function called when the user or Close closes the window.
func (w *Window) OnClose(fn func()) { w.native.OnClose(fn) }

// Close closes the window. Closing a closed window does nothing.
func (w *Window) Close() { w.native.Close() }

// OnDraw sets the function that draws the window's content and requests a
// frame. It runs again whenever the window needs a new frame, such as after a
// resize. The window is cleared to black first.
func (w *Window) OnDraw(fn func(c *Canvas)) {
	w.native.OnDraw(func(s *scene.Scene, width, height, scale float64) {
		fn(newCanvas(s, Size{Width: Pixels(width), Height: Pixels(height)}, float32(scale), w.app.Text()))
	})
}

// OnRender sets the function that builds the window's content and requests a
// frame. It replaces OnDraw. The element it returns is laid out in the whole
// window; use SizeFull to fill it.
func (w *Window) OnRender(fn func() Element) {
	w.OnDraw(func(c *Canvas) { c.paintElement(fn()) })
}

// Refresh requests a new frame. Requests before the next frame are combined.
func (w *Window) Refresh() { w.native.Refresh() }
