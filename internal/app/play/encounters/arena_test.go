package encounters

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestArenasAreReadyWhenAllOfThemRuns(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := rand.New(rand.NewPCG(3, 4))
		a := &arena{at: geom.ChunkPos{X: 1, Z: -1}}
		var ready, not int
		for range 400 {
			switch r.IntN(4) {
			case 0:
				clear(b.inactive)
			case 1, 2:
				b.inactive[geom.ChunkPos{X: r.Int32N(19) - 9, Z: r.Int32N(19) - 9}] = true
			}
			near := r.IntN(5) > 0
			a.hold(b.s, b.land, near)
			want := near // and at least 112 blocks to each side
			for p := range b.inactive {
				if max(p.X-a.at.X, a.at.X-p.X, p.Z-a.at.Z, a.at.Z-p.Z) <= 7 {
					want = false
				}
			}
			if a.ready != want {
				b.t.Fatalf("ready: %t with somebody near: %t and without %v", a.ready, near, b.inactive)
			}
			if (b.holds == 1) != near || b.holds > 1 {
				b.t.Fatalf("held %d times with somebody near: %t", b.holds, near)
			}
			if ready++; !want {
				ready, not = ready-1, not+1
			}
		}
		if ready < 50 || not < 50 {
			b.t.Errorf("ready %d times, not %d times", ready, not)
		}
		clear(b.inactive)
		a.hold(b.s, b.land, false)
		a.hold(b.s, b.land, false)

		edge := &arena{at: geom.ChunkPos{X: labSize - 6}}
		if edge.hold(b.s, b.land, true); edge.ready {
			b.t.Error("an arena is ready with chunks that are not loaded")
		}
		edge.hold(b.s, b.land, false)

		b.s.env.Active, b.s.env.Hold = nil, nil
		if a.hold(b.s, b.land, true); !a.ready {
			b.t.Error("a server that runs everything has no arena")
		}
		a.hold(b.s, b.land, false)
	})
}
