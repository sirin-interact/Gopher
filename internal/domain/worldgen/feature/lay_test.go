package feature

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// TestLayIsLikeSet compares the fast ways to write with one block after the other, at places inside and across the edges of the chunk.
func TestLayIsLikeSet(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 9))
	f := realFacts(t)
	fast, slow := flatArea(f, 60), flatArea(f, 60)
	var some []State
	for _, n := range []string{"air", "stone", "water[level=0]", "oak_leaves[distance=7,persistent=false,waterlogged=false]", "short_grass", "oak_fence[east=false,north=false,south=false,waterlogged=false,west=false]"} {
		some = append(some, parse(t, f, "minecraft:"+n))
	}
	soft := &Set{make([]uint64, len(fast.Data.States)>>6+1)}
	for _, s := range []State{some[0], some[2], some[4]} {
		soft.words[s>>6] |= 1 << (s & 63)
	}
	inside := func(x, z int32) bool { return x>>4 == fast.X && z>>4 == fast.Z }
	for range 400 {
		wide, tall, deep := 1+r.Int32N(19), 1+r.Int32N(12), 1+r.Int32N(19)
		x, y, z := fast.X<<4-10+r.Int32N(30), fast.Bottom-4+r.Int32N(fast.Top-fast.Bottom), fast.Z<<4-10+r.Int32N(30)
		cells := make([]State, wide*tall*deep)
		for i := range cells {
			if cells[i] = Hole; r.IntN(4) > 0 {
				cells[i] = some[r.IntN(len(some))]
			}
			px, py, pz := x+int32(i)%wide, y+int32(i)/(wide*deep), z+int32(i)/wide%deep
			if cells[i] != Hole && inside(px, pz) && py > slow.Bottom {
				slow.Set(px, py, pz, cells[i])
			}
		}
		fast.Lay(x, y, z, wide, tall, deep, cells)
		if x, z := x+5, z+5; inside(x, z) {
			fast.Pillar(x, y, z, some[1], soft)
			for h := y; h < slow.Top && h > slow.Bottom+1 && soft.Has(slow.Get(x, h, z)); h-- {
				slow.Set(x, h, z, some[1])
			}
		}
		if a, b := fast.Chunks[4], slow.Chunks[4]; !slices.Equal(a.States, b.States) {
			t.Fatal("other blocks")
		} else if a.Heights != b.Heights {
			t.Fatal("other heights")
		}
	}
}
