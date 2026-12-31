package gui

import "sync"

// PreventSleep keeps the computer from going to sleep because the user is idle,
// until release is called or the app ends. The screen can still turn off, and
// the user can still put the computer to sleep. Some systems show the reason to
// the user. If the system refuses, this is only logged.
//
// release can be called from any goroutine, and more than once.
func (cx *App) PreventSleep(reason string) (release func()) {
	end := cx.native.PreventSleep(reason)
	return sync.OnceFunc(func() { cx.Dispatch(end) })
}
