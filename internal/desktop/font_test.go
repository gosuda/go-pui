//go:build linux || windows

package desktop

import (
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gosmallcaps"

	"github.com/gosuda/go-pui/internal/text"
)

func TestAddFont(t *testing.T) {
	a := &App{} // no window has opened
	if err := a.loadText(); err != nil {
		t.Fatal(err)
	}
	name := func(family string) string {
		run := a.text.Shape("a", text.Font{Family: family, Weight: 400}, 16).Runs[0]
		name, _ := a.text.fontMap.FontMetadata(a.text.fonts[run.Font].face.Font)
		return name
	}
	standard := name("")
	if got := name("Go Smallcaps"); got != standard {
		t.Fatalf("font before = %q, want %q", got, standard)
	}
	for _, data := range [][]byte{gosmallcaps.TTF, gomono.TTF} {
		if err := a.AddFont(data); err != nil {
			t.Fatal(err)
		}
	}
	small, mono := name("Go Smallcaps"), name("Go Mono")
	if small == standard || mono == standard || small == mono {
		t.Errorf("fonts = %q and %q, the system font is %q", small, mono, standard)
	}
	if got := name(""); got != standard {
		t.Errorf("system font = %q, want %q", got, standard)
	}
	for _, data := range [][]byte{nil, []byte("not a font")} {
		if err := a.AddFont(data); err == nil {
			t.Errorf("no error for %q", data)
		}
	}
}
