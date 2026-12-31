// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import (
	"errors"
	"fmt"
	"log/slog"
	"math"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

const (
	styleTitled         = 1 << 0
	styleClosable       = 1 << 1
	styleMiniaturizable = 1 << 2
	styleResizable      = 1 << 3

	backingStoreBuffered = 2

	redrawDuringViewResize   = 2
	contentsPlacementTopLeft = 11
)

type point struct{ X, Y float64 }

type size struct{ Width, Height float64 }

type rect struct {
	Origin point
	Size   size
}

// Window is a native window.
type Window struct {
	native     objc.ID // zero once closed
	view       objc.ID
	layer      objc.ID
	cursor     platform.Cursor
	canClose   func() bool // nil means yes
	onClose    func()
	onActive   func()
	onDraw     platform.DrawFunc
	onMouse    func(platform.MouseEvent)
	event      objc.ID // that onMouse is handling, or zero
	onKey      func(platform.KeyEvent) bool
	onFiles    func(platform.FileEvent) bool
	onMoveArea func(x, y float64) bool
	input      platform.InputHandler // nil if no text field has the focus

	full   fullscreen
	normal platform.Rect      // content area before the window was maximized or in full screen
	last   platform.Placement // when it closed

	accessibility accessibility

	displayLink    objc.ID // zero until the first RequestFrame
	frameRequested bool    // by RequestFrame, for the next refresh of the display

	lastEquivalent *platform.KeyEvent // the last key performKeyEquivalent: got
	command        *platform.KeyEvent // the key the input method is handling
	commandHandled *bool              // set once the input method returned that key
}

// Open shows a new window.
func (a *App) Open(options platform.WindowOptions) (*Window, error) {
	p := options.Placement
	width, height := p.Width, p.Height
	if !(width > 0 && height > 0) {
		return nil, fmt.Errorf("window size must be positive, got %vx%v", width, height)
	}
	if a.renderer == nil {
		r, err := newRenderer()
		if err != nil {
			return nil, err
		}
		if a.text, err = NewTextSystem(); err != nil {
			return nil, err
		}
		a.text.atlas = r.atlas
		a.renderer = r
	}
	style := uint(styleTitled | styleClosable | styleMiniaturizable | styleResizable)
	if options.HideTitleBar {
		style |= styleFullSizeContentView
	}
	native := class("NSWindow").Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		rect{Size: size{width, height}},
		style,
		uint(backingStoreBuffered),
		false,
	)
	if native == 0 {
		return nil, errors.New("AppKit could not create a window")
	}
	// windowWillClose releases the window instead.
	native.Send(sel("setReleasedWhenClosed:"), false)
	native.Send(sel("setTitle:"), nsString(options.Title))
	if options.HideTitleBar {
		native.Send(sel("setTitlebarAppearsTransparent:"), true)
		native.Send(sel("setTitleVisibility:"), titleHidden)
	}
	if options.Transparent {
		native.Send(sel("setOpaque:"), false)
		// AppKit does not draw the shadow right with a fully clear color.
		native.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("colorWithSRGBRed:green:blue:alpha:"), 0.0, 0.0, 0.0, 0.0001))
	}
	native.Send(sel("setDelegate:"), a.delegate)
	w := &Window{native: native}
	if options.Center {
		native.Send(sel("center"))
	} else {
		w.moveTo(p.X, p.Y)
	}
	w.normal = w.contentRect()
	a.windows[native] = w
	a.addView(w, rect{Size: size{width, height}})
	native.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	if p.Maximized {
		w.SetMaximized(true)
	}
	if p.Fullscreen {
		w.SetFullscreen(true)
	}
	return w, nil
}

// addView fills the window with a view that draws through Metal.
func (a *App) addView(w *Window, frame rect) {
	w.layer = class("CAMetalLayer").Send(sel("new"))
	w.layer.Send(sel("setDevice:"), a.renderer.device)
	w.layer.Send(sel("setPixelFormat:"), uint(pixelFormatBGRA8Unorm))
	w.layer.Send(sel("setColorspace:"), class("NSColorSpace").Send(sel("sRGBColorSpace")).Send(sel("CGColorSpace")))
	w.layer.Send(sel("setOpaque:"), objc.Send[bool](w.native, sel("isOpaque")))
	w.layer.Send(sel("setPresentsWithTransaction:"), true)
	w.layer.Send(sel("setNeedsDisplayOnBoundsChange:"), true)

	w.view = a.viewClass.Send(sel("alloc")).Send(sel("initWithFrame:"), frame)
	a.views[w.view] = w
	addTrackingArea(w.view)
	acceptFiles(w.view)
	w.view.Send(sel("setWantsLayer:"), true)
	w.view.Send(sel("setLayerContentsRedrawPolicy:"), redrawDuringViewResize)
	// Keep an old frame in place, not stretched, until the new size is drawn.
	w.view.Send(sel("setLayerContentsPlacement:"), contentsPlacementTopLeft)
	w.native.Send(sel("setContentView:"), w.view)
	w.native.Send(sel("makeFirstResponder:"), w.view)
	w.view.Send(sel("release")) // the window retains it
	w.Refresh()
}

// OnDraw sets the function that draws the window and requests a frame.
func (w *Window) OnDraw(fn platform.DrawFunc) {
	w.onDraw = fn
	w.Refresh()
}

// Refresh requests a new frame. Requests before the next frame are combined.
func (w *Window) Refresh() {
	if w.native != 0 {
		w.layer.Send(sel("setNeedsDisplay"))
	}
}

func makeBackingLayer(view objc.ID, _ objc.SEL) objc.ID {
	return current.views[view].layer
}

func viewDidChangeBackingProperties(view objc.ID, _ objc.SEL) {
	if w := current.views[view]; w != nil {
		w.Refresh()
	}
}

func displayLayer(view objc.ID, _ objc.SEL, _ objc.ID) {
	w := current.views[view]
	if w == nil {
		return
	}
	bounds := objc.Send[rect](view, sel("bounds")).Size
	scale := objc.Send[float64](w.native, sel("backingScaleFactor"))
	w.layer.Send(sel("setContentsScale:"), scale)
	w.layer.Send(sel("setDrawableSize:"), size{
		Width:  max(1, math.Round(bounds.Width*scale)),
		Height: max(1, math.Round(bounds.Height*scale)),
	})

	current.renderer.atlas.trim()
	current.renderer.textures.trim()
	var s scene.Scene
	if w.onDraw != nil {
		w.onDraw(&s, bounds.Width, bounds.Height, scale)
	}
	if w.native == 0 { // onDraw closed the window
		return
	}
	if err := current.renderer.draw(w.layer, &s); err != nil {
		slog.Error("go-pui: draw window", "error", err)
	}
}

// OnCloseRequest sets the function that decides whether the user may close the
// window. Close does not call it.
func (w *Window) OnCloseRequest(fn func() bool) { w.canClose = fn }

// RequestClose does what the close button of the window does.
func (w *Window) RequestClose() {
	w.later(func() { w.native.Send(sel("performClose:"), objc.ID(0)) })
}

// OnClose sets the function called when the window closes.
func (w *Window) OnClose(fn func()) { w.onClose = fn }

// Close closes the window. Closing a closed window does nothing.
func (w *Window) Close() {
	if w.native == 0 {
		return
	}
	// AppKit would never answer a dialog that is still open.
	if sheet := w.native.Send(sel("attachedSheet")); sheet != 0 {
		w.native.Send(sel("endSheet:returnCode:"), sheet, modalResponseCancel)
	}
	if w.native != 0 {
		w.native.Send(sel("close"))
	}
}

func windowShouldClose(_ objc.ID, _ objc.SEL, native objc.ID) bool {
	w := current.windows[native]
	return w == nil || w.canClose == nil || w.canClose()
}

func windowWillClose(_ objc.ID, _ objc.SEL, notification objc.ID) {
	native := notification.Send(sel("object"))
	w := current.windows[native]
	if w == nil {
		return
	}
	w.last = w.Placement()
	delete(current.windows, native)
	delete(current.views, w.view)
	w.stopDisplayLink()
	w.closeAccessible()
	w.native = 0
	w.layer.Send(sel("release"))
	w.layer = 0
	native.Send(sel("setDelegate:"), objc.ID(0))
	// AppKit still uses the window during this callback.
	native.Send(sel("autorelease"))
	if w.onClose != nil {
		w.onClose()
	}
}
