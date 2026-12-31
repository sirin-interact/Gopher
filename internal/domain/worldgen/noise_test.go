package worldgen

import (
	"math"
	"testing"
)

func TestImprovedNoiseBoundsAndContinuity(t *testing.T) {
	r := NewXoroshiro(2026)
	n := NewImprovedNoise(&r)

	minV, maxV := 1e9, -1e9
	for x := -20; x <= 20; x++ {
		for y := -10; y <= 10; y++ {
			for z := -20; z <= 20; z++ {
				v := n.Sample(float64(x)*0.13, float64(y)*0.17, float64(z)*0.19)
				if math.IsNaN(v) || math.IsInf(v, 0) || v < -1.05 || v > 1.05 {
					t.Fatalf("out of bounds noise at (%d,%d,%d): %v", x, y, z, v)
				}
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
		}
	}
	if maxV-minV < 0.8 {
		t.Fatalf("noise dynamic range too narrow: [%v, %v]", minV, maxV)
	}

	// Continuity check
	a := n.Sample(12.345, 67.890, -45.678)
	b := n.Sample(12.345001, 67.890001, -45.678001)
	if math.Abs(a-b) > 1e-4 {
		t.Fatalf("noise discontinuity: %v vs %v", a, b)
	}
}

func TestNoiseColumnMatchesPointSample(t *testing.T) {
	r := NewXoroshiro(987654321)
	nn := NewNormalNoise(&r, -7, []float64{1.0, 1.0, 2.0, 2.0, 2.0, 1.0, 1.0, 1.0, 1.0})

	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	out := make([]float64, len(ys))

	for _, pt := range [][2]float64{{0, 0}, {123.5, -456.25}, {-1024, 2048}, {15.75, 31.25}} {
		nn.SampleColumn(pt[0], pt[1], ys, out)
		for i, y := range ys {
			want := nn.Sample(pt[0], y, pt[1])
			if math.Abs(out[i]-want) > 1e-12 {
				t.Fatalf("at (%v,%v,%v): SampleColumn=%v, Sample=%v (diff=%g)",
					pt[0], y, pt[1], out[i], want, math.Abs(out[i]-want))
			}
		}
	}
}

func TestNoiseZeroAllocs(t *testing.T) {
	r := NewXoroshiro(77)
	nn := NewNormalNoise(&r, -6, []float64{1, 1, 1, 1})
	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	out := make([]float64, len(ys))

	allocsPoint := testing.AllocsPerRun(500, func() {
		_ = nn.Sample(10.5, 64.0, -20.25)
	})
	if allocsPoint != 0 {
		t.Fatalf("NormalNoise.Sample allocated %.1f allocs/run", allocsPoint)
	}

	allocsCol := testing.AllocsPerRun(500, func() {
		nn.SampleColumn(10.5, -20.25, ys, out)
	})
	if allocsCol != 0 {
		t.Fatalf("NormalNoise.SampleColumn allocated %.1f allocs/run", allocsCol)
	}
}

func BenchmarkImprovedNoiseSample(b *testing.B) {
	r := NewXoroshiro(42)
	n := NewImprovedNoise(&r)
	var sink float64
	b.ReportAllocs()
	for b.Loop() {
		sink += n.Sample(12.34, 56.78, -90.12)
	}
	_ = sink
}

func BenchmarkNormalNoisePoint49(b *testing.B) {
	r := NewXoroshiro(42)
	nn := NewNormalNoise(&r, -7, []float64{1, 1, 2, 2, 2, 1, 1, 1, 1})
	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	var sink float64
	b.ReportAllocs()
	for b.Loop() {
		for _, y := range ys {
			sink += nn.Sample(128.0, y, -256.0)
		}
	}
	_ = sink
}

func BenchmarkNormalNoiseColumn49(b *testing.B) {
	r := NewXoroshiro(42)
	nn := NewNormalNoise(&r, -7, []float64{1, 1, 2, 2, 2, 1, 1, 1, 1})
	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	out := make([]float64, 49)
	b.ReportAllocs()
	for b.Loop() {
		nn.SampleColumn(128.0, -256.0, ys, out)
	}
	_ = out[0]
}
