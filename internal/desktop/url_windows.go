package desktop

import "golang.org/x/sys/windows"

// OpenURL opens an address with the app that the user has chosen for it.
func (a *App) OpenURL(address string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
