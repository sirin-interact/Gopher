package blocks

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// An edit of a whole section and the reactions after it have to leave what the same changes one by one leave.
func TestEditIsLikeManySets(t *testing.T) {
	texts := []string{
		"stone", "stone", "stone", "air", "air", "air", "oak_fence", "water", "lava", "torch", "wall_torch[facing=east]", "chest", "sand", "oak_door[half=lower]", "oak_door[half=upper]",
		"redstone_wire", "redstone_block", "redstone_lamp", "comparator", "oak_stairs", "furnace", "oak_slab[waterlogged=true]", "grass_block", "short_grass", "rail", "observer", "glass_pane", "barrel",
	}
	for seed := range uint64(6) {
		one, two := newScene(t), newScene(t)
		r := rand.New(rand.NewPCG(seed, 1))
		for round := range 12 {
			at := geom.ChunkPos{X: int32(r.IntN(2)) - 1, Z: int32(r.IntN(2)) - 1}
			section := 1 + r.IntN(3)
			c := two.l.world.Column(at)
			var cells, olds Cells
			var mask world.Cells
			var changes []Change
			c.Blocks(section).Unpack(cells[:])
			olds = cells
			few := r.IntN(2) == 0
			same := two.state(texts[r.IntN(len(texts))])
			for i := range cells {
				if few && r.IntN(100) > 0 {
					continue
				}
				s := same
				if few || round%3 > 0 {
					s = two.state(texts[r.IntN(len(texts))])
				}
				cells[i] = uint16(s)
				mask.Add(i)
				changes = append(changes, Change{Pos: cellAt(c, section, i), State: s})
			}
			one.b.SetAll(one.l.Level, changes, true)
			two.b.Edit(two.l.Level, c, section, &cells)
			two.b.React(two.l.Level, c, section, &mask, &olds, false, true)
			for range r.IntN(3) {
				one.run(1)
				two.run(1)
			}
			for c := range two.l.world.All() {
				other := one.l.world.Column(c.Pos)
				for s := 1; s < len(c.Sec)-1; s++ {
					for i := range world.Volume {
						if got, want := c.StateAt(s, i), other.StateAt(s, i); got != want {
							t.Fatalf("seed %d, round %d: %v is %s, want %s", seed, round, cellAt(c, s, i), two.data.AppendState(nil, got), two.data.AppendState(nil, want))
						}
					}
				}
				if len(c.Entities) != len(other.Entities) || len(c.BlockTicks) != len(other.BlockTicks) || len(c.FluidTicks) != len(other.FluidTicks) {
					t.Fatalf("seed %d, round %d: %d block entities, %d and %d ticks, want %d, %d and %d", seed, round,
						len(c.Entities), len(c.BlockTicks), len(c.FluidTicks), len(other.Entities), len(other.BlockTicks), len(other.FluidTicks))
				}
			}
		}
	}
}

func TestReactLetsNewBlocksSettle(t *testing.T) {
	s := newScene(t)
	c := s.l.world.Column(geom.ChunkPos{})
	var cells, olds Cells
	var mask world.Cells
	sand := 5<<8 | 5<<4 | 5
	cells[sand] = uint16(s.state("sand"))
	mask.Add(sand)
	s.b.Edit(s.l.Level, c, 2, &cells)
	if len(c.BlockTicks) != 0 {
		t.Fatal("sand falls although nobody asked for it")
	}
	s.b.React(s.l.Level, c, 2, &mask, &olds, true, true)
	if len(c.BlockTicks) != 1 {
		t.Fatal("sand in the air does not fall")
	}
}

func BenchmarkEditMillion(b *testing.B) {
	s := newScene(b)
	stone, air := uint16(s.state("stone")), uint16(0)
	var olds Cells
	var mask world.Cells
	for i := range world.Volume {
		mask.Add(i)
	}
	for b.Loop() {
		stone, air = air, stone
		var cells Cells
		for i := range cells {
			cells[i], olds[i] = stone, air
		}
		n := 0
		for c := range s.l.world.All() {
			for section := 1; section <= 6 && n < 244; section++ {
				s.b.Edit(s.l.Level, c, section, &cells)
				s.b.React(s.l.Level, c, section, &mask, &olds, true, true)
				n++
			}
		}
		s.l.world.ClearChanges()
	}
}
