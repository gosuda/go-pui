package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/gosuda/go-pui/internal/platform"
)

// The programs that SDL and OpenURL start. They write down their arguments, and
// zenity answers with what the test has written.
const (
	fakeZenity = `#!/bin/sh
if [ "$1" = --version ]; then echo 4.0.0; exit 0; fi
printf '%s\n' "$@" > "$GOPUI_TEST_DIR/args"
cat "$GOPUI_TEST_DIR/answer"
exit "$(cat "$GOPUI_TEST_DIR/status")"
`
	fakeOpen = `#!/bin/sh
printf '%s\n' "$@" > "$GOPUI_TEST_DIR/url"
`
)

func init() {
	scenarios["dialogs ask for files"] = func() error {
		dir := os.Getenv("GOPUI_TEST_DIR")
		if dir == "" {
			return restartWithFakes()
		}
		defer os.RemoveAll(dir)
		read := func(name string) string {
			data, _ := os.ReadFile(filepath.Join(dir, name))
			return string(data)
		}
		var failed *error
		var answers []string
		err := Run(func(a *App) error {
			w, err := openWindow(a, "dialogs", 300, 200)
			if err != nil {
				return err
			}
			// ask shows a dialog that ends with the output and exit code of zenity.
			ask := func(dialog platform.FileDialog, output, status string) func() {
				return func() {
					answers = nil
					err := errors.Join(
						os.WriteFile(filepath.Join(dir, "answer"), []byte(output), 0o600),
						os.WriteFile(filepath.Join(dir, "status"), []byte(status), 0o600),
					)
					if err != nil {
						answers = append(answers, err.Error())
						return
					}
					w.FileDialog(dialog, func(paths []string, err error) {
						answers = append(answers, fmt.Sprintf("%q %v", paths, err))
					})
				}
			}
			answered := func(want string, args ...string) func() bool {
				return func() bool {
					if len(answers) != 1 || answers[0] != want {
						return false
					}
					got := "\n" + read("args")
					for _, arg := range args {
						if !strings.Contains(got, "\n"+arg+"\n") {
							return false
						}
					}
					return a.openDialogs == 0
				}
			}
			failed = runSteps(a, []step{
				{"open files", ask(platform.FileDialog{Multiple: true, Directory: "/tmp"}, "/tmp/a b\n/tmp/보고서\n", "0"),
					answered(`["/tmp/a b" "/tmp/보고서"] <nil>`, "--multiple", "--filename\n/tmp/")},
				{"open a folder", ask(platform.FileDialog{Folders: true}, "/tmp\n", "0"), answered(`["/tmp"] <nil>`, "--directory")},
				{"save", ask(platform.FileDialog{Save: true, Directory: "/tmp", Name: "a.txt"}, "/tmp/a.txt\n", "0"),
					answered(`["/tmp/a.txt"] <nil>`, "--save", "--filename\n/tmp/a.txt")},
				{"cancel", ask(platform.FileDialog{}, "", "1"), answered("[] <nil>")},
				{"fail", ask(platform.FileDialog{}, "", "2"), answered(fmt.Sprintf("[] %v", errDialog))},
				{"open an address", func() {
					answers = nil
					if err := a.OpenURL("https://example.com/?a=b&c"); err != nil {
						answers = append(answers, err.Error())
					}
				}, func() bool { return read("url") == "https://example.com/?a=b&c\n" }},
				{"after closing", func() { w.Close(); ask(platform.FileDialog{}, "", "0")() },
					answered(fmt.Sprintf("[] %v", platform.ErrWindowClosed))},
			})
			return nil
		})
		if err != nil {
			return err
		}
		if *failed != nil {
			return fmt.Errorf("%w\nanswers: %q\narguments: %q", *failed, answers, read("args"))
		}
		return nil
	}
}

// restartWithFakes starts the test again, as C code does not see changes that Go
// makes to the environment.
func restartWithFakes() error {
	dir, err := os.MkdirTemp("", "dialog")
	if err != nil {
		return err
	}
	for name, script := range map[string]string{"zenity": fakeZenity, "xdg-open": fakeOpen} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			return err
		}
	}
	for name, value := range map[string]string{
		"GOPUI_TEST_DIR":         dir,
		"SDL_FILE_DIALOG_DRIVER": "zenity",
		"PATH":                   dir + ":" + os.Getenv("PATH"),
	} {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return syscall.Exec("/proc/self/exe", os.Args, os.Environ())
}
