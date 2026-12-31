# go-pui

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

**A GPU-accelerated UI framework for Go.**

go-pui is for Go developers who want native desktop apps without an embedded browser. Views are Go structs, styling is chained method calls, and frames are drawn through the platform's graphics API.

> [!WARNING]
> go-pui is in early development. Today it opens windows on macOS, Linux and Windows, lays out `Div` elements with flexbox, grid and block layout, draws text, images, icons, paths, rectangles, borders and shadows, redraws views when their state changes, animates elements, and handles the mouse, scrolling, key bindings, the clipboard and text input. The API may change.

```go
func (h *HelloWorld) Render(w *gui.Window, cx *gui.Context[HelloWorld]) gui.Element {
	return gui.Div().
		Flex().
		JustifyCenter().
		ItemsCenter().
		Size(gui.Px(500)).
		Bg(gui.RGB(0x505050)).
		TextColor(gui.RGB(0xffffff)).
		Child(gui.Text("Hello, " + h.Text + "!"))
}
```

- **Native rendering.** Metal on macOS, Vulkan on Linux and Direct3D 12 on Windows. No webview.
- **Explicit state.** Change a struct, call `cx.Notify()`, and the next frame reflects it. No virtual DOM and no hooks.
- **Layout in Go.** Flexbox, grid and utility-style methods, with no separate markup or stylesheet language.
- **Go, not a binding.** No Rust toolchain or Rust library is needed to build an app.

Contents: [Status](#status) · [Why go-pui](#why-go-pui) · [Example](#example) · [Concepts](#concepts) · [Open questions](#open-questions) · [Contributing](#contributing) · [License](#license-and-attribution)

## Status

Each stage must run end to end before the next one starts.

| Stage | Scope | State |
|---|---|---|
| Window | Native window and event loop on macOS | Working: title, size, minimum size, minimizing, maximizing, full screen, whether a window is active, asking for attention, marking unsaved changes and the document of a window on macOS, asking before closing, restoring windows on several screens, title bars drawn by the app, transparent windows on macOS and X11, the system's dialogs for opening and saving files, showing a file in the file manager, questions with buttons, the menu bar of macOS, and the system's dark mode |
| Renderer | Rectangles, borders and shadows with Metal | Working: also dashed borders, linear gradients and inset shadows |
| Layout | `Div`, flexbox, grid and styling methods | Working: flexbox, grid and block layout |
| Text | Shaping, glyph atlas and text elements; `hello_world` runs | Working: wrapping, alignment, italics, straight and wavy underlines, fallback fonts, fonts that come with the app, OpenType features, truncation at the start, middle or end, and several styles in one text, all in one font size |
| State | Entities, contexts, notifications and subscriptions | Working: views, observers, typed events, globals and updates from goroutines |
| Input | Mouse, keyboard, focus, actions, key bindings and IME, including Korean composition | In progress: mouse, cursor styles, hiding the pointer while typing, drag and drop within a window, dragging files from and to other apps, scrolling, pinch gestures, key events, focus, tab order, actions, key bindings, clipboard text and input method support. Korean composition works with IBus on Linux. On macOS it is covered by tests, but not yet checked with the real input method |
| Elements | Images, SVG, animations, scrolling and virtualized lists | In progress: images, animated GIFs, SVG icons, animations with easing, scroll containers with scrollbars, and `List` and `UniformList`, which only build the visible rows of a list, `ListState.FollowEnd` for chats and logs, and `Deferred` and `Anchored` for menus and popovers, and tooltips. |
| Accessibility | Screen readers and other assistive technology | In progress: text, buttons, text fields and elements described with `Accessible` on macOS, Linux (AT-SPI) and Windows (UI Automation), covered by tests but not yet checked with VoiceOver, Orca or Narrator. Assistive technology cannot move the caret in a text field, and takes a whole paragraph for a line |
| Platforms | Linux and Windows | In progress: apps run on Linux, tested on X11 with a software GPU. On Windows, only the automated tests have run, with keyboard, mouse and input methods untested. On Wayland, drawing, mouse, keyboard, clipboard text, window sizes and dragging files are tested in Sway without a screen, but not input methods. Real GPUs are untested |

To try the current stage on macOS, Linux or Windows, run this from a checkout. It shows text and a row of squares, and exits when you close the window:

```sh
go run ./examples/hello_world
```

`./examples/window` draws its own title bar, changes the size and state of its window and restores it the next time, `./examples/transparent` shows a round window, `./examples/input` has two text fields with key bindings, copy and paste, and a menu bar on macOS, `./examples/buttons` reacts to the mouse, `./examples/menu` opens a dropdown and a context menu, `./examples/tooltip` explains buttons, `./examples/drag` moves cards between columns, `./examples/files` lists files dropped from Finder and lets you drag them back, `./examples/dialogs` asks for files and folders, asks a question, opens a web page, shows a file in the file manager and asks for attention, `./examples/images` fits an image into boxes, `./examples/icons` draws SVG icons, `./examples/paths` draws a chart, curves and lines, `./examples/shapes` draws rectangles, shadows and gradients directly on a canvas, `./examples/text` shows text styles, `./examples/scroll` shows a list of 100,000 rows, `./examples/list` shows messages of different heights, `./examples/zoom` follows a pinch on the trackpad, `./examples/counter` updates an entity from a goroutine, `./examples/theme` follows the system's dark mode and switches the theme of two windows, `./examples/animation` slides and pulses boxes, `./examples/layout` arranges boxes that follow the window size, and `./examples/grid` places the parts of a page in a grid.

Native calls go through [purego](https://github.com/ebitengine/purego), so building needs no cgo or C toolchain. The module does not build on other operating systems yet. On Linux, file dialogs need the desktop portal or `zenity`, opening web pages needs `xdg-open`, showing a file needs a file manager with the `org.freedesktop.FileManager1` interface or `xdg-open`, and following the system's setting for less motion needs the desktop portal.

Browsers and mobile platforms are out of scope for now.

## Why go-pui

go-pui keeps application state in long-lived entities and rebuilds the element tree from that state. A view stays a plain function of its data, while the framework handles layout, text and drawing.

Background work uses ordinary goroutines and `context.Context`, and failures are ordinary `error` values.

## Example

A complete program that opens a window and draws centered text:

```go
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type HelloWorld struct {
	Text string
}

func (h *HelloWorld) Render(w *gui.Window, cx *gui.Context[HelloWorld]) gui.Element {
	return gui.Div().
		Flex().
		JustifyCenter().
		ItemsCenter().
		Size(gui.Px(500)).
		Bg(gui.RGB(0x505050)).
		TextColor(gui.RGB(0xffffff)).
		Child(gui.Text("Hello, " + h.Text + "!"))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{}, func(cx *gui.Context[HelloWorld]) *HelloWorld {
			return &HelloWorld{Text: "World"}
		})
		if err != nil {
			return err
		}
		w.OnClose(cx.Quit)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

## Concepts

| Type | Purpose |
|---|---|
| `*App` | Owns application state; used only on the main thread. `App.Dispatch` brings results from goroutines back to it |
| `Entity[T]` | Typed handle to state. Closing a window releases its root view; call `Release` on other entities that observe something |
| `*Context[T]` | Access to the app while working with one entity |
| `App.Global[G]` | The app's only value of type `G`, such as a theme. `SetGlobal` and `UpdateGlobal` change it and redraw the windows that read it |
| `*Subscription` | Lasts until `Cancel` or the release of either entity |
| `Renderer[T]` | The `Render` method that turns state into an element tree |
| `Element` | A node of that tree. `Div()` makes a box with chained styling methods, `Text` wraps a string, and `List` and `UniformList` make long lists |
| `FocusHandle` | Identifies an element that can have the keyboard focus |
| `KeyBinding` | Runs an action, which is any Go value, when keys are pressed. Add it with `App.BindKeys` and handle the action with `OnAction`; `KeyContext` limits it to a part of the window |
| `ScrollHandle` | Reads and changes the scroll position of an element |
| `InputHandler[T]` | Text that input methods can edit; pass it to `HandleInput` while painting |
| `LinearGradient` | A change from one color to another along a line, mixed in sRGB or Oklab. Pass it to `Div.BgGradient` or `Canvas.PaintGradient` |
| `Path` | A shape made of lines and curves. `Canvas.FillPath` fills it and `Canvas.StrokePath` draws a solid or dashed line along it. The CPU draws its image, which is kept while the shape stays the same |

## Open questions

| Question | Options or constraint |
|---|---|
| Garbage collection | Element trees are rebuilt often, so their allocation must not disturb frame times. `go test -run '^$' -bench Frame ./gui` measures a frame without Core Text and the GPU: a list of 100 rows takes about 1.1 ms and 1.9 MB on an Apple Silicon Mac. Most of the memory goes to layout nodes and elements. `UniformList` avoids this for long lists, because it only builds the visible rows |

## Contributing

Feedback on the proposed API and the open questions is the most useful contribution right now. Read the [contribution guide](.github/CONTRIBUTING.md) for the issue and pull request rules. [Open an issue](https://github.com/gosuda/go-pui/issues/new/choose) before starting a large change, or talk to us on [Discord](https://discord.gg/SxSXVkp9JB).

Before copying or translating code from another project, read the [porting rules](docs/PORTING.md). They cover allowed sources, file headers and third-party notices.

## License and attribution

go-pui is licensed under [Apache-2.0](LICENSE).

The design, and any code ported from it, comes from [GPUI](https://github.com/zed-industries/gpui) by Zed Industries and its contributors. The layout engine is ported from [Taffy](https://github.com/DioxusLabs/taffy), which GPUI uses, under the MIT license. See [NOTICE](NOTICE). go-pui is an independent [GoSuda](https://github.com/gosuda) project and is not affiliated with or endorsed by Zed Industries.
