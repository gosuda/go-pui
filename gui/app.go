// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/app.rs

package gui

import (
	"reflect"
	"time"

	"github.com/gosuda/go-pui/internal/system"
)

// App is the running application.
type App struct {
	native  *system.App
	updates int                  // nested update calls
	effects []func()             // run when the outermost update ends
	drawing *Window              // the window being rendered
	stopped bool                 // a listener stopped the current event
	globals map[reflect.Type]any // the *global[G] of each type G

	windows map[*system.Window]*Window // the open ones

	keymap  keymap
	actions []actionListener
	// after calls fn on the main thread after d, unless cancel is called first.
	after func(d time.Duration, fn func()) (cancel func())
	// reduceMotion reports whether the user wants less motion. Nil means no.
	reduceMotion func() bool

	dark   bool // the system is set to dark mode
	onDark []func(dark bool, cx *App)
}

// Run starts the application, calls start once it has launched, and blocks
// until App.Quit. If start fails, Run stops and returns its error. Run can be
// called once per process.
func Run(start func(cx *App) error) error {
	return system.Run(func(native *system.App) error {
		cx := &App{native: native, windows: make(map[*system.Window]*Window)}
		cx.after, cx.reduceMotion = cx.startTimer, native.ReduceMotion
		cx.dark = native.DarkMode()
		native.OnDarkModeChange(func() { cx.update(func() { cx.setDarkMode(native.DarkMode()) }) })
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

func (cx *App) startTimer(d time.Duration, fn func()) (cancel func()) {
	canceled := false // the timer can end just before cancel stops it
	timer := time.AfterFunc(d, func() {
		cx.Dispatch(func() {
			if !canceled {
				fn()
			}
		})
	})
	return func() {
		canceled = true
		timer.Stop()
	}
}

// StopPropagation keeps the current event from the elements behind and around
// the one that handles it.
func (cx *App) StopPropagation() { cx.stopped = true }

// AppContext is an *App or a *Context.
type AppContext interface{ app() *App }

func (cx *App) app() *App { return cx }

// update runs fn, and then its effects once the outermost update ends. Every
// callback from the platform goes through it.
func (cx *App) update(fn func()) {
	cx.updates++
	fn()
	if cx.updates == 1 {
		for len(cx.effects) > 0 {
			effect := cx.effects[0]
			cx.effects[0] = nil
			cx.effects = cx.effects[1:]
			effect()
		}
	}
	cx.updates--
}

func (cx *App) push(effect func()) { cx.effects = append(cx.effects, effect) }
