//go:build linux || windows

package desktop

import (
	"github.com/Zyko0/go-sdl3/sdl"

	"github.com/gosuda/go-pui/internal/platform"
)

// fileDrag is a drag that DragFiles started.
type fileDrag struct {
	window *Window
	paths  []string
}

// OnFiles sets the function that receives files dragged over the window. SDL
// only tells which files they are once they are dropped, so for files from other
// apps the function gets FilesEntered and FilesDropped together.
func (w *Window) OnFiles(fn func(platform.FileEvent) bool) { w.onFiles = fn }

func (w *Window) fileDrop(e *sdl.DropEvent) {
	send := func(kind platform.FileKind, paths []string) {
		if w.onFiles != nil {
			x, y := w.toPoints(e.X, e.Y)
			w.onFiles(platform.FileEvent{Kind: kind, X: x, Y: y, Paths: paths})
		}
	}
	drag := w.app.drag
	switch e.Type {
	case sdl.EVENT_DROP_BEGIN:
		w.dropped, w.filesInside = nil, false
	case sdl.EVENT_DROP_POSITION:
		switch {
		case drag == nil:
		case w.filesInside:
			send(platform.FilesMoved, nil)
		default:
			w.filesInside = true
			send(platform.FilesEntered, drag.paths)
		}
	case sdl.EVENT_DROP_FILE:
		w.dropped = append(w.dropped, e.Data)
	case sdl.EVENT_DROP_COMPLETE:
		paths, inside := w.dropped, w.filesInside
		w.dropped, w.filesInside = nil, false
		switch {
		case len(paths) > 0:
			if !inside {
				send(platform.FilesEntered, paths)
			}
			if w.native != nil {
				send(platform.FilesDropped, nil)
			}
		case inside && w.onFiles != nil:
			w.onFiles(platform.FileEvent{Kind: platform.FilesLeft})
		}
	}
}
