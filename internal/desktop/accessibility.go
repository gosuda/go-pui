//go:build linux || windows

package desktop

import "github.com/gosuda/go-pui/internal/platform"

// OnAccessible does nothing yet, so assistive technology does not see the
// content of the window.
func (w *Window) OnAccessible(func(), func(uint64, platform.AccessibleAction) bool) {}

// SetAccessible does nothing, as OnAccessible never starts it.
func (w *Window) SetAccessible([]platform.AccessibleNode) {}
