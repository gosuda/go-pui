// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_apple/src/dispatcher.rs

package macos

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// dispatcher runs functions on the main thread.
type dispatcher struct {
	async    func(queue, context, work uintptr)
	queue    uintptr
	callback uintptr

	mu      sync.Mutex
	pending []func()
}

func newDispatcher() (*dispatcher, error) {
	queue, err := purego.Dlsym(purego.RTLD_DEFAULT, "_dispatch_main_q")
	if err != nil {
		return nil, fmt.Errorf("find the main queue: %w", err)
	}
	d := &dispatcher{queue: queue}
	purego.RegisterLibFunc(&d.async, purego.RTLD_DEFAULT, "dispatch_async_f")
	d.callback = purego.NewCallback(func(uintptr) { d.run() })
	return d, nil
}

func (d *dispatcher) run() {
	d.mu.Lock()
	pending := d.pending
	d.pending = nil
	d.mu.Unlock()

	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	for _, fn := range pending {
		fn()
	}
}

// Dispatch queues fn to run on the main thread and returns at once. Unlike the
// rest of the package, it can be called from any goroutine.
func (a *App) Dispatch(fn func()) {
	d := a.dispatcher
	d.mu.Lock()
	d.pending = append(d.pending, fn)
	first := len(d.pending) == 1
	d.mu.Unlock()
	if first {
		d.async(d.queue, 0, d.callback)
	}
}
