package main

import (
	"strings"
	"testing"

	"github.com/gosuda/go-pui/gui"
)

func edit(t *testing.T, content string, fn func(f *textInput, cx *gui.Context[textInput])) *textInput {
	t.Helper()
	cx := &gui.App{}
	e := newTextInput(cx, "")
	e.Update(cx, func(f *textInput, cx *gui.Context[textInput]) {
		f.content = content
		f.moveTo(len(content))
		fn(f, cx)
	})
	return e.Read(cx)
}

func expect(t *testing.T, f *textInput, content string, selected span) {
	t.Helper()
	if f.content != content || f.selected != selected {
		t.Errorf("content %q, selected %v, want %q, %v", f.content, f.selected, content, selected)
	}
}

func TestKoreanComposition(t *testing.T) {
	// The emoji takes two UTF-16 units and four bytes.
	edit(t, "😀", func(f *textInput, cx *gui.Context[textInput]) {
		for _, s := range []string{"ㅎ", "하", "한"} {
			f.ReplaceAndMarkTextInRange(nil, s, &gui.UTF16Range{Start: 1, End: 1}, nil, cx)
			expect(t, f, "😀"+s, span{7, 7})
			if r, ok := f.MarkedTextRange(nil, cx); !ok || r != (gui.UTF16Range{Start: 2, End: 3}) {
				t.Errorf("marked %v %v", r, ok)
			}
		}
		f.ReplaceTextInRange(nil, "한", nil, cx)
		if f.marked != nil {
			t.Error("the text is still marked")
		}
		f.ReplaceAndMarkTextInRange(nil, "ㄱ", &gui.UTF16Range{Start: 1, End: 1}, nil, cx)
		f.ReplaceAndMarkTextInRange(nil, "", &gui.UTF16Range{}, nil, cx)
		expect(t, f, "😀한", span{7, 7})
		if f.marked != nil {
			t.Error("empty text is marked")
		}
		f.moveTo(0)
		f.ReplaceAndMarkTextInRange(nil, "ㄱ", &gui.UTF16Range{Start: 5, End: 9}, nil, cx)
		expect(t, f, "ㄱ😀한", span{3, 3})
		f.ReplaceTextInRange(&gui.UTF16Range{Start: 3, End: 4}, "글", nil, cx)
		expect(t, f, "ㄱ😀글", span{10, 10})
	})
}

func TestEditingActions(t *testing.T) {
	const family = "👨‍👩‍👧"
	const all = "한" + family
	type action = func(*textInput, *gui.Context[textInput])
	do := func(name string) action {
		return func(f *textInput, cx *gui.Context[textInput]) {
			switch name {
			case "left":
				f.left(left{}, nil, cx)
			case "right":
				f.right(right{}, nil, cx)
			case "select left":
				f.selectLeft(selectLeft{}, nil, cx)
			case "select right":
				f.selectRight(selectRight{}, nil, cx)
			case "select all":
				f.selectAll(selectAll{}, nil, cx)
			case "home":
				f.home(home{}, nil, cx)
			case "end":
				f.end(end{}, nil, cx)
			case "backspace":
				f.backspace(backspace{}, nil, cx)
			case "delete":
				f.deleteNext(deleteNext{}, nil, cx)
			default:
				t.Fatal(name)
			}
		}
	}
	for _, tt := range []struct {
		actions  []string
		content  string
		selected span
	}{
		{[]string{"backspace"}, "한", span{3, 3}},
		{[]string{"left"}, all, span{3, 3}},
		{[]string{"home", "right"}, all, span{3, 3}},
		{[]string{"home", "end"}, all, span{len(all), len(all)}},
		{[]string{"home", "delete"}, family, span{0, 0}},
		{[]string{"select left"}, all, span{3, len(all)}},
		{[]string{"left", "select left", "select right", "select right"}, all, span{3, len(all)}},
		{[]string{"select all", "left"}, all, span{0, 0}},
		{[]string{"select all", "right"}, all, span{len(all), len(all)}},
		{[]string{"select all", "backspace"}, "", span{0, 0}},
		{[]string{"select all", "delete"}, "", span{0, 0}},
	} {
		t.Run(strings.Join(tt.actions, ", "), func(t *testing.T) {
			f := edit(t, all, func(f *textInput, cx *gui.Context[textInput]) {
				for _, name := range tt.actions {
					do(name)(f, cx)
				}
			})
			expect(t, f, tt.content, tt.selected)
		})
	}
}

func TestBindingsAreValid(t *testing.T) {
	if err := new(gui.App).BindKeys(bindings...); err != nil {
		t.Error(err)
	}
}
