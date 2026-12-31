package noise

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// testVolumes are the boxes the filling is tried on: some places, some blocks apart, some of them behind the origin.
func testVolumes() []Volume {
	var all []Volume
	for _, s := range []struct{ size, step int32 }{
		{1, 1}, {1, 4}, {1, 8}, {5, 1}, {5, 4}, {5, 8}, {17, 1}, {17, 4}, {17, 8},
	} {
		all = append(all, Volume{X: -30, Y: -200, Z: -7, SX: s.size, SY: s.size, SZ: s.size, DX: s.step, DY: s.step, DZ: s.step})
	}
	all = append(all, Volume{X: -3, Y: -9, Z: -5, SX: 3, SY: 600, SZ: 4, DX: 8, DY: 4, DZ: 4})
	return all
}

func testNormal() *Normal {
	return NewNormal(random.NewXoroshiro(1234), Params{BaseAmplitude: 0.7, BaseOctave: 2, Modifiers: []float64{1, 0.5, 0}})
}

func testBlended() *Blended {
	return NewBlended(random.NewXoroshiro(4321), BlendedParams{0.25, 0.125, 80, 160, 8})
}

// TestFillLikeGet says that filling a volume writes what Get returns at every place, bit for bit.
func TestFillLikeGet(t *testing.T) {
	n, bl := testNormal(), testBlended()
	for _, v := range testVolumes() {
		v := v
		t.Run(fmt.Sprintf("%dx%dx%d by %d,%d,%d", v.SX, v.SY, v.SZ, v.DX, v.DY, v.DZ), func(t *testing.T) {
			out := make([]float32, v.Len())
			n.Fill(&Room{}, out, &v, 0.25, 0.125)
			for i := range out {
				x, y, z := place(v, i)
				if want := n.Get(float64(x)*0.25, float64(y)*0.125, float64(z)*0.25); math.Float32bits(want) != math.Float32bits(out[i]) {
					t.Fatalf("at %d, %d, %d: a Normal fills with %d, Get returns %d", x, y, z, math.Float32bits(out[i]), math.Float32bits(want))
				}
			}
			bl.Fill(&Room{}, out, &v)
			for i := range out {
				x, y, z := place(v, i)
				if want := bl.Get(float64(x), float64(y), float64(z)); math.Float32bits(want) != math.Float32bits(out[i]) {
					t.Fatalf("at %d, %d, %d: a Blended fills with %d, Get returns %d", x, y, z, math.Float32bits(out[i]), math.Float32bits(want))
				}
			}
		})
	}
}

// TestFillFlatLikeGet says the same for a Normal whose y does not change.
func TestFillFlatLikeGet(t *testing.T) {
	n := testNormal()
	for _, v := range testVolumes() {
		v := v
		t.Run(fmt.Sprintf("%dx%dx%d by %d,%d,%d", v.SX, v.SY, v.SZ, v.DX, v.DY, v.DZ), func(t *testing.T) {
			out := make([]float32, v.Len())
			n.Fill(&Room{}, out, &v, 0.25, 0)
			for i := range out {
				x, y, z := place(v, i)
				if want := n.Get(float64(x)*0.25, 0, float64(z)*0.25); math.Float32bits(want) != math.Float32bits(out[i]) {
					t.Fatalf("at %d, %d, %d: a Normal fills with %d, Get returns %d", x, y, z, math.Float32bits(out[i]), math.Float32bits(want))
				}
			}
		})
	}
}

// TestFillAllocatesNothing says that neither filling allocates.
func TestFillAllocatesNothing(t *testing.T) {
	n, bl := testNormal(), testBlended()
	v := Volume{X: -30, Y: -200, Z: -7, SX: 17, SY: 17, SZ: 17, DX: 4, DY: 8, DZ: 4}
	out, room := make([]float32, v.Len()), &Room{}
	if a := testing.AllocsPerRun(5, func() { n.Fill(room, out, &v, 0.25, 0.125) }); a != 0 {
		t.Errorf("a Normal fills with %f allocations per run", a)
	}
	if a := testing.AllocsPerRun(5, func() { bl.Fill(room, out, &v) }); a != 0 {
		t.Errorf("a Blended fills with %f allocations per run", a)
	}
}

func BenchmarkFillNormal(b *testing.B) {
	n := testNormal()
	v := Volume{X: -20, Y: -64, Z: -20, SX: 5, SY: 49, SZ: 5, DX: 4, DY: 8, DZ: 4}
	out, room := make([]float32, v.Len()), &Room{}
	b.ReportAllocs()
	for b.Loop() {
		n.Fill(room, out, &v, 0.25, 0.125)
	}
}

func BenchmarkFillBlended(b *testing.B) {
	n := testBlended()
	v := Volume{X: -20, Y: -64, Z: -20, SX: 5, SY: 49, SZ: 5, DX: 4, DY: 8, DZ: 4}
	out, room := make([]float32, v.Len()), &Room{}
	b.ReportAllocs()
	for b.Loop() {
		n.Fill(room, out, &v)
	}
}

// place returns the blocks of a volume at a place of its values.
func place(v Volume, i int) (x, y, z int32) {
	y = int32(i) % v.SY
	i /= int(v.SY)
	z = int32(i) % v.SZ
	x = int32(i / int(v.SZ))
	return v.X + x*v.DX, v.Y + y*v.DY, v.Z + z*v.DZ
}

// TestFillOverwrites also looks far away, where the order of the products shows in the last bit.
func TestFillOverwrites(t *testing.T) {
	n := NewNormal(random.NewXoroshiro(5), Params{BaseAmplitude: 1, BaseOctave: -3, Modifiers: []float64{1, 1, 1, 1}})
	for _, at := range []int32{0, 29_999_000, -29_999_000} {
		for _, scale := range []float64{1, 0.7142857142857143, 1500, 3.3} {
			v := Volume{X: at, Y: -64, Z: -at, SX: 9, SY: 60, SZ: 9, DX: 3, DY: 7, DZ: 5}
			out := make([]float32, v.Len())
			for i := range out {
				out[i] = 7
			}
			n.Fill(&Room{}, out, &v, scale, scale)
			for x := range v.SX {
				for z := range v.SZ {
					for y := range v.SY {
						want := n.Get(float64(v.X+x*v.DX)*scale, float64(v.Y+y*v.DY)*scale, float64(v.Z+z*v.DZ)*scale)
						if got := out[v.Index(x, y, z)]; math.Float32bits(got) != math.Float32bits(want) {
							t.Fatalf("at %d scale %v, place %d %d %d: got %v, want %v", at, scale, x, y, z, got, want)
						}
					}
				}
			}
		}
	}
}
