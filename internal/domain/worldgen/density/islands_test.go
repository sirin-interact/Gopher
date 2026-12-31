package density

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// TestIslandsKept holds that what is kept gives the same as what the noise gives for every column, bit for bit, near the middle, far away
// and at negative places.
func TestIslandsKept(t *testing.T) {
	is := &islands{n: newIslandNoise(21)}
	var c Context
	v := noise.Volume{SX: 16, SY: 4, SZ: 16}
	out := make([]float32, v.Len())
	for _, start := range []int64{-40000, -1290, -17, 0, 3} {
		for i := int64(0); i < 2000; i++ {
			x, z := int32(start+i), int32(start*3-i)
			want := is.plain(x, z)
			if got := is.at(x, 7, z); math.Float32bits(got) != math.Float32bits(want) {
				t.Fatalf("%d %d: kept %v, want %v", x, z, got, want)
			}
			v.X, v.Z = x, z
			c.fillIslands(is, &v, out)
			if got := out[0]; math.Float32bits(got) != math.Float32bits(want) {
				t.Fatalf("filling %d %d: got %v, want %v", x, z, got, want)
			}
		}
	}
}
