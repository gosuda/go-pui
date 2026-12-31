// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/app.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/app/entity_map.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/platform.rs
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/window.rs

package gui

import (
	"maps"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/system"
)

// WindowOptions configures a new window.
type WindowOptions struct {
	Title string
	// Size is the size of the content area. The zero value means 800 by 600.
	Size Size
	// MinSize is the smallest size of the content area.
	MinSize Size
	// Restore opens the window as Window.State described it, instead of
	// centered and with Size. If no screen shows that position anymore, the
	// window is centered.
	Restore *WindowState
	// HideTitleBar lets the content fill the whole window, so that the app can
	// draw its own title bar. Mark that with DivElement.MoveWindow. macOS still
	// shows its three buttons in the top left corner, except in full screen. On
	// Linux and Windows the app has to draw buttons itself.
	HideTitleBar bool
	// Transparent lets what is behind the window show through where the content
	// does not cover it. It works on macOS, and on X11 if a compositor runs. On
	// Wayland and Windows it has no effect: uncovered parts are black, as in
	// other windows.
	Transparent bool
}

// Window is an open window.
type Window struct {
	app       *App
	native    *system.Window
	dragFiles func(paths []string) bool // native.DragFiles, except in tests
	// nativePrompt is native.Prompt, or nil in tests.
	nativePrompt func(p platform.Prompt, done func(button int)) bool
	prompts      []*prompt // drawn inside the window; only the first one shows
	onClose      func()
	onActive     func(active bool)
	active       bool // what onActive was told last
	canClose     func() bool
	accessed     map[*entityState]struct{} // used by the last frame
	closed       bool
	minSize      Size
	mouse        mouseState
	keys         keyState
	lines        lineCache
	accessible   bool // assistive technology is in use

	animations animations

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
	native, err := app.openNative(options)
	if err != nil {
		return nil, err
	}
	if options.MinSize != (Size{}) {
		native.SetMinSize(float64(options.MinSize.Width), float64(options.MinSize.Height))
	}
	w := &Window{app: app, native: native, dragFiles: native.DragFiles, nativePrompt: native.Prompt, minSize: options.MinSize}
	app.windows[native] = w
	root := app.New(build)
	native.OnClose(func() {
		app.update(func() {
			w.untrack(w.accessed)
			w.closed = true
			delete(app.windows, native)
			w.keys.clearPending()
			w.cancelPrompts()
			if w.onClose != nil {
				w.onClose()
			}
			root.Release(app)
		})
	})
	native.OnCloseRequest(func() (ok bool) {
		app.update(func() { ok = len(w.prompts) == 0 && (w.canClose == nil || w.canClose()) })
		return ok
	})
	native.OnActiveChange(func() {
		w.Refresh()
		app.update(func() { w.setActive(w.IsActive()) })
	})
	content := View[T, V](root)
	native.OnDraw(func(s *scene.Scene, width, height, scale float64) {
		app.update(func() {
			c := newCanvas(s, Size{Width: Pixels(width), Height: Pixels(height)}, float32(scale), app.native.Text())
			w.track(func() { w.drawFrame(c, content) })
		})
	})
	native.OnMouse(func(e platform.MouseEvent) {
		app.update(func() { w.handleMouse(e) })
	})
	native.OnMoveArea(func(x, y float64) bool { return w.movesWindow(Point{Pixels(x), Pixels(y)}) })
	native.OnKey(func(e platform.KeyEvent) (handled bool) {
		app.update(func() { handled = w.handleKey(e) })
		return handled
	})
	native.OnAccessible(func() {
		w.accessible = true
		w.Refresh()
	}, func(id uint64, action platform.AccessibleAction) (done bool) {
		app.update(func() { done = w.handleAccessible(id, action) })
		return done
	})
	native.OnFiles(func(e platform.FileEvent) (accepted bool) {
		app.update(func() { accepted = w.handleFiles(e) })
		return accepted
	})
	return w, nil
}

func (cx *App) openNative(options WindowOptions) (*system.Window, error) {
	native := platform.WindowOptions{Title: options.Title, Center: true, HideTitleBar: options.HideTitleBar, Transparent: options.Transparent}
	size := options.Size
	if r := options.Restore; r != nil && r.Size.Width > 0 && r.Size.Height > 0 {
		size = r.Size
		native.Center = !reachable(r.Position, size.atLeast(options.MinSize), cx.Displays())
		native.X, native.Y = float64(r.Position.X), float64(r.Position.Y)
		native.Maximized, native.Fullscreen = r.Maximized, r.Fullscreen
	}
	size = size.atLeast(options.MinSize)
	native.Width, native.Height = float64(size.Width), float64(size.Height)
	return cx.native.Open(native)
}

// OnClose sets the function called when the user or Close closes the window.
func (w *Window) OnClose(fn func()) { w.onClose = fn }

// OnCloseRequest sets the function called when the user asks to close the
// window. The window stays open if fn returns false, for example to ask about
// unsaved changes first. Close does not call fn.
func (w *Window) OnCloseRequest(fn func() bool) { w.canClose = fn }

// Close closes the window. Closing a closed window does nothing.
func (w *Window) Close() { w.native.Close() }

// Refresh requests a new frame. Requests before the next frame are combined.
func (w *Window) Refresh() { w.native.Refresh() }

// RequestAnimationFrame requests a frame at the next refresh of the display.
// Call it while rendering or painting to draw something that keeps changing.
// Animate does this on its own.
func (w *Window) RequestAnimationFrame() { w.native.RequestFrame() }

// PreventDefault keeps the current event from having its usual effect: a mouse
// press does not move the focus, a key does not click the focused element, and
// the mouse wheel does not scroll.
func (w *Window) PreventDefault() { w.prevented = true }

// drawFrame draws content and collects its hitboxes.
func (w *Window) drawFrame(c *Canvas, content Element) {
	m := &w.mouse
	m.size, m.scale = c.size, c.scale
	w.lines.nextFrame(c.text)
	c.text = &w.lines
	w.animations.beginFrame(w.app.reduceMotion != nil && w.app.reduceMotion())
	// Layout can move elements under a still pointer. Draw again with the new
	// hover styles, but only once, as they can move the elements back.
	var covered []hitbox // by a prompt
	for range 2 {
		*c.scene = scene.Scene{}
		m.hitboxes = nil
		w.keys.reset()
		w.native.SetInput(nil) // HandleInput sets it again
		c.paintElement(w, content)
		covered = w.paintPrompt(c)
		w.paintTooltip(c)
		if !m.updateHover() {
			break
		}
	}
	w.paintDrag(c)
	w.animations.endFrame()
	w.scheduleFrame()
	w.native.SetCursor(platform.Cursor(m.cursor))
	if w.accessible {
		w.native.SetAccessible(w.accessibleNodes())
	}
	shown := make(map[elementKey]bool, len(m.hitboxes))
	for _, h := range covered {
		shown[h.key] = true
	}
	for _, h := range m.hitboxes {
		shown[h.key] = true
	}
	maps.DeleteFunc(m.active, func(key elementKey, _ bool) bool { return !shown[key] })
	maps.DeleteFunc(m.pressed, func(key elementKey, _ MouseDownEvent) bool { return !shown[key] })
	if m.dragPress != nil && !shown[m.dragPress.key] {
		m.dragPress = nil
	}
	maps.DeleteFunc(m.scrolled, func(key elementKey, _ *ScrollHandle) bool { return !shown[key] })
}

// track calls draw and records the entities it uses, so that they redraw w
// when they notify.
func (w *Window) track(draw func()) {
	cx := w.app
	outer, before := cx.drawing, w.accessed
	cx.drawing, w.accessed = w, make(map[*entityState]struct{}, len(before))
	draw()
	cx.drawing = outer
	w.untrack(before)
	if w.closed { // draw closed the window
		return
	}
	for e := range w.accessed {
		if e.windows == nil {
			e.windows = make(map[*Window]struct{})
		}
		e.windows[w] = struct{}{}
	}
}

func (w *Window) untrack(entities map[*entityState]struct{}) {
	for e := range entities {
		delete(e.windows, w)
	}
}
