package desktop

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gosuda/go-pui/internal/platform"
	"github.com/gosuda/go-pui/internal/scene"
)

func init() {
	scenarios["files are dragged on Wayland"] = waylandScenario
	scenarios["a window works on Wayland"] = waylandInputScenario
}

func TestWaylandAccepted(t *testing.T) {
	var got []bool
	d := &waylandDrag{onAccepted: func(accepted bool) { got = append(got, accepted) }}
	for _, e := range []struct {
		opcode uint32
		value  uint64
	}{
		{sourceTarget, 1}, {sourceAction, waylandCopy}, {sourceAction, waylandCopy}, {sourceTarget, 0},
		{sourceTarget, 1}, {sourceAction, 0}, {sourceAction, waylandCopy}, {sourceTarget, 0},
	} {
		d.handle(e.opcode, &[2]uint64{e.value})
	}
	if want := []bool{true, false, true, false, true, false}; !slices.Equal(got, want) {
		t.Errorf("accepted %v, want %v", got, want)
	}
}

func TestWaylandDragEnds(t *testing.T) {
	for opcode, want := range map[uint32]bool{sourceDropped: false, sourceCancelled: true, sourceFinished: true} {
		d := &waylandDrag{}
		if d.handle(opcode, &[2]uint64{}); d.over != want {
			t.Errorf("event %d: over is %v, want %v", opcode, d.over, want)
		}
	}
}

// virtualMouse is a mouse of a compositor that is based on wlroots.
type virtualMouse struct {
	conn     net.Conn
	callback uint32
	start    time.Time
}

func newVirtualMouse(socket string) (*virtualMouse, error) {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return nil, err
	}
	m := &virtualMouse{conn: conn, callback: 3, start: time.Now()}
	const manager = "zwlr_virtual_pointer_manager_v1"
	name := uint32(0)
	m.send(1, 1, 2) // wl_display.get_registry
	err = m.sync(func(global uint32, kind string) {
		if kind == manager {
			name = global
		}
	})
	if err == nil && name == 0 {
		err = errors.New("the compositor has no virtual mice")
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	text := make([]byte, (len(manager)+4)&^3)
	copy(text, manager)
	args := []uint32{name, uint32(len(manager) + 1)}
	for i := 0; i < len(text); i += 4 {
		args = append(args, binary.NativeEndian.Uint32(text[i:]))
	}
	// Objects must be numbered in order, and the first callback was 3.
	m.send(2, 0, append(args, 1, 4)...) // wl_registry.bind
	m.send(4, 0, 0, 5)                  // create_virtual_pointer
	m.callback = 6
	return m, m.sync(nil)
}

func (m *virtualMouse) send(object, opcode uint32, args ...uint32) {
	message := binary.NativeEndian.AppendUint32(nil, object)
	message = binary.NativeEndian.AppendUint32(message, uint32(8+4*len(args))<<16|opcode)
	for _, arg := range args {
		message = binary.NativeEndian.AppendUint32(message, arg)
	}
	_, _ = m.conn.Write(message) // sync reports a lost connection
}

// sync waits until the compositor has handled all requests.
func (m *virtualMouse) sync(global func(name uint32, kind string)) error {
	callback := m.callback
	m.callback++
	m.send(1, 0, callback)
	for {
		var head [8]byte
		if _, err := io.ReadFull(m.conn, head[:]); err != nil {
			return err
		}
		object, word := binary.NativeEndian.Uint32(head[:]), binary.NativeEndian.Uint32(head[4:])
		body := make([]byte, word>>16-8)
		if _, err := io.ReadFull(m.conn, body); err != nil {
			return err
		}
		switch {
		case object == 1 && word&0xffff == 0:
			return fmt.Errorf("protocol error %q", body)
		case object == 2 && global != nil:
			size := binary.NativeEndian.Uint32(body[4:])
			global(binary.NativeEndian.Uint32(body), string(body[8:8+size-1]))
		case object == callback:
			return nil
		}
	}
}

func (m *virtualMouse) time() uint32 { return uint32(time.Since(m.start).Milliseconds()) }

func (m *virtualMouse) move(x, y uint32) error {
	m.send(5, 1, m.time(), x, y, 1280, 1024)
	m.send(5, 4) // frame
	err := m.sync(nil)
	time.Sleep(100 * time.Millisecond)
	return err
}

func (m *virtualMouse) press(down bool) error {
	state := uint32(0)
	if down {
		state = 1
	}
	m.send(5, 2, m.time(), 0x110, state) // BTN_LEFT
	m.send(5, 4)
	err := m.sync(nil)
	time.Sleep(100 * time.Millisecond)
	return err
}

// startSway starts a compositor without a screen, which stops when the test
// ends. It returns the environment for its apps.
func startSway(t *testing.T, config string) []string {
	t.Helper()
	sway, err := exec.LookPath("sway")
	if err != nil {
		t.Skip("sway is not installed")
	}
	if os.Geteuid() == 0 {
		t.Skip("sway does not run as root")
	}
	dir := t.TempDir()
	config = "output HEADLESS-1 resolution 1280x1024\ndefault_floating_border none\n" + config
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, v := range os.Environ() {
		if name, _, _ := strings.Cut(v, "="); name != "DISPLAY" && name != "WAYLAND_DISPLAY" && name != "SWAYSOCK" {
			env = append(env, v)
		}
	}
	env = append(env, "XDG_RUNTIME_DIR="+dir)
	log, err := os.Create(filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	server := exec.Command(sway, "-c", filepath.Join(dir, "config"))
	server.Env = append(slices.Clone(env), "WLR_BACKENDS=headless", "WLR_LIBINPUT_NO_DEVICES=1", "WLR_RENDERER=pixman")
	server.Stdout, server.Stderr = log, log
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
		_ = log.Close()
		if t.Failed() {
			text, _ := os.ReadFile(log.Name())
			t.Logf("sway: %s", text)
		}
	})
	var mouse *virtualMouse
	socket := filepath.Join(dir, "wayland-1")
	for range 100 {
		if mouse, err = newVirtualMouse(socket); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	// SDL 3.4.0 crashes if the compositor has no input devices, so this one stays.
	t.Cleanup(func() { _ = mouse.conn.Close() })
	return append(env, "WAYLAND_DISPLAY=wayland-1", "SDL_VIDEO_DRIVER=wayland")
}

func runWayland(t *testing.T, env []string, scenario, mode string) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(slices.Clone(env), scenarioEnv+"="+scenario, "GOPUI_TEST_WAYLAND="+mode)
	timer := time.AfterFunc(40*time.Second, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestWaylandDrag(t *testing.T) {
	env := startSway(t, `for_window [title="^drag"] floating enable
for_window [title="^drag0$"] move absolute position 100 100
for_window [title="^drag1$"] move absolute position 500 100
for_window [title="^drag2$"] move absolute position 100 500
`)
	for _, mode := range []string{"drop", "quit"} {
		t.Run(mode, func(t *testing.T) { runWayland(t, env, "files are dragged on Wayland", mode) })
	}
}

func TestWaylandInput(t *testing.T) {
	for _, tool := range []string{"wtype", "wl-copy", "wl-paste", "grim", "convert"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	env := startSway(t, "for_window [title=\"^input$\"] floating enable, border none, move absolute position 100 100\n")
	runWayland(t, append(env, "LC_ALL=C.UTF-8"), "a window works on Wayland", "input")
}

// waylandInputScenario checks drawing, the mouse, the keyboard, the clipboard
// and sizes. Sway does not maximize floating windows.
func waylandInputScenario() error {
	if os.Getenv("GOPUI_TEST_WAYLAND") != "input" {
		return nil // started by TestScenarios
	}
	mouse, err := newVirtualMouse(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY")))
	if err != nil {
		return err
	}
	defer mouse.conn.Close()
	var failed error
	err = Run(func(a *App) error {
		w, err := openWindow(a, "input", 300, 200)
		if err != nil {
			return err
		}
		f := &field{}
		var keys, clicks []string
		var drawn [2]float64
		w.OnKey(func(e platform.KeyEvent) bool {
			if e.Kind == platform.KeyDown {
				keys = append(keys, fmt.Sprintf("%s %q %v", e.Key, e.Char, e.Control))
			}
			return e.Key == "x"
		})
		w.OnMouse(func(e platform.MouseEvent) {
			if e.Kind == platform.MouseDown || e.Kind == platform.MouseUp {
				clicks = append(clicks, fmt.Sprint(e.Kind, e.X, e.Y, e.Button, e.Clicks))
			}
		})
		w.OnDraw(func(s *scene.Scene, width, height, scale float64) {
			drawn = [2]float64{width, height}
			w.SetInput(f)
			all := scene.Rect{Width: float32(width * scale), Height: float32(height * scale)}
			s.AddQuad(scene.Quad{Bounds: all, Background: scene.Color{R: 1, A: 1}, ContentMask: all})
		})
		do := func(fn func()) {
			done := make(chan struct{})
			a.Dispatch(func() { fn(); close(done) })
			<-done
		}
		// expect waits until got returns want.
		expect := func(what, want string, got func() string) error {
			var last string
			for range 150 {
				if do(func() { last = got() }); last == want {
					return nil
				}
				time.Sleep(20 * time.Millisecond)
			}
			return fmt.Errorf("%s: got %s, want %s", what, last, want)
		}
		shell := func(command string) (string, error) {
			out, err := exec.Command("timeout", "10", "sh", "-c", command).Output()
			if err != nil {
				err = fmt.Errorf("%s: %w", command, err)
			}
			return strings.TrimSpace(string(out)), err
		}
		size := func() string { return fmt.Sprint(drawn, w.IsFullscreen()) }
		check := func() error {
			if err := expect("open", "[300 200] false", size); err != nil {
				return err
			}
			time.Sleep(500 * time.Millisecond)
			color, err := shell("grim -t ppm - | convert - -crop 1x1+250+200 -depth 8 rgb:- | od -An -tu1 | xargs")
			if err != nil || color != "255 0 0" {
				return fmt.Errorf("the screen shows %q (%v)", color, err)
			}

			if err := errors.Join(mouse.move(130, 140), mouse.move(140, 130), mouse.press(true), mouse.press(false)); err != nil {
				return err
			}
			if err := expect("click", "[0 40 30 0 1 1 40 30 0 1]", func() string { return fmt.Sprint(clicks) }); err != nil {
				return err
			}

			if _, err := shell("wtype -s 300 a -s 100 x -s 100 B -s 100 -M ctrl c -m ctrl -s 100 -k Left -s 100 한 -s 300"); err != nil {
				return err
			}
			if err := expect("keys", `[a "a" false x "x" false B "B" false c "" true left "" false 한 "한" false]`, func() string { return fmt.Sprint(keys) }); err != nil {
				return err
			}
			if err := expect("text", `[replace <nil> "a" replace <nil> "B" replace <nil> "한"]`, func() string { return fmt.Sprint(f.log) }); err != nil {
				return err
			}

			do(func() { WriteClipboard("한글 😀") })
			if text, err := shell("wl-paste -n"); err != nil || text != "한글 😀" {
				return fmt.Errorf("another app pasted %q (%v)", text, err)
			}
			if _, err := shell("printf '밖에서' | wl-copy >/dev/null 2>&1"); err != nil {
				return err
			}
			if err := expect("paste", "밖에서", func() string { s, _ := ReadClipboard(); return s }); err != nil {
				return err
			}

			do(func() { w.SetSize(400, 250) })
			if err := expect("resize", "[400 250] false", size); err != nil {
				return err
			}
			do(func() { w.SetFullscreen(true) })
			if err := expect("full screen", "[1280 1024] true", size); err != nil {
				return err
			}
			do(func() { w.SetFullscreen(false) })
			return expect("end full screen", "[400 250] false", size)
		}
		go func() {
			err := check()
			a.Dispatch(func() { failed = err; a.Quit() })
		}()
		return nil
	})
	return errors.Join(err, failed)
}

// waylandScenario runs in the processes that TestWaylandDrag starts. The mode
// "target" is another app that prints its events.
func waylandScenario() error {
	mode := os.Getenv("GOPUI_TEST_WAYLAND")
	if mode == "" {
		return nil // started by TestScenarios
	}
	paths := []string{"/a b", "/한"}
	if mode == "target" {
		return Run(func(a *App) error {
			w, err := a.Open(platform.WindowOptions{Title: "drag2", Placement: platform.Placement{Width: 200, Height: 200}})
			if err != nil {
				return err
			}
			w.OnFiles(func(e platform.FileEvent) bool {
				fmt.Printf("%d %q\n", e.Kind, e.Paths)
				if e.Kind == platform.FilesDropped {
					a.Quit()
				}
				return true
			})
			time.AfterFunc(35*time.Second, func() { a.Dispatch(a.Quit) })
			return nil
		})
	}

	mouse, err := newVirtualMouse(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY")))
	if err != nil {
		return err
	}
	defer mouse.conn.Close()
	var target *exec.Cmd
	var printed strings.Builder
	if mode == "drop" {
		target = exec.Command(os.Args[0])
		target.Env = append(os.Environ(), "GOPUI_TEST_WAYLAND=target")
		target.Stdout, target.Stderr = &printed, os.Stderr
		if err := target.Start(); err != nil {
			return err
		}
		defer func() { _ = target.Process.Kill() }()
	}

	var failed error
	err = Run(func(a *App) error {
		var got [2][]string // the kinds of events, without repeated moves
		moves, movesAfter := 0, 0
		invalid := false // whether the next drag has the wrong number
		canceled := false
		for i := range got {
			w, err := a.Open(platform.WindowOptions{Title: fmt.Sprint("drag", i), Placement: platform.Placement{Width: 200, Height: 200}})
			if err != nil {
				return err
			}
			w.OnFiles(func(e platform.FileEvent) bool {
				kind := fmt.Sprint(e.Kind)
				if e.Kind == platform.FilesEntered && !slices.Equal(e.Paths, paths) {
					kind += fmt.Sprintf(" with %q", e.Paths)
				}
				if n := len(got[i]); e.Kind != platform.FilesMoved || n == 0 || got[i][n-1] != kind {
					got[i] = append(got[i], kind)
				}
				return true
			})
			if i == 0 {
				w.OnMouse(func(e platform.MouseEvent) {
					if a.drag != nil {
						moves++
					} else {
						movesAfter++
					}
					if e.Kind == platform.MouseMove && e.Button == 0 && e.X > 200 {
						if invalid {
							lastPress.origin.serial = 0
						}
						w.DragFiles(append([]string{"relative"}, paths...))
					}
				})
			}
		}
		do := func(fn func()) {
			done := make(chan struct{})
			a.Dispatch(func() { fn(); close(done) })
			<-done
		}
		wait := func(what string, ok func() bool) error {
			for range 150 {
				var reached bool
				do(func() { reached = ok() })
				if reached {
					return nil
				}
				time.Sleep(20 * time.Millisecond)
			}
			var state string
			do(func() { state = fmt.Sprintf("events %q, drag %+v", got, a.drag) })
			return fmt.Errorf("%s: %s", what, state)
		}
		move := func(x, y uint32) func() error {
			return func() error { return errors.Join(mouse.move(x-10, y), mouse.move(x, y)) }
		}
		press := func(down bool) func() error { return func() error { return mouse.press(down) } }
		pull := func() error {
			do(func() { got = [2][]string{} })
			return errors.Join(mouse.move(190, 200), mouse.move(200, 200), mouse.press(true), mouse.move(250, 200), mouse.move(330, 200))
		}
		start := func() error {
			if err := pull(); err != nil {
				return err
			}
			return wait("start", func() bool { return a.drag != nil })
		}
		end := func(what, want string) func() error {
			return func() error {
				begin := time.Now()
				err := wait(what, func() bool { return a.drag == nil })
				if took := time.Since(begin); err == nil && took > waylandTimeout/2 {
					err = fmt.Errorf("%s: the drag ended only after %v", what, took)
				}
				do(func() {
					if events := fmt.Sprint(got[0], got[1]); err == nil && events != want {
						err = fmt.Errorf("%s: events %s, want %s", what, events, want)
					}
				})
				return err
			}
		}
		steps := []func() error{
			start,
			move(600, 200),
			func() error {
				return wait("enter the other window", func() bool { return len(got[1]) >= 2 && !a.drag.refused })
			},
		}
		if mode == "drop" {
			steps = append(steps,
				press(false), end("drop", "[4] [0 1 3]"),

				start, move(200, 200),
				func() error { return wait("come back", func() bool { return len(got[0]) >= 2 }) },
				func() error { do(func() { a.drag.cancel() }); return nil },
				end("cancel", "[0 1 2 4] []"),
				func() error { do(func() { movesAfter = 0 }); return nil },
				move(150, 200), // the compositor must have ended the drag as well
				func() error { return wait("mouse after cancel", func() bool { return movesAfter > 0 }) },
				press(false),

				// Sway cancels a drag with the wrong number.
				func() error { do(func() { invalid = true }); return nil },
				pull,
				func() error { return wait("invalid drag", func() bool { return len(got[0]) > 0 }) },
				end("invalid drag", "[4] []"),
				func() error { do(func() { invalid = false }); return nil },
				press(false),

				// Others ignore it, so the window keeps the mouse.
				move(200, 200), press(true),
				func() error {
					do(func() { a.drag = &fileDrag{cancel: func() { canceled = true }} })
					return nil
				},
				press(false),
				func() error { return wait("ignored drag", func() bool { return canceled }) },
				func() error { do(func() { a.drag = nil }); return nil },

				start, move(900, 800),
				func() error { return wait("refuse", func() bool { return a.drag.refused }) },
				press(false), end("drop on nothing", "[4] []"),

				start, move(200, 600),
				func() error { return wait("accept", func() bool { return !a.drag.refused }) },
				press(false), end("drop on another app", "[4] []"),
				func() error {
					if moves > 0 {
						return fmt.Errorf("%d mouse events during the drags", moves)
					}
					return nil
				},
			)
		}
		go func() {
			time.Sleep(2 * time.Second)
			var err error
			for _, step := range steps {
				if err = step(); err != nil {
					break
				}
			}
			a.Dispatch(func() { failed = err; a.Quit() })
		}()
		return nil
	})
	if mode == "quit" {
		err = errors.Join(err, mouse.press(false))
	}
	if err = errors.Join(err, failed); err != nil || target == nil {
		return err
	}
	if err := target.Wait(); err != nil {
		return fmt.Errorf("the other app: %w", err)
	}
	if want := fmt.Sprintf("0 %q\n3 []\n", paths); printed.String() != want {
		return fmt.Errorf("the other app got %q, want %q", printed.String(), want)
	}
	return nil
}
