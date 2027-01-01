package blocks

import "testing"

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
