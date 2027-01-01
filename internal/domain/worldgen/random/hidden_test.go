package random

import (
	"crypto/md5"
	"encoding/binary"
	"testing"
)

// TestHiddenPlace compares places whose name is only known by its hash with those of the name itself.
func TestHiddenPlace(t *testing.T) {
	for _, name := range []string{"minecraft:clay_bands", "minecraft:bedrock_floor", "x"} {
		sum := md5.Sum([]byte(name))
		h := Hidden{binary.BigEndian.Uint64(sum[:8]), binary.BigEndian.Uint64(sum[8:]), javaStringHash(name)}
		for _, seed := range []int64{0, 1234, -7} {
			for oldest, root := range map[bool]Source{false: NewXoroshiro(seed), true: NewLegacy(seed)} {
				want := root.ForkPositional().FromHashOf(name).ForkPositional().At(-160, 5, 48)
				got := h.Place(seed, oldest, -160, 5, 48)
				for i := range 50 {
					if w, g := want.Bool(), got.Bool(); w != g {
						t.Fatalf("%s with seed %d: number %d is %v, want %v", name, seed, i, g, w)
					}
				}
			}
		}
	}
	h := Hidden{1, 2, 3}
	if n := testing.AllocsPerRun(100, func() {
		p := h.Place(1, false, 16, 0, 32)
		q := h.Place(1, true, 16, 0, 32)
		if p.Bool() == q.Bool() {
			p.Bool()
		}
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
