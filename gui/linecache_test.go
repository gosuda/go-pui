package gui

import (
	"reflect"
	"testing"

	"github.com/gosuda/go-pui/internal/scene"
	"github.com/gosuda/go-pui/internal/system"
	"github.com/gosuda/go-pui/internal/text"
)

// countingText records what it shapes.
type countingText struct {
	fakeText
	log *[]string
}

func (c countingText) Shape(s string, font text.Font, size float32, changes ...text.FontChange) *text.Line {
	*c.log = append(*c.log, s)
	return c.fakeText.Shape(s, font, size, changes...)
}

func TestLinesAreShapedAgainOnlyWhenNeeded(t *testing.T) {
	w := &Window{app: &App{}, native: &system.Window{}}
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

	log = nil
	mixed := func(first string, style func(*TextSpan)) {
		span := Span("d")
		style(span)
		draw(Div().Child(Spans(Span(first), span)))
	}
	mixed("c", func(*TextSpan) {})
	mixed("c", func(s *TextSpan) { s.TextColor(ink).Underline() }) // the same shape
	expectLog(t, log, "cd")
	for _, style := range []func(*TextSpan){
		func(s *TextSpan) { s.FontWeight(Bold) },
		func(s *TextSpan) { s.Italic() },
		func(s *TextSpan) { s.FontFamily("Menlo") },
		func(s *TextSpan) { s.FontFeature("tnum", 1) },
	} {
		log = nil
		mixed("c", style)
		mixed("c", style)
		expectLog(t, log, "cd")
	}
	log = nil
	draw(Div().FontFeature("tnum", 1).Child(Text("f")))
	draw(Div().FontFeature("tnum", 1).Child(Div().FontFeature("liga", 0).Child(Text("f"))))
	draw(Div().FontFeature("liga", 0).FontFeature("tnum", 1).Child(Text("f"))) // the same font
	expectLog(t, log, "f", "f")
	log = nil
	draw(Div().FontFamily("Menlo", "Arial").Child(Text("e")))
	draw(Div().FontFamily("Menlo", "Times").Child(Text("e")))
	draw(Div().FontFamily("Menlo", "Times").Child(Text("e")))
	expectLog(t, log, "e", "e")
	log = nil
	draw(Div().Child(Spans(Span("cd").FontFamily("Menlo")))) // changes earlier
	expectLog(t, log, "cd")
}

func TestLinesWithOtherFontChangesAreShapedAgain(t *testing.T) {
	var got [][]text.FontChange
	var cache lineCache
	cache.nextFrame(changeLog{changes: &got})
	font := text.Font{Weight: 400}
	want := [][]text.FontChange{
		{{Font: font}},
		{{Start: 1, Font: font}},
		{{Font: text.Font{Family: "Menlo", Weight: 400}}},
		{{Font: text.Font{Weight: 700}}},
		{{Font: text.Font{Weight: 400, Italic: true}}},
		{{Font: text.Font{Weight: 400, Features: "tnum=1"}}},
	}
	for range 2 {
		for _, changes := range want {
			cache.Shape("ab", font, 16, changes...)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("shaped with %v, want %v", got, want)
	}
}

func TestResetLinesAreShapedAgain(t *testing.T) {
	var got [][]text.FontChange
	var cache lineCache
	font := text.Font{Weight: 400}
	shape := func() { cache.Shape("ab", font, 16, text.FontChange{Font: font}) }
	cache.nextFrame(changeLog{changes: &got})
	shape()
	cache.reset() // drops the lines of this frame
	shape()
	cache.nextFrame(changeLog{changes: &got})
	cache.reset() // drops those of the last one
	shape()
	shape()
	if len(got) != 3 {
		t.Errorf("shaped %d times, want 3", len(got))
	}
}
