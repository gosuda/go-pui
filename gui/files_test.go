package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/platform"
)

func (m *mouseTest) files(kind platform.FileKind, x, y float64, paths ...string) (accepted bool) {
	m.w.app.update(func() { accepted = m.w.handleFiles(platform.FileEvent{Kind: kind, X: x, Y: y, Paths: paths}) })
	return accepted
}

func TestDropFiles(t *testing.T) {
	over := RGB(0x123456)
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().
			OnDragMove(func(e DragMoveEvent[FilePaths], _ *Window, _ *App) {
				m.log = append(m.log, fmt.Sprint("move ", e.Position))
			}).
			Child(at(0, 0).OnDrop(m.onDrop("int"))).
			Child(at(50, 50).DragOver(func(d *DivElement, _ FilePaths) { d.Bg(over) }).
				CanDrop(func(files FilePaths) bool { return len(files) == 2 }).
				OnDrop(func(files FilePaths, _ *Window, _ *App) { m.log = append(m.log, fmt.Sprint("drop ", files)) }))
	})
	if m.files(platform.FilesEntered, 10, 10, "/a", "/b") {
		t.Error("an element for another type took the files")
	}
	if !m.files(platform.FilesMoved, 60, 60) || !m.files(platform.FilesMoved, 60, 60) {
		t.Error("the element did not take the files")
	}
	m.draw()
	if _, ok := m.hasQuad(over); !ok {
		t.Error("the element is not marked")
	}
	if !m.files(platform.FilesDropped, 60, 60) {
		t.Error("the drop was refused")
	}
	expectLog(t, m.log, "move {10 10}", "move {60 60}", "drop [/a /b]")
	m.draw()
	if _, ok := m.hasQuad(over); ok || m.w.Dragged() != nil {
		t.Error("the drag did not end")
	}
	m.files(platform.FilesLeft, 0, 0) // AppKit reports the end after a drop too

	m.log = nil
	if m.files(platform.FilesEntered, 60, 60, "/a") || m.files(platform.FilesDropped, 60, 60) {
		t.Error("CanDrop was ignored")
	}
	if m.files(platform.FilesDropped, 60, 60) {
		t.Error("files were dropped twice")
	}
	expectLog(t, m.log, "move {60 60}")
}

func TestFilesLeaveTheWindow(t *testing.T) {
	hover := RGB(0x123456)
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnClick(m.onClick("click")).Hover(func(d *DivElement) { d.Bg(hover) }).
			OnDrop(func(FilePaths, *Window, *App) { m.log = append(m.log, "drop") })
	})
	m.down(10, 10)
	m.files(platform.FilesEntered, 10, 10, "/a")
	if m.files(platform.FilesLeft, 0, 0) || m.w.Dragged() != nil {
		t.Error("the drag did not end")
	}
	m.draw()
	if _, ok := m.hasQuad(hover); ok {
		t.Error("the element is hovered after the files left")
	}
	if m.files(platform.FilesMoved, 10, 10) || m.files(platform.FilesDropped, 10, 10) {
		t.Error("files are taken after they left")
	}
	m.up(10, 10)
	expectLog(t, m.log)
}

func TestFileDropListenerClosesTheWindow(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnDrop(func(_ FilePaths, w *Window, _ *App) { w.closed = true })
	})
	m.files(platform.FilesEntered, 10, 10, "/a")
	if !m.files(platform.FilesDropped, 10, 10) {
		t.Error("the drop was refused")
	}
}

// dragOut is a window with a draggable 7 at the top left. Its files are
// "/<value>", and started says whether macOS takes over the drag.
func dragOut(started *bool) *mouseTest {
	preview := RGB(0x123456)
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().
			Child(at(0, 0).
				OnDrag(7, func(int) Element { return Div().Size(Px(5)).Bg(preview) }).
				DragFiles(func(value int) FilePaths {
					m.log = append(m.log, "paths")
					if value == 0 {
						return nil
					}
					return FilePaths{fmt.Sprint("/", value)}
				})).
			Child(at(50, 50).OnDrop(m.onDrop("int"))).
			Child(at(50, 0).OnDrop(func(files FilePaths, _ *Window, _ *App) { m.log = append(m.log, fmt.Sprint("files ", files)) }))
	})
	m.w.dragFiles = func(paths []string) bool {
		m.log = append(m.log, fmt.Sprint("start ", paths))
		return *started
	}
	return m
}

func TestDragFilesOut(t *testing.T) {
	started, preview := true, RGB(0x123456)
	m := dragOut(&started)
	m.down(10, 10)
	m.drag(0, 0)
	m.drag(99, 99)
	m.draw()
	if _, ok := m.hasQuad(preview); !ok {
		t.Error("no preview inside the window")
	}
	expectLog(t, m.log)
	m.drag(100, 50)
	expectLog(t, m.log, "paths", "start [/7]")
	m.draw()
	if _, ok := m.hasQuad(preview); ok || m.w.Dragged() != nil {
		t.Error("the window still drags the value")
	}

	for range 2 { // the original value returns every time
		if !m.files(platform.FilesEntered, 60, 60, "/7") || m.w.Dragged() != 7 {
			t.Errorf("dragged %v after coming back", m.w.Dragged())
		}
		m.draw()
		if _, ok := m.hasQuad(preview); ok {
			t.Error("the preview covers the icons of macOS")
		}
		if m.files(platform.FilesMoved, 60, 10) {
			t.Error("an element for files took the value")
		}
		m.files(platform.FilesLeft, 0, 0)
		if m.w.Dragged() != nil {
			t.Error("the value stayed in the window")
		}
	}
	m.files(platform.FilesEntered, 60, 60, "/7")
	if !m.files(platform.FilesDropped, 60, 60) {
		t.Error("the drop was refused")
	}
	m.files(platform.FilesEnded, 0, 0)
	expectLog(t, m.log, "paths", "start [/7]", "int 7")

	// A later drag from another app has nothing to do with this one.
	m.log = nil
	m.files(platform.FilesEntered, 60, 10, "/a")
	m.files(platform.FilesDropped, 60, 10)
	expectLog(t, m.log, "files [/a]")
}

func TestDragFilesEndsOutside(t *testing.T) {
	started := true
	m := dragOut(&started)
	m.down(10, 10)
	m.drag(-1, 10)
	m.files(platform.FilesEnded, 0, 0)
	if m.w.mouse.systemDrag != nil {
		t.Error("the drag did not end")
	}
	m.files(platform.FilesEntered, 60, 10, "/a")
	if _, ok := m.w.Dragged().(FilePaths); !ok {
		t.Errorf("dragged %v", m.w.Dragged())
	}
	m.files(platform.FilesEnded, 0, 0)
	if m.w.Dragged() != nil {
		t.Error("the drag did not end inside the window")
	}
}

func TestDragFilesAtEachEdge(t *testing.T) {
	for _, p := range []Point{{-1, 50}, {50, -1}, {100, 50}, {50, 100}} {
		started := true
		m := dragOut(&started)
		m.down(10, 10)
		m.drag(float64(p.X), float64(p.Y))
		expectLog(t, m.log, "paths", "start [/7]")
	}
}

func TestDragFilesRefused(t *testing.T) {
	started := false
	m := dragOut(&started)
	m.down(10, 10)
	m.drag(-10, 10)
	m.drag(-20, 10)
	expectLog(t, m.log, "paths", "start [/7]") // only one try
	m.drag(60, 60)
	m.up(60, 60)
	expectLog(t, m.log, "paths", "start [/7]", "int 7")

	for name, change := range map[string]func(d *DivElement, w *Window){
		"no paths":     func(d *DivElement, _ *Window) { d.DragFiles(func(int) FilePaths { return nil }) },
		"another type": func(d *DivElement, _ *Window) { d.DragFiles(func(string) FilePaths { return FilePaths{"/a"} }) },
		"stopped": func(d *DivElement, w *Window) {
			d.DragFiles(func(int) FilePaths { w.StopDrag(); return FilePaths{"/a"} })
		},
		"none": func(*DivElement, *Window) {},
	} {
		m := newMouseTest(func(m *mouseTest) Element {
			d := at(0, 0).OnDrag(7, nil)
			change(d, m.w)
			return Div().SizeFull().Child(d)
		})
		m.w.dragFiles = func([]string) bool { t.Errorf("%s: macOS got the drag", name); return true }
		m.down(10, 10)
		m.drag(-10, 10)
		if stopped := name == "stopped"; stopped != (m.w.Dragged() == nil) {
			t.Errorf("%s: dragged %v", name, m.w.Dragged())
		}
	}
}
