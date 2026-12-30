package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/system"
)

type (
	theme    struct{ name string }
	fontSize int
	otherInt int
)

func TestGlobalsAreFoundByType(t *testing.T) {
	cx := &App{}
	cx.update(func() {
		if got := cx.Global[theme](); got != (theme{}) {
			t.Errorf("unset global = %v, want the zero value", got)
		}
		cx.SetGlobal(theme{"dark"})
		cx.SetGlobal(fontSize(12))
		cx.UpdateGlobal(func(n *fontSize) { *n += 2 })
		cx.UpdateGlobal(func(n *otherInt) { *n += 5 })
		cx.SetGlobal[fmt.Stringer](testStringer{})
	})
	if a, b, c := cx.Global[theme](), cx.Global[fontSize](), cx.Global[otherInt](); a.name != "dark" || b != 14 || c != 5 {
		t.Errorf("globals = %v, %v, %v", a, b, c)
	}
	if got := cx.Global[fmt.Stringer]().String(); got != "stringer" {
		t.Errorf("global of an interface type = %q", got)
	}
}

type testStringer struct{}

func (testStringer) String() string { return "stringer" }

func TestObserveGlobal(t *testing.T) {
	cx := &App{}
	var log []string
	var e Entity[model]
	var sub *Subscription
	cx.update(func() {
		sub = cx.ObserveGlobal[fontSize](func(cx *App) { log = append(log, fmt.Sprint("app ", cx.Global[fontSize]())) })
		e = cx.New(func(cx *Context[model]) *model {
			cx.ObserveGlobal[fontSize](func(m *model, cx *Context[model]) {
				m.n = int(cx.Global[fontSize]())
				log = append(log, fmt.Sprint("entity ", m.n))
			})
			return &model{}
		})
	})
	cx.update(func() {
		cx.SetGlobal(fontSize(1))
		cx.SetGlobal(fontSize(2))
		cx.SetGlobal(theme{"dark"})
		log = append(log, "end")
	})
	expectLog(t, log, "end", "app 2", "entity 2")

	log = nil
	cx.update(func() { e.Release(cx) })
	cx.update(func() { cx.SetGlobal(fontSize(3)) })
	expectLog(t, log, "app 3")
	sub.Cancel()
	cx.update(func() { cx.SetGlobal(fontSize(4)) })
	expectLog(t, log, "app 3")
}

func TestWindowTracksTheGlobalsItReads(t *testing.T) {
	cx := &App{}
	w := &Window{app: cx, native: &system.Window{}}
	shows := func() bool { _, ok := cx.global[theme]().windows[w]; return ok }
	cx.update(func() { w.track(func() { cx.Global[theme]() }) }) // before it is set
	if !shows() {
		t.Error("the window does not track the global that it read")
	}
	cx.update(func() { w.track(func() { cx.Global[fontSize]() }) })
	if shows() {
		t.Error("the window still tracks a global that it no longer reads")
	}
}
