package publish

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestClientsNeverSeeAFalseBlock(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			mode, radius, workers int
			seed                  uint64
		}{{1, 2, 1, 1}, {1, 1, 4, 2}, {2, 2, 4, 3}, {3, 2, 1, 4}} {
			if raceEnabled && c.workers == 1 {
				continue
			}
			t.Run(fmt.Sprintf("%+v", c), func(t *testing.T) { digAround(t, d, c.mode, c.radius, c.workers, c.seed) })
		}
	})
}

func digAround(t *testing.T, d *registry.Data, mode, radius, workers int, seed uint64) {
	q := newQuarry(t, d, workers, AntiXray{Enabled: true, Mode: mode, Hidden: []string{"gold_ore", "chest", "obsidian"}, Replacements: []string{"stone", "oak_planks"}, MaxHeight: 17, UpdateRadius: radius}, nil)
	q.rand = rand.New(rand.NewPCG(seed, 0))
	for z := int32(-3); z <= 3; z++ {
		for x := int32(-3); x <= 3; x++ {
			if q.rand.IntN(3) > 0 {
				q.put(geom.ChunkPos{X: x, Z: z})
			}
		}
	}
	rounds := 40
	if raceEnabled {
		rounds = 10
	}
	fakes, seen := 0, 0
	for round := range rounds {
		if len(q.clients) < 3 && q.rand.IntN(4) == 0 {
			q.join(q.level, q.rand.Float64()*40-20, q.rand.Float64()*40-20, 2)
		}
		if len(q.clients) == 3 && q.rand.IntN(10) == 0 {
			q.leave(q.clients[q.rand.IntN(3)])
		}
		for range q.rand.IntN(3) {
			p := geom.ChunkPos{X: int32(q.rand.IntN(7) - 3), Z: int32(q.rand.IntN(7) - 3)}
			if q.level.Blocks.Column(p) == nil {
				q.put(p)
			} else if len(q.levels) > 0 && q.levels[0].cells[p] == nil {
				q.drop(p)
			}
		}
		var changed, uncovered []geom.BlockPos
		for range q.rand.IntN(30) {
			p := geom.BlockPos{X: int32(q.rand.IntN(70) - 35), Y: int32(q.rand.IntN(48) - 16), Z: int32(q.rand.IntN(70) - 35)}
			if q.rand.IntN(3) == 0 { // corners of chunks
				p.X, p.Z = p.X&^15-int32(q.rand.IntN(2)), p.Z&^15-int32(q.rand.IntN(2))
			}
			if q.rand.IntN(4) == 0 {
				if !q.buried(p) && q.level.Blocks.Column(p.Chunk()) != nil {
					q.tell(p)
					uncovered = append(uncovered, p)
				}
				q.Uncover(q.level, p)
				continue
			}
			if old, ok := q.level.Blocks.Get(p); ok {
				q.level.Blocks.Set(p, q.random())
				if now, _ := q.level.Blocks.Get(p); now != old {
					q.told[p] = true
					changed = append(changed, p)
				}
			}
		}
		for _, c := range q.clients {
			if q.rand.IntN(5) == 0 {
				q.moveTo(q.level, c.body, q.rand.Float64()*40-20, q.rand.Float64()*40-20)
			}
		}
		if q.rand.IntN(20) == 0 {
			q.Refresh(q.level, geom.ChunkPos{})
		}
		for _, p := range changed {
			if !q.solid(p) {
				q.tell(p)
				uncovered = append(uncovered, p)
			}
			if col := q.level.Blocks.Column(p.Chunk()); col.NeedsLight() {
				col.Relit()
			}
		}
		q.step()
		for _, p := range uncovered {
			q.around(p, func(at geom.BlockPos) {
				for _, c := range q.clients {
					if c.chunks[at.Chunk()] == nil || c.fresh[at.Chunk()] == q.tick.Number || !c.Has(at.Chunk()) {
						continue
					}
					if real, _ := q.level.Blocks.Get(at); c.chunks[at.Chunk()][at] != real {
						t.Fatalf("round %d: client %d has %d at %v next to the opening %v, not %d", round, c.link.Num, c.chunks[at.Chunk()][at], at, p, real)
					}
				}
			})
		}
		record := q.tape.Record()
		q.checkFrames(record[seen:])
		seen = len(record)
		for _, c := range q.clients {
			fakes += q.compare(c)
		}
	}
	if fakes == 0 {
		t.Error("nothing was hidden")
	}
	q.checkBooks()
	t.Log(fakes, "hidden blocks")
}
