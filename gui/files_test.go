package gui

import (
	"fmt"
	"testing"

	"github.com/gosuda/go-pui/internal/macos"
)

func (m *mouseTest) files(kind macos.FileKind, x, y float64, paths ...string) (accepted bool) {
	m.w.app.update(func() { accepted = m.w.handleFiles(macos.FileEvent{Kind: kind, X: x, Y: y, Paths: paths}) })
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
	if m.files(macos.FilesEntered, 10, 10, "/a", "/b") {
		t.Error("an element for another type took the files")
	}
	if !m.files(macos.FilesMoved, 60, 60) || !m.files(macos.FilesMoved, 60, 60) {
		t.Error("the element did not take the files")
	}
	m.draw()
	if _, ok := m.hasQuad(over); !ok {
		t.Error("the element is not marked")
	}
	if !m.files(macos.FilesDropped, 60, 60) {
		t.Error("the drop was refused")
	}
	expectLog(t, m.log, "move {10 10}", "move {60 60}", "drop [/a /b]")
	m.draw()
	if _, ok := m.hasQuad(over); ok || m.w.Dragged() != nil {
		t.Error("the drag did not end")
	}
	m.files(macos.FilesLeft, 0, 0) // AppKit reports the end after a drop too

	m.log = nil
	if m.files(macos.FilesEntered, 60, 60, "/a") || m.files(macos.FilesDropped, 60, 60) {
		t.Error("CanDrop was ignored")
	}
	if m.files(macos.FilesDropped, 60, 60) {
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
	m.files(macos.FilesEntered, 10, 10, "/a")
	if m.files(macos.FilesLeft, 0, 0) || m.w.Dragged() != nil {
		t.Error("the drag did not end")
	}
	m.draw()
	if _, ok := m.hasQuad(hover); ok {
		t.Error("the element is hovered after the files left")
	}
	if m.files(macos.FilesMoved, 10, 10) || m.files(macos.FilesDropped, 10, 10) {
		t.Error("files are taken after they left")
	}
	m.up(10, 10)
	expectLog(t, m.log)
}

func TestFileDropListenerClosesTheWindow(t *testing.T) {
	m := newMouseTest(func(m *mouseTest) Element {
		return Div().SizeFull().OnDrop(func(_ FilePaths, w *Window, _ *App) { w.closed = true })
	})
	m.files(macos.FilesEntered, 10, 10, "/a")
	if !m.files(macos.FilesDropped, 10, 10) {
		t.Error("the drop was refused")
	}
}
