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

	gpui "github.com/gosuda/go-pui"
)

type helloWorld struct{}

func (*helloWorld) Render(*gpui.Window, *gpui.Context[helloWorld]) gpui.Element {
	squares := gpui.Div().Flex().Gap(gpui.Px(8))
	for _, color := range []uint32{0xff0000, 0x008000, 0x0000ff, 0xffff00, 0x000000, 0xffffff} {
		squares.Child(gpui.Div().Size(gpui.Px(32)).Rounded(6).Bg(gpui.RGB(color)).
			Border(1).BorderColor(gpui.RGB(0xffffff)))
	}
	return gpui.Div().
		Flex().
		FlexCol().
		Gap(gpui.Px(12)).
		SizeFull().
		JustifyCenter().
		ItemsCenter().
		Bg(gpui.RGB(0x505050)).
		TextXl().
		TextColor(gpui.RGB(0xffffff)).
		Child(gpui.Text("Hello, World!")).
		Child(gpui.Text("안녕하세요, 세계! 👋")).
		Child(squares)
}

func main() {
	err := gpui.Run(func(cx *gpui.App) error {
		w, err := gpui.OpenWindow(cx, gpui.WindowOptions{Title: "Hello World", Size: gpui.Size{Width: 500, Height: 500}}, func(*gpui.Context[helloWorld]) *helloWorld {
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
