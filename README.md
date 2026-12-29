# go-pui

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

**GPUI, Zed's GPU-accelerated UI framework, ported to Go.**

go-pui is a port of [GPUI](https://github.com/zed-industries/gpui) for Go developers who want native desktop apps without an embedded browser. Views are Go structs, styling is chained method calls, and frames are drawn through the platform's graphics API.

> [!WARNING]
> go-pui is in early development. Today it opens native windows on macOS, lays out `Div` elements with flexbox and block layout, and draws text, rectangles, borders and shadows. The state and input described below are the intended design.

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
- **A port, not a binding.** No Rust toolchain or Rust library is needed to build an app.

Contents: [Status](#status) · [Why go-pui](#why-go-pui) · [Proposed API](#proposed-api) · [From GPUI to Go](#from-gpui-to-go) · [Open questions](#open-questions) · [Contributing](#contributing) · [License](#license-and-attribution)

## Status

Each stage must run end to end before the next one starts.

| Stage | Scope | State |
|---|---|---|
| Window | Native window and event loop on macOS | Working |
| Renderer | Rectangles, borders and shadows with Metal | Working |
| Layout | `Div`, flexbox and styling methods | Working: flexbox and block layout. Grid is not supported yet |
| Text | Shaping, glyph atlas and text elements; `hello_world` runs | Working: one style per text element, with wrapping and alignment. Underlines, truncation and mixed styles are not supported yet |
| State | Entities, contexts, notifications and subscriptions | Not started |
| Input | Mouse, keyboard, focus, actions, key bindings and IME, including Korean composition | Not started |
| Elements | Images, SVG, scrolling and virtualized lists | Not started |
| Platforms | Linux and Windows | Not started |

To try the current stage on macOS, run this from a checkout. It shows text and a row of squares, and exits when you close the window:

```sh
go run ./examples/hello_world
```

`./examples/layout` arranges boxes that follow the window size, and `./examples/shapes` draws directly on a canvas.

Native calls go through [purego](https://github.com/ebitengine/purego), so building needs no cgo or C toolchain. The module does not build on other operating systems yet.

GPUI also runs in the browser and has experimental iOS support. Both are out of scope for now.

## Why go-pui

GPUI keeps application state in long-lived entities and rebuilds the element tree from that state. A view stays a plain function of its data, while the framework handles layout, text and drawing. Zed's editor is built on it.

go-pui brings that model to Go. It keeps GPUI's concepts and names where they fit, so GPUI's documentation remains a useful guide. It drops the parts that exist only for Rust's ownership rules, and uses goroutines, `context.Context` and `error` in place of async tasks and `Result`.

## Proposed API

This sketch follows GPUI's [`hello_world`](https://github.com/zed-industries/gpui/blob/main/crates/gpui/examples/hello_world.rs) example. It does not compile yet, and names may change.

```go
package main

import (
	"log"

	gpui "github.com/gosuda/go-pui"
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
		return gpui.OpenWindow(cx, gpui.WindowOptions{}, func(cx *gpui.Context[HelloWorld]) *HelloWorld {
			return &HelloWorld{Text: "World"}
		})
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

## From GPUI to Go

| GPUI (Rust) | go-pui (proposed) | Notes |
|---|---|---|
| `App` | `*App` | Owns application state; used only on the main thread |
| `Entity<T>` | `Entity[T]` | Typed handle to state owned by the app |
| `Context<T>` | `*Context[T]` | Access to the app while working with one entity |
| `Render` trait | `Render` method | Turns state into an element tree |
| `IntoElement` | `Element` interface | Strings are wrapped with `Text` |
| `div().flex()` | `Div().Flex()` | Chained styling methods |
| `Task<T>` and async | Goroutines and `context.Context` | Results return to the main thread before touching state |
| `Result<T>` | `(T, error)` | Standard Go error handling |

## Open questions

| Question | Options or constraint |
|---|---|
| Entity lifetime | Rust releases an entity when its last handle drops; Go needs an explicit rule for entities and their subscriptions |
| Garbage collection | Element trees are rebuilt often, so their allocation must not disturb frame times |

## Contributing

Feedback on the proposed API and the open questions is the most useful contribution right now. Read the [contribution guide](CONTRIBUTING.md) for the issue and pull request rules. [Open an issue](https://github.com/gosuda/go-pui/issues/new/choose) before starting a large change, or talk to us on [Discord](https://discord.gg/SxSXVkp9JB).

Before porting code from GPUI, read the [porting rules](PORTING.md). They cover allowed sources, file headers and third-party notices.

## License and attribution

go-pui is licensed under [Apache-2.0](LICENSE), the same license as GPUI.

The design, and any code ported from it, comes from [GPUI](https://github.com/zed-industries/gpui) by Zed Industries and its contributors. The layout engine is ported from [Taffy](https://github.com/DioxusLabs/taffy), which GPUI uses, under the MIT license. See [NOTICE](NOTICE). go-pui is an independent [GoSuda](https://github.com/gosuda) project and is not affiliated with or endorsed by Zed Industries.
