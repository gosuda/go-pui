package main

import (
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

func TestEditingKeys(t *testing.T) {
	shift, command := gui.Modifiers{Shift: true}, gui.Modifiers{Platform: true}
	const family = "👨‍👩‍👧"
	for _, tt := range []struct {
		name     string
		keys     []gui.KeyDownEvent
		content  string
		selected span
	}{
		{"backspace", []gui.KeyDownEvent{{Key: "backspace"}}, "한", span{3, 3}},
		{"left", []gui.KeyDownEvent{{Key: "left"}}, "한" + family, span{3, 3}},
		{"delete", []gui.KeyDownEvent{{Key: "home"}, {Key: "delete"}}, family, span{0, 0}},
		{"select left", []gui.KeyDownEvent{{Key: "left", Modifiers: shift}}, "한" + family, span{3, 3 + len(family)}},
		{"select back and forth", []gui.KeyDownEvent{{Key: "left"}, {Key: "left", Modifiers: shift}, {Key: "right", Modifiers: shift}, {Key: "right", Modifiers: shift}}, "한" + family, span{3, 3 + len(family)}},
		{"collapse left", []gui.KeyDownEvent{{Key: "a", Modifiers: command}, {Key: "left"}}, "한" + family, span{0, 0}},
		{"delete all", []gui.KeyDownEvent{{Key: "a", Modifiers: command}, {Key: "backspace"}}, "", span{0, 0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := edit(t, "한"+family, func(f *textInput, cx *gui.Context[textInput]) {
				for _, e := range tt.keys {
					f.onKeyDown(e, nil, cx)
				}
			})
			expect(t, f, tt.content, tt.selected)
		})
	}
}
