package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
	"golang.org/x/image/font/gofont/gosmallcaps"

	"github.com/gosuda/go-pui/internal/text"
)

func TestAddFont(t *testing.T) {
	a := &App{text: newTestText(t)}
	name := func(family string) string {
		run := a.text.Shape("a", text.Font{Family: family, Weight: 400}, 16).Runs[0]
		return objc.Send[string](a.text.fonts[run.Font].Send(sel("fontName")), sel("UTF8String"))
	}
	if got, want := name("Go Smallcaps"), name(""); got != want {
		t.Fatalf("font before = %q, want %q", got, want)
	}
	for range 2 { // the second time, it is there already
		if err := a.AddFont(gosmallcaps.TTF); err != nil {
			t.Fatal(err)
		}
		if got := name("Go Smallcaps"); got != "GoSmallcaps" {
			t.Errorf("font = %q", got)
		}
	}
	for _, data := range [][]byte{nil, []byte("not a font")} {
		if err := a.AddFont(data); err == nil {
			t.Errorf("no error for %q", data)
		}
	}
}
