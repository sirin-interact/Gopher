package entities

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// farm puts so many beings into one chunk that it has several parts, and some more of them around it. A player stands close by
// on a pillar, whom the monsters go for and never find a way to.
func (b *lab) farm(n int) {
	b.join("Anna", 0, 0, 0)
	stone, _ := b.data.ParseState("stone")
	ground := b.level.Blocks.Column(geom.ChunkPos{X: 3, Z: 1}).Height(world.MotionBlocking, 60, 28)
	for y := ground; y < ground+8; y++ {
		b.level.Blocks.Set(geom.BlockPos{X: 60, Y: y, Z: 28}, stone)
	}
	b.Move(b.Players()[0].Entity, Place{Level: b.level, Pos: geom.Vec3{X: 60.5, Y: float64(ground + 8), Z: 28.5}})
	r := rand.New(rand.NewPCG(5, 5))
	kinds := []key.Key{"minecraft:zombie", "minecraft:cow", "minecraft:zombie", "minecraft:zombie", "minecraft:chicken", "minecraft:spider", "minecraft:zombie"}
	for i := range n {
		x, z := 32+r.Float64()*16, 16+r.Float64()*16
		if i%10 == 9 {
			x, z = 20+r.Float64()*50, 4+r.Float64()*50
		}
		c := b.level.Blocks.Column(geom.ChunkPos{X: int32(x) >> 4, Z: int32(z) >> 4})
		y := float64(c.Height(world.MotionBlocking, int32(x), int32(z)))
		e := b.Spawn(b.level, b.Types.ID(kinds[i%len(kinds)]), geom.Vec3{X: x, Y: y, Z: z}, Summoned)
		e.Logic.(*Mob).Stays = true
	}
}

// farmPassOn is pass with a tick in which the workers share the regions, and with shared set the parts of every chunk too, as the
// engine does it with a chunk that is expensive.
func (b *lab) farmPassOn(workers int, shared bool) (most int) {
	type task struct {
		region tick.RegionKey
		chunk  geom.ChunkPos
		part   int // or -1 for the whole region
	}
	m, tk := motion{b.Entities}, &tick.Tick{}
	regions := m.Regions(tk, nil)
	slices.SortFunc(regions, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	var tasks []task
	for _, k := range slices.Compact(regions) {
		if !shared {
			tasks = append(tasks, task{region: k, part: -1})
			continue
		}
		for j := range int32(16) {
			chunk := geom.ChunkPos{X: k.X<<2 + j&3, Z: k.Z<<2 + j>>2}
			parts := m.Parts(tk, k, chunk)
			most = max(most, parts)
			for part := range parts {
				tasks = append(tasks, task{k, chunk, part})
			}
		}
	}
	intents := make([][]tick.Intent, len(tasks))
	var next atomic.Int32
	var all sync.WaitGroup
	for w := range workers {
		all.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(tasks); i = int(next.Add(1)) - 1 {
				if t := tasks[i]; t.part >= 0 {
					intents[i] = m.ComputePart(tk, w, t.region, t.chunk, t.part, nil)
					continue
				}
				var chunks []geom.ChunkPos
				for j := range int32(16) {
					chunks = append(chunks, geom.ChunkPos{X: tasks[i].region.X<<2 + j&3, Z: tasks[i].region.Z<<2 + j>>2})
				}
				intents[i] = m.Compute(tk, w, tasks[i].region, chunks, nil)
			}
		})
	}
	all.Wait()
	for _, list := range intents {
		for i := range list {
			if in := &list[i]; in.Kind == tick.MoveEntity && b.applyMove(tk, b.level, in) {
				in.Entity = 0
			}
		}
	}
	for _, list := range intents {
		for i := range list {
			b.commit(tk, b.level, &list[i])
		}
	}
	b.tickPlayers(tk)
	b.tickEffects(tk)
	b.sweep(tk)
	return most
}

// A chunk full of beings comes out the same whether one worker moves all of them or several share it, in any number.
func TestFullChunkOnAnyNumberOfWorkers(t *testing.T) {
	type run struct {
		workers int
		shared  bool
	}
	results := map[run]string{}
	for _, c := range []run{{1, false}, {1, true}, {3, true}, {8, true}, {8, true}, {8, false}} {
		b, _ := newPlain(t)
		b.workers = make([]worker, c.workers)
		b.farm(400)
		most, refused, looked := 0, 0, 0
		var trail []string
		for i := range 120 {
			most = max(most, b.farmPassOn(c.workers, c.shared))
			for _, e := range b.of("zombie") {
				if m := e.Logic.(*Mob); m.mind.refused != 0 {
					refused++
				} else if len(m.mind.way) > 0 {
					looked++
				}
			}
			if i%20 == 19 {
				trail = append(trail, b.hash())
			}
		}
		if c.shared && most < 4 {
			t.Fatalf("the fullest chunk has %d parts, that is no good scene", most)
		}
		if refused < 10 || looked < 100 {
			t.Fatalf("%d times a zombie was not allowed to look for a way, %d times one had a way: that is no good scene", refused, looked)
		}
		got := fmt.Sprint(trail)
		if want, ok := results[run{1, false}]; ok && got != want {
			t.Errorf("%d workers, sharing chunks %v: the beings end up as %v, one worker alone leaves %v", c.workers, c.shared, got, want)
		}
		results[c] = got
	}
}
