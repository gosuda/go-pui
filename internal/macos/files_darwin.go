// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/window.rs

package macos

import (
	"os"
	"path/filepath"

	"github.com/ebitengine/purego/objc"
)

// FileKind says what a FileEvent reports.
type FileKind int

const (
	FilesEntered FileKind = iota
	FilesMoved
	FilesLeft // also when the user cancels the drag
	FilesDropped
	FilesEnded // a drag that DragFiles started is over, wherever it was dropped
)

// FileEvent is a step of dragging files over a window, or of a drag that it started.
type FileEvent struct {
	Kind  FileKind
	X, Y  float64  // in points from the top left of the content area; not set for FilesLeft and FilesEnded
	Paths []string // only set for FilesEntered
}

const (
	pasteboardFileURL = "public.file-url"

	dragOperationNone = 0
	dragOperationCopy = 1

	dragIconSize = 32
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

// DragFiles lets the user drop files on other apps. It works only while OnMouse
// handles a drag of the left button, and reports whether macOS took over the
// drag. The window then gets no mouse events until FilesEnded.
func (w *Window) DragFiles(paths []string) bool {
	if w.native == 0 || w.event == 0 {
		return false
	}
	pointer := objc.Send[point](w.event, sel("locationInWindow"))
	frame := rect{point{pointer.X - dragIconSize/2, pointer.Y - dragIconSize/2}, size{dragIconSize, dragIconSize}}
	icons := make(map[string]objc.ID)
	items := class("NSMutableArray").Send(sel("array"))
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		kind := filepath.Ext(path)
		info, err := os.Stat(path)
		folder := err == nil && info.IsDir()
		if folder {
			kind = "/"
		}
		// Unlike an NSString, this can hold a path that is not UTF-8.
		url := class("NSURL").Send(sel("fileURLWithFileSystemRepresentation:isDirectory:relativeToURL:"), path, folder, objc.ID(0))
		icon, ok := icons[kind]
		if !ok {
			icon = fileIcon(kind)
			icons[kind] = icon
		}
		item := class("NSDraggingItem").Send(sel("alloc")).Send(sel("initWithPasteboardWriter:"), url)
		item.Send(sel("setDraggingFrame:contents:"), frame, icon)
		items.Send(sel("addObject:"), item)
		item.Send(sel("release"))
	}
	if objc.Send[uint](items, sel("count")) == 0 {
		return false
	}
	// The delegate is the source because the window can close during the drag.
	if w.view.Send(sel("beginDraggingSessionWithItems:event:source:"), items, w.event, current.delegate) == 0 {
		return false
	}
	current.dragSource = w
	return true
}

// fileIcon returns the icon for a file extension with its dot, or for a folder
// if kind is "/". The icon of the file itself can take long to load, for
// example from a network drive.
func fileIcon(kind string) objc.ID {
	var contentType objc.ID
	switch kind {
	case "/":
		contentType = class("UTType").Send(sel("typeWithIdentifier:"), nsString("public.folder"))
	case "", ".":
	default:
		if extension := nsString(kind[1:]); extension != 0 { // zero if it is not UTF-8
			contentType = class("UTType").Send(sel("typeWithFilenameExtension:"), extension)
		}
	}
	if contentType == 0 {
		contentType = class("UTType").Send(sel("typeWithIdentifier:"), nsString("public.data"))
	}
	return class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("iconForContentType:"), contentType)
}

func dragSourceMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("draggingSession:sourceOperationMaskForDraggingContext:"), Fn: dragSourceOperations},
		{Cmd: sel("draggingSession:endedAtPoint:operation:"), Fn: dragSourceEnded},
	}
}

// dragSourceOperations offers only a copy, so that a drop never removes the file.
func dragSourceOperations(_ objc.ID, _ objc.SEL, _ objc.ID, _ int) uint { return dragOperationCopy }

func dragSourceEnded(_ objc.ID, _ objc.SEL, _ objc.ID, _ point, _ uint) {
	w := current.dragSource
	current.dragSource = nil
	if w != nil && w.onFiles != nil {
		w.onFiles(FileEvent{Kind: FilesEnded})
	}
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
