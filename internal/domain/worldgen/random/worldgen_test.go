package random

import "testing"

func TestWorldGenOverLegacyMatches(t *testing.T) {
	for seed := int64(0); seed < 5; seed++ {
		a, b := NewLegacy(seed), NewWorldGen(NewLegacy(seed))
		for i := 0; i < 1000; i++ {
			switch i % 5 {
			case 0:
				if a.Int() != b.Int() {
					t.Fatalf("Int differs for seed %d", seed)
				}
			case 1:
				if a.IntN(10) != b.IntN(10) {
					t.Fatalf("IntN differs for seed %d", seed)
				}
			case 2:
				if a.Long() != b.Long() {
					t.Fatalf("Long differs for seed %d", seed)
				}
			case 3:
				if a.Float() != b.Float() {
					t.Fatalf("Float differs for seed %d", seed)
				}
			case 4:
				if a.Double() != b.Double() {
					t.Fatalf("Double differs for seed %d", seed)
				}
			}
		}
	}
}

func TestWorldGenKeepsGaussianAcrossSetSeed(t *testing.T) {
	ref := NewLegacy(0)
	ref.Gaussian()
	kept := ref.Gaussian()

	w := NewWorldGen(NewLegacy(0))
	w.Gaussian()
	w.SetSeed(9)
	if got := w.Gaussian(); got != kept {
		t.Errorf("Gaussian after SetSeed = %v, want the kept %v", got, kept)
	}
}

func TestWorldGenSeedsWrappedGenerator(t *testing.T) {
	l := NewLegacy(0)
	w := NewWorldGen(l)
	w.SetSeed(4)
	if l.Int() != NewLegacy(4).Int() {
		t.Error("the wrapped Legacy was not re-seeded")
	}

	x := NewXoroshiro(0)
	w = NewWorldGen(x)
	w.SetSeed(4)
	if x.Int() != NewXoroshiro(4).Int() {
		t.Error("the wrapped Xoroshiro was not re-seeded")
	}
}

func TestWorldGenOverXoroshiroUsesLegacyFormulas(t *testing.T) {
	w := NewWorldGen(NewXoroshiro(0))
	w.SetSeed(13)

	// The next(bits) of the wrapped generator, shifted like the legacy ones.
	ref := NewXoroshiro(13)
	for i := 0; i < 100; i++ {
		n := uint(32 - i%32)
		want := int32(uint64(ref.Long()) >> (64 - n))
		if got := w.next(n); got != want {
			t.Fatalf("next(%d) = %d, want %d", n, got, want)
		}
	}
}

func TestWorldGenForkAndPositional(t *testing.T) {
	if got, want := NewWorldGen(NewLegacy(6)).Fork().Int(), NewLegacy(6).Fork().Int(); got != want {
		t.Errorf("Fork = %d, want %d", got, want)
	}
	if got, want := NewWorldGen(NewLegacy(6)).ForkPositional().At(1, 1, 1).Int(),
		NewLegacy(6).ForkPositional().At(1, 1, 1).Int(); got != want {
		t.Errorf("ForkPositional = %d, want %d", got, want)
	}
}

func TestWorldGenConsume(t *testing.T) {
	a := NewLegacy(2)
	b := NewWorldGen(NewLegacy(2))
	a.Consume(9)
	b.Consume(9)
	if a.Int() != b.Int() {
		t.Errorf("Consume = %d, want %d", b.Int(), a.Int())
	}
}

func TestWorldGenSeedHelpers(t *testing.T) {
	w := NewWorldGen(NewLegacy(0))

	if got := w.SetDecorationSeed(88, 3, -4); got != expectedDecoration(t, w, 88, 3, -4) {
		t.Errorf("SetDecorationSeed = %d", got)
	}

	// SetFeatureSeed must land on the same stream as a direct seed.
	ref := NewLegacy(0)
	ref.SetSeed(88 + 2 + 10000*1)
	w.SetFeatureSeed(88, 2, 1)
	if w.Int() != ref.Int() {
		t.Errorf("SetFeatureSeed = %d, want %d", w.Int(), ref.Int())
	}

	// SetLargeFeatureSeed consumes two values after seeding with level.
	ref = NewLegacy(7)
	ref.SetSeed(7)
	la, lb := ref.Long(), ref.Long()
	want := int64(5)*la ^ int64(-6)*lb ^ 7
	w.SetLargeFeatureSeed(7, 5, -6)
	if ref := NewLegacy(want).Int(); w.Int() != ref {
		t.Errorf("SetLargeFeatureSeed = %d, want %d", w.Int(), ref)
	}

	ref.SetSeed(int64(5)*341873128712 + int64(-6)*132897987541 + 7 + int64(9))
	w.SetLargeFeatureWithSalt(7, 5, -6, 9)
	if ref.Int() != w.Int() {
		t.Errorf("SetLargeFeatureWithSalt = %d, want %d", w.Int(), ref.Int())
	}
}

func expectedDecoration(t *testing.T, w *WorldGen, level int64, x, z int32) int64 {
	t.Helper()
	ref := NewLegacy(0)
	ref.SetSeed(level)
	a, b := ref.Long()|1, ref.Long()|1
	return (int64(x)*a + int64(z)*b) ^ level
}

func TestSlime(t *testing.T) {
	ref := NewLegacy(0)
	salt := int64(3)
	var sum int64
	cx, cz := int32(5), int32(-6)
	sum += int64(cx*cx*4987142) + int64(cx*5947611) + int64(cz*cz)*4392871 + int64(cz*389711)
	ref.SetSeed(int64(2) + sum ^ salt)

	if got, want := Slime(cx, cz, 2, salt).Int(), ref.Int(); got != want {
		t.Errorf("Slime = %d, want %d", got, want)
	}
}
