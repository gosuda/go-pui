package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/godbus/dbus/v5"
)

// fakeFileManager answers like a file manager. It fails for the file "/fail".
type fakeFileManager struct{ asked chan string }

func (m fakeFileManager) ShowItems(uris []string, startup string) *dbus.Error {
	m.asked <- fmt.Sprintf("%q %q", uris, startup)
	if uris[0] == "file:///fail" {
		return dbus.MakeFailedError(errors.New("failed"))
	}
	return nil
}

func init() {
	scenarios["the file manager shows a file"] = func() error {
		dir := os.Getenv("GOPUI_TEST_DIR")
		if dir == "" {
			return restartWithBus()
		}
		defer os.RemoveAll(dir)
		if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte(fakeOpen), 0o700); err != nil {
			return err
		}
		if err := os.Setenv("PATH", dir+":"+os.Getenv("PATH")); err != nil {
			return err
		}
		bus, err := dbus.ConnectSessionBus()
		if err != nil {
			return err
		}
		defer bus.Close()
		manager := fakeFileManager{make(chan string, 8)}
		if err := bus.Export(manager, fileManagerPath, fileManager); err != nil {
			return err
		}
		if _, err := bus.RequestName(fileManager, dbus.NameFlagDoNotQueue); err != nil {
			return err
		}
		var result error
		err = Run(func(a *App) error {
			go func() {
				result = checkReveal(a, bus, manager, filepath.Join(dir, "url"))
				a.Dispatch(a.Quit)
			}()
			return nil
		})
		return errors.Join(err, result)
	}
}

func checkReveal(a *App, bus *dbus.Conn, manager fakeFileManager, opened string) error {
	asked := func(path, want string) error {
		if err := a.RevealFile(path); err != nil {
			return err
		}
		return waitFor("request for "+path, func() bool {
			select {
			case got := <-manager.asked:
				return got == want
			default:
				return false
			}
		})
	}
	folder := func(want string) error {
		return waitFor("folder "+want, func() bool {
			data, _ := os.ReadFile(opened)
			return string(data) == want+"\n"
		})
	}
	if err := asked("/tmp/한 #%.txt", `["file:///tmp/%ED%95%9C%20%23%25.txt"] ""`); err != nil {
		return err
	}
	if err := asked("/fail", `["file:///fail"] ""`); err != nil {
		return err
	}
	if err := folder("/"); err != nil { // and not /tmp, as the first request succeeded
		return err
	}
	if _, err := bus.ReleaseName(fileManager); err != nil {
		return err
	}
	if err := a.RevealFile("/tmp/a b/c.txt"); err != nil {
		return err
	}
	return folder("/tmp/a b")
}
