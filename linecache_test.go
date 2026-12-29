package gpui

import (
	"testing"

	"github.com/gosuda/go-pui/internal/macos"
	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/text"
)

// countingText records what it shapes.
type countingText struct {
	fakeText
	log *[]string
}

func (c countingText) Shape(s string, font text.Font, size float32) *text.Line {
	*c.log = append(*c.log, s)
	return c.fakeText.Shape(s, font, size)
}

func TestLinesAreShapedAgainOnlyWhenNeeded(t *testing.T) {
	w := &Window{app: &App{}, native: &macos.Window{}}
	var log []string
	draw := func(content Element) {
		w.app.update(func() {
			w.drawFrame(newCanvas(&scene.Scene{}, Size{100, 100}, 1, countingText{log: &log}), content)
		})
	}
	draw(Div().Child(Text("a")).Child(Text("a")).Child(Text("b")))
	expectLog(t, log, "a", "b")
	draw(Div().Child(Text("a")))
	draw(Div().Child(Text("a")))
	expectLog(t, log, "a", "b")
	draw(Div().Child(Text("b"))) // not in the frame before
	expectLog(t, log, "a", "b", "b")
	draw(Div().TextSize(20).Child(Text("b")))
	draw(Div().TextSize(20).FontWeight(Bold).Child(Text("b")))
	expectLog(t, log, "a", "b", "b", "b", "b")
}
