package macos

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() {
	scenarios["Finder is asked to show a file"] = func() error {
		dir, err := os.MkdirTemp("", "reveal")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		file := filepath.Join(dir, "a #%.txt")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			return err
		}
		var got []string
		err = Run(func(a *App) error {
			defer a.Quit()
			// A subclass takes the place of Finder.
			workspace := class("NSWorkspace").Send(sel("sharedWorkspace"))
			fake, err := objc.RegisterClass("GoPUITestWorkspace", objc.Send[objc.Class](workspace, sel("class")), nil, nil, []objc.MethodDef{{
				Cmd: sel("activateFileViewerSelectingURLs:"),
				Fn: func(_ objc.ID, _ objc.SEL, urls objc.ID) {
					for i := range objc.Send[uint](urls, sel("count")) {
						got = append(got, goString(urls.Send(sel("objectAtIndex:"), i).Send(sel("path"))))
					}
				},
			}})
			if err != nil {
				return err
			}
			var setClass func(objc.ID, objc.Class) objc.Class
			purego.RegisterLibFunc(&setClass, purego.RTLD_DEFAULT, "object_setClass")
			original := setClass(workspace, fake)
			defer setClass(workspace, original)
			return errors.Join(a.RevealFile(file), a.RevealFile(dir), a.RevealFile("/tmp/a\xff"))
		})
		if err != nil {
			return err
		}
		if len(got) != 3 || !slices.Equal(got[:2], []string{file, dir}) {
			return fmt.Errorf("asked for %q", got)
		}
		return nil
	}
}
