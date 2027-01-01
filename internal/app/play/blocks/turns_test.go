package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestHopperCountdownAtItsTurn(t *testing.T) {
	active := true
	s := newScene(t, func(e *Env) {
		e.Settings = decided(func(set *Settings) { set.HopperCheck = 8 })
		e.Active = func(*tick.Level, geom.ChunkPos) bool { return active }
	})
	first, a, b, last := p3(0, 1, 0), p3(2, 1, 0), p3(4, 1, 0), p3(6, 1, 0)
	s.put(first, "furnace")
	s.put(a, "hopper")
	s.put(b, "hopper")
	s.put(last, "furnace")
	s.run(3)
	check := func(p pos, want int32) {
		t.Helper()
		if n, ok := s.b.EntityData(s.l.Level, p).Int32("TransferCooldown"); !ok || n != want {
			t.Fatalf("at time %d, saved %d at %v, want %d", s.l.world.Time, n, p, want)
		}
	}
	check(a, 6)
	if len(s.l.turns.cooling) != 1 || s.l.tickers[s.l.entity(a)].bucket == 0 {
		t.Fatal("idle hoppers do not share the chunk clock")
	}
	active = false
	s.run(7)
	s.l.world.Time += 64 // neither resting nor a time jump advances the cooldown
	s.run(1)
	check(b, 6)
	active = true
	var seen []pos
	s.l.kind(s.l.get(first)).run = func(l *level, p pos, _ state, _ blockEntity) {
		seen = append(seen, p)
		if p == first {
			check(a, 6)
			check(b, 6)
			l.wakeAt(a)
		} else {
			check(a, 5)
			check(b, 5)
			l.wakeAt(b)
		}
	}
	s.l.wakeAt(first)
	s.l.wakeAt(last)
	s.run(1)
	if !slices.Equal(seen, []pos{first, last}) {
		t.Fatal("missing observations")
	}
	for _, p := range []pos{a, b} {
		check(p, 5)
		d := s.l.entity(p).Data.(*Storage)
		if d.sleeping != nil || d.ticked != s.l.world.Time {
			t.Fatalf("lost hopper turn at %v", p)
		}
	}
}

func TestHopperClockReleasedOnUnload(t *testing.T) {
	s := newScene(t, func(e *Env) {
		e.Settings = decided(func(set *Settings) { set.HopperCheck = 100 })
	})
	p := p3(-15, 1, -1)
	s.put(p, "hopper")
	s.run(11)
	d := s.l.entity(p).Data.(*Storage)
	if d.sleeping == nil {
		t.Fatal("no clock")
	}
	s.l.world.Remove(p.Chunk())
	if len(s.l.turns.cooling) != 0 || d.sleeping != nil || d.cooldown != 90 {
		t.Fatal("unloading did not settle the cooldown or retained a column")
	}
}

func TestHopperCountdownReplaced(t *testing.T) {
	s := newScene(t, func(e *Env) {
		e.Settings = decided(func(set *Settings) { set.HopperCheck = 8 })
	})
	p := p3(3, 1, 3)
	s.put(p, "hopper")
	s.run(4)
	if !s.b.SetEntityData(s.l.Level, p, nbt.NewCompound().Put("TransferCooldown", int32(4))) {
		t.Fatal("could not replace the data of the hopper")
	}
	if n, _ := s.b.EntityData(s.l.Level, p).Int32("TransferCooldown"); n != 4 {
		t.Fatalf("got %d after replacing the cooldown", n)
	}
	s.run(1)
	if n, _ := s.b.EntityData(s.l.Level, p).Int32("TransferCooldown"); n != 3 {
		t.Fatalf("got %d after one turn", n)
	}
}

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

func TestTickerReplacementWaitsForTheOldTurn(t *testing.T) {
	s := newScene(t)
	p := p3(2, 1, 2)
	s.put(p, "furnace")
	first := s.l.tickers[s.l.entity(p)]
	calls := 0
	s.l.kind(s.l.get(p)).run = func(l *level, p pos, _ state, e blockEntity) {
		calls++
		if calls == 1 {
			s.put(p, "air")
			s.put(p, "furnace")
			if !first.gone || first.entity != nil || first.column != nil || l.tickers[l.entity(p)] == first {
				t.Fatal("a replacement acquired its predecessor's turn during a callback")
			}
		}
		l.waitForChange()
	}
	s.run(1)
	second := s.l.tickers[s.l.entity(p)]
	if calls != 2 || second == nil || !second.asleep {
		t.Fatal("the replacement did not get its own turn")
	}
	q := p3(4, 1, 2)
	s.put(q, "hopper")
	if k := s.l.tickers[s.l.entity(q)]; k != first || k.gone || k.asleep || k.at != q || k.column == nil {
		t.Fatal("the old ticker was not available for a fresh registration after the turn")
	}
}

func TestMovingPistonPlaceholders(t *testing.T) {
	for _, x := range []struct {
		how  change
		hot  Frequent
		want int
	}{
		{rigid | moved | sealed, 0, 0},
		{rigid | unplaced, 0, 0},
		{rigid | moved | sealed, Noises, 1},
		{moved | sealed, 0, 1},
		{rigid | notify, 0, 1},
	} {
		s := newScene(t)
		p := p3(1, 1, 1)
		st := s.state("moving_piston[facing=east]")
		k := s.l.kind(st)
		makeData, calls := k.entity, 0
		k.entity = func(l *level, p pos, st state) entityData {
			calls++
			return makeData(l, p, st)
		}
		s.b.hot = x.hot
		m := &movingData{state: s.state("stone"), facing: geom.East, extending: true}
		s.l.putMoving(p, st, m, x.how)
		if calls != x.want || s.l.movingAt(p) != m || len(s.l.tickers) != 1 {
			t.Fatalf("how %d, listeners %d: got %d placeholders and %d tickers", x.how, x.hot, calls, len(s.l.tickers))
		}
		s.run(3)
		s.expect(p, "stone")
	}
}
