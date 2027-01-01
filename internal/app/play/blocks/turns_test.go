package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestTurnOrderDuringWakeAndRemoval(t *testing.T) {
	s := newScene(t)
	at := func(i int) pos { return p3(int32(i%16), 1, int32(i/16)) }
	for i := range 132 {
		s.put(at(i), "furnace")
	}
	s.run(1)
	var order []int
	s.l.kind(s.l.get(at(0))).run = func(l *level, p pos, _ state, _ blockEntity) {
		i := int(p.X + 16*p.Z)
		order = append(order, i)
		switch {
		case i == 2 && l.world.Time == 2:
			l.wakeAt(at(130))
			l.wakeAt(at(64))
			l.wakeAt(at(63))
			l.wakeAt(at(0)) // already past
		case i == 63 && l.world.Time == 2:
			l.wakeAt(at(2)) // must not get a second turn
			s.put(at(64), "air")
			s.put(at(132), "furnace") // joins the end of this turn
		}
		l.waitForChange()
	}
	s.l.wakeAt(at(2))
	s.run(1)
	// 62 and 126 are due for their periodic checks.
	if want := []int{2, 62, 63, 126, 130, 132}; !slices.Equal(order, want) {
		t.Fatalf("first tick: %v, want %v", order, want)
	}
	order = nil
	s.run(1)
	// 63 changed the world while at work and has to check again.
	if want := []int{0, 2, 61, 63, 125}; !slices.Equal(order, want) {
		t.Fatalf("second tick: %v, want %v", order, want)
	}
}

func TestParkedHopperSeesArrivalDuringTurn(t *testing.T) {
	for _, moves := range []bool{false, true} {
		s := newScene(t)
		first, hopper := p3(-1, 1, 0), p3(15, 15, -1)
		s.put(first, "furnace")
		s.put(hopper, "hopper")
		spawn := func(at geom.Vec3) being {
			return s.crowd.Spawn(nil, s.data.ID("minecraft:entity_type", "minecraft:item"), at, geom.Vec3{}, &lying{s.item("stone", 1)})
		}
		var visitor being
		if moves {
			visitor = spawn(geom.Vec3{X: -10, Y: 4, Z: -1})
		}
		s.run(2)
		if k := s.l.tickers[s.l.entity(hopper)]; k.bucket == 0 || k.views == 0 {
			t.Fatal("the hopper should be on the wheel")
		}
		s.l.kind(s.l.get(first)).run = func(l *level, _ pos, _ state, _ blockEntity) {
			here := geom.Vec3{X: 15.5, Y: 16, Z: -0.5}
			if moves {
				visitor.Body.Pos = here
				l.Ents.Moved(visitor)
			} else {
				spawn(here)
			}
		}
		s.l.wakeAt(first)
		s.run(1)
		if s.count(hopper) != 1 {
			t.Fatalf("moves %v: the hopper missed an item arriving before its turn", moves)
		}
	}
}

func TestTickerCacheDetachedImmediately(t *testing.T) {
	s := newScene(t)
	p := p3(-1, -13, -1)
	for i := range 256 {
		s.put(p, "hopper")
		s.run(1)
		e := s.l.entity(p)
		k := s.l.tickers[e]
		if k == nil || k.column.StateAt(int(k.section), int(k.cell)) != s.l.get(p) || k.bucket == 0 {
			t.Fatal("incorrect cached column or section")
		}
		c := k.column
		switch i % 3 {
		case 0:
			s.l.world.Remove(c.Pos)
			if err := s.l.world.Add(s.l.Dim.NewColumn(c.Pos)); err != nil {
				t.Fatal(err)
			}
		case 1:
			c.PutEntity(&world.BlockEntity{Type: e.Type, Pos: p})
			s.put(p, "air")
		case 2:
			s.put(p, "air")
		}
		if !k.gone || k.column != nil || k.bucket != 0 || len(s.l.tickers) != 0 || len(s.l.sleepers.at) != 0 || len(s.l.turns.visits.sections) != 0 {
			t.Fatalf("round %d: the old hopper is still registered", i)
		}
	}
	if len(s.l.turns.order) > 68 {
		t.Fatal("removed tickers accumulated")
	}
}
