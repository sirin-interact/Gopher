package blocks

import (
	"strconv"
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

// BenchmarkRandomTicksOnFlatLand has the random ticks of chunks of grass on dirt, in which nothing is left to do: around one player, and
// around thousands.
func BenchmarkRandomTicksOnFlatLand(b *testing.B) {
	for _, wide := range []int32{20, 304} {
		b.Run(strconv.Itoa(int(wide*wide)), func(b *testing.B) { flatLand(b, wide/4) })
	}
}

// flatLand has wide regions to each side.
func flatLand(b *testing.B, wide int32) {
	s := newScene(b)
	d := s.l.Dim
	var cells [world.Volume]uint16
	for y, name := range []string{"bedrock", "dirt", "dirt", "grass_block"} {
		for i := range 256 {
			cells[y<<8|i] = uint16(s.state(name))
		}
	}
	var all []geom.ChunkPos // by region, as the engine hands them out
	for i := range 16 * wide * wide {
		c := d.NewColumn(geom.ChunkPos{X: 400 + i>>4%wide<<2 + i&3, Z: i>>4/wide<<2 + i>>2&3})
		c.LightValid = true
		for i := range c.Sec {
			if err := c.SetLevels(world.Sky, i, world.Uniform(true)); err != nil {
				b.Fatal(err)
			}
		}
		if err := c.Fill(2, &cells); err != nil {
			b.Fatal(err)
		}
		c.BuildHeights()
		if err := s.l.world.Add(c); err != nil {
			b.Fatal(err)
		}
		all = append(all, c.Pos)
	}
	r, tk := randomTicks{s.b}, &tick.Tick{}
	r.Regions(tk, nil)
	var search, rest time.Duration
	picked := 0
	b.ReportAllocs()
	for b.Loop() {
		tk.Number++
		began := time.Now()
		for i := 0; i < len(all); i += 16 {
			r.Compute(tk, 0, tick.RegionKey{}, all[i:i+16], nil)
		}
		picked += len(s.b.picks[0].list)
		found := time.Now()
		s.b.runRandomTicks(tk)
		search, rest = search+found.Sub(began), rest+time.Since(found)
	}
	b.ReportMetric(float64(search.Microseconds())/float64(b.N), "µs-search/op")
	b.ReportMetric(float64(rest.Microseconds())/float64(b.N), "µs-rest/op")
	b.ReportMetric(float64(picked)/float64(b.N), "picks/op")
}
