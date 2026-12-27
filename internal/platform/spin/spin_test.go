package spin

import (
	"testing"
	"time"
)

func TestPauseReturns(t *testing.T) {
	start := time.Now()
	for _, n := range []uint32{0, 1, 2, 1000} {
		Pause(n)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("a thousand pauses took %v", d)
	}
}

func BenchmarkPause(b *testing.B) {
	for b.Loop() {
		Pause(1)
	}
}
