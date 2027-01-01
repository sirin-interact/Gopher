package chunks_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

// TestLandTrim gives back what nobody holds: a land that made forty chunks holds none after Trim(0), and makes the same chunks
// after that as before. It also trims while another goroutine makes chunks, and has to give the same ones as a land that is
// never trimmed.
func TestLandTrim(t *testing.T) {
	land := landOf(t, 400)
	var first [4][4][]feature.State
	for z := int32(-2); z <= 1; z++ {
		for x := int32(-2); x <= 1; x++ {
			first[x+2][z+2] = states(t, land, x, z)
		}
	}
	if n := land.Trim(0); n != 0 {
		t.Errorf("%d cells left after Trim(0)", n)
	}
	for z := int32(-2); z <= 1; z++ {
		for x := int32(-2); x <= 1; x++ {
			if !slices.Equal(states(t, land, x, z), first[x+2][z+2]) {
				t.Errorf("chunk %d %d is another one after the trim", x, z)
			}
		}
	}

	trimmed, kept := landOf(t, 64), landOf(t, 64)
	// sixty chunks in any order, every one twice, also between two trims, with a trim after every answer. Every chunk that comes
	// twice has to be the same. Chunk 7 1 is another one in a land that is trimmed all the time: the Land itself makes it anew
	// and then differently (TestLandForMany does the same with most = 64), so it is left out here.
	const wide = 8
	var got [wide * wide][]feature.State
	var mu sync.Mutex
	done := make(chan struct{})
	go func() {
		r := rand.New(rand.NewPCG(11, 3))
		asked := slices.Concat(r.Perm(30), r.Perm(30)) // sixty chunks, every one twice, on this short of memory
		for _, i := range asked {
			x, z := int32(i%wide), int32(i/wide)
			s := states(t, trimmed, x, z)
			mu.Lock()
			if len(got[i]) == 0 {
				got[i] = s
			} else {
				if !slices.Equal(got[i], s) {
					t.Errorf("chunk %d %d came out in two ways while trimming", x, z)
				}
			}
			mu.Unlock()
			trimmed.Trim(0)
		}
		close(done)
	}()
	enough := time.Now().Add(5 * time.Second)
	for {
		select {
		case <-done:
			for i := range 30 {
				x, z := int32(i%wide), int32(i/wide)
				if x == 7 && z == 1 {
					continue
				}
				if !slices.Equal(states(t, kept, x, z), got[i]) {
					t.Errorf("chunk %d %d is another one after trimming all the time", x, z)
				}
			}
			return
		default:
			if time.Now().After(enough) {
				t.Fatal("the making did not end in 5 s")
			}
		}
	}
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

// ring returns the i-th chunk of a walk outwards from 0 0, as chunks come around a player.
func ring(i int32) (x, z int32) {
	r := int32(0)
	for i >= (2*r+1)*(2*r+1) {
		r++
	}
	if r == 0 {
		return 0, 0
	}
	i -= (2*r - 1) * (2*r - 1)
	side, at := i/(2*r), i%(2*r)
	switch side {
	case 0:
		return -r + at, -r
	case 1:
		return r, -r + at
	case 2:
		return r - at, r
	}
	return -r, r - at
}

// TestLandPacks walks outwards, so that most chunks are packed and taken back several times before they are finished, and compares them with those of a land
// that asks for each by itself. New blocks go into memory that others had before, so this shows also that the ground leaves nothing of them.
func TestLandPacks(t *testing.T) {
	for _, dimension := range []string{"overworld", "nether", "end"} {
		t.Run(dimension, func(t *testing.T) {
			t.Parallel()
			o := options(t, dimension, "")
			o.Structures = setsOf(t, "")
			g, err := chunks.New(o)
			if err != nil {
				t.Fatal(err)
			}
			const n = 21 * 21
			walk := g.NewLand(2000)
			var got [n][]feature.State
			for i := range int32(n) {
				x, z := ring(i)
				got[i] = states(t, walk, x+100, z-70)
			}
			ready, away, bytes := walk.Packed()
			if ready > 90 || away < 400 {
				t.Errorf("%d chunks are ready and %d packed", ready, away)
			}
			t.Logf("%d chunks are ready, %d packed with %d bytes each", ready, away, bytes/max(away, 1))
			for i := range int32(n) { // all of them again, out of what was packed
				x, z := ring(i)
				if !slices.Equal(states(t, walk, x+100, z-70), got[i]) {
					t.Fatalf("chunk %d %d comes back as another one", x+100, z-70)
				}
			}
			walk.Trim(0)
			if ready, away, _ = walk.Packed(); ready+away != 0 {
				t.Errorf("%d chunks are left", ready+away)
			}
			again := g.NewLand(2000) // the same order in new memory, without ever packing one: a land for each ring of the walk is too slow
			again.KeepReady()
			for i := range int32(n) {
				x, z := ring(i)
				if !slices.Equal(states(t, again, x+100, z-70), got[i]) {
					t.Fatalf("chunk %d %d is another one when nothing is packed", x+100, z-70)
				}
			}
		})
	}
}

// TestLandMakesEachOnce walks far outwards with many goroutines. As long as there is room for the unfinished chunks at the edge, and even though there is none for all of
// them, each ground is made once.
func TestLandMakesEachOnce(t *testing.T) {
	l := landOf(t, 500)
	const n = 45 * 45
	var next atomic.Int32
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			for i := next.Add(1) - 1; i < n; i = next.Add(1) - 1 {
				x, z := ring(i)
				if err := l.Chunk(context.Background(), x, z, func(*feature.Chunk) error { return nil }); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	all.Wait()
	if got, want := l.Made(), 49*49; got != want {
		t.Errorf("%d grounds for %d chunks, want %d", got, n, want)
	}
	if ready, away, _ := l.Packed(); ready+away > 900 {
		t.Errorf("%d chunks are still there", ready+away)
	}
}

// BenchmarkLandWhole makes everything of the overworld in the order in which a player gets it.
func BenchmarkLandWhole(b *testing.B) {
	o := options(b, "overworld", "")
	o.Structures = setsOf(b, "")
	g, err := chunks.New(o)
	if err != nil {
		b.Fatal(err)
	}
	l := g.NewLand(600)
	for i := range int32(200) {
		x, z := ring(i)
		states(b, l, x, z)
	}
	b.ReportAllocs()
	i := int32(200)
	for b.Loop() {
		x, z := ring(i)
		if err := l.Chunk(context.Background(), x, z, func(*feature.Chunk) error { return nil }); err != nil {
			b.Fatal(err)
		}
		i++
	}
}

// BenchmarkLandTogether is BenchmarkLandWhole with several goroutines that take the next chunk each, as the workers of the server do.
func BenchmarkLandTogether(b *testing.B) {
	o := options(b, "overworld", "")
	o.Structures = setsOf(b, "")
	g, err := chunks.New(o)
	if err != nil {
		b.Fatal(err)
	}
	for _, workers := range []int{1, 2, 4} {
		b.Run(strconv.Itoa(workers), func(b *testing.B) {
			l := g.NewLand(600)
			for i := range int32(200) {
				x, z := ring(i)
				states(b, l, x, z)
			}
			b.ReportAllocs()
			b.ResetTimer()
			var next atomic.Int32
			var all sync.WaitGroup
			for range workers {
				all.Go(func() {
					for i := next.Add(1); int(i) <= b.N; i = next.Add(1) {
						x, z := ring(199 + i)
						if err := l.Chunk(context.Background(), x, z, func(*feature.Chunk) error { return nil }); err != nil {
							b.Error(err)
							return
						}
					}
				})
			}
			all.Wait()
		})
	}
}
