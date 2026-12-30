//go:build linux || windows

package desktop

import (
	"testing"

	"github.com/Zyko0/go-sdl3/sdl"
)

func TestEdgeAt(t *testing.T) {
	for _, test := range []struct {
		x, y float64
		want sdl.HitTestResult
	}{
		{0, 0, sdl.HITTEST_RESIZE_TOPLEFT},
		{10, 0, sdl.HITTEST_RESIZE_TOPLEFT},
		{0, 10, sdl.HITTEST_RESIZE_TOPLEFT},
		{50, 4, sdl.HITTEST_RESIZE_TOP},
		{299, 0, sdl.HITTEST_RESIZE_TOPRIGHT},
		{299, 100, sdl.HITTEST_RESIZE_RIGHT},
		{299, 199, sdl.HITTEST_RESIZE_BOTTOMRIGHT},
		{150, 199, sdl.HITTEST_RESIZE_BOTTOM},
		{0, 199, sdl.HITTEST_RESIZE_BOTTOMLEFT},
		{0, 100, sdl.HITTEST_RESIZE_LEFT},
		{10, 10, sdl.HITTEST_NORMAL},
		{5, 100, sdl.HITTEST_NORMAL},
	} {
		if got := edgeAt(test.x, test.y, 300, 200); got != test.want {
			t.Errorf("edge at %v, %v = %d, want %d", test.x, test.y, got, test.want)
		}
	}
}

func TestDoubleClick(t *testing.T) {
	var p press
	for i, test := range []struct {
		next press
		want bool
	}{
		{press{1e9, 10, 10}, false},
		{press{1.2e9, 12, 10}, true},
		{press{1.3e9, 12, 10}, false}, // the third click starts again
		{press{2e9, 12, 10}, false},   // too late
		{press{2.1e9, 30, 10}, false}, // too far
		{press{2.2e9, 30, 30}, false},
		{press{2.3e9, 30, 30}, true},
	} {
		if got := p.again(test.next); got != test.want {
			t.Errorf("press %d: double click = %v", i, got)
		}
	}
}
