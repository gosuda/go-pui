package gui

import "github.com/gosuda/go-pui/internal/system"

// ReadClipboard returns the text on the system clipboard, and whether there is
// any.
func (cx *App) ReadClipboard() (string, bool) { return system.ReadClipboard() }

// WriteClipboard replaces the content of the system clipboard with text.
func (cx *App) WriteClipboard(text string) { system.WriteClipboard(text) }
