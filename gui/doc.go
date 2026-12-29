// Package gui is a GPU-accelerated UI framework for native desktop apps.
//
// It currently opens native windows on macOS, lays out Div elements in them with
// flexbox and block layout, and draws text, rectangles, borders and shadows.
// Elements respond to the mouse and the keyboard, and text can be edited with
// input methods. State lives in entities, and views turn it into elements. Call
// Run from the main goroutine, and use everything else only from callbacks that
// Run invokes. App.Dispatch is the exception.
package gui
