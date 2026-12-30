//go:build linux || windows

package desktop

import (
	"testing"

	"github.com/gosuda/go-pui/internal/text"
)

func BenchmarkShape(b *testing.B) {
	for _, bench := range []struct{ name, text string }{
		{"english", "The quick brown fox jumps over the lazy dog"},
		{"korean", "다람쥐 헌 쳇바퀴에 타고파"},
		{"emoji", "Done 🎉 and ❤️ shipped 🚀"},
	} {
		b.Run(bench.name, func(b *testing.B) {
			system, err := NewTextSystem()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				system.Shape(bench.text, regular, 16)
			}
		})
	}
}

func BenchmarkRasterize(b *testing.B) {
	for _, s := range []string{"g", "한", "🎉"} {
		b.Run(s, func(b *testing.B) {
			system, err := NewTextSystem()
			if err != nil {
				b.Fatal(err)
			}
			run := system.Shape(s, regular, 16).Runs[0]
			p := text.Raster{Font: run.Font, Glyph: run.Glyphs[0].ID, Color: run.Color, Scale: 2}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := system.Rasterize(p); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkRasterizeSVG(b *testing.B) {
	icon := newSVG(`viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"`,
		`<circle cx="12" cy="12" r="3"/><path d="M4 12a8 8 0 0 1 16 0 8 8 0 0 1-16 0z M12 1v3 M12 20v3 M1 12h3 M20 12h3"/>`)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := RasterizeSVG(icon, 48, 48); err != nil {
			b.Fatal(err)
		}
	}
}
