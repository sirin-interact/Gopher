package angle

import (
	"math"
	"testing"
)

func TestNextToTheRealOnes(t *testing.T) {
	for v := -20.0; v < 20; v += 0.00317 {
		if d := math.Abs(float64(Sin(v)) - math.Sin(v)); d > 5e-5 {
			t.Fatalf("the sine of %v is %v off", v, d)
		}
		if d := math.Abs(float64(Cos(v)) - math.Cos(v)); d > 5e-5 {
			t.Fatalf("the cosine of %v is %v off", v, d)
		}
	}
	if Sin(0) != 0 || Cos(0) != 1 || Sin(math.Pi/2) != 1 {
		t.Fatal("the corners are off")
	}
}

// otherTable and otherTurns are the other way to find an entry, with the
// constant of carve.go written out, which the golden test of the ground was
// made with. The two ways differ in the last bit of the constant (this
// package has steps/(2*math.Pi)) but must land on the same entries.
var otherTable = func() (t [steps]float32) {
	for i := range t {
		t[i] = float32(math.Sin(float64(i) * math.Pi * 2 / steps))
	}
	return
}()

const otherTurns = 10430.378350470453

func otherSin(v float64) float32 { return otherTable[int64(math.Floor(v*otherTurns+0.5))&(steps-1)] }
func otherCos(v float64) float32 {
	return otherTable[int64(math.Floor(v*otherTurns+steps/4+0.5))&(steps-1)]
}

// TestSameEntriesAsTheOtherWay asks both ways for 5 million angles between
// -1000 and 1000, also at the borders of entries, and says whether they ever
// differ. They did not: the test fails on any difference.
func TestSameEntriesAsTheOtherWay(t *testing.T) {
	diff := 0
	for i := 0; i < 5000000; i++ {
		v := -1000 + 2000*float64(i)/4999999
		if a, b := Sin(v), otherSin(v); a != b {
			if diff < 5 {
				t.Errorf("Sin differs at %v: %v against %v", v, a, b)
			}
			diff++
		}
		if a, b := Cos(v), otherCos(v); a != b {
			if diff < 5 {
				t.Errorf("Cos differs at %v: %v against %v", v, a, b)
			}
			diff++
		}
	}
	// The borders of the entries: where v*turns + 0.5 (or +16384.5) crosses an
	// integer, over the whole range, each with tiny steps around it.
	for k := int64(-10430378); k <= 10430378; k++ {
		for _, d := range []float64{-1e-6, -1e-9, 0, 1e-9, 1e-6} {
			if a, b := Sin(float64(k)/turns), otherSin(float64(k)/turns); a != b {
				if diff < 5 {
					t.Errorf("border Sin differs near entry %d: %v against %v", k, a, b)
				}
				diff++
			}
			v := (float64(k) + 16384.0 + d) / turns
			if a, b := Cos(v), otherCos(v); a != b {
				if diff < 5 {
					t.Errorf("border Cos differs near entry %d: %v against %v", k, a, b)
				}
				diff++
			}
		}
	}
	if diff > 0 {
		t.Fatalf("the two ways differ %d times", diff)
	}
}

var sink float32

// BenchmarkSin walks the angles of a tunnel step, the way carve.go does, on
// angles that were made once. Sin runs per place, so it must not allocate.
func BenchmarkSin(b *testing.B) {
	ys := make([]float64, 4096)
	ps := make([]float64, 4096)
	for i := range ys {
		ys[i] = float64(i) * 0.01
		ps[i] = float64(i) * 0.002
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink = 0
		for j := range ys {
			sink += angleSum(ys[j], ps[j])
		}
	}
}

func angleSum(yaw, pitch float64) float32 {
	co := Cos(pitch)
	return Sin(float64(float32(Sin(pitch) + Cos(yaw)*co)))
}

// TestSinAllocates holds what BenchmarkSin shows: no allocation per place.
func TestSinAllocates(t *testing.T) {
	if n := testing.AllocsPerRun(100, func() { sink = angleSum(1.5, 0.3) }); n != 0 {
		t.Fatalf("one place allocates %v times", n)
	}
}

// TestOlderAngles compares the two ways to find an entry: to the next one, and by leaving out the fraction, on both sides of 0.
func TestOlderAngles(t *testing.T) {
	differ := 0
	for v := -20.0; v < 20; v += 0.00317 {
		a, b := int64(math.Trunc(v*turns)), int64(math.Floor(v*turns+0.5))
		if got := Cut.Sin(v); got != sines[a&(steps-1)] || Nearest.Sin(v) != sines[b&(steps-1)] {
			t.Fatalf("the sine of %v is %v", v, got)
		}
		if a != b {
			differ++
		}
	}
	if differ < 1000 || Cut.Cos(0) != 1 || Cut.Sin(-1e-5) != 0 || Nearest.Sin(-1e-4) == 0 {
		t.Errorf("only %d angles differ", differ)
	}
}
