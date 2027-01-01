package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// lit lets lamps shine everywhere near.
func lit(t *testing.T, s *scene) {
	t.Helper()
	c := s.l.world.Column(geom.ChunkPos{})
	for i := range c.Sec {
		if err := c.SetLevels(world.Glow, i, world.Uniform(true)); err != nil {
			t.Fatal(err)
		}
	}
}

// Measured: ice and snow that melt are heard since 26.3, ice in the Nether and each step of frosted ice since 26.4.
func TestMeltingIsHeard(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		new, newest := d.Version.Protocol >= newTools, d.Version.Data > lastOf263
		at := p3(0, 1, 2)
		for _, dim := range []key.Key{"minecraft:overworld", "minecraft:the_nether"} {
			if d.Version.Name == "test" {
				t.Skip("the test data have no dimensions of their own")
			}
			s := sceneOf(t, d, dim).floor()
			x := &spy{s: s}
			s.b.env.Listener, s.b.hot = x, Noises
			for _, c := range []struct {
				before string
				random func(*level, pos, state)
				what   noise.Event
				heard  bool
			}{
				{"ice", func(l *level, p pos, st state) { l.melt(p, st) }, noise.BlockDestroy, newest || new && !s.l.hot(at)},
				{"frosted_ice[age=3]", tickFrost, noise.BlockDestroy, newest || new && !s.l.hot(at)},
				{"frosted_ice[age=1]", tickFrost, noise.BlockChange, newest},
				{"snow[layers=2]", randomSnow, noise.BlockDestroy, new},
			} {
				s.put(at, c.before)
				lit(t, s)
				x.heard = nil
				for before, i := s.l.get(at), 0; s.l.get(at) == before && i < 1000; i++ {
					c.random(s.l, at, before)
				}
				var want []sound
				if c.heard {
					want = []sound{{c.what, at, nil}}
				}
				if s.text(at) == c.before || !slices.Equal(x.heard, want) {
					t.Errorf("%s in %s becomes %s and is heard as %v, want %v", c.before, dim, s.text(at), x.heard, want)
				}
			}
			s.fill(p3(-1, 1, 1), p3(1, 1, 3), "frosted_ice")
			s.raw(at, "frosted_ice[age=3]")
			lit(t, s)
			x.heard = nil
			for before, i := s.l.get(at), 0; s.l.get(at) == before && i < 1000; i++ {
				tickFrost(s.l, at, before)
			}
			var want []sound
			if newest || new && !s.l.hot(at) {
				want = append(want, sound{noise.BlockDestroy, at, nil})
			}
			if newest { // and everything beside it grows older
				for side := geom.North; side <= geom.East; side++ {
					want = append(want, sound{noise.BlockChange, block.Next(at, side), nil})
				}
			}
			if !slices.Equal(x.heard, want) {
				t.Errorf("ice among ice in %s is heard as %v, want %v", dim, x.heard, want)
			}
		}
	})
}
