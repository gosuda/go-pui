package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getWindowText = user32.NewProc("GetWindowTextW")

func init() {
	scenarios["Explorer shows a file"] = func() error {
		paths, err := testFiles()
		if err != nil {
			return err
		}
		dir := filepath.Dir(paths[0])
		defer os.RemoveAll(dir)
		return Run(func(a *App) error {
			defer a.Quit()
			if a.RevealFile(paths[0]+" missing") == nil {
				return errors.New("no error for a missing file")
			}
			if err := a.RevealFile(paths[1]); err != nil {
				return err
			}
			for range 100 {
				window, titles := explorerWindow(filepath.Base(dir))
				if window != 0 {
					const wmClose = 0x10
					postMessage.Call(uintptr(window), wmClose, 0, 0)
					return nil
				}
				if time.Sleep(200 * time.Millisecond); len(titles) > 0 {
					err = fmt.Errorf("Explorer shows %q", titles)
				}
			}
			return errors.Join(errors.New("Explorer does not show the folder"), err)
		})
	}
}

// explorerWindow returns the window of Explorer that shows a folder, or 0 and
// the titles of its other windows.
func explorerWindow(folder string) (found windows.HWND, titles []string) {
	windows.EnumWindows(explorerCallback, unsafe.Pointer(&explorerSearch{folder, &found, &titles}))
	return found, titles
}

type explorerSearch struct {
	folder string
	found  *windows.HWND
	titles *[]string
}

var explorerCallback = windows.NewCallback(func(window windows.HWND, search *explorerSearch) uintptr {
	var text [256]uint16
	if _, err := windows.GetClassName(window, &text[0], int32(len(text))); err != nil || windows.UTF16ToString(text[:]) != "CabinetWClass" {
		return 1
	}
	text = [256]uint16{}
	getWindowText.Call(uintptr(window), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	title := windows.UTF16ToString(text[:])
	if strings.Contains(title, search.folder) {
		*search.found = window
		return 0
	}
	*search.titles = append(*search.titles, title)
	return 1
})
