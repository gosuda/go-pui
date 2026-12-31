//go:build linux || windows

package desktop

import (
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

// Window is a native window.
type Window struct {
	app      *App
	native   *sdl.Window // nil once closed
	id       sdl.WindowID
	canClose func() bool // nil means yes
	onClose  func()
	onActive func()
	onDraw   platform.DrawFunc
	onMouse  func(platform.MouseEvent)
	onKey    func(platform.KeyEvent) bool
	onFiles  func(platform.FileEvent) bool

	onMoveArea func(x, y float64) bool
	titlePress press // the last one on the area that moves the window

	input    platform.InputHandler
	skipText bool   // the last key was used up, so its text must not be typed
	marked   string // text that the input method has not finished
	lost     string // finished text that SDL may have dropped
	cursor   platform.Cursor
	pinched  pinchScale
	dropped  []string // files of the current drop

	filesInside bool // a drag of this app is over the window
	transparent bool // where the content does not cover it

	accessibility windowAccessibility

	minWidth, minHeight float64            // in points, or zero
	normal, last        platform.Placement // before it was maximized or in full screen, and when it closed

	refresh        bool // draw as soon as possible
	frameRequested bool // by RequestFrame, for the next refresh of the display
	drawn          time.Time
}

// Open shows a new window. The system chooses the position of a centered one.
func (a *App) Open(options platform.WindowOptions) (*Window, error) {
	p, center := options.Placement, options.Center
	width, height := p.Width, p.Height
	if !(width > 0 && height > 0) {
		return nil, fmt.Errorf("window size must be positive, got %vx%v", width, height)
	}
	flags := sdl.WINDOW_RESIZABLE | sdl.WINDOW_HIGH_PIXEL_DENSITY | sdl.WINDOW_HIDDEN
	if options.HideTitleBar {
		flags |= sdl.WINDOW_BORDERLESS
	}
	transparent, reset := false, func() {}
	if options.Transparent {
		var err error
		if transparent, reset, err = useAlpha(); err != nil {
			return nil, fmt.Errorf("prepare a transparent window: %w", err)
		}
	}
	native, err := sdl.CreateWindow(options.Title, int(math.Round(width)), int(math.Round(height)), flags)
	reset()
	if err != nil {
		return nil, fmt.Errorf("create a window: %w", err)
	}
	w := &Window{app: a, native: native, transparent: transparent, refresh: true}
	if err := w.open(p, center); err != nil {
		w.closeAccessible()
		native.Destroy()
		w.native = nil
		return nil, err
	}
	a.windows[w.id] = w
	if center {
		w.keepNormal()
	} else {
		// On X11, a new window reports another position for a moment.
		w.normal = platform.Placement{X: p.X, Y: p.Y, Width: width, Height: height}
	}
	if p.Maximized {
		w.change("maximize the window", native.Maximize)
	}
	if p.Fullscreen {
		w.change("change full screen", func() error { return native.SetFullscreen(true) })
	}
	return w, nil
}

func (w *Window) open(p platform.Placement, center bool) (err error) {
	if w.id, err = w.native.ID(); err != nil {
		return err
	}
	// X11 measures windows in pixels, whatever the scale of the display is.
	x, y, err := w.toNative(p.Width, p.Height)
	if err != nil {
		return err
	}
	if err := w.native.SetSize(x, y); err != nil {
		return err
	}
	if !center {
		// Wayland does not let apps choose the position.
		_ = w.native.SetPosition(int32(math.Round(p.X)), int32(math.Round(p.Y)))
	}
	a := w.app
	w.change("let the mouse move the window", func() error { return w.native.SetHitTest(a.hitTests) })
	if err := a.device.ClaimWindow(w.native); err != nil {
		return fmt.Errorf("draw in the window: %w", err)
	}
	format := a.device.SwapchainTextureFormat(w.native)
	if a.renderer == nil {
		if err := a.prepareDrawing(format); err != nil {
			a.device.ReleaseWindow(w.native)
			return err
		}
	}
	if format != a.format {
		a.device.ReleaseWindow(w.native)
		return fmt.Errorf("the window has pixel format %d, but the first one had %d", format, a.format)
	}
	w.openAccessible()
	if err := w.native.Show(); err != nil {
		a.device.ReleaseWindow(w.native)
		return err
	}
	return nil
}

// prepareDrawing creates what all windows share.
func (a *App) prepareDrawing(format sdl.GPUTextureFormat) error {
	system, err := NewTextSystem()
	if err != nil {
		return err
	}
	r, err := newRenderer(a.device, format)
	if err != nil {
		return err
	}
	system.atlas = r.atlas
	a.renderer, a.text, a.format = r, system, format
	return nil
}

// scale returns the number of device pixels per point.
func (w *Window) scale() float32 {
	scale, err := w.native.DisplayScale()
	if err != nil || scale <= 0 {
		return 1
	}
	return scale
}

// OnDraw sets the function that draws the window and requests a frame.
func (w *Window) OnDraw(fn platform.DrawFunc) {
	w.onDraw = fn
	w.Refresh()
}

// Refresh requests a new frame. Requests before the next frame are combined.
func (w *Window) Refresh() { w.refresh = true }

// RequestFrame requests a new frame at the next refresh of the display. Unlike
// Refresh, it can be called while the window is drawn. Requests are combined.
func (w *Window) RequestFrame() { w.frameRequested = true }

// OnCloseRequest sets the function that decides whether the user may close the
// window. Close does not call it.
func (w *Window) OnCloseRequest(fn func() bool) { w.canClose = fn }

// RequestClose does what the close button of the window does.
func (w *Window) RequestClose() {
	if w.native != nil && (w.canClose == nil || w.canClose()) {
		w.Close()
	}
}

// OnClose sets the function called when the window closes.
func (w *Window) OnClose(fn func()) { w.onClose = fn }

// Close closes the window. Closing a closed window does nothing.
func (w *Window) Close() {
	if w.native == nil {
		return
	}
	w.destroy()
	if w.onClose != nil {
		w.onClose()
	}
}

func (w *Window) destroy() {
	w.last = w.Placement()
	delete(w.app.windows, w.id)
	w.closeAccessible()
	w.app.device.ReleaseWindow(w.native)
	w.native.Destroy()
	w.native = nil
}

// untilDraw returns how long to wait before drawing the window. It reports
// false if the window needs no frame or cannot be seen.
func (w *Window) untilDraw() (time.Duration, bool) {
	if !w.refresh && !w.frameRequested || w.native.Flags()&(sdl.WINDOW_HIDDEN|sdl.WINDOW_MINIMIZED|sdl.WINDOW_OCCLUDED) != 0 {
		return 0, false
	}
	if w.refresh {
		return 0, true
	}
	return w.interval() - time.Since(w.drawn), true
}

// interval returns the time between two frames of an animation. It is a bit
// shorter than that of the display, whose vertical sync does the exact timing.
func (w *Window) interval() time.Duration {
	rate := float32(60)
	if mode, err := sdl.GetDisplayForWindow(w.native).CurrentDisplayMode(); err == nil && mode.RefreshRate > 0 {
		rate = mode.RefreshRate
	}
	return time.Duration(0.9 / rate * float32(time.Second))
}

func (w *Window) draw() {
	w.refresh, w.frameRequested, w.drawn = false, false, time.Now()
	width, height, err := w.native.SizeInPixels()
	if err != nil {
		slog.Error("go-pui: draw window", "error", err)
		return
	}
	scale := float64(w.scale())
	w.app.renderer.atlas.trim()
	w.app.renderer.textures.trim(w.app.device)
	var s scene.Scene
	if w.onDraw != nil {
		w.onDraw(&s, float64(width)/scale, float64(height)/scale, scale)
	}
	if w.native == nil { // onDraw closed the window
		return
	}
	if err := w.present(&s); err != nil {
		slog.Error("go-pui: draw window", "error", err)
	}
	w.updateInput()
}

func (w *Window) present(s *scene.Scene) error {
	commands, err := w.app.device.AcquireCommandBuffer()
	if err != nil {
		return err
	}
	target, err := commands.WaitAndAcquireGPUSwapchainTexture(w.native)
	if err != nil {
		_ = commands.Cancel()
		return err
	}
	if target.Texture == nil { // the window cannot be drawn right now
		w.frameRequested = true
		return commands.Cancel()
	}
	// Commands with a texture of the window must be submitted even after an error.
	err = w.app.renderer.encode(commands, target.Texture, target.Width, target.Height, w.transparent, s)
	if submitErr := commands.Submit(); err == nil {
		err = submitErr
	}
	return err
}
