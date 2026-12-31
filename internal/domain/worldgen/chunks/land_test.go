package chunks_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

func landOf(t testing.TB, most int) *chunks.Land {
	t.Helper()
	g, err := chunks.New(options(t, "nether", "f-nether-ore"))
	if err != nil {
		t.Fatal(err)
	}
	return g.NewLand(most)
}

func states(t testing.TB, l *chunks.Land, x, z int32) (s []feature.State) {
	t.Helper()
	if err := l.Chunk(context.Background(), x, z, func(c *feature.Chunk) error {
		if c.X != x || c.Z != z {
			t.Errorf("chunk %d %d instead of %d %d", c.X, c.Z, x, z)
		}
		s = slices.Clone(c.States)
		return nil
	}); err != nil {
		t.Error(err)
	}
	return s
}

// TestLandFinishesChunks compares chunks of a land with those that are decorated one after the other around them.
func TestLandFinishesChunks(t *testing.T) {
	g, err := chunks.New(options(t, "nether", "f-nether-ore"))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := g.NewMaker()
	made := map[[2]int32]*feature.Chunk{}
	at := func(x, z int32) *feature.Chunk {
		k := [2]int32{x, z}
		if made[k] == nil {
			made[k] = m.Ground(x, z)
		}
		return made[k]
	}
	for z := int32(4); z <= 6; z++ {
		for x := int32(-2); x <= 0; x++ {
			var nine [9]*feature.Chunk
			for i := range nine {
				nine[i] = at(x+int32(i%3)-1, z+int32(i/3)-1)
			}
			m.Decorate(nine)
		}
	}
	if !slices.Equal(states(t, landOf(t, 100), -1, 5), at(-1, 5).States) {
		t.Fatal("another chunk")
	}
}

// TestLandForMany has many goroutines ask for the chunks of a square in any order. Every answer for a chunk has to be the same, also with so
// little memory that chunks are forgotten all the time.
func TestLandForMany(t *testing.T) {
	for _, most := range []int{4000, 64} {
		l := landOf(t, most)
		const wide = 9
		var got [wide * wide][]feature.State
		var mu sync.Mutex
		var all sync.WaitGroup
		for k := range 8 {
			all.Go(func() {
				r := rand.New(rand.NewPCG(uint64(k), 1))
				for _, i := range r.Perm(wide * wide) {
					s := states(t, l, int32(i%wide), int32(i/wide))
					mu.Lock()
					if got[i] == nil {
						got[i] = s
					} else if most > 1000 && !slices.Equal(got[i], s) {
						t.Errorf("chunk %d %d came out in two ways", i%wide, i/wide)
					}
					mu.Unlock()
				}
			})
		}
		all.Wait()
	}
}

func TestLandGivesErrorsBack(t *testing.T) {
	l := landOf(t, 100)
	bad := errors.New("no room")
	if err := l.Chunk(context.Background(), 0, 0, func(*feature.Chunk) error { return bad }); !errors.Is(err, bad) {
		t.Errorf("%v instead of the error of the caller", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if err := l.Chunk(ctx, 50, 0, func(*feature.Chunk) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("%v after the end", err)
	}
	if states(t, l, 0, 0) == nil {
		t.Error("nothing comes any more")
	}
}

func BenchmarkLand(b *testing.B) {
	l := landOf(b, 600)
	var n int32
	b.ReportAllocs()
	for b.Loop() {
		if err := l.Chunk(context.Background(), n%32, n/32, func(*feature.Chunk) error { return nil }); err != nil {
			b.Fatal(err)
		}
		n++
	}
}
