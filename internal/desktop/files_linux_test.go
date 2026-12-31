package desktop

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/gosuda/go-pui/internal/platform"
)

func init() {
	scenarios["files are dragged between windows"] = func() error { return dragScenario(false) }
	scenarios["the app quits during a drag of files"] = func() error { return dragScenario(true) }
}

func TestFileList(t *testing.T) {
	got := string(fileList([]string{"/a b", "/한#1%"}))
	if want := "file:///a%20b\r\nfile:///%ED%95%9C%231%25\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// otherApp is a target of drags with its own connection to the X server.
type otherApp struct {
	conn   *xgb.Conn
	window xproto.Window
	accept bool
	got    chan string // the messages and the files, without repeated positions
}

func openOtherApp(x, y int16, accept bool) (*otherApp, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, err
	}
	o := &otherApp{conn: conn, accept: accept, got: make(chan string, 100)}
	atom := func(name string) xproto.Atom {
		reply, atomErr := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if atomErr != nil {
			err = errors.Join(err, atomErr)
			return 0
		}
		return reply.Atom
	}
	names := map[xproto.Atom]string{}
	for _, name := range []string{"XdndEnter", "XdndPosition", "XdndLeave", "XdndDrop"} {
		names[atom(name)] = name
	}
	aware, status, finished := atom("XdndAware"), atom("XdndStatus"), atom("XdndFinished")
	selection, list, targets, copies := atom("XdndSelection"), atom("text/uri-list"), atom("TARGETS"), atom("XdndActionCopy")
	if err != nil {
		return nil, err
	}
	if o.window, err = xproto.NewWindowId(conn); err != nil {
		return nil, err
	}
	screen := xproto.Setup(conn).DefaultScreen(conn)
	err = xproto.CreateWindowChecked(conn, screen.RootDepth, o.window, screen.Root, x, y, 100, 100, 0, xproto.WindowClassInputOutput,
		screen.RootVisual, xproto.CwOverrideRedirect, []uint32{1}).Check()
	if err != nil {
		return nil, err
	}
	version := make([]byte, 4)
	xgb.Put32(version, 5)
	xproto.ChangeProperty(conn, xproto.PropModeReplace, o.window, aware, xproto.AtomAtom, 32, 1, version)
	if err := xproto.MapWindowChecked(conn, o.window).Check(); err != nil {
		return nil, err
	}
	send := func(to uint32, kind xproto.Atom, data ...uint32) {
		message := xproto.ClientMessageEvent{Format: 32, Window: xproto.Window(to), Type: kind,
			Data: xproto.ClientMessageDataUnionData32New(append([]uint32{uint32(o.window)}, data...))}
		xproto.SendEvent(conn, false, xproto.Window(to), 0, string(message.Bytes()))
	}
	convert := func(target xproto.Atom) {
		xproto.ConvertSelection(conn, o.window, selection, target, target, xproto.TimeCurrentTime)
	}
	go func() {
		defer close(o.got)
		last, source, position := "", uint32(0), uint32(0)
		for {
			event, xerr := conn.WaitForEvent()
			if event == nil && xerr == nil {
				return
			}
			switch e := event.(type) {
			case xproto.ClientMessageEvent:
				name := names[e.Type]
				if name == "" {
					continue
				}
				switch {
				case name == "XdndDrop":
					o.got <- fmt.Sprint(name, " at ", position>>16, " ", position&0xffff)
				case name != last:
					o.got <- name
				}
				last, source = name, e.Data.Data32[0]
				switch name {
				case "XdndPosition":
					position = e.Data.Data32[2]
					accept := uint32(0)
					if o.accept {
						accept = 1
					}
					send(source, status, accept, 0, 0, uint32(copies))
				case "XdndDrop":
					convert(targets)
				}
			case xproto.SelectionNotifyEvent:
				if e.Property == 0 {
					o.got <- "refused"
					continue
				}
				reply, err := xproto.GetProperty(conn, true, o.window, e.Property, xproto.GetPropertyTypeAny, 0, 1<<16).Reply()
				if err != nil {
					o.got <- err.Error()
					continue
				}
				switch e.Target {
				case targets:
					var formats []xproto.Atom
					for i := 0; i+4 <= len(reply.Value); i += 4 {
						formats = append(formats, xproto.Atom(xgb.Get32(reply.Value[i:])))
					}
					if !slices.Equal(formats, []xproto.Atom{targets, list}) {
						o.got <- fmt.Sprint("formats ", formats)
					}
					convert(copies) // not a format
					convert(list)
				case list:
					o.got <- string(reply.Value)
					send(source, finished, 1, uint32(copies), 0, 0)
				}
			}
		}
	}()
	return o, nil
}

// messages returns what the app got so far.
func (o *otherApp) messages() []string {
	var all []string
	for {
		select {
		case m := <-o.got:
			all = append(all, m)
		default:
			return all
		}
	}
}

// dragScenario drags files with the mouse from one window to other windows.
func dragScenario(quit bool) error {
	stop, err := startOpenbox()
	if err != nil {
		return err
	}
	defer stop()
	taker, err := openOtherApp(100, 450, true)
	if err != nil {
		return err
	}
	defer taker.conn.Close()
	refuser, err := openOtherApp(300, 450, false)
	if err != nil {
		return err
	}
	defer refuser.conn.Close()

	paths := []string{"/a b", "/한"}
	var failed error
	err = Run(func(a *App) error {
		var got [2][]string // the kinds of events, without repeated moves
		var windows [2]*Window
		moves := 0
		for i := range windows {
			w, err := a.Open(platform.WindowOptions{
				Title: fmt.Sprint("drag", i), Placement: platform.Placement{X: float64(100 + 400*i), Y: 150, Width: 200, Height: 200},
			})
			if err != nil {
				return err
			}
			windows[i] = w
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
		}
		source := windows[0]
		source.OnMouse(func(e platform.MouseEvent) {
			if a.drag != nil {
				moves++
			}
			if e.Kind == platform.MouseMove && e.Button == 0 && e.X > 200 {
				source.DragFiles(append([]string{"relative"}, paths...))
			}
		})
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
		mouse := func(args string) error {
			out, err := exec.Command("sh", "-c", "xdotool "+args+" sleep 0.1").CombinedOutput()
			if err != nil {
				return fmt.Errorf("xdotool %s: %w: %s", args, err, out)
			}
			return nil
		}
		in := func(i, x int) string {
			return fmt.Sprintf("mousemove --window $(xdotool search --name '^drag%d$' | tail -n 1) %d 100", i, x)
		}
		start := func() error {
			do(func() { got = [2][]string{} })
			taker.messages()
			refuser.messages()
			err := mouse(in(0, 100) + " sleep 0.1 mousedown 1 sleep 0.1 mousemove_relative 40 0 sleep 0.1 mousemove_relative 80 0")
			if err != nil {
				return err
			}
			return wait("start", func() bool { return a.drag != nil })
		}
		end := func(what, want string) error {
			begin := time.Now()
			err := wait(what, func() bool { return a.drag == nil })
			if took := time.Since(begin); err == nil && took > xdndTimeout/2 {
				err = fmt.Errorf("%s: the drag ended only after %v", what, took)
			}
			do(func() {
				if events := fmt.Sprint(got[0], got[1]); err == nil && events != want {
					err = fmt.Errorf("%s: events %s, want %s", what, events, want)
				}
			})
			return err
		}
		messages := func(what string, o *otherApp, want ...string) error {
			if got := o.messages(); !slices.Equal(got, want) {
				return fmt.Errorf("%s: messages %q, want %q", what, got, want)
			}
			return nil
		}
		steps := []func() error{
			start,
			func() error { return mouse(in(1, 90) + " sleep 0.1 " + in(1, 100)) },
			func() error {
				return wait("enter the other window", func() bool { return len(got[1]) >= 2 && !a.drag.refused })
			},
		}
		if !quit {
			steps = append(steps,
				func() error { return mouse("mouseup 1") },
				func() error { return end("drop", "[4] [0 1 3]") },

				start,
				func() error { return mouse(in(0, 90) + " sleep 0.1 " + in(0, 100)) },
				func() error { return wait("come back", func() bool { return len(got[0]) >= 2 }) },
				func() error { return mouse("key Escape") },
				func() error { return end("cancel", "[0 1 2 4] []") },
				func() error { return mouse("mouseup 1") },

				start,
				func() error { return mouse("mousemove 340 490 sleep 0.1 mousemove 350 500") },
				func() error { return wait("refuse", func() bool { return a.drag.refused }) },
				func() error { return mouse("mousemove 140 490 sleep 0.1 mousemove 150 500") },
				func() error { return wait("accept", func() bool { return !a.drag.refused }) },
				func() error { return messages("leave", refuser, "XdndEnter", "XdndPosition", "XdndLeave") },
				func() error { return mouse("mouseup 1") },
				func() error { return end("drop on another app", "[4] []") },
				func() error {
					return messages("drop on another app", taker, "XdndEnter", "XdndPosition", "XdndDrop at 150 500", "refused", string(fileList(paths)))
				},

				start,
				func() error { return mouse("mousemove 340 490 sleep 0.1 mousemove 350 500 sleep 0.1 mouseup 1") },
				func() error { return end("drop where it is refused", "[4] []") },
				func() error {
					return messages("drop where it is refused", refuser, "XdndEnter", "XdndPosition", "XdndLeave")
				},
				func() error {
					if moves > 0 {
						return fmt.Errorf("%d mouse events during the drags", moves)
					}
					return nil
				},
			)
		}
		go func() {
			time.Sleep(time.Second)
			var err error
			for _, step := range steps {
				if err = step(); err != nil {
					break
				}
			}
			if err != nil {
				_ = exec.Command("xdotool", "mouseup", "1").Run()
			}
			a.Dispatch(func() { failed = err; a.Quit() })
		}()
		return nil
	})
	if quit && err == nil && failed == nil {
		// The button is still pressed, but the source must have left.
		time.Sleep(200 * time.Millisecond)
		out, _ := exec.Command("xdotool", "mousemove", "150", "500", "sleep", "0.2", "mouseup", "1").CombinedOutput()
		if got := taker.messages(); len(got) > 0 {
			failed = fmt.Errorf("after the end another app got %s (%s)", strings.Join(got, " "), out)
		}
	}
	return errors.Join(err, failed)
}
