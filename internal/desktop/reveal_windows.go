package desktop

import (
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var openFolderAndSelect = shell32.NewProc("SHOpenFolderAndSelectItems")

// RevealFile shows a file or folder in Explorer and selects it.
func (a *App) RevealFile(path string) error {
	item, err := shellItem(path)
	if err != nil {
		return err
	}
	defer freeItem.Call(item)
	// Without a list of items, it selects the item itself in its folder.
	if result, _, _ := openFolderAndSelect.Call(item, 0, 0, 0); int32(result) < 0 {
		return fmt.Errorf("open the folder: %#x", uint32(result))
	}
	return nil
}

// shellItem returns the shell's name (PIDL) of a file that exists. The caller
// frees it with freeItem.
func shellItem(path string) (uintptr, error) {
	name, err := windows.UTF16PtrFromString(filepath.Clean(path)) // the shell does not take slashes
	if err != nil {
		return 0, err
	}
	var item uintptr
	result, _, _ := parseDisplayName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&item)), 0, 0)
	if int32(result) < 0 || item == 0 {
		return 0, fmt.Errorf("find the file: %#x", uint32(result))
	}
	return item, nil
}
