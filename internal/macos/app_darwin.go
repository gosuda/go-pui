// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui_platform_macos/src/platform.rs

// Package macos implements windows and the event loop with AppKit, without cgo.
// Everything in it except App.Dispatch must be called on the main thread.
package macos

import (
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	activationPolicyRegular     = 0
	eventTypeApplicationDefined = 15
)

// AppKit only works on the main thread, and init runs on it.
func init() { runtime.LockOSThread() }

// App is the running AppKit application.
type App struct {
	native     objc.ID
	delegate   objc.ID
	viewClass  objc.ID
	renderer   *renderer // created with the first window
	text       *TextSystem
	dispatcher *dispatcher
	start      func(*App) error
	startErr   error
	windows    map[objc.ID]*Window // by NSWindow
	views      map[objc.ID]*Window // by content view

	menus menuBar

	accessibleClass objc.ID
	accessibles     map[objc.ID]accessible

	onDarkMode func()

	dragSource *Window // that started the current drag with DragFiles, or nil
}

// AppKit has one application per process, so its delegate callbacks find it here.
var current *App

var loadAppKit = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
	if err != nil {
		return fmt.Errorf("load AppKit: %w", err)
	}
	return nil
})

// Run starts the application, calls start once it has launched, and blocks
// until Quit. It returns the error from start. It can run once per process.
func Run(start func(*App) error) error {
	if err := loadAppKit(); err != nil {
		return err
	}
	if !objc.Send[bool](class("NSThread"), sel("isMainThread")) {
		return errors.New("Run must be called from the main goroutine")
	}
	if current != nil {
		return errors.New("Run can only be called once per process")
	}

	delegateMethods := []objc.MethodDef{
		{Cmd: sel("applicationDidFinishLaunching:"), Fn: didFinishLaunching},
		{Cmd: sel("windowShouldClose:"), Fn: windowShouldClose},
		{Cmd: sel("windowWillClose:"), Fn: windowWillClose},
		{Cmd: sel("observeValueForKeyPath:ofObject:change:context:"), Fn: observeValue},
	}
	delegateMethods = append(delegateMethods, dragSourceMethods()...)
	delegateMethods = append(delegateMethods, windowStateMethods()...)
	delegateMethods = append(delegateMethods, menuMethods()...)
	delegateClass, err := objc.RegisterClass("GoPUIDelegate", objc.GetClass("NSObject"), nil, nil, delegateMethods)
	if err != nil {
		return fmt.Errorf("register delegate: %w", err)
	}

	viewMethods := []objc.MethodDef{
		{Cmd: sel("makeBackingLayer"), Fn: makeBackingLayer},
		{Cmd: sel("displayLayer:"), Fn: displayLayer},
		{Cmd: sel("displayLinkFired:"), Fn: displayLinkFired},
		{Cmd: sel("viewDidChangeBackingProperties"), Fn: viewDidChangeBackingProperties},
		{Cmd: sel("acceptsFirstMouse:"), Fn: acceptsFirstMouse},
		{Cmd: sel("_opaqueRectForWindowMoveWhenInTitlebar"), Fn: opaqueTitleBarRect},
		{Cmd: sel("resetCursorRects"), Fn: resetCursorRects},
		{Cmd: sel("acceptsFirstResponder"), Fn: acceptsFirstResponder},
		{Cmd: sel("keyDown:"), Fn: keyDown},
		{Cmd: sel("keyUp:"), Fn: keyChanged},
		{Cmd: sel("flagsChanged:"), Fn: keyChanged},
		{Cmd: sel("performKeyEquivalent:"), Fn: performKeyEquivalent},
	}
	viewMethods = append(viewMethods, textInputMethods()...)
	viewMethods = append(viewMethods, fileDropMethods()...)
	viewMethods = append(viewMethods, accessibleViewMethods()...)
	for _, name := range mouseSelectors {
		viewMethods = append(viewMethods, objc.MethodDef{Cmd: sel(name), Fn: mouseEvent})
	}
	viewClass, err := objc.RegisterClass("GoPUIView", objc.GetClass("NSView"),
		[]*objc.Protocol{objc.GetProtocol("NSTextInputClient")}, nil, viewMethods)
	if err != nil {
		return fmt.Errorf("register view: %w", err)
	}
	accessibleClass, err := objc.RegisterClass("GoPUIAccessible", objc.GetClass("NSAccessibilityElement"), nil, nil, accessibleMethods())
	if err != nil {
		return fmt.Errorf("register accessible element: %w", err)
	}

	if err := keyboard.load(); err != nil {
		return err
	}
	dispatcher, err := newDispatcher()
	if err != nil {
		return err
	}

	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))

	app := &App{
		native:     class("NSApplication").Send(sel("sharedApplication")),
		delegate:   objc.ID(delegateClass).Send(sel("new")),
		viewClass:  objc.ID(viewClass),
		dispatcher: dispatcher,
		start:      start,
		windows:    make(map[objc.ID]*Window),
		views:      make(map[objc.ID]*Window),

		accessibleClass: objc.ID(accessibleClass),
		accessibles:     make(map[objc.ID]accessible),
	}
	current = app
	app.native.Send(sel("setDelegate:"), app.delegate)
	app.native.Send(sel("run"))
	return app.startErr
}

// Quit stops the event loop, which makes Run return.
func (a *App) Quit() {
	a.native.Send(sel("stop:"), objc.ID(0))
	// AppKit checks for stop only after it handles an event, so send one.
	event := class("NSEvent").Send(
		sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		uint(eventTypeApplicationDefined), point{}, uint(0), float64(0), 0, objc.ID(0), int16(0), 0, 0,
	)
	a.native.Send(sel("postEvent:atStart:"), event, true)
}

// Text returns the text system. It is nil until a window has opened.
func (a *App) Text() *TextSystem { return a.text }

func didFinishLaunching(_ objc.ID, _ objc.SEL, _ objc.ID) {
	app := current
	// Setting this before launch leaves the menu bar of an unbundled app unclickable.
	app.native.Send(sel("setActivationPolicy:"), activationPolicyRegular)
	app.native.Send(sel("activateIgnoringOtherApps:"), true)
	if err := app.start(app); err != nil {
		app.startErr = err
		app.Quit()
	}
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), s)
}
