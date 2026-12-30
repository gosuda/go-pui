//go:build linux || windows

package desktop

import (
	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

// OnFiles sets the function that receives files dragged over the window. SDL
// only tells which files they are once they are dropped, so the function gets
// FilesEntered and FilesDropped together.
func (w *Window) OnFiles(fn func(platform.FileEvent) bool) { w.onFiles = fn }

// DragFiles reports false, as SDL cannot drag files to other apps.
func (w *Window) DragFiles([]string) bool { return false }

func (w *Window) fileDrop(e *sdl.DropEvent) {
	switch e.Type {
	case sdl.EVENT_DROP_BEGIN:
		w.dropped = nil
	case sdl.EVENT_DROP_FILE:
		w.dropped = append(w.dropped, e.Data)
	case sdl.EVENT_DROP_COMPLETE:
		paths := w.dropped
		w.dropped = nil
		if len(paths) == 0 || w.onFiles == nil { // the drag left the window
			return
		}
		x, y := w.toPoints(e.X, e.Y)
		w.onFiles(platform.FileEvent{Kind: platform.FilesEntered, X: x, Y: y, Paths: paths})
		w.onFiles(platform.FileEvent{Kind: platform.FilesDropped, X: x, Y: y})
	}
}
