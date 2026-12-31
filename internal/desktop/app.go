//go:build linux || windows

// Package desktop opens windows and draws on Linux through SDL.
package desktop

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

// SDL must be used on the main thread.
func init() { runtime.LockOSThread() }

// App is the running application.
type App struct {
	device   *sdl.GPUDevice
	renderer *renderer // nil until a window has opened
	text     *TextSystem
	format   sdl.GPUTextureFormat
	windows  map[sdl.WindowID]*Window
	hitTests sdl.HitTest // calls hitTest
	cursors  map[sdl.SystemCursor]*sdl.Cursor
	typing   bool // the pointer is hidden until the mouse moves
	quit     bool

	onDarkMode   func()
	reduceMotion bool // set by watchMotion on Linux

	accessibility appAccessibility

	drag  *fileDrag // in progress, or nil
	modal func()    // runs once after the current events and may take long, or nil

	openDialogs int
	freeDialogs []*dialogCallback

	mu      sync.Mutex
	pending []func()
	done    bool // SDL can no longer be used
}

var started bool

// Run starts the app, calls start on the main thread and handles events until
// Quit. It returns the error from start. It can run once per process.
func Run(start func(*App) error) error {
	if started {
		return errors.New("Run can only be called once per process")
	}
	started = true
	if err := loadSDL(); err != nil {
		return err
	}
	for name, value := range map[string]string{
		sdl.HINT_QUIT_ON_LAST_WINDOW_CLOSE: "0",
		sdl.HINT_IME_IMPLEMENTED_UI:        "composition", // text fields show it, not the input method
		sdl.HINT_MOUSE_FOCUS_CLICKTHROUGH:  "1",           // the click that activates a window also reaches it
	} {
		if err := sdl.SetHint(name, value); err != nil {
			return fmt.Errorf("configure SDL: %w", err)
		}
	}
	if err := sdl.Init(sdl.INIT_VIDEO); err != nil {
		return fmt.Errorf("start SDL: %w", err)
	}
	defer sdl.Quit()
	device, err := sdl.CreateGPUDevice(shaderFormats, false, "")
	if err != nil {
		return fmt.Errorf("open the GPU: %w", err)
	}
	defer device.Destroy()
	a := &App{device: device, windows: make(map[sdl.WindowID]*Window), cursors: make(map[sdl.SystemCursor]*sdl.Cursor)}
	a.hitTests = sdl.NewHitTest(a.hitTest)
	defer a.startAccessible()()
	defer a.watchMotion()()
	defer a.stop()
	if err := start(a); err != nil {
		return err
	}
	for !a.quit {
		a.runPending()
		a.drawWindows()
		if !a.quit {
			a.handleEvents()
		}
		if run := a.modal; run != nil && !a.quit {
			a.modal = nil
			run()
		}
	}
	return nil
}

func (a *App) stop() {
	a.mu.Lock()
	a.done, a.pending = true, nil
	a.mu.Unlock()
	if a.drag != nil && a.drag.cancel != nil {
		a.drag.cancel()
	}
	for _, w := range a.windows {
		w.destroy()
	}
	if a.renderer != nil {
		a.renderer.release()
	}
}

// Text returns the text system. It is nil until a window has opened.
func (a *App) Text() *TextSystem { return a.text }

// Quit stops the event loop, which makes Run return.
func (a *App) Quit() { a.quit = true }

// Dispatch queues fn to run on the main thread and returns at once. Unlike the
// rest of the package, it can be called from any goroutine.
func (a *App) Dispatch(fn func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.done {
		return
	}
	a.pending = append(a.pending, fn)
	if len(a.pending) == 1 {
		// If the queue of SDL is full, the loop is awake anyway.
		_ = sdl.PushEvent(&sdl.Event{Type: sdl.EVENT_USER})
	}
}

func (a *App) runPending() {
	a.mu.Lock()
	pending := a.pending
	a.pending = nil
	a.mu.Unlock()
	for _, fn := range pending {
		fn()
	}
}

func (a *App) drawWindows() {
	for _, w := range a.windows {
		if wait, ok := w.untilDraw(); ok && wait <= 0 {
			w.draw()
		}
	}
}

// handleEvents waits for an event or the next frame, and handles all events
// that have arrived.
func (a *App) handleEvents() {
	timeout := int32(-1)
	for _, w := range a.windows {
		if wait, ok := w.untilDraw(); ok {
			// Round up, or the loop would spin during the last millisecond.
			ms := int32((max(wait, 0) + time.Millisecond - 1) / time.Millisecond)
			if timeout < 0 || ms < timeout {
				timeout = ms
			}
		}
	}
	if a.openDialogs > 0 && (timeout < 0 || timeout > dialogPoll) {
		timeout = dialogPoll
	}
	var e sdl.Event
	for ok := sdl.WaitEventTimeout(&e, timeout); ok && !a.quit; ok = sdl.PollEvent(&e) {
		a.handle(&e)
	}
	// Not during the events, as a window can grow before it counts as maximized.
	for _, w := range a.windows {
		w.keepNormal()
	}
}

func (a *App) handle(e *sdl.Event) {
	if e.Type == sdl.EVENT_QUIT {
		a.Quit()
		return
	}
	if e.Type == sdl.EVENT_SYSTEM_THEME_CHANGED && a.onDarkMode != nil {
		a.onDarkMode()
		return
	}
	w := a.windows[windowOf(e)]
	if w == nil {
		return
	}
	switch e.Type {
	case sdl.EVENT_TEXT_INPUT, sdl.EVENT_TEXT_EDITING:
	default:
		w.skipText = false // the last key did not type anything
	}
	switch e.Type {
	case sdl.EVENT_MOUSE_MOTION, sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_WINDOW_MOUSE_ENTER, sdl.EVENT_WINDOW_MOUSE_LEAVE,
		sdl.EVENT_WINDOW_FOCUS_LOST, sdl.EVENT_DROP_BEGIN:
		w.app.showPointer()
	}
	switch e.Type {
	case sdl.EVENT_WINDOW_DISPLAY_SCALE_CHANGED:
		w.scaleChanged()
		w.Refresh()
	case sdl.EVENT_WINDOW_EXPOSED, sdl.EVENT_WINDOW_PIXEL_SIZE_CHANGED, sdl.EVENT_WINDOW_MAXIMIZED, sdl.EVENT_WINDOW_RESTORED,
		sdl.EVENT_WINDOW_ENTER_FULLSCREEN, sdl.EVENT_WINDOW_LEAVE_FULLSCREEN:
		w.Refresh()
	case sdl.EVENT_WINDOW_FOCUS_LOST:
		w.endComposition()
		w.activeChanged()
	case sdl.EVENT_WINDOW_FOCUS_GAINED:
		w.activeChanged()
	case sdl.EVENT_WINDOW_CLOSE_REQUESTED:
		w.RequestClose()
	case sdl.EVENT_WINDOW_HIT_TEST:
		w.titlePressed(e.WindowEvent().Timestamp)
	case sdl.EVENT_WINDOW_MOUSE_ENTER:
		w.showCursor()
	case sdl.EVENT_WINDOW_MOUSE_LEAVE:
		w.mouseLeft()
	case sdl.EVENT_MOUSE_MOTION:
		w.mouseMoved(e.MouseMotionEvent())
	case sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP:
		w.mouseButton(e.MouseButtonEvent())
	case sdl.EVENT_MOUSE_WHEEL:
		w.mouseWheel(e.MouseWheelEvent())
	case sdl.EVENT_PINCH_BEGIN, sdl.EVENT_PINCH_UPDATE, sdl.EVENT_PINCH_END:
		w.pinch(e.Type, pinchEvent(e).Scale)
	case sdl.EVENT_KEY_DOWN, sdl.EVENT_KEY_UP:
		w.key(e.KeyboardEvent())
	case sdl.EVENT_TEXT_INPUT:
		w.text(e.TextInputEvent().Text)
	case sdl.EVENT_TEXT_EDITING:
		edit := e.TextEditingEvent()
		w.composing(edit.Text, int(edit.Start), int(edit.Length))
	case sdl.EVENT_DROP_BEGIN, sdl.EVENT_DROP_POSITION, sdl.EVENT_DROP_FILE, sdl.EVENT_DROP_COMPLETE:
		w.fileDrop(e.DropEvent())
	}
}

// windowOf returns the window that an event is for, or 0.
func windowOf(e *sdl.Event) sdl.WindowID {
	switch {
	case e.Type >= sdl.EVENT_PINCH_BEGIN && e.Type <= sdl.EVENT_PINCH_END:
		return pinchEvent(e).WindowID
	case e.Type >= sdl.EVENT_WINDOW_FIRST && e.Type <= sdl.EVENT_WINDOW_LAST,
		e.Type >= sdl.EVENT_KEY_DOWN && e.Type <= sdl.EVENT_TEXT_INPUT,
		e.Type >= sdl.EVENT_MOUSE_MOTION && e.Type <= sdl.EVENT_MOUSE_WHEEL,
		e.Type >= sdl.EVENT_DROP_FILE && e.Type <= sdl.EVENT_DROP_POSITION:
		// These events have the window at the same place.
		return e.WindowEvent().WindowID
	}
	return 0
}
