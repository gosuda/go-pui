//go:build linux || windows

package desktop

import "github.com/gosuda/go-pui/internal/platform"

// Prompt reports false, as the message box of SDL would block the event loop.
func (w *Window) Prompt(platform.Prompt, func(button int)) bool { return false }
