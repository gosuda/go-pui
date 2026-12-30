// Package system is the operating system that the program is built for. The
// packages it chooses from share the types in package platform.
package system

import "github.com/gosuda/go-pui/internal/macos"

type (
	App    = macos.App
	Window = macos.Window
)

// Run starts the app and blocks until it quits.
func Run(start func(*App) error) error { return macos.Run(start) }

// ReadClipboard returns the text on the clipboard, if there is any.
func ReadClipboard() (string, bool) { return macos.ReadClipboard() }

// WriteClipboard replaces the clipboard with text.
func WriteClipboard(text string) { macos.WriteClipboard(text) }

// SVGSize returns the size that an SVG file asks for.
func SVGSize(svg []byte) (width, height float64, err error) { return macos.SVGSize(svg) }

// RasterizeSVG draws an SVG file in the given size.
func RasterizeSVG(svg []byte, width, height int) ([]byte, error) {
	return macos.RasterizeSVG(svg, width, height)
}
