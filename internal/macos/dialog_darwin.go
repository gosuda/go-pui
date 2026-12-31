// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/platform.rs

package macos

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/ebitengine/purego/objc"

	"github.com/gosuda/go-pui/internal/platform"
)

const (
	modalResponseCancel = 0
	modalResponseOK     = 1
)

// FileDialog asks for files in a sheet of the window. It calls done from the
// event loop, without paths if the user cancels.
func (w *Window) FileDialog(dialog platform.FileDialog, done func(paths []string, err error)) {
	// Showing the sheet draws the window.
	current.Dispatch(func() {
		if w.native == 0 {
			done(nil, platform.ErrWindowClosed)
			return
		}
		panel := filePanel(dialog)
		if panel == 0 {
			done(nil, errors.New("macOS could not create the dialog"))
			return
		}
		panel.Send(sel("retain"))
		handler := objc.NewBlock(func(_ objc.Block, response int) {
			var paths []string
			if response == modalResponseOK {
				paths = panelPaths(panel, dialog.Save)
			}
			panel.Send(sel("autorelease"))
			// The sheet is still open here.
			current.Dispatch(func() { done(paths, nil) })
		})
		defer handler.Release() // AppKit keeps its own reference
		panel.Send(sel("beginSheetModalForWindow:completionHandler:"), w.native, handler)
	})
}

// filePanel returns an NSSavePanel or its subclass NSOpenPanel, or 0.
func filePanel(dialog platform.FileDialog) objc.ID {
	var panel objc.ID
	if dialog.Save {
		if panel = class("NSSavePanel").Send(sel("savePanel")); panel == 0 {
			return 0
		}
		if dialog.Name != "" {
			panel.Send(sel("setNameFieldStringValue:"), nsString(dialog.Name))
		}
	} else {
		if panel = class("NSOpenPanel").Send(sel("openPanel")); panel == 0 {
			return 0
		}
		panel.Send(sel("setCanChooseFiles:"), !dialog.Folders)
		panel.Send(sel("setCanChooseDirectories:"), dialog.Folders)
		panel.Send(sel("setAllowsMultipleSelection:"), dialog.Multiple)
		panel.Send(sel("setResolvesAliases:"), false)
	}
	panel.Send(sel("setCanCreateDirectories:"), true)
	if dialog.Directory != "" {
		url := class("NSURL").Send(sel("fileURLWithFileSystemRepresentation:isDirectory:relativeToURL:"), dialog.Directory, true, objc.ID(0))
		panel.Send(sel("setDirectoryURL:"), url)
	}
	return panel
}

func panelPaths(panel objc.ID, save bool) []string {
	if save {
		path := objc.Send[string](panel.Send(sel("URL")).Send(sel("path")), sel("UTF8String"))
		if path == "" {
			return nil
		}
		return []string{fixExtension(path, macOSVersion())}
	}
	var paths []string
	urls := panel.Send(sel("URLs"))
	for i := range objc.Send[uint](urls, sel("count")) {
		url := urls.Send(sel("objectAtIndex:"), i)
		if objc.Send[bool](url, sel("isFileURL")) {
			paths = append(paths, objc.Send[string](url.Send(sel("path")), sel("UTF8String")))
		}
	}
	return paths
}

// fixExtension removes an extension that macOS 15 and later sometimes add:
// "a.sql" becomes "a.sql.s", and "a.txtx" becomes "a.txtx.txt".
// See https://github.com/zed-industries/zed/issues/16969.
func fixExtension(path string, version int) string {
	parts := strings.Split(path[strings.LastIndexByte(path, '/')+1:], ".")
	if version >= 15 && len(parts) == 3 && strings.HasPrefix(parts[1], parts[2]) {
		return strings.TrimSuffix(path, "."+parts[2])
	}
	return path
}

// macOSVersion returns the major version, or 0 if it is unknown.
func macOSVersion() int {
	version, err := syscall.Sysctl("kern.osproductversion")
	if err != nil {
		return 0
	}
	major, _, _ := strings.Cut(version, ".")
	n, _ := strconv.Atoi(major)
	return n
}

// OpenURL opens an address with the app that the user has chosen for it.
func (a *App) OpenURL(address string) error {
	url := class("NSURL").Send(sel("URLWithString:"), nsString(address))
	if url == 0 {
		return errors.New("the address is not valid")
	}
	if !objc.Send[bool](class("NSWorkspace").Send(sel("sharedWorkspace")), sel("openURL:"), url) {
		return errors.New("no app could open it")
	}
	return nil
}

// RevealFile shows a file or folder in Finder and selects it.
func (a *App) RevealFile(path string) error {
	url := fileURL(path)
	if url == 0 {
		return errors.New("the path is not valid")
	}
	class("NSWorkspace").Send(sel("sharedWorkspace")).
		Send(sel("activateFileViewerSelectingURLs:"), class("NSArray").Send(sel("arrayWithObject:"), url))
	return nil
}

// fileURL returns the NSURL of a file or folder.
func fileURL(path string) objc.ID {
	info, err := os.Stat(path)
	folder := err == nil && info.IsDir()
	// Unlike an NSString, this can hold a path that is not UTF-8.
	return class("NSURL").Send(sel("fileURLWithFileSystemRepresentation:isDirectory:relativeToURL:"), path, folder, objc.ID(0))
}
