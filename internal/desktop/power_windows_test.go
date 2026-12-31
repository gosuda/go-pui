package desktop

import (
	"fmt"
	"os/exec"
	"strings"
)

func init() {
	scenarios["the computer stays awake"] = func() error {
		// powercfg only lists requests for administrators, as in CI.
		requests := func() (string, error) {
			out, err := exec.Command("powercfg", "/requests").CombinedOutput()
			if err != nil {
				err = fmt.Errorf("powercfg: %w: %s", err, out)
			}
			return string(out), err
		}
		return Run(func(a *App) error {
			defer a.Quit()
			first, second := a.PreventSleep("go-pui test one"), a.PreventSleep("go-pui test two")
			for _, step := range []struct {
				release  func()
				one, two bool
			}{{func() {}, true, true}, {first, false, true}, {second, false, false}} {
				step.release()
				list, err := requests()
				if err != nil {
					return err
				}
				if strings.Contains(list, "go-pui test one") != step.one || strings.Contains(list, "go-pui test two") != step.two {
					return fmt.Errorf("want requests %v %v, got:\n%s", step.one, step.two, list)
				}
			}
			return nil
		})
	}
}
