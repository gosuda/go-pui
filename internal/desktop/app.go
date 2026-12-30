//go:build linux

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
	quit     bool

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
	if err := sdl.SetHint(sdl.HINT_QUIT_ON_LAST_WINDOW_CLOSE, "0"); err != nil {
		return fmt.Errorf("configure SDL: %w", err)
	}
	if err := sdl.Init(sdl.INIT_VIDEO); err != nil {
		return fmt.Errorf("start SDL: %w", err)
	}
	defer sdl.Quit()
	device, err := sdl.CreateGPUDevice(sdl.GPU_SHADERFORMAT_SPIRV, false, "")
	if err != nil {
		return fmt.Errorf("open the GPU: %w", err)
	}
	defer device.Destroy()
	a := &App{device: device, windows: make(map[sdl.WindowID]*Window)}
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
	}
	return nil
}

func (a *App) stop() {
	a.mu.Lock()
	a.done, a.pending = true, nil
	a.mu.Unlock()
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
	var e sdl.Event
	for ok := sdl.WaitEventTimeout(&e, timeout); ok && !a.quit; ok = sdl.PollEvent(&e) {
		a.handle(&e)
	}
}

func (a *App) handle(e *sdl.Event) {
	switch e.Type {
	case sdl.EVENT_QUIT:
		a.Quit()
	case sdl.EVENT_WINDOW_EXPOSED, sdl.EVENT_WINDOW_PIXEL_SIZE_CHANGED, sdl.EVENT_WINDOW_DISPLAY_SCALE_CHANGED:
		if w := a.windows[e.WindowEvent().WindowID]; w != nil {
			w.Refresh()
		}
	case sdl.EVENT_WINDOW_CLOSE_REQUESTED:
		if w := a.windows[e.WindowEvent().WindowID]; w != nil {
			w.Close()
		}
	}
}
