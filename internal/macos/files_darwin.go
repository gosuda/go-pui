// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import "github.com/ebitengine/purego/objc"

// FileKind says what a FileEvent reports.
type FileKind int

const (
	FilesEntered FileKind = iota
	FilesMoved
	FilesLeft // also when the user cancels the drag
	FilesDropped
)

// FileEvent is a step of dragging files from another app over a window.
type FileEvent struct {
	Kind  FileKind
	X, Y  float64  // in points from the top left of the content area; not set for FilesLeft
	Paths []string // only set for FilesEntered
}

const (
	pasteboardFileURL = "public.file-url"

	dragOperationNone = 0
	dragOperationCopy = 1
)

func fileDropMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("draggingEntered:"), Fn: draggingEntered},
		{Cmd: sel("draggingUpdated:"), Fn: draggingUpdated},
		{Cmd: sel("draggingExited:"), Fn: draggingLeft},
		{Cmd: sel("draggingEnded:"), Fn: draggingLeft},
		{Cmd: sel("performDragOperation:"), Fn: performDragOperation},
	}
}

func acceptFiles(view objc.ID) {
	view.Send(sel("registerForDraggedTypes:"), class("NSArray").Send(sel("arrayWithObject:"), nsString(pasteboardFileURL)))
}

// OnFiles sets the function that receives files dragged from other apps. It
// reports whether the window takes them at that position.
func (w *Window) OnFiles(fn func(FileEvent) bool) { w.onFiles = fn }

func draggingEntered(view objc.ID, _ objc.SEL, info objc.ID) uint {
	paths := filePaths(info.Send(sel("draggingPasteboard")))
	if len(paths) == 0 {
		return dragOperationNone
	}
	return dragOperation(sendFiles(view, info, FileEvent{Kind: FilesEntered, Paths: paths}))
}

func draggingUpdated(view objc.ID, _ objc.SEL, info objc.ID) uint {
	return dragOperation(sendFiles(view, info, FileEvent{Kind: FilesMoved}))
}

func performDragOperation(view objc.ID, _ objc.SEL, info objc.ID) bool {
	return sendFiles(view, info, FileEvent{Kind: FilesDropped})
}

// draggingLeft gets no information about the drag if it left the window.
func draggingLeft(view objc.ID, _ objc.SEL, _ objc.ID) {
	if w := current.views[view]; w != nil && w.onFiles != nil {
		w.onFiles(FileEvent{Kind: FilesLeft})
	}
}

func dragOperation(accepted bool) uint {
	if accepted {
		return dragOperationCopy
	}
	return dragOperationNone
}

func sendFiles(view, info objc.ID, e FileEvent) bool {
	w := current.views[view]
	if w == nil || w.onFiles == nil {
		return false
	}
	position := objc.Send[point](info, sel("draggingLocation"))
	e.X = position.X
	e.Y = objc.Send[rect](view, sel("bounds")).Size.Height - position.Y // AppKit measures from the bottom
	return w.onFiles(e)
}

// filePaths returns the paths of the files on a pasteboard.
func filePaths(pasteboard objc.ID) []string {
	classes := class("NSArray").Send(sel("arrayWithObject:"), class("NSURL"))
	urls := pasteboard.Send(sel("readObjectsForClasses:options:"), classes, objc.ID(0))
	var paths []string
	for i := range objc.Send[uint](urls, sel("count")) {
		url := urls.Send(sel("objectAtIndex:"), i)
		// Some apps refer to a file by its number, and filePathURL looks up its
		// path. It is nil if the file is gone, and for web addresses.
		if url = url.Send(sel("filePathURL")); url != 0 {
			paths = append(paths, objc.Send[string](url.Send(sel("path")), sel("UTF8String")))
		}
	}
	return paths
}
