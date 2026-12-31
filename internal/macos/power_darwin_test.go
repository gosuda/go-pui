package macos

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func init() {
	scenarios["the computer stays awake"] = func() error {
		// held reports whether macOS lists a request of this process.
		held := func(reason string) (bool, error) {
			out, err := exec.Command("pmset", "-g", "assertions").Output()
			for line := range strings.Lines(string(out)) {
				if strings.Contains(line, fmt.Sprintf("pid %d(", os.Getpid())) &&
					strings.Contains(line, "PreventUserIdleSystemSleep") && strings.Contains(line, reason) {
					return true, err
				}
			}
			return false, err
		}
		return Run(func(a *App) error {
			defer a.Quit()
			first, second := a.PreventSleep("go-pui test one"), a.PreventSleep("go-pui test two")
			for _, step := range []struct {
				release  func()
				one, two bool
			}{{func() {}, true, true}, {first, false, true}, {second, false, false}} {
				step.release()
				one, err := held("go-pui test one")
				if err != nil {
					return err
				}
				two, err := held("go-pui test two")
				if err != nil {
					return err
				}
				if one != step.one || two != step.two {
					return fmt.Errorf("requests %v %v, want %v %v", one, two, step.one, step.two)
				}
			}
			a.PreventSleep("")()
			return nil
		})
	}
}
