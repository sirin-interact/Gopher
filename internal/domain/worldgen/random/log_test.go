package random

import (
	"math"
	"testing"
)

func TestLog(t *testing.T) {
	for _, x := range []float64{1, 2, 0.5, 0.25, 1024, math.MaxFloat64, math.E, 1 - 0x1p-53, 1 + 0x1p-52} {
		got, about := Log(x), math.Log(x)
		if math.Abs(got-about) > math.Abs(about)*0x1p-51 {
			t.Errorf("Log(%v) = %v, want about %v", x, got, about)
		}
	}
	if Log(1) != 0 || Log(0x1p-1074) != -744.4400719213812 || !math.IsInf(Log(0), -1) || !math.IsNaN(Log(-1)) || !math.IsInf(Log(math.Inf(1)), 1) {
		t.Error("the logarithm of a special value is wrong")
	}
	// Go's own logarithm is one bit off here.
	if got := Log(0.7291104847946507); got != -0.3159300018114157 {
		t.Errorf("got %v", got)
	}
}

func BenchmarkLog(b *testing.B) {
	x := 0.123
	for b.Loop() {
		x = 1 / (1 - Log(x))
	}
}
