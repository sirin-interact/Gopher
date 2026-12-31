package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestTraderFearsFromAfar has from how far away a trader runs from somebody.
func TestTraderFearsFromAfar(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("wandering_trader", 0.5, 64, 0.5)
	b.pass(3)
	shuns := &m.kind.goals[slices.IndexFunc(m.kind.goals, func(g goal) bool { return g.name == "avoid_entity" })]
	runs := func() (n int) {
		for range 1000 {
			if m.mind.way, m.mind.at = nil, 0; shuns.begin(b.shoreThought(e)) {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		foe       string
		aside, up float64
		want      bool
	}{
		{"husk", 7.9, 0, true}, {"husk", 8.2, 0, false}, {"zoglin", 9.9, 0, true}, {"zoglin", 10.2, 0, false}, {"evoker", 11.9, 0, true}, {"evoker", 12.2, 0, false},
		{"pillager", 14.9, 0, true}, {"pillager", 15.2, 0, false}, {"ravager", 3, 0, false}, {"husk", 3, 2.9, true}, {"husk", 3, 6, false},
	} {
		o, x := b.put(c.foe, 0.5+c.aside, 64+c.up, 0.5)
		x.Still = true
		n := runs()
		if equal(t, c.foe, n > 0, c.want); c.want && (n < 200 || n > 450) { // of the official server it was 30 %
			t.Errorf("%s: %d of 1000 looks find a way out", c.foe, n)
		}
		b.exit(o, entity.Discarded)
	}
}

func TestTraderLlamasAndFrostbites(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	llama, _ := b.put("trader_llama", 0.5, 64, 0.5)
	frostbite, x := b.put("frostbite", 6.5, 64, 0.5)
	x.Still = true
	b.until("it aims", 400, func() bool { return TargetOf(llama) == frostbite.ID })
}

// TestTraderSeeksItsWayHome has a home that is far beyond the pen of a trader: it does not stand still at the fence.
func TestTraderSeeksItsWayHome(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-24, 40, -24, 24, 62, 24, "stone")
	b.place(-3, 64, -3, 3, 66, 3, "stone")
	b.place(-2, 64, -2, 2, 66, 2, "air")
	e, m := b.put("wandering_trader", 0.5, 64, 0.5)
	m.Nature.(*Trader).Home, m.Nature.(*Trader).reach = geom.BlockPos{X: 200, Y: 64}, 16
	moves := 0
	for range 1200 {
		at := e.Body.Pos
		b.pass(1)
		moves += int(switched(e.Body.Pos != at))
	}
	if moves < 300 {
		t.Errorf("it moves in %d of 1200 ticks", moves)
	}
	b.exit(e, entity.Discarded)
	b.place(-3, 64, -3, 3, 66, 3, "air")
	const many = 800
	left := 0
	for range many {
		e, m := b.put("wandering_trader", 0.5, 64, 0.5)
		m.Nature.(*Trader).Home, m.Nature.(*Trader).reach = geom.BlockPos{X: 200, Y: 64}, 16
		b.pass(4) // it looks once
		left += int(switched(len(m.mind.way) > 0))
		b.exit(e, entity.Discarded)
	}
	if left < many*0.4 || left > many*0.6 {
		t.Errorf("%d of %d looks find a place, want about half", left, many)
	}
}

// TestTraderHomesInParts writes the place and the radius in two commands.
func TestTraderHomesInParts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, _ := b.put("wandering_trader", 0.5, 64, 0.5)
	sets := func(field string, to any) {
		if err := b.Rewrite(e, b.Save(e).Put(field, to)); err != nil {
			t.Fatal(err)
		}
	}
	kept := func(field string) string {
		x, _ := b.Save(e).Get(field)
		return nbt.Format(x)
	}
	sets("home_radius", int32(16))
	equal(t, "radius", kept("home_radius"), "16")
	equal(t, "place", kept("home_pos"), "[I;0,0,0]")
	sets("home_pos", []int32{5, 64, 5})
	equal(t, "radius", kept("home_radius"), "16")
	equal(t, "place", kept("home_pos"), "[I;5,64,5]")
}
