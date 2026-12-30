package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

const scenarioEnv = "GOPUI_TEST_SCENARIO"

type parentView struct {
	child   Entity[childView]
	renders *[]string
	app     *App
}

type childView struct{ text string }

func (c *childView) Render(*Window, *Context[childView]) Element { return Div().Child(Text(c.text)) }

func (p *parentView) Render(w *Window, cx *Context[parentView]) Element {
	*p.renders = append(*p.renders, p.child.Read(cx).text)
	switch len(*p.renders) {
	case 1:
		go p.app.Dispatch(func() {
			p.child.Update(p.app, func(c *childView, cx *Context[childView]) { c.text = "goroutine"; cx.Notify() })
		})
	case 2:
		go p.app.Dispatch(w.Close)
	}
	return Div().SizeFull().Child(View(p.child))
}

// AppKit needs the main thread and one application per process, so the scenario
// runs from TestMain in its own process.
func scenario() error {
	var renders, ends []string
	var child Entity[childView]
	err := Run(func(cx *App) error {
		w, err := OpenWindow(cx, WindowOptions{Size: Size{200, 100}}, func(cx *Context[parentView]) *parentView {
			cx.OnRelease(func(*parentView, *App) { ends = append(ends, "released"); cx.Quit() })
			child = cx.New(func(*Context[childView]) *childView { return &childView{text: "start"} })
			return &parentView{child: child, renders: &renders, app: cx.App}
		})
		if err != nil {
			return err
		}
		w.OnClose(func() { ends = append(ends, "closed") })
		return nil
	})
	if err != nil {
		return err
	}
	if len(child.ref.windows) != 0 {
		return errors.New("the closed window still tracks entities")
	}
	if got := fmt.Sprint(renders, ends); got != "[start goroutine] [closed released]" {
		return errors.New("got " + got)
	}
	return nil
}

type animatedView struct {
	progress []float32
	ended    int // frames after the end
}

func (v *animatedView) Render(w *Window, cx *Context[animatedView]) Element {
	return Animate("a", Animation{Duration: 100 * time.Millisecond}, func(t float32) Element {
		v.progress = append(v.progress, t)
		if t == 1 {
			if v.ended++; v.ended == 1 {
				time.AfterFunc(300*time.Millisecond, func() { cx.Dispatch(w.Close) })
			}
		}
		return Div()
	})
}

// animationScenario ends only if the display asks for the frames of an animation.
func animationScenario() error {
	v := &animatedView{}
	err := Run(func(cx *App) error {
		cx.reduceMotion = nil // whatever this machine is set to
		w, err := OpenWindow(cx, WindowOptions{Size: Size{200, 100}}, func(*Context[animatedView]) *animatedView { return v })
		if err != nil {
			return err
		}
		w.OnClose(cx.Quit)
		return nil
	})
	if err == nil && v.progress[0] != 0 {
		return fmt.Errorf("progress %v does not start at 0", v.progress)
	}
	if err == nil && v.ended > 5 { // others can ask for a frame too
		return fmt.Errorf("%d frames after the end", v.ended)
	}
	return err
}

func TestMain(m *testing.M) {
	scenarios := map[string]func() error{"views": scenario, "animation": animationScenario}
	if run := scenarios[os.Getenv(scenarioEnv)]; run != nil {
		if err := run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestNotifyFromAGoroutineRedrawsAndCloseReleasesTheView(t *testing.T) { runScenario(t, "views") }

func TestAnimationRunsInAWindow(t *testing.T) { runScenario(t, "animation") }

func runScenario(t *testing.T, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), scenarioEnv+"="+name)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v (%v)\n%s", err, ctx.Err(), out)
	}
}
