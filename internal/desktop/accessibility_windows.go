package desktop

import "github.com/gosuda/go-pui/internal/platform"

type (
	appAccessibility    struct{}
	windowAccessibility struct{}
)

// OnAccessible does nothing yet, so assistive technology does not see the
// content of the window.
func (w *Window) OnAccessible(func(), func(uint64, platform.AccessibleAction) bool) {}

// SetAccessible does nothing, as OnAccessible never starts it.
func (w *Window) SetAccessible([]platform.AccessibleNode) {}

func (a *App) startAccessible() (stop func()) { return func() {} }

func (w *Window) updateAccessible() {}
func (w *Window) focusAccessible()  {}
func (w *Window) closeAccessible()  {}
