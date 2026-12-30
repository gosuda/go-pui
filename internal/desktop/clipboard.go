//go:build linux || windows

package desktop

import (
	"log/slog"
	"strings"

	"github.com/Zyko0/go-sdl3/sdl"
)

// ReadClipboard returns the text on the system clipboard, and whether there is
// any.
func ReadClipboard() (string, bool) {
	text, err := sdl.GetClipboardText()
	if err != nil {
		slog.Error("go-pui: read clipboard", "error", err)
	}
	// Windows ends lines with "\r\n".
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ToValidUTF8(text, "\uFFFD"), text != ""
}

// WriteClipboard replaces the content of the system clipboard with text. Zero
// bytes are left out, as they would end the text.
func WriteClipboard(text string) {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, "\uFFFD"), "\x00", "")
	if err := sdl.SetClipboardText(text); err != nil {
		slog.Error("go-pui: write clipboard", "error", err)
	}
}
