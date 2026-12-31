package worldgen

import (
	"crypto/md5"
	"encoding/binary"
	"math/bits"
	"testing"
)

func TestXoroshiroDeterminismAndReference(t *testing.T) {
	// Independent reference calculation for seed = 0
	l := uint64(0) ^ 0x6A09E667F3BCC909
	h := l + 0x9E3779B97F4A7C15
	mix := func(z uint64) uint64 {
		z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
		z = (z ^ (z >> 27)) * 0x94D049BB133111EB
		return z ^ (z >> 31)
	}
	wantLo, wantHi := mix(l), mix(h)
	r := NewXoroshiro(0)
	if r.Lo != wantLo || r.Hi != wantHi {
		t.Fatalf("seed 0 init got (%x, %x), want (%x, %x)", r.Lo, r.Hi, wantLo, wantHi)
	}

	// Verify first 16 outputs against independent Xoroshiro128++ step
	s0, s1 := wantLo, wantHi
	for i := range 16 {
		want := bits.RotateLeft64(s0+s1, 17) + s0
		s1 ^= s0
		s0 = bits.RotateLeft64(s0, 49) ^ s1 ^ (s1 << 21)
		s1 = bits.RotateLeft64(s1, 28)
		if got := r.NextUint64(); got != want {
			t.Fatalf("step %d: got %x, want %x", i, got, want)
		}
	}

	// Zero-state guard
	z := NewXoroshiro128(0, 0)
	if z.Lo == 0 && z.Hi == 0 {
		t.Fatal("NewXoroshiro128(0, 0) must not remain all-zero")
	}
}

func TestPositionalXoroshiroFromHashOf(t *testing.T) {
	base := NewXoroshiro(123456789)
	pos := base.ForkPositional()
	got := pos.FromHashOf("minecraft:continentalness")
	sum := md5.Sum([]byte("minecraft:continentalness"))
	wantLo := binary.BigEndian.Uint64(sum[0:8]) ^ pos.Lo
	wantHi := binary.BigEndian.Uint64(sum[8:16]) ^ pos.Hi
	if got.Lo != wantLo || got.Hi != wantHi {
		t.Fatalf("FromHashOf mismatch: got (%x,%x), want (%x,%x)", got.Lo, got.Hi, wantLo, wantHi)
	}
}

func TestXoroshiroRanges(t *testing.T) {
	r := NewXoroshiro(42)
	for range 10000 {
		v := r.NextIntN(256)
		if v < 0 || v >= 256 {
			t.Fatalf("NextIntN(256) out of range: %d", v)
		}
		v2 := r.NextIntN(37)
		if v2 < 0 || v2 >= 37 {
			t.Fatalf("NextIntN(37) out of range: %d", v2)
		}
		f := r.NextFloat64()
		if f < 0 || f >= 1 {
			t.Fatalf("NextFloat64 out of range: %v", f)
		}
		f32 := r.NextFloat32()
		if f32 < 0 || f32 >= 1 {
			t.Fatalf("NextFloat32 out of range: %v", f32)
		}
	}
}

func TestLegacyLCG(t *testing.T) {
	r := NewLegacyLCG(12345)
	// Standard 48-bit LCG reference
	st := (uint64(12345) ^ 0x5DEECE66D) & ((1 << 48) - 1)
	step := func(n uint) int32 {
		st = (st*0x5DEECE66D + 11) & ((1 << 48) - 1)
		return int32(st >> (48 - n))
	}
	for i := range 32 {
		if got, want := r.NextInt32(), step(32); got != want {
			t.Fatalf("step %d: got %d, want %d", i, got, want)
		}
	}
	for range 1000 {
		v := r.NextIntN(100)
		if v < 0 || v >= 100 {
			t.Fatalf("LegacyLCG NextIntN(100) out of range: %d", v)
		}
		f := r.NextFloat64()
		if f < 0 || f >= 1 {
			t.Fatalf("LegacyLCG NextFloat64 out of range: %v", f)
		}
	}
}

func TestPRNGZeroAllocs(t *testing.T) {
	r := NewXoroshiro(999)
	p := r.ForkPositional()
	allocs := testing.AllocsPerRun(1000, func() {
		_ = r.NextUint64()
		_ = r.NextIntN(256)
		_ = r.NextFloat64()
		_ = p.At(12, 64, -34)
		_ = p.FromHashOf("minecraft:temperature")
	})
	if allocs != 0 {
		t.Fatalf("PRNG hot path allocated %.1f allocs/run, want 0", allocs)
	}
}

func BenchmarkXoroshiroNextUint64(b *testing.B) {
	r := NewXoroshiro(42)
	var sink uint64
	b.ReportAllocs()
	for b.Loop() {
		sink ^= r.NextUint64()
	}
	_ = sink
}

func BenchmarkPositionalFromHashOf(b *testing.B) {
	r := NewXoroshiro(42)
	p := r.ForkPositional()
	var sink uint64
	b.ReportAllocs()
	for b.Loop() {
		c := p.FromHashOf("minecraft:continentalness")
		sink ^= c.Lo
	}
	_ = sink
}
