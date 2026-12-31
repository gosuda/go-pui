package desktop

import (
	"context"
	"log/slog"
	"net/url"
	"path/filepath"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	fileManager     = "org.freedesktop.FileManager1"
	fileManagerPath = dbus.ObjectPath("/org/freedesktop/FileManager1")
)

// RevealFile shows a file or folder in the file manager and selects it. If the
// file manager cannot do this, it shows the folder that contains it.
func (a *App) RevealFile(path string) error {
	go func() { // the file manager may have to start first
		if showItem(path) == nil {
			return
		}
		if err := a.OpenURL(filepath.Dir(path)); err != nil {
			slog.Error("go-pui: reveal a file", "error", err)
		}
	}()
	return nil
}

func showItem(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	session, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return err
	}
	defer session.Close()
	if err := session.Auth(nil); err != nil {
		return err
	}
	if err := session.Hello(); err != nil {
		return err
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	return session.Object(fileManager, fileManagerPath).
		CallWithContext(ctx, fileManager+".ShowItems", 0, []string{uri}, "").Err
}
