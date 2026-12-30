package desktop

import (
	"log/slog"
	"os/exec"
)

// OpenURL opens an address with the app that the user has chosen for it.
func (a *App) OpenURL(address string) error {
	cmd := exec.Command("xdg-open", address)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { // it can run as long as the browser
		if err := cmd.Wait(); err != nil {
			slog.Error("go-pui: open an address", "error", err)
		}
	}()
	return nil
}
