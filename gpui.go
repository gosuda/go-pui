// Package gpui is a Go port of GPUI, Zed's GPU-accelerated UI framework.
//
// It currently opens native windows on macOS, lays out Div elements in them with
// flexbox and block layout, and draws text, rectangles, borders and shadows.
// Elements respond to the mouse and the keyboard, and text can be edited with
// input methods. State lives in entities, and views turn it into elements. Call
// Run from the main goroutine, and use everything else only from callbacks that
// Run invokes. App.Dispatch is the exception.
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
type App struct {
	native  *macos.App
	updates int      // nested update calls
	effects []func() // run when the outermost update ends
	drawing *Window  // the window being rendered
	stopped bool     // a listener stopped the current event
}

// Run starts the application, calls start once it has launched, and blocks
// until App.Quit. If start fails, Run stops and returns its error. Run can be
// called once per process.
func Run(start func(cx *App) error) error {
	return macos.Run(func(native *macos.App) error {
		cx := &App{native: native}
		var err error
		cx.update(func() { err = start(cx) })
		return err
	})
}

// Quit stops the event loop, which makes Run return. Closing the last window
// does not quit on its own.
func (cx *App) Quit() { cx.native.Quit() }

// Dispatch queues fn to run on the main thread and returns at once. It is the
// only method that other goroutines may call: use it to bring their results
// back before touching entities.
func (cx *App) Dispatch(fn func()) {
	cx.native.Dispatch(func() { cx.update(fn) })
}

// WindowOptions configures a new window.
type WindowOptions struct {
	Title string
	// Size is the size of the content area. The zero value means 800 by 600.
	Size Size
}

// Window is an open window.
type Window struct {
	app      *App
	native   *macos.Window
	onClose  func()
	accessed map[*entityState]struct{} // used by the last frame
	closed   bool
	mouse    mouseState
	keys     keyState
	lines    lineCache

	prevented bool // a listener prevented the default of the current event
}

// OpenWindow opens a centered window, brings it to the front and shows the view
// that build returns. The view fills the window if its root element uses
// SizeFull. It is released when the window closes.
func OpenWindow[T any, V Renderer[T]](cx AppContext, options WindowOptions, build func(cx *Context[T]) *T) (*Window, error) {
	app := cx.app()
	if options.Size == (Size{}) {
		options.Size = Size{Width: 800, Height: 600}
	}
	native, err := app.native.OpenWindow(options.Title, float64(options.Size.Width), float64(options.Size.Height))
	if err != nil {
		return nil, err
	}
	w := &Window{app: app, native: native}
	root := app.New(build)
	native.OnClose(func() {
		app.update(func() {
			w.untrack(w.accessed)
			w.closed = true
			if w.onClose != nil {
				w.onClose()
			}
			root.Release(app)
		})
	})
	content := View[T, V](root)
	native.OnDraw(func(s *scene.Scene, width, height, scale float64) {
		app.update(func() {
			c := newCanvas(s, Size{Width: Pixels(width), Height: Pixels(height)}, float32(scale), app.native.Text())
			w.track(func() { w.drawFrame(c, content) })
		})
	})
	native.OnMouse(func(e macos.MouseEvent) {
		app.update(func() { w.handleMouse(e) })
	})
	native.OnKey(func(e macos.KeyEvent) (handled bool) {
		app.update(func() { handled = w.handleKey(e) })
		return handled
	})
	return w, nil
}

// OnClose sets the function called when the user or Close closes the window.
func (w *Window) OnClose(fn func()) { w.onClose = fn }

// Close closes the window. Closing a closed window does nothing.
func (w *Window) Close() { w.native.Close() }

// Refresh requests a new frame. Requests before the next frame are combined.
func (w *Window) Refresh() { w.native.Refresh() }
