package gui

import "fmt"

// AddFont makes the fonts of a TrueType or OpenType file available to
// FontFamily under their own family names. Of a collection, macOS only adds the
// first font. On Linux and Windows, text in SVGs does not use added fonts.
func (cx *App) AddFont(data []byte) error {
	if err := cx.native.AddFont(data); err != nil {
		return fmt.Errorf("add a font: %w", err)
	}
	for _, w := range cx.windows {
		w.lines.reset()
		w.Refresh()
	}
	return nil
}
