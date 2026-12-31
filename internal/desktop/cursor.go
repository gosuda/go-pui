//go:build linux || windows

package desktop

import (
	"log/slog"

	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

// cursors are the closest shapes that SDL has. The others are arrows.
var cursors = map[platform.Cursor]sdl.SystemCursor{
	platform.CursorText:                  sdl.SYSTEM_CURSOR_TEXT,
	platform.CursorVerticalText:          sdl.SYSTEM_CURSOR_TEXT,
	platform.CursorCrosshair:             sdl.SYSTEM_CURSOR_CROSSHAIR,
	platform.CursorPointingHand:          sdl.SYSTEM_CURSOR_POINTER,
	platform.CursorOpenHand:              sdl.SYSTEM_CURSOR_MOVE,
	platform.CursorClosedHand:            sdl.SYSTEM_CURSOR_MOVE,
	platform.CursorResizeLeft:            sdl.SYSTEM_CURSOR_W_RESIZE,
	platform.CursorResizeRight:           sdl.SYSTEM_CURSOR_E_RESIZE,
	platform.CursorResizeLeftRight:       sdl.SYSTEM_CURSOR_EW_RESIZE,
	platform.CursorResizeUp:              sdl.SYSTEM_CURSOR_N_RESIZE,
	platform.CursorResizeDown:            sdl.SYSTEM_CURSOR_S_RESIZE,
	platform.CursorResizeUpDown:          sdl.SYSTEM_CURSOR_NS_RESIZE,
	platform.CursorResizeUpLeftDownRight: sdl.SYSTEM_CURSOR_NWSE_RESIZE,
	platform.CursorResizeUpRightDownLeft: sdl.SYSTEM_CURSOR_NESW_RESIZE,
	platform.CursorNotAllowed:            sdl.SYSTEM_CURSOR_NOT_ALLOWED,
}

// Cursor returns the shape set by SetCursor.
func (w *Window) Cursor() platform.Cursor { return w.cursor }

// SetCursor sets the shape of the pointer while it is over the window.
func (w *Window) SetCursor(c platform.Cursor) {
	if w.cursor == c {
		return
	}
	w.cursor = c
	if w.native != nil && sdl.GetMouseFocus() == w.native {
		w.showCursor()
	}
}

// showCursor applies the shape. SDL has one for all windows, so this is needed
// whenever the pointer enters a window.
func (w *Window) showCursor() {
	shape := cursors[w.cursor]
	if drag := w.app.drag; drag != nil {
		shape = sdl.SYSTEM_CURSOR_DEFAULT
		if drag.refused {
			shape = sdl.SYSTEM_CURSOR_NOT_ALLOWED
		}
	}
	cursor := w.app.cursors[shape]
	if cursor == nil {
		var err error
		if cursor, err = sdl.CreateSystemCursor(shape); err != nil {
			slog.Error("go-pui: create cursor", "error", err)
			return
		}
		w.app.cursors[shape] = cursor // SDL frees it at the end
	}
	if err := sdl.SetCursor(cursor); err != nil {
		slog.Error("go-pui: set cursor", "error", err)
	}
}

// hidePointer hides the pointer until the mouse is used, as it often covers the
// text that the user types.
func (a *App) hidePointer() {
	if a.typing || !hidesPointer() {
		return
	}
	if err := sdl.HideCursor(); err != nil {
		slog.Error("go-pui: hide the pointer", "error", err)
		return
	}
	a.typing = true
}

func (a *App) showPointer() {
	if !a.typing {
		return
	}
	a.typing = false
	if err := sdl.ShowCursor(); err != nil {
		slog.Error("go-pui: show the pointer", "error", err)
	}
}
