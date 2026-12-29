# go-pui

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

**A GPU-accelerated UI framework for Go, modeled on Zed's GPUI.**

go-pui brings the features of [GPUI](https://github.com/zed-industries/gpui) to Go developers who want native desktop apps without an embedded browser. It is not a line-by-line port: the implementation is free to differ, and uses Go libraries where they perform well. Views are Go structs, styling is chained method calls, and frames are drawn through the platform's graphics API.

> [!WARNING]
> go-pui is in early development. Today it opens native windows on macOS, lays out `Div` elements with flexbox and block layout, draws text, rectangles, borders and shadows, redraws views when their state changes, and handles the mouse, the keyboard and text input. The API may change.

```go
func (h *HelloWorld) Render(w *gpui.Window, cx *gpui.Context[HelloWorld]) gpui.Element {
	return gpui.Div().
		Flex().
		JustifyCenter().
		ItemsCenter().
		Size(gpui.Px(500)).
		Bg(gpui.RGB(0x505050)).
		TextColor(gpui.RGB(0xffffff)).
		Child(gpui.Text("Hello, " + h.Text + "!"))
}
```

- **Native rendering.** Metal on macOS first, then Linux and Windows. No webview.
- **Explicit state.** Change a struct, call `cx.Notify()`, and the next frame reflects it. No virtual DOM and no hooks.
- **Layout in Go.** Flexbox and utility-style methods, with no separate markup or stylesheet language.
- **Go, not a binding.** No Rust toolchain or Rust library is needed to build an app.

Contents: [Status](#status) · [Why go-pui](#why-go-pui) · [Example](#example) · [From GPUI to Go](#from-gpui-to-go) · [Open questions](#open-questions) · [Contributing](#contributing) · [License](#license-and-attribution)

## Status

Each stage must run end to end before the next one starts.

| Stage | Scope | State |
|---|---|---|
| Window | Native window and event loop on macOS | Working |
| Renderer | Rectangles, borders and shadows with Metal | Working |
| Layout | `Div`, flexbox and styling methods | Working: flexbox and block layout. Grid is not supported yet |
| Text | Shaping, glyph atlas and text elements; `hello_world` runs | Working: one style per text element, with wrapping and alignment. Underlines, truncation and mixed styles are not supported yet |
| State | Entities, contexts, notifications and subscriptions | Working: views, observers, typed events and updates from goroutines. Globals are not supported yet |
| Input | Mouse, keyboard, focus, actions, key bindings and IME, including Korean composition | In progress: mouse, key events, focus and input method support. Korean composition is covered by tests, but not yet checked with the real input method. Scrolling, drag and drop, actions and key bindings are not supported yet |
| Elements | Images, SVG, scrolling and virtualized lists | Not started |
| Platforms | Linux and Windows | Not started |

To try the current stage on macOS, run this from a checkout. It shows text and a row of squares, and exits when you close the window:

```sh
go run ./examples/hello_world
```

`./examples/input` has two text fields, `./examples/buttons` reacts to the mouse, `./examples/counter` updates an entity from a goroutine, `./examples/layout` arranges boxes that follow the window size, and `./examples/shapes` draws directly on a canvas.

Native calls go through [purego](https://github.com/ebitengine/purego), so building needs no cgo or C toolchain. The module does not build on other operating systems yet.

GPUI also runs in the browser and has experimental iOS support. Both are out of scope for now.

## Why go-pui

GPUI keeps application state in long-lived entities and rebuilds the element tree from that state. A view stays a plain function of its data, while the framework handles layout, text and drawing. Zed's editor is built on it.

go-pui brings that model to Go. It keeps GPUI's concepts and names where they fit, so GPUI's documentation remains a useful guide. It drops the parts that exist only for Rust's ownership rules, and uses goroutines, `context.Context` and `error` in place of async tasks and `Result`.

## Example

This sketch follows GPUI's [`hello_world`](https://github.com/zed-industries/gpui/blob/main/crates/gpui/examples/hello_world.rs) example.

```go
package main

import (
	"log"

	"github.com/gosuda/go-pui/gpui"
)

type HelloWorld struct {
	Text string
}

func (h *HelloWorld) Render(w *gpui.Window, cx *gpui.Context[HelloWorld]) gpui.Element {
	return gpui.Div().
		Flex().
		JustifyCenter().
		ItemsCenter().
		Size(gpui.Px(500)).
		Bg(gpui.RGB(0x505050)).
		TextColor(gpui.RGB(0xffffff)).
		Child(gpui.Text("Hello, " + h.Text + "!"))
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{}, func(cx *gpui.Context[HelloWorld]) *HelloWorld {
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

## From GPUI to Go

| GPUI (Rust) | go-pui | Notes |
|---|---|---|
| `App` | `*App` | Owns application state; used only on the main thread |
| `Entity<T>` | `Entity[T]` | Typed handle to state. Closing a window releases its root view; call `Release` on other entities that observe something |
| `Subscription` | `*Subscription` | Lasts until `Cancel` or the release of either entity, not until the handle drops |
| `Context<T>` | `*Context[T]` | Access to the app while working with one entity |
| `Render` trait | `Render` method | Turns state into an element tree |
| `FocusHandle` | `FocusHandle` | Identifies an element that can have the keyboard focus |
| `EntityInputHandler` | `InputHandler[T]` | Text that input methods can edit; pass it to `HandleInput` while painting |
| `IntoElement` | `Element` interface | Strings are wrapped with `Text` |
| `div().flex()` | `Div().Flex()` | Chained styling methods |
| `Task<T>` and async | Goroutines and `context.Context` | `App.Dispatch` brings results back to the main thread before they touch state |
| `Result<T>` | `(T, error)` | Standard Go error handling |

## Open questions

| Question | Options or constraint |
|---|---|
| Garbage collection | Element trees are rebuilt often, so their allocation must not disturb frame times. `go test -run '^$' -bench Frame ./gpui` measures a frame without Core Text and the GPU: a list of 100 rows takes about 1.1 ms and 1.9 MB on an Apple Silicon Mac. Most of the memory goes to layout nodes and elements |

## Contributing

Feedback on the proposed API and the open questions is the most useful contribution right now. Read the [contribution guide](.github/CONTRIBUTING.md) for the issue and pull request rules. [Open an issue](https://github.com/gosuda/go-pui/issues/new/choose) before starting a large change, or talk to us on [Discord](https://discord.gg/SxSXVkp9JB).

Match GPUI's features, not its code. Before copying or translating any of its code, read the [porting rules](docs/PORTING.md). They cover allowed sources, file headers and third-party notices.

## License and attribution

go-pui is licensed under [Apache-2.0](LICENSE), the same license as GPUI.

The design, and any code ported from it, comes from [GPUI](https://github.com/zed-industries/gpui) by Zed Industries and its contributors. The layout engine is ported from [Taffy](https://github.com/DioxusLabs/taffy), which GPUI uses, under the MIT license. See [NOTICE](NOTICE). go-pui is an independent [GoSuda](https://github.com/gosuda) project and is not affiliated with or endorsed by Zed Industries.
