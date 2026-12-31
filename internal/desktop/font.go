//go:build linux || windows

package desktop

import (
	"bytes"
	"fmt"
)

// AddFont makes the fonts of a file available to all windows. It can be called
// before the first window opens.
func (a *App) AddFont(data []byte) error {
	if err := a.loadText(); err != nil {
		return err
	}
	return a.text.addFont(data)
}

// loadText creates the text system unless there is one.
func (a *App) loadText() (err error) {
	if a.text == nil {
		a.text, err = NewTextSystem()
	}
	return err
}

func (t *TextSystem) addFont(data []byte) error {
	// The font map tells fonts apart by the names of their files.
	name := fmt.Sprintf("go-pui font %d", t.added)
	if err := t.fontMap.AddFont(bytes.NewReader(bytes.Clone(data)), name, ""); err != nil {
		return err
	}
	t.added++
	return nil
}
