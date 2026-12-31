package desktop

import (
	"fmt"
	"os/exec"

	"github.com/Zyko0/go-sdl3/sdl"
)

func init() {
	scenarios["real keys hide the pointer"] = func() error {
		stop, err := startOpenbox()
		if err != nil {
			return err
		}
		defer stop()
		var failed *error
		var command error
		err = Run(func(a *App) error {
			w, err := openWindow(a, "pointer", 300, 200)
			if err != nil {
				return err
			}
			w.SetInput(&field{})
			run := func(line string) func() {
				return func() {
					if out, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil {
						command = fmt.Errorf("%s: %w: %s", line, err, out)
					}
				}
			}
			move := "xdotool mousemove --window $(xdotool search --name '^pointer$' | tail -n 1) "
			failed = runSteps(a, []step{
				{"open", func() {}, func() bool { return w.IsActive() && w.native.TextInputActive() }},
				{"move over the window", run(move + "40 30"), func() bool { return sdl.GetMouseFocus() == w.native }},
				{"type", run("xdotool key a"), func() bool { return !sdl.CursorVisible() }},
				{"type again", run("xdotool key b sleep 0.3"), func() bool { return !sdl.CursorVisible() }},
				{"move the mouse", run(move + "60 50"), sdl.CursorVisible},
			})
			return nil
		})
		if err != nil {
			return err
		}
		if command != nil {
			return command
		}
		return *failed
	}
}
