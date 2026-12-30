package gui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/gosuda/go-pui/internal/system"
)

type model struct{ n int }

func newModel(cx *App) Entity[model] {
	return cx.New(func(*Context[model]) *model { return &model{} })
}

func notify(cx *App, e Entity[model]) {
	e.Update(cx, func(m *model, cx *Context[model]) { m.n++; cx.Notify() })
}

func emit(cx *App, e Entity[model], event any) {
	e.Update(cx, func(_ *model, cx *Context[model]) { cx.Emit(event) })
}

func expectLog(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNotificationsAreCombinedAndRunAfterTheUpdate(t *testing.T) {
	cx := &App{}
	var log []string
	var e Entity[model]
	cx.update(func() {
		e = newModel(cx)
		cx.Observe(e, func(e Entity[model], cx *App) { log = append(log, fmt.Sprint("saw ", e.Read(cx).n)) })
	})
	cx.update(func() {
		notify(cx, e)
		cx.update(func() { notify(cx, e) })
		log = append(log, "end")
	})
	expectLog(t, log, "end", "saw 2")
	cx.update(func() { notify(cx, e) })
	expectLog(t, log, "end", "saw 2", "saw 3")
}

func TestSubscriptionsMissEarlierEvents(t *testing.T) {
	cx := &App{}
	var log []string
	cx.update(func() {
		e := newModel(cx)
		emit(cx, e, 1)
		cx.Subscribe(e, func(_ Entity[model], n int, _ *App) { log = append(log, fmt.Sprint(n)) })
		emit(cx, e, "other type")
		emit(cx, e, 2)
	})
	expectLog(t, log, "2")
}

func TestCancelDuringACallback(t *testing.T) {
	cx := &App{}
	var log []string
	var second *Subscription
	cx.update(func() {
		e := newModel(cx)
		cx.Observe(e, func(Entity[model], *App) { log = append(log, "first"); second.Cancel(); second.Cancel() })
		second = cx.Observe(e, func(Entity[model], *App) { log = append(log, "second") })
		cancelled := cx.Observe(e, func(Entity[model], *App) { log = append(log, "cancelled") })
		cancelled.Cancel() // before it became active
		cx.Observe(e, func(Entity[model], *App) { log = append(log, "third") })
		notify(cx, e)
	})
	expectLog(t, log, "first", "third")
}

func TestReleaseEndsSubscriptions(t *testing.T) {
	cx := &App{}
	var log []string
	add := func(s string) { log = append(log, s) }
	var target, observer Entity[model]
	cx.update(func() {
		target = newModel(cx)
		observer = cx.New(func(cx *Context[model]) *model {
			cx.Observe(target, func(m *model, e Entity[model], cx *Context[model]) { m.n = e.Read(cx).n; add("observe") })
			cx.Subscribe(target, func(_ *model, _ Entity[model], n int, _ *Context[model]) { add("event") })
			cx.ObserveRelease(target, func(*model, Entity[model], *Context[model]) { add("target released") })
			cx.OnRelease(func(m *model, _ *App) { add(fmt.Sprint("observer released with ", m.n)) })
			return &model{}
		})
	})
	cx.update(func() { notify(cx, target); emit(cx, target, 1) })
	expectLog(t, log, "observe", "event")

	log = nil
	cx.update(func() { observer.Release(cx); observer.Release(cx) })
	expectLog(t, log, "observer released with 1")
	cx.update(func() { notify(cx, target); emit(cx, target, 1); target.Release(cx) })
	expectLog(t, log, "observer released with 1")
	s := &target.ref.entityState
	if len(s.observers)+len(s.listeners)+len(s.releases) != 0 {
		t.Error("a released observer is still registered")
	}
}

func TestReleasedEntityIsSilent(t *testing.T) {
	cx := &App{}
	var log []string
	var e Entity[model]
	cx.update(func() {
		e = newModel(cx)
		cx.Observe(e, func(Entity[model], *App) { log = append(log, "observe") })
	})
	cx.update(func() {
		notify(cx, e)
		e.Release(cx)
		notify(cx, e)
		cx.Observe(e, func(Entity[model], *App) { log = append(log, "late") })
		notify(cx, e)
	})
	expectLog(t, log)
	if len(e.ref.observers) != 0 {
		t.Error("a released entity keeps observers")
	}
	if e.Read(cx).n != 3 {
		t.Error("released state is not readable")
	}
}

func TestReadBeforeNewReturnsPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	cx := &App{}
	cx.New(func(cx *Context[model]) *model { return cx.Entity().Read(cx) })
}

func TestWindowTracksTheEntitiesOfItsLastFrame(t *testing.T) {
	cx := &App{}
	w := &Window{app: cx, native: &system.Window{}}
	observed := 0
	var a, b Entity[model]
	cx.update(func() {
		a, b = newModel(cx), newModel(cx)
		cx.Observe(a, func(Entity[model], *App) { observed++ })
	})
	shows := func(e Entity[model]) bool { _, ok := e.ref.windows[w]; return ok }

	cx.update(func() { w.track(func() { a.Read(cx); notify(cx, a) }) })
	if !shows(a) || shows(b) {
		t.Error("first frame tracked the wrong entities")
	}
	cx.update(func() { w.track(func() { notify(cx, a) }) })
	cx.update(func() { w.track(func() { b.Read(cx) }) })
	if shows(a) || !shows(b) {
		t.Error("last frame tracked the wrong entities")
	}
	// Only the first notification came from an entity that no window had shown.
	if observed != 1 {
		t.Errorf("observed %d notifications", observed)
	}
	cx.update(func() { w.track(func() { w.closed = true; a.Read(cx) }) })
	if shows(a) || shows(b) {
		t.Error("a closed window still tracks entities")
	}
}
