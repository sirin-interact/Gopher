package worldgen

import (
	"math"
	"testing"
)

func testNoiseMap(seed int64) map[string]*NormalNoise {
	r := NewXoroshiro(seed)
	p := r.ForkPositional()
	mk := func(name string, first int, amps []float64) *NormalNoise {
		sub := p.FromHashOf(name)
		return NewNormalNoise(&sub, first, amps)
	}
	return map[string]*NormalNoise{
		"continentalness": mk("minecraft:continentalness", -9, []float64{1, 1, 2, 2, 2, 1, 1, 1, 1}),
		"erosion":         mk("minecraft:erosion", -9, []float64{1, 1, 0, 1, 1}),
		"weirdness":       mk("minecraft:ridge", -7, []float64{1, 2, 1, 0, 0, 0}),
		"base3d":          mk("minecraft:jagged", -6, []float64{1, 1, 1, 1}),
		"cave":            mk("minecraft:cave_cheese", -7, []float64{0.5, 1, 2, 1, 2, 1}),
		"shift":           mk("minecraft:offset", -3, []float64{1, 1, 1, 0}),
	}
}

func buildTestOverworldDensity() *DensityNode {
	cont := DCache2D(DNoise("continentalness", 0.25, 0))
	eros := DCache2D(DNoise("erosion", 0.25, 0))
	weird := DCache2D(DNoise("weirdness", 0.25, 0))

	// Nested 2-level cubic Hermite spline (continentalness -> erosion -> offset)
	inlandErosion := &SplineNode{
		Coordinate: eros,
		Points: []SplinePoint{
			{Location: -0.8, Derivative: 0, Value: &SplineNode{IsConst: true, ConstVal: 0.7}},
			{Location: 0.0, Derivative: -0.2, Value: &SplineNode{IsConst: true, ConstVal: 0.25}},
			{Location: 0.8, Derivative: 0, Value: &SplineNode{IsConst: true, ConstVal: 0.05}},
		},
	}
	offsetSpline := DSpline(&SplineNode{
		Coordinate: cont,
		Points: []SplinePoint{
			{Location: -0.8, Derivative: 0, Value: &SplineNode{IsConst: true, ConstVal: -0.6}},
			{Location: -0.15, Derivative: 0.5, Value: &SplineNode{IsConst: true, ConstVal: -0.1}},
			{Location: 0.2, Derivative: 0.3, Value: inlandErosion},
			{Location: 0.9, Derivative: 0, Value: &SplineNode{IsConst: true, ConstVal: 0.85}},
		},
	})

	// Shared DAG node (CSE test)
	grad := DYClampedGradient(-64, 320, 1.5, -1.5)
	base3d := DNoise("base3d", 0.25, 0.25)
	shifted := DShiftedNoise("cave", 0.5, 0.5, weird, DConst(0), eros)
	terrain := DAdd(
		DAdd(grad, offsetSpline),
		DMul(DConst(0.35), DMap(OpSqueeze, base3d)),
	)
	withCaves := DMin(terrain, DAdd(DMap(OpAbs, shifted), DConst(-0.15)))
	return DClamp(DRangeChoice(grad, -1.0, 1.2, withCaves, DMap(OpHalfNeg, terrain)), -64, 64)
}

func TestDensityCompileHoistingAndCSE(t *testing.T) {
	noises := testNoiseMap(42)
	root := buildTestOverworldDensity()
	prog, err := CompileDensity(root, noises)
	if err != nil {
		t.Fatalf("CompileDensity failed: %v", err)
	}
	if prog.NumOps2D() == 0 {
		t.Fatalf("expected 2D hoisted ops > 0, got 0 (ops3D=%d)", prog.NumOps3D())
	}
	if prog.NumOps3D() == 0 {
		t.Fatalf("expected 3D ops > 0, got 0")
	}

	// Missing noise must error
	if _, err := CompileDensity(DNoise("missing_noise", 1, 1), noises); err == nil {
		t.Fatal("expected error for missing noise")
	}
}

func TestDensitySplineMath(t *testing.T) {
	// Single-level cubic Hermite spline with exact analytical check
	// f(0)=0, f'(0)=1, f(1)=1, f'(1)=1 => exact linear f(x)=x everywhere including extrapolation!
	sp := DSpline(&SplineNode{
		Coordinate: DYClampedGradient(-10, 10, -2, 2),
		Points: []SplinePoint{
			{Location: 0, Derivative: 1, Value: &SplineNode{IsConst: true, ConstVal: 0}},
			{Location: 1, Derivative: 1, Value: &SplineNode{IsConst: true, ConstVal: 1}},
		},
	})
	prog, err := CompileDensity(sp, nil)
	if err != nil {
		t.Fatal(err)
	}
	sc := NewDensityScratch(prog, 64)
	for _, y := range []float64{-10, -5, 0, 2.5, 5, 7.5, 10} {
		coord := -2.0 + (y+10.0)/20.0*4.0
		got := sc.EvalPoint(prog, 0, y, 0)
		if math.Abs(got-coord) > 1e-12 {
			t.Fatalf("spline at y=%v (coord=%v): got %v, want %v", y, coord, got, coord)
		}
	}
}

func TestDensityUnaryOpsAndWeirdScaled(t *testing.T) {
	noises := testNoiseMap(7)
	x := DYClampedGradient(0, 10, -2, 2)
	root := DAdd(
		DAdd(DMap(OpAbs, x), DMap(OpSquare, x)),
		DAdd(
			DAdd(DMap(OpCube, x), DMap(OpQuarterNeg, x)),
			DAdd(DWeirdScaled(x, "base3d", 1), DWeirdScaled(x, "cave", 2)),
		),
	)
	prog, err := CompileDensity(root, noises)
	if err != nil {
		t.Fatal(err)
	}
	sc := NewDensityScratch(prog, 32)
	ys := []float64{0, 1, 2.5, 4, 5, 7.5, 9, 10}
	out := make([]float64, len(ys))
	sc.EvalColumn(prog, 16, -32, ys, out)
	for i, y := range ys {
		want := sc.EvalPoint(prog, 16, y, -32)
		if math.Abs(out[i]-want) > 1e-11 {
			t.Fatalf("at y=%v: EvalColumn=%v, EvalPoint=%v", y, out[i], want)
		}
	}
}

func TestDensityColumnMatchesPointAndZeroAllocs(t *testing.T) {
	noises := testNoiseMap(1337)
	prog, err := CompileDensity(buildTestOverworldDensity(), noises)
	if err != nil {
		t.Fatal(err)
	}
	sc := NewDensityScratch(prog, 64)
	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	out := make([]float64, len(ys))

	for _, pt := range [][2]float64{{0, 0}, {64, -128}, {-512, 1024}, {12, 28}} {
		sc.EvalColumn(prog, pt[0], pt[1], ys, out)
		for i, y := range ys {
			want := sc.EvalPoint(prog, pt[0], y, pt[1])
			if math.Abs(out[i]-want) > 1e-11 {
				t.Fatalf("at (%v,%v,%v): EvalColumn=%v, EvalPoint=%v (diff=%g)",
					pt[0], y, pt[1], out[i], want, math.Abs(out[i]-want))
			}
		}
	}

	if a := testing.AllocsPerRun(200, func() { _ = sc.EvalPoint(prog, 16, 64, -32) }); a != 0 {
		t.Fatalf("EvalPoint allocated %.1f allocs/run", a)
	}
	if a := testing.AllocsPerRun(200, func() { sc.EvalColumn(prog, 16, -32, ys, out) }); a != 0 {
		t.Fatalf("EvalColumn allocated %.1f allocs/run", a)
	}
}

func BenchmarkDensityEvalPoint49(b *testing.B) {
	prog, err := CompileDensity(buildTestOverworldDensity(), testNoiseMap(1337))
	if err != nil {
		b.Fatal(err)
	}
	sc := NewDensityScratch(prog, 64)
	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	var sink float64
	b.ReportAllocs()
	for b.Loop() {
		for _, y := range ys {
			sink += sc.EvalPoint(prog, 128, y, -256)
		}
	}
	_ = sink
}

func BenchmarkDensityEvalColumn49(b *testing.B) {
	prog, err := CompileDensity(buildTestOverworldDensity(), testNoiseMap(1337))
	if err != nil {
		b.Fatal(err)
	}
	sc := NewDensityScratch(prog, 64)
	ys := make([]float64, 49)
	for i := range ys {
		ys[i] = float64(-64 + i*8)
	}
	out := make([]float64, 49)
	b.ReportAllocs()
	for b.Loop() {
		sc.EvalColumn(prog, 128, -256, ys, out)
	}
	_ = out[0]
}
