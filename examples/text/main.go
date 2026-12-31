// Command text shows text styles. Resize the window to see text cut off.
package main

import (
	"log"

	"golang.org/x/image/font/gofont/gosmallcaps"

	"github.com/gosuda/go-pui/gui"
)

const long = "This text is too long for a narrow window, so it wraps or ends early. 긴 글은 줄을 바꾸거나 끝을 줄입니다."

const path = "/Users/me/Documents/Projects/2026/사진/a long name of a file.png"

type styles struct{}

func (*styles) Render(*gui.Window, *gui.Context[styles]) gui.Element {
	return gui.Div().Flex().FlexCol().Gap(gui.Px(12)).P(gui.Px(16)).SizeFull().
		Bg(gui.RGB(0x1f2937)).TextColor(gui.RGB(0xffffff)).
		Child(gui.Div().Italic().Child(gui.Text("Italic"))).
		Child(gui.Div().Italic().FontWeight(gui.Bold).Child(gui.Text("Bold italic"))).
		Child(gui.Div().Underline().Child(gui.Text("Underlined, 밑줄"))).
		Child(gui.Spans(gui.Span("A "), gui.Span("mispeled").WavyUnderline().UnderlineColor(gui.RGB(0xf87171)), gui.Span(" word, 맞춤법"))).
		Child(gui.Div().LineThrough().Child(gui.Text("Struck through, 취소선"))).
		Child(gui.Spans(
			gui.Span("Several "), gui.Span("styles").FontWeight(gui.Bold).TextColor(gui.RGB(0xfbbf24)),
			gui.Span(" in "), gui.Span("one text").Bg(gui.RGB(0x4b5563)), gui.Span(", "),
			gui.Span("한 글에 여러 스타일").Italic().Underline())).
		Child(gui.Div().FontFamily("Menlo", "Consolas", "DejaVu Sans Mono", "AppleMyungjo", "Batang", "Noto Serif CJK KR").
			Child(gui.Text("Fallback fonts, 대체 글꼴"))).
		Child(gui.Div().FontFamily("Go Smallcaps").Child(gui.Text("A font that comes with the app"))).
		Child(gui.Div().FontFeature("liga", 0).FontFeature("tnum", 1).Child(gui.Text("Font features: fi 11:11"))).
		Child(gui.Div().Truncate().Child(gui.Text(long))).
		Child(gui.Div().TruncateStart().Child(gui.Text(path))).
		Child(gui.Div().TruncateMiddle().Child(gui.Text(path))).
		Child(gui.Div().LineClamp(2).Child(gui.Text(long)))
}

func main() {
	err := gui.Run(func(cx *gui.App) error {
		if err := cx.AddFont(gosmallcaps.TTF); err != nil {
			return err
		}
		w, err := gui.OpenWindow(cx, gui.WindowOptions{Title: "Text", Size: gui.Size{Width: 360, Height: 540}},
			func(*gui.Context[styles]) *styles { return &styles{} })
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
