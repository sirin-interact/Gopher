package offheap_test

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/world/worldtest"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func TestEveryDirectoryFitsInFront(t *testing.T) {
	for limit := int64(offheap.SlabSize); limit <= offheap.MaxLimit; limit = limit*3/2 + offheap.SlabSize {
		if n := world.DirectorySize(limit); n > offheap.MaxFront || n > limit/32+1<<18 {
			t.Errorf("the directory for %d bytes needs %d", limit, n)
		}
	}
	if n := world.DirectorySize(offheap.MaxLimit); n > offheap.MaxFront {
		t.Errorf("the largest directory needs %d bytes", n)
	}
}

// TestListing adds and removes chunks that want the same places, in two worlds at once.
func TestListing(t *testing.T) {
	r := newListedRealm(t, 64<<20)
	worlds := []*world.World{r.world(t), r.world(t)}
	dice := rand.New(rand.NewPCG(7, 7))
	var s worldtest.Section
	most, missing := 0, 0
	for n := range 6000 {
		w := worlds[dice.IntN(2)]
		// All of these have the same place in their groups, of which there are few.
		p := geom.ChunkPos{X: (dice.Int32N(8) - 4) * 16, Z: (dice.Int32N(8) - 4) * 16}
		if w.Column(p) == nil {
			c := w.Dim.NewColumn(p)
			must(t, w.Add(c))
			w.Set(geom.BlockPos{X: p.X << 4, Y: 3, Z: p.Z << 4}, registry.State(n%stateCount))
		} else if dice.IntN(8) < n/1000 {
			w.Remove(p)
		}
		if n%50 == 0 {
			r.arena.Reclaim()
		}
		if n%200 != 0 {
			continue
		}
		listed := 0
		for i, w := range worlds {
			for x := int32(-4); x < 4; x++ {
				for z := int32(-4); z < 4; z++ {
					p := geom.ChunkPos{X: x * 16, Z: z * 16}
					c := w.Column(p)
					ok := r.seen.Read(&s, int32(i+1), p, 0)
					switch {
					case ok && c == nil:
						t.Fatalf("%v is listed without being there", p)
					case ok && registry.State(s.Blocks[3<<8]) != c.Get(p.X<<4, 3, p.Z<<4):
						t.Fatalf("%v is another chunk", p)
					case ok:
						listed++
					case c != nil:
						missing++
					}
				}
			}
		}
		most = max(most, listed)
	}
	if most < 50 || missing == 0 {
		t.Fatalf("at most %d chunks were listed, and %d had no place", most, missing)
	}
}

// TestPublishAgain gives a world with chunks another number, and then none.
func TestPublishAgain(t *testing.T) {
	r := newListedRealm(t, 64<<20)
	w := r.world(t)
	for x := range int32(5) {
		must(t, w.Add(w.Dim.NewColumn(geom.ChunkPos{X: x})))
	}
	r.look(t, w, 1, 0)
	w.Publish(r.listed, 9)
	r.look(t, w, 9, 0)
	if _, _, ok := r.seen.Listed(1, geom.ChunkPos{}); ok {
		t.Fatal("the old number is still listed")
	}
	w.Publish(nil, 0)
	if _, _, ok := r.seen.Listed(9, geom.ChunkPos{}); ok {
		t.Fatal("still listed")
	}
	w.Set(geom.BlockPos{}, 5)
	for x := range int32(5) {
		w.Remove(geom.ChunkPos{X: x})
	}
	r.isEmpty(t)
}
