package building

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func TestFloorDiv(t *testing.T) {
	for a := int32(-40); a <= 40; a++ {
		for b := int32(1); b <= 9; b++ {
			if got, want := floorDiv(a, b), int32(math.Floor(float64(a)/float64(b))); got != want {
				t.Errorf("floorDiv(%d, %d) is %d, want %d", a, b, got, want)
			}
		}
	}
}

var spreadSettings = []struct {
	spacing, separation, salt int32
	triangle                  bool
}{
	{34, 8, 0, false}, {34, 8, 0, true}, {34, 8, 12345, true}, {34, 8, 7, false},
	{20, 8, 0, false}, {20, 8, 3, true}, {20, 8, 777, false},
	{2, 1, 0, false}, {2, 1, 5, true},
}

// TestSpread wants one chunk in every square of spacing chunks, near its corner, and the chunk
// function naming that chunk for every chunk of the square. Squares run from -3 to 3 so that
// negative numbers occur.
func TestSpread(t *testing.T) {
	for _, set := range spreadSettings {
		s := &spread{seed: 99, spacing: set.spacing, separation: set.separation, salt: set.salt, triangle: set.triangle, frequency: 1}
		for sx := int32(-3); sx <= 3; sx++ {
			for sz := int32(-3); sz <= 3; sz++ {
				cx, cz, found := int32(0), int32(0), false
				for x := sx * s.spacing; x < (sx+1)*s.spacing; x++ {
					for z := sz * s.spacing; z < (sz+1)*s.spacing; z++ {
						if s.begins(x, z) {
							if found {
								t.Errorf("spacing %d, separation %d, salt %d, triangle %v: both %d %d and %d %d begin in square %d %d",
									set.spacing, set.separation, set.salt, set.triangle, cx, cz, x, z, sx, sz)
							}
							cx, cz, found = x, z, true
						}
					}
				}
				if !found {
					t.Errorf("spacing %d, separation %d, salt %d, triangle %v: square %d %d has no chunk", set.spacing, set.separation, set.salt, set.triangle, sx, sz)
					continue
				}
				for x := sx * s.spacing; x < (sx+1)*s.spacing; x++ {
					for z := sz * s.spacing; z < (sz+1)*s.spacing; z++ {
						if gx, gz := s.chunk(x, z); gx != cx || gz != cz {
							t.Errorf("spacing %d, separation %d, salt %d, triangle %v: chunk of %d %d is %d %d, not %d %d in square %d %d",
								set.spacing, set.separation, set.salt, set.triangle, x, z, gx, gz, cx, cz, sx, sz)
						}
					}
				}
				for _, d := range [2]int32{cx - sx*s.spacing, cz - sz*s.spacing} {
					if d < 0 || d > s.spacing-s.separation-1 {
						t.Errorf("spacing %d, separation %d, salt %d, triangle %v: chunk %d %d lies %d from the corner of square %d %d, want at most %d",
							set.spacing, set.separation, set.salt, set.triangle, cx, cz, d, sx, sz, s.spacing-s.separation-1)
					}
				}
			}
		}
	}
}

// TestSpreadSalts wants another chunk for at least 8 of 10 other salts, per square, where the
// draw has room to move at all.
func TestSpreadSalts(t *testing.T) {
	for _, set := range spreadSettings {
		if set.spacing-set.separation <= 1 { // no room for another draw
			continue
		}
		base := &spread{seed: 99, spacing: set.spacing, separation: set.separation, salt: set.salt, triangle: set.triangle, frequency: 1}
		other := &spread{seed: 99, spacing: set.spacing, separation: set.separation, triangle: set.triangle, frequency: 1}
		for sx := int32(-3); sx <= 3; sx++ {
			for sz := int32(-3); sz <= 3; sz++ {
				bx, bz := base.chunk(sx*set.spacing, sz*set.spacing)
				differing := 0
				for k := int32(1); k <= 10; k++ {
					other.salt = set.salt + 101*k
					if ox, oz := other.chunk(sx*set.spacing, sz*set.spacing); ox != bx || oz != bz {
						differing++
					}
				}
				if differing < 8 {
					t.Errorf("spacing %d, separation %d, salt %d, triangle %v: square %d %d has the same chunk for %d of 10 other salts, want at most 2",
						set.spacing, set.separation, set.salt, set.triangle, sx, sz, 10-differing)
				}
			}
		}
	}
}

var oftenMethods = []string{"", "legacy_type_1", "legacy_type_2", "legacy_type_3"}

// TestOften wants the frequency kept: never at 0, always at 1, and near the chance at 0.3.
func TestOften(t *testing.T) {
	for _, method := range oftenMethods {
		s := &spread{seed: 7, salt: 3, method: method}
		s.frequency = 0
		for i := int32(0); i < 100; i++ {
			if s.often(i-50, -i%37) {
				t.Errorf("method %q at frequency 0 begins chunk %d %d", method, i-50, -i%37)
			}
		}
		s.frequency = 1
		for i := int32(0); i < 100; i++ {
			if !s.often(i-50, -i%37) {
				t.Errorf("method %q at frequency 1 leaves chunk %d %d out", method, i-50, -i%37)
			}
		}
		s.frequency = 0.3
		r := rand.New(rand.NewPCG(3, 4)) // scattered chunks, so that no seed pattern shows through
		taken := 0
		for range 4000 {
			if s.often(int32(-64+r.IntN(128)), int32(-64+r.IntN(128))) {
				taken++
			}
		}
		if taken < 1000 || taken > 1400 { // 25 to 35 of 100, over 4000 chunks
			t.Errorf("method %q takes %d of 4000 chunks at frequency 0.3, want 1000 to 1400", method, taken)
		}
	}
}

// ringsAt returns rings whose places are known, in a land where no biome moves one.
func ringsAt(at ...[2]int32) *rings {
	r := &rings{preferred: make([]bool, 1), all: make([]ringPlace, len(at)), near: map[[2]int32][]int32{}}
	r.squares = func() func(x, z, wide int32, out []uint16) { return func(int32, int32, int32, []uint16) {} }
	for i, a := range at {
		r.put(int32(i), a[0], a[1], nil)
	}
	return r
}

// TestRingsMove puts biomes that are preferred into every corner of what is looked at, and wants a place to be found in all chunks that it can be moved to, and nowhere before.
func TestRingsMove(t *testing.T) {
	for _, from := range [][2]int32{{0, 0}, {15, -16}, {-9, 7}, {1000, -2000}} {
		for _, cell := range []int{0, ringWide - 1, ringWide*ringWide - ringWide, ringWide*ringWide - 1, ringWide * ringReach} {
			r := &rings{preferred: []bool{false, true}, all: make([]ringPlace, 1), near: map[[2]int32][]int32{}}
			r.squares = func() func(x, z, wide int32, out []uint16) {
				return func(_, _, _ int32, out []uint16) { clear(out); out[cell] = 1 }
			}
			r.put(0, from[0], from[1], random.NewLegacy(1))
			x, z := (from[0]*4+2-ringReach+int32(cell%ringWide))>>2, (from[1]*4+2-ringReach+int32(cell/ringWide))>>2
			if !r.begins(x, z) {
				t.Errorf("nothing begins at %d %d, where the one from %v has gone", x, z, from)
			}
			h := &r.all[0]
			for _, q := range [][2]int32{{x << 4, z << 4}, {from[0]<<4 + 500, from[1]<<4 - 900}, {0, 0}} {
				dx, dz := int64(x)<<4+8-int64(q[0]), int64(z)<<4+8-int64(q[1])
				if least := h.least(q[0], q[1]); least > dx*dx+dz*dz {
					t.Errorf("it is at least %d from %v, but %d", least, q, dx*dx+dz*dz)
				}
			}
		}
	}
}

func TestRings(t *testing.T) {
	r := ringsAt([2]int32{3, -2}, [2]int32{0, 0}, [2]int32{-7, 5})
	for x := int32(-8); x <= 8; x++ {
		for z := int32(-8); z <= 8; z++ {
			want := (x == 3 && z == -2) || (x == 0 && z == 0) || (x == -7 && z == 5)
			if got := r.begins(x, z); got != want {
				t.Errorf("rings begins at %d %d is %v, want %v", x, z, got, want)
			}
		}
	}
}

// TestPlacementMemory wants no allocation for begins.
func TestPlacementMemory(t *testing.T) {
	r := ringsAt([2]int32{3, -2})
	if n := testing.AllocsPerRun(100, func() { _ = r.begins(3, -2) }); n != 0 {
		t.Errorf("rings begins takes %.0f allocations a run, want 0", n)
	}
	s := &spread{seed: 99, spacing: 34, separation: 8, salt: 12345, frequency: 1}
	t.Logf("spread begins takes %.0f allocations a run", testing.AllocsPerRun(100, func() { _ = s.begins(5, 40) }))
}

func BenchmarkSpreadChunk(b *testing.B) {
	s := &spread{seed: 99, spacing: 34, separation: 8, salt: 12345, frequency: 1}
	b.ReportAllocs()
	for range b.N {
		_, _ = s.chunk(int32(b.N), int32(b.N))
	}
}

func BenchmarkSpreadBegins(b *testing.B) {
	s := &spread{seed: 99, spacing: 34, separation: 8, salt: 12345, frequency: 1}
	b.ReportAllocs()
	for range b.N {
		_ = s.begins(int32(b.N), int32(b.N))
	}
}

func BenchmarkRingsBegins(b *testing.B) {
	r := ringsAt([2]int32{3, -2}, [2]int32{0, 0})
	b.ReportAllocs()
	for range b.N {
		_ = r.begins(int32(b.N), int32(b.N))
	}
}
