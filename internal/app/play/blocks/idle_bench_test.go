package blocks

import (
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// A tick in a built-up area, including the occasional checks of sleeping blocks.
func BenchmarkIdleBlocks(b *testing.B) {
	for _, kind := range []string{"furnace", "campfire", "bee_nest", "mixed"} {
		b.Run(kind, func(b *testing.B) {
			s := newScene(b).floor()
			mixed := []string{"furnace", "campfire", "bee_nest", "spawner", "beacon", "conduit"}
			n := 0
			for x := int32(-40); x < 40; x += 2 {
				for z := int32(-40); z < 40; z += 2 {
					block := kind
					if block == "mixed" {
						block = mixed[n%len(mixed)]
					}
					s.put(p3(x, 1, z), block)
					n++
				}
			}
			tick := func() {
				s.l.world.Time++
				s.b.runBlockEntities(nil)
			}
			tick()
			if len(s.l.tickers) != n {
				b.Fatalf("got %d ticking blocks, want %d", len(s.l.tickers), n)
			}
			b.ReportAllocs()
			for b.Loop() {
				tick()
			}
		})
	}
}

func BenchmarkFertility(b *testing.B) {
	for _, at := range []struct {
		name string
		x    int32
	}{{"middle", 4}, {"edge", -16}} {
		b.Run(at.name, func(b *testing.B) {
			s := newScene(b)
			p := p3(at.x, 1, at.x)
			for x := p.X - 1; x <= p.X+1; x++ {
				for z := p.Z - 1; z <= p.Z+1; z++ {
					s.put(p3(x, 0, z), "farmland[moisture=7]")
				}
				s.put(p3(x, 1, p.Z), "wheat")
			}
			state := s.l.get(p)
			if got := s.l.fertility(p, state); got != 10 {
				b.Fatalf("fertility %f", got)
			}
			b.ReportAllocs()
			for b.Loop() {
				s.l.fertility(p, state)
			}
		})
	}
}

func BenchmarkSpreadFire(b *testing.B) {
	s := newScene(b).floor()
	p, fire := p3(4, 1, 4), s.state("fire")
	b.ReportAllocs()
	for b.Loop() {
		s.l.spreadFire(p, fire, 2, false)
	}
}

// BenchmarkRandomTicksOnFlatLand has the random ticks of 10,000 chunks of grass on dirt, in which nothing is left to do.
func BenchmarkRandomTicksOnFlatLand(b *testing.B) {
	s := newScene(b)
	w, d := s.l.world, s.l.Dim
	const wide = 100
	for x := range int32(wide) {
		for z := range int32(wide) {
			p := geom.ChunkPos{X: x - wide/2, Z: z - wide/2}
			if w.Column(p) == nil {
				c := d.NewColumn(p)
				c.LightValid = true
				for i := range c.Sec {
					if err := c.SetLevels(world.Sky, i, world.Uniform(true)); err != nil {
						b.Fatal(err)
					}
				}
				if err := w.Add(c); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	s.fill(p3(-8*wide, 0, -8*wide), p3(8*wide-1, 0, 8*wide-1), "bedrock")
	s.fill(p3(-8*wide, 1, -8*wide), p3(8*wide-1, 2, 8*wide-1), "dirt")
	s.fill(p3(-8*wide, 3, -8*wide), p3(8*wide-1, 3, 8*wide-1), "grass_block")
	r, tk := randomTicks{s.b}, &tick.Tick{}
	var all []geom.ChunkPos
	for c := range w.All() {
		all = append(all, c.Pos)
	}
	r.Regions(tk, nil)
	var search, rest time.Duration
	picked := 0
	b.ReportAllocs()
	for b.Loop() {
		tk.Number++
		began := time.Now()
		r.Compute(tk, 0, tick.RegionKey{}, all, nil)
		picked += len(s.b.picks[0].list)
		found := time.Now()
		s.b.runRandomTicks(tk)
		search, rest = search+found.Sub(began), rest+time.Since(found)
	}
	b.ReportMetric(float64(search.Microseconds())/float64(b.N), "µs-search/op")
	b.ReportMetric(float64(rest.Microseconds())/float64(b.N), "µs-rest/op")
	b.ReportMetric(float64(picked)/float64(b.N), "picks/op")
}
