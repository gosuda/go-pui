package macos

import (
	"runtime"
	"testing"

	"github.com/gosuda/go-pui/internal/text"
)

// BenchmarkShape measures what Core Text costs for one short text.
func BenchmarkShape(b *testing.B) {
	for _, s := range []string{"some detail", "한글과 English 텍스트"} {
		b.Run(s, func(b *testing.B) {
			// Autorelease pools belong to a thread, and b.Run starts a goroutine.
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			system, err := NewTextSystem()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				system.Shape(s, text.Font{Weight: 400}, 16)
			}
		})
	}
}
