package gui

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/gosuda/go-pui/internal/platform"
)

// OpenFilesOptions configures Window.OpenFiles.
type OpenFilesOptions struct {
	// Folders asks for folders instead of files.
	Folders bool
	// Multiple lets the user choose more than one.
	Multiple bool
	// Directory is the folder that the dialog starts in. If it is empty or does
	// not exist, the system chooses one.
	Directory string
}

// SaveFileOptions configures Window.SaveFile.
type SaveFileOptions struct {
	// Directory is the folder that the dialog starts in. If it is empty or does
	// not exist, the system chooses one.
	Directory string
	// Name is the suggested file name.
	Name string
}

// OpenFiles shows the system's dialog for choosing files and returns at once.
// Later, done gets the absolute paths, or none if the user cancels. On Linux,
// the dialog needs the desktop portal or zenity, and done gets an error without
// them.
func (w *Window) OpenFiles(options OpenFilesOptions, done func(paths []string, err error, cx *App)) {
	w.fileDialog(platform.FileDialog{
		Folders:   options.Folders,
		Multiple:  options.Multiple,
		Directory: startDirectory(options.Directory),
	}, done)
}

// SaveFile shows the system's dialog for choosing where to save a file and
// returns at once. It does not write anything. Later, done gets the absolute
// path, or "" if the user cancels. The dialog has asked the user already if the
// file exists. It needs the same as OpenFiles on Linux.
func (w *Window) SaveFile(options SaveFileOptions, done func(path string, err error, cx *App)) {
	w.fileDialog(platform.FileDialog{
		Save:      true,
		Directory: startDirectory(options.Directory),
		Name:      fileName(options.Name),
	}, func(paths []string, err error, cx *App) {
		path := ""
		if len(paths) > 0 {
			path = paths[0]
		}
		done(path, err, cx)
	})
}

func (w *Window) fileDialog(dialog platform.FileDialog, done func(paths []string, err error, cx *App)) {
	w.native.FileDialog(dialog, func(paths []string, err error) {
		w.app.update(func() { done(paths, err, w.app) })
	})
}

// startDirectory returns the absolute path of a folder, or "" if there is none.
// Windows would fail to show the dialog.
func startDirectory(dir string) string {
	if dir == "" {
		return ""
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return ""
	}
	return path
}

// fileName returns the last part of name in a form that every system accepts.
func fileName(name string) string {
	if name == "" {
		return ""
	}
	return strings.ToValidUTF8(filepath.Base(name), "_")
}

// OpenURL opens an address such as "https://example.com" with the app that the
// user has chosen for it. Do not pass addresses from others unchecked: those
// that start with "file:" can run programs.
func (cx *App) OpenURL(address string) error {
	escaped, err := escapeURL(address)
	if err != nil {
		return err
	}
	if err := cx.native.OpenURL(escaped); err != nil {
		return fmt.Errorf("open %q: %w", address, err)
	}
	return nil
}

// RevealFile shows a file or folder in the system's file manager, such as Finder,
// and selects it. On Linux, a file manager that cannot do this shows the folder
// that contains it, and errors of the file manager are only logged.
func (cx *App) RevealFile(path string) error {
	full, err := existingPath(path)
	if err == nil {
		err = cx.native.RevealFile(full)
	}
	if err != nil {
		return fmt.Errorf("reveal %q: %w", path, err)
	}
	return nil
}

// existingPath returns the absolute path of a file or folder. A link counts as
// a file, even if its target is missing.
func existingPath(path string) (string, error) {
	if path == "" {
		return "", errors.New("the path is empty")
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(full); err != nil {
		return "", err
	}
	return full, nil
}

// escapeURL escapes the characters that macOS does not accept in an address,
// such as Korean ones. It rejects what a system could take for a file or an
// option.
func escapeURL(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	if len(u.Scheme) < 2 { // one letter is a drive of Windows
		return "", fmt.Errorf("open %q: the address needs a scheme such as https", address)
	}
	var b strings.Builder
	for i := range len(address) {
		if c := address[i]; c <= ' ' || c >= 0x7f || strings.IndexByte("\"<>\\^`{|}", c) >= 0 {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}
