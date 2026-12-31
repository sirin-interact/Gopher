package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestShuffledIsPerm(t *testing.T) {
	a, b := dice(7), dice(7)
	var list [27]int
	for range 1000 {
		n := a.IntN(28)
		if b.IntN(28) != n {
			t.Fatal("the dice differ")
		}
		if got, want := shuffled(a, list[:n]), b.Perm(n); !slices.Equal(got, want) {
			t.Fatalf("%d numbers come as %v, want %v", n, got, want)
		}
	}
	if a.Uint64() != b.Uint64() {
		t.Error("other random numbers follow")
	}
	if n := testing.AllocsPerRun(100, func() {
		var list [27]int
		shuffled(a, list[:])
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestChargesGather(t *testing.T) {
	r, together := dice(3), 0
	for range 2000 {
		var all []charge
		for range r.IntN(mostCharges + 1) {
			all = append(all, charge{at: p3(r.Int32N(3), r.Int32N(2), 0), points: 1 + r.Int32N(mostCharge*3/4), wait: r.Int32N(2)})
		}
		// The last one at every place, looked up by the place.
		var got, want []charge
		places := map[pos]int{}
		for _, c := range all {
			got = gather(got, c)
			if i, ok := places[c.at]; ok && want[i].points+c.points <= mostCharge {
				want[i].points += c.points
				together++
				continue
			}
			places[c.at] = len(want)
			want = append(want, c)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%v becomes %v, want %v", all, got, want)
		}
	}
	if together < 1000 {
		t.Errorf("only %d charges came together", together)
	}
}

// Most of what a sensor hears is nothing for it, such as steps while it is at work.
func TestUnheardVibrationsCostNoMemory(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		at := p3(0, 1, 0)
		s.put(at, "sculk_sensor[sculk_sensor_phase=active]")
		cow := s.crowd.add("cow", geom.Vec3{X: 3.5, Y: 1, Z: 0.5})
		ears := s.l.ears[at.Chunk()]
		if len(ears) != 1 {
			t.Fatalf("%d sensors listen", len(ears))
		}
		what := s.b.noises[noise.Step]
		if n := testing.AllocsPerRun(100, func() { s.l.listen(ears[0], what, 1, cow.Body.Pos, cow, 0) }); n != 0 {
			t.Errorf("%v allocations", n)
		}
	})
}

// watchedSky counts the looks at the weather.
type watchedSky struct {
	Sky
	looks int
}

func (x *watchedSky) Raining(l *tick.Level) bool { x.looks++; return x.Sky.Raining(l) }

func TestHivesLookOutWhenABeeWantsToLeave(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		x := &watchedSky{Sky: s.b.env.Sky}
		s.b.env.Sky = x
		s.enter(at, false, 20)
		s.enter(at, false, 20)
		e := s.l.entity(at)
		for range 21 {
			runHive(s.l, at, s.l.get(at), e)
		}
		if x.looks != 0 || len(s.crowd.flown) != 0 {
			t.Errorf("%d looks while the bees rest, and %d leave", x.looks, len(s.crowd.flown))
		}
		runHive(s.l, at, s.l.get(at), e)
		if x.looks != 1 || len(s.crowd.flown) != 2 {
			t.Errorf("%d looks when both bees want to leave, and %d do", x.looks, len(s.crowd.flown))
		}
	})
}
