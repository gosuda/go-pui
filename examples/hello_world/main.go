// Copyright 2022 - 2025 Zed Industries, Inc.
// Copyright 2026 The go-pui Authors
// SPDX-License-Identifier: Apache-2.0
//
// Ported from GPUI and modified for Go:
// https://github.com/zed-industries/gpui/blob/65540dc32469966a7504550f8c730b05b355ec56/crates/gpui/examples/hello_world.rs

// Command hello_world centers text and a row of colored squares.
package main

import (
	"log"

	"github.com/gosuda/go-pui/gui"
)

type helloWorld struct{}

func (*helloWorld) Render(*gui.Window, *gui.Context[helloWorld]) gui.Element {
	squares := gui.Div().Flex().Gap(gui.Px(8))
	for _, color := range []uint32{0xff0000, 0x008000, 0x0000ff, 0xffff00, 0x000000, 0xffffff} {
		squares.Child(gui.Div().Size(gui.Px(32)).Rounded(6).Bg(gui.RGB(color)).
			Border(1).BorderColor(gui.RGB(0xffffff)))
	}
	return gui.Div().
		Flex().
		FlexCol().
		Gap(gui.Px(12)).
		SizeFull().
		JustifyCenter().
		ItemsCenter().
		Bg(gui.RGB(0x505050)).
		TextXl().
		TextColor(gui.RGB(0xffffff)).
		Child(gui.Text("Hello, World!")).
		Child(gui.Text("안녕하세요, 세계! 👋")).
		Child(squares)
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Hello World", Size: gui.Size{Width: 500, Height: 500}}, func(*gui.Context[helloWorld]) *helloWorld {
			return &helloWorld{}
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
