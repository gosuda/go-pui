// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/src/view.rs

package gpui

import "github.com/gosuda/go-pui/internal/layout"

// Renderer is a *T that can be shown in a window. Render turns its state into
// elements, and runs for every frame.
type Renderer[T any] interface {
	*T
	Render(w *Window, cx *Context[T]) Element
}

// View returns an element that shows an entity inside another view.
func View[T any, V Renderer[T]](e Entity[T]) Element {
	return view(func(w *Window, cx *App) Element {
		return V(e.Read(cx)).Render(w, e.context(cx))
	})
}

type view func(w *Window, cx *App) Element

func (v view) build(b builder) box { return v(b.window, b.window.app).build(b) }

// PaintFunc is an element that fills its parent and draws itself. Bounds is
// its position on the canvas.
type PaintFunc func(c *Canvas, bounds Bounds)

func (fn PaintFunc) build(b builder) box {
	style := layout.DefaultStyle()
	style.Size = layout.Size[layout.Length]{Width: layout.Percent(1), Height: layout.Percent(1)}
	return box{
		node: b.tree.NewLeaf(style, nil),
		paint: func(c *Canvas, bounds Bounds, _ Pixels, _ func(*Canvas)) {
			styled := *c
			styled.style = b.style
			fn(&styled, bounds)
		},
	}
}
