package macos

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

func TestFixExtension(t *testing.T) {
	for _, test := range []struct {
		path    string
		version int
		want    string
	}{
		{"/a.b/a.sql.s", 15, "/a.b/a.sql"},
		{"/a/a.txtx.txt", 26, "/a/a.txtx"},
		{"/a/a.sql.s", 14, "/a/a.sql.s"},
		{"/a/a.tar.gz", 15, "/a/a.tar.gz"},
		{"/a/a.sql", 15, "/a/a.sql"},
		{"/a/b.a.sql.s", 15, "/a/b.a.sql.s"},
		{"/a.sql.s/b", 15, "/a.sql.s/b"},
	} {
		if got := fixExtension(test.path, test.version); got != test.want {
			t.Errorf("fixExtension(%q, %d) = %q, want %q", test.path, test.version, got, test.want)
		}
	}
	if v := macOSVersion(); v < 11 {
		t.Errorf("macOS version = %d", v)
	}
}

func init() {
	scenarios["dialogs ask for files"] = func() error {
		dir, err := os.MkdirTemp("", "dialog")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if dir, err = filepath.EvalSymlinks(dir); err != nil {
			return err
		}
		var failed *error
		var answers []string
		err = Run(func(a *App) error {
			w, err := openWindow(a, "dialogs", 600, 400)
			if err != nil {
				return err
			}
			sheet := func() objc.ID { return w.native.Send(sel("attachedSheet")) }
			// The save dialog leaves out the /private of temporary folders.
			short := strings.TrimPrefix(dir, "/private")
			answer := func(paths []string, err error) {
				for i := range paths {
					paths[i] = strings.TrimPrefix(paths[i], "/private")
				}
				answers = append(answers, fmt.Sprint(paths, err))
			}
			answered := func(want string) func() bool {
				return func() bool { return len(answers) > 0 && answers[len(answers)-1] == want && sheet() == 0 }
			}
			flag := func(name string) bool { return objc.Send[bool](sheet(), sel(name)) }
			// AppKit does not let programs press the button of its file dialogs.
			accept := func() { w.native.Send(sel("endSheet:returnCode:"), sheet(), modalResponseOK) }
			failed = runSteps(a, []step{
				{"open files", func() {
					w.FileDialog(platform.FileDialog{Multiple: true, Directory: dir}, answer)
				}, func() bool {
					return sheet() != 0 && flag("canChooseFiles") && !flag("canChooseDirectories") && flag("allowsMultipleSelection") &&
						goString(sheet().Send(sel("directoryURL")).Send(sel("path"))) == dir
				}},
				{"cancel", func() { sheet().Send(sel("cancel:"), objc.ID(0)) }, answered("[] <nil>")},
				{"open a folder", func() {
					w.FileDialog(platform.FileDialog{Folders: true, Directory: dir}, answer)
				}, func() bool {
					return sheet() != 0 && !flag("canChooseFiles") && flag("canChooseDirectories") && !flag("allowsMultipleSelection") &&
						slices.Equal(panelPaths(sheet(), false), []string{dir}) // the panel reads the folder in the background
				}},
				{"choose the folder", accept, answered("[" + short + "] <nil>")},
				{"save", func() {
					w.FileDialog(platform.FileDialog{Save: true, Directory: dir, Name: "보고서.txt"}, answer)
				}, func() bool {
					return sheet() != 0 && goString(sheet().Send(sel("nameFieldStringValue"))) == "보고서.txt"
				}},
				// AppKit returns the name in decomposed form.
				{"choose the name", accept, answered("[" + short + "/\u1107\u1169\u1100\u1169\u1109\u1165.txt] <nil>")},
				{"close during a dialog", func() {
					answers = nil
					w.FileDialog(platform.FileDialog{}, answer)
				}, func() bool { return sheet() != 0 }},
				{"close", w.Close, func() bool { return len(answers) == 1 }},
				{"after closing", func() { answers = nil; w.FileDialog(platform.FileDialog{}, answer) }, func() bool {
					return len(answers) == 1 && answers[0] == fmt.Sprint([]string(nil), platform.ErrWindowClosed)
				}},
			})
			return nil
		})
		if err != nil {
			return err
		}
		if *failed != nil {
			return errors.Join(*failed, fmt.Errorf("answers: %q", answers))
		}
		return nil
	}
}
