package random

import (
	"testing"
)

func TestLegacyIntAgainstJava(t *testing.T) {
	r := NewLegacy(42)
	want := []int32{-1170105035, 234785527, -1360544799, 205897768}
	for i, w := range want {
		if got := r.Int(); got != w {
			t.Errorf("Int #%d = %d, want %d", i, got, w)
		}
	}
}

func TestLegacyIntNAgainstJava(t *testing.T) {
	r := NewLegacy(0)
	want := []int32{0, 8, 9, 7, 5, 3, 1, 1, 9, 4}
	for i, w := range want {
		if got := r.IntN(10); got != w {
			t.Errorf("IntN(10) #%d = %d, want %d", i, got, w)
		}
	}
}

func TestLegacyGaussianAgainstJava(t *testing.T) {
	r := NewLegacy(0)
	want := []float64{0.8025330637390305, -0.9015460884175122, 2.080920790428163}
	for i, w := range want {
		if got := r.Gaussian(); got != w {
			t.Errorf("Gaussian #%d = %v, want %v", i, got, w)
		}
	}
}

func TestLegacyIntNPanics(t *testing.T) {
	r := NewLegacy(1)
	for _, n := range []int32{0, -3} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("IntN(%d) did not panic", n)
				}
			}()
			r.IntN(n)
		}()
	}
}

func TestXoroshiroRanges(t *testing.T) {
	r := NewXoroshiro(7)
	seen := map[int64]bool{}
	for i := 0; i < 5000; i++ {
		if v := r.IntN(10); v < 0 || v >= 10 {
			t.Fatalf("IntN(10) = %d", v)
		}
		if v := r.Double(); v < 0 || v >= 1 {
			t.Fatalf("Double = %v", v)
		}
		if v := r.Float(); v < 0 || v >= 1 {
			t.Fatalf("Float = %v", v)
		}
		seen[r.Long()] = true
	}
	if len(seen) < 4900 {
		t.Errorf("Long repeated too often: %d distinct of 5000", len(seen))
	}
}

func TestXoroshiroForkAndConsume(t *testing.T) {
	r := NewXoroshiro(7)
	r.Consume(4)
	child := r.Fork()

	ref := NewXoroshiro(7)
	ref.Consume(4)
	lo, hi := ref.Long(), ref.Long()

	if got, want := child.Int(), NewXoroshiro128(uint64(lo), uint64(hi)).Int(); got != want {
		t.Errorf("Fork = %d, want %d", got, want)
	}

	ref.Consume(1)
	r.Consume(1)
	if got, want := r.Int(), ref.Int(); got != want {
		t.Errorf("Consume = %d, want %d", got, want)
	}
}

func TestLegacySetSeedForgetsGaussian(t *testing.T) {
	fresh := NewLegacy(3).Gaussian()

	r := NewLegacy(3)
	r.Gaussian()
	r.SetSeed(3)
	if got := r.Gaussian(); got != fresh {
		t.Errorf("Gaussian after SetSeed = %v, want the fresh %v", got, fresh)
	}
}

func TestXoroshiroSetSeedForgetsGaussian(t *testing.T) {
	fresh := NewXoroshiro(3).Gaussian()

	r := NewXoroshiro(3)
	r.Gaussian()
	r.SetSeed(3)
	if got := r.Gaussian(); got != fresh {
		t.Errorf("Gaussian after SetSeed = %v, want the fresh %v", got, fresh)
	}
}

func TestLegacyConsumeAndFork(t *testing.T) {
	r := NewLegacy(5)
	r.Consume(4)
	child := r.Fork()

	ref := NewLegacy(5)
	ref.Consume(4)
	seed := ref.Long()

	if got, want := child.Int(), NewLegacy(seed).Int(); got != want {
		t.Errorf("Fork = %d, want %d", got, want)
	}
	if got, want := r.Long(), ref.Long(); got != want {
		t.Errorf("state after Fork = %d, want %d", got, want)
	}
}

func TestLegacyPositional(t *testing.T) {
	const name = "minecraft:continentalness"
	p := NewLegacy(9).ForkPositional().(*legacyPositional)

	a := NewLegacy(int64(javaStringHash(name)) ^ p.seed)
	b := p.FromHashOf(name)
	for i := 0; i < 10; i++ {
		if a.Int() != b.Int() {
			t.Fatalf("FromHashOf disagrees at draw %d", i)
		}
	}

	if got, want := p.At(1, 2, 3).Int(), NewLegacy(BlockSeed(1, 2, 3)^p.seed).Int(); got != want {
		t.Errorf("At(1, 2, 3) = %d, want %d", got, want)
	}
	if got, want := p.FromSeed(4).Int(), NewLegacy(4).Int(); got != want {
		t.Errorf("FromSeed(4) = %d, want %d", got, want)
	}
}

func TestXoroshiroPositional(t *testing.T) {
	p := NewXoroshiro(11).ForkPositional().(*xoroshiroPositional)
	if got, want := p.FromSeed(5).Int(), NewXoroshiro128(uint64(5)^p.lo, uint64(5)^p.hi).Int(); got != want {
		t.Errorf("FromSeed(5) = %d, want %d", got, want)
	}
	if got, want := p.At(1, 2, 3).Int(), NewXoroshiro128(uint64(BlockSeed(1, 2, 3))^p.lo, p.hi).Int(); got != want {
		t.Errorf("At(1, 2, 3) = %d, want %d", got, want)
	}
	if p.At(0, 0, 0).Int() == p.At(1, 0, 0).Int() {
		t.Error("two positions agree")
	}
}

func TestJavaStringHash(t *testing.T) {
	if got := javaStringHash("abc"); got != 96354 {
		t.Errorf("javaStringHash(abc) = %d, want 96354", got)
	}

	const name = "minecraft:continentalness"
	var want int32
	for i := 0; i < len(name); i++ {
		want = 31*want + int32(name[i])
	}
	if got := javaStringHash(name); got != want {
		t.Errorf("javaStringHash(%s) = %d, want %d", name, got, want)
	}
}

func TestBlockSeed(t *testing.T) {
	var x, y, z int32 = 1, 2, 3
	i := int64(x*3129871) ^ (int64(z) * 116129781) ^ int64(y)
	i = i*i*42317861 + i*11
	if got, want := BlockSeed(x, y, z), i>>16; got != want {
		t.Errorf("BlockSeed(1, 2, 3) = %d, want %d", got, want)
	}
	if BlockSeed(0, 0, 0) == BlockSeed(0, 0, 1) {
		t.Error("two positions hash the same")
	}
}

func TestHelpers(t *testing.T) {
	r := NewLegacy(17)
	for i := 0; i < 200; i++ {
		if v := Between(r, -2, 5); v < -2 || v > 5 {
			t.Fatalf("Between = %d", v)
		}
		if v := Range(r, -2, 5); v < -2 || v >= 5 {
			t.Fatalf("Range = %d", v)
		}
		if v := Triangle(r, 10, 3); v < 7 || v > 13 {
			t.Fatalf("Triangle = %v", v)
		}
	}

	s := []int{0, 1, 2, 3, 4, 5, 6, 7}
	Shuffle(r, s)
	seen := map[int]bool{}
	for _, v := range s {
		if seen[v] {
			t.Fatalf("Shuffle produced a duplicate: %v", s)
		}
		seen[v] = true
	}
}

func TestSourceAllocs(t *testing.T) {
	r := NewLegacy(21)
	w := NewWorldGen(NewXoroshiro(21))

	var sink int64
	cases := []struct {
		name string
		run  func()
	}{
		{"Legacy.Int", func() { sink += int64(r.Int()) }},
		{"Legacy.IntN", func() { sink += int64(r.IntN(7)) }},
		{"Legacy.Double", func() { sink += int64(r.Double()) }},
		{"Legacy.Gaussian", func() { sink += int64(r.Gaussian()) }},
		{"Xoroshiro.Int", func() { sink += int64(w.Int()) }},
		{"Xoroshiro.IntN", func() { sink += int64(w.IntN(7)) }},
		{"Xoroshiro.Double", func() { sink += int64(w.Double()) }},
		{"Xoroshiro.Gaussian", func() { sink += int64(w.Gaussian()) }},
		{"WorldGen.SetFeatureSeed", func() { w.SetFeatureSeed(5, 2, 1) }},
	}

	for _, c := range cases {
		if n := testing.AllocsPerRun(200, c.run); n != 0 {
			t.Errorf("%s: %v allocs per run, want 0", c.name, n)
		}
	}
}

var _ Source = (*Legacy)(nil)
var _ Source = (*Xoroshiro)(nil)
var _ Source = (*WorldGen)(nil)
var _ Positional = (*legacyPositional)(nil)
var _ Positional = (*xoroshiroPositional)(nil)

// TestPassShuffle leaves the generator where Shuffle leaves it, also for the few highest numbers, for which IntN has to draw again.
func TestPassShuffle(t *testing.T) {
	same := func(state uint64, n int) {
		t.Helper()
		a, b := &Legacy{state: state}, &Legacy{state: state}
		Shuffle(a, make([]int, n))
		b.PassShuffle(n)
		if a.state != b.state {
			t.Fatalf("%d things from the state %d: the next one is %d, want %d", n, state, b.state, a.state)
		}
	}
	for seed := range uint64(200) {
		for n := range 40 {
			same(seed*0x9E3779B97F4A7C15&legacyMask, n)
		}
	}
	// The state before another one is found with the inverse of the multiplier, by Newton's way: each round doubles the bits that are right.
	inverse := uint64(legacyMultiplier)
	for range 6 {
		inverse *= 2 - legacyMultiplier*inverse
	}
	for n := 2; n < 40; n++ {
		for below := range uint64(45) {
			highest := uint64(1<<31-1-below) << 17
			same((highest-legacyIncrement)*inverse&legacyMask, n)
		}
	}
}
