package blocks

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestRestingBlocksWakeOnTheNextTurn(t *testing.T) {
	s := newScene(t).floor()
	oven, firepit, nest := p3(-18, 1, 0), p3(-6, 1, 0), p3(16, 1, 0)
	s.put(oven, "furnace")
	s.put(firepit, "campfire[lit=true]")
	s.put(nest, "bee_nest")
	s.run(2)
	if len(s.l.tickers) != 3 {
		t.Fatal("missing ticker")
	}
	for _, k := range s.l.tickers {
		if !k.asleep {
			t.Fatalf("%s did not sleep", s.name(k.at))
		}
	}
	s.stock(oven, 0, "stone", 1)
	p := s.player()
	p.stand(-5.5, 1, -1.5, 0, 0)
	p.hold("apple", 1)
	p.click(firepit, geom.North)
	if !s.b.EnterHive(s.l.Level, nest, nbt.NewCompound().Put("id", "minecraft:bee"), 100) {
		t.Fatal("bee turned away")
	}
	for _, k := range s.l.tickers {
		if k.asleep {
			t.Errorf("%s slept through its change", s.name(k.at))
		}
	}
	s.run(1)
	if done := s.l.entity(firepit).Data.(*grill).done[0]; done != 1 {
		t.Errorf("the campfire cooked for %d ticks", done)
	}
	inside := beesIn(s.l.entity(nest))[0].(*nbt.Compound)
	if elapsed, _ := inside.Int32("ticks_in_hive"); elapsed != 1 {
		t.Errorf("the bee has been inside for %d ticks", elapsed)
	}
	s.run(8)
	if s.crowd.popped != 0 || s.l.storageAt(oven).Inventory.Get(2).Count != 0 {
		t.Fatal("finished before the tenth tick")
	}
	s.run(1)
	if s.crowd.popped != 1 || s.l.storageAt(oven).Inventory.Get(2).Count != 1 {
		t.Fatal("missed the tenth tick")
	}
	s.run(1)
	if !s.l.tickers[0].asleep || !s.l.tickers[1].asleep || s.l.tickers[2].asleep {
		t.Fatal("only the occupied nest should still be ticking")
	}
	(&yard{scene: s}).checkBeds()
}

// Always waking one copy also checks the order of the random calls and
// the phases of scheduled work when the time is changed.
func TestRestingBlocksMatchEveryTurn(t *testing.T) {
	a, b := newScene(t).floor(), newScene(t).floor()
	var places []pos
	for i, name := range []string{"beacon", "conduit", "bee_nest", "campfire", "furnace", "spawner", "daylight_detector", "vault"} {
		p := p3(int32(i)*8-31, 1, -17)
		for _, s := range []*scene{a, b} {
			s.put(p, name)
		}
		places = append(places, p)
	}
	sleeping := map[pos]bool{}
	for turn := range 241 {
		for _, s := range []*scene{a, b} {
			switch turn {
			case 3:
				s.stock(places[4], 0, "stone", 3)
			case 9:
				s.b.EnterHive(s.l.Level, places[2], nbt.NewCompound().Put("id", "minecraft:bee"), 1000)
			case 19, 123:
				if !s.b.SetEntityData(s.l.Level, places[3], s.b.EntityData(s.l.Level, places[3])) {
					t.Fatal("could not replace data")
				}
			case 41:
				s.l.world.Time += 17
			case 50:
				s.put(places[4], "air")
				s.put(places[4], "furnace")
			case 85:
				s.put(places[2], "bee_nest[facing=east]")
			case 139:
				s.stock(places[4], 0, "stone", 1)
			}
		}
		b.l.wakeAll()
		a.run(1)
		b.run(1)
		if a.b.rand.Uint64() != b.b.rand.Uint64() {
			t.Fatalf("turn %d: random calls differ", turn)
		}
		for _, k := range a.l.tickers {
			sleeping[k.at] = sleeping[k.at] || k.asleep
		}
		for _, p := range places {
			x, y := a.b.EntityData(a.l.Level, p), b.b.EntityData(b.l.Level, p)
			if a.l.get(p) != b.l.get(p) || !nbt.Equal(x, y) {
				t.Fatalf("turn %d at %v: %s %v vs %s %v", turn, p, a.text(p), x, b.text(p), y)
			}
		}
	}
	for _, p := range places {
		if !sleeping[p] {
			t.Errorf("%s never rested", a.name(p))
		}
	}
	(&yard{scene: a}).checkBeds()
}

func TestBlockEntityReplacedDuringItsTurn(t *testing.T) {
	for _, unload := range []bool{false, true} {
		s := newScene(t).floor()
		p := p3(-1, 1, -16)
		s.put(p, "furnace")
		s.run(2)
		s.stock(p, 0, "stone", 1)
		k := s.l.kind(s.l.get(p))
		k.run = func(l *level, p pos, _ state, e *world.BlockEntity) {
			if unload {
				l.world.Remove(p.Chunk())
				return
			}
			l.world.Column(p.Chunk()).PutEntity(&world.BlockEntity{Type: e.Type, Pos: p})
		}
		s.b.runBlockEntities(nil)
		if len(s.l.tickers) != 0 || len(s.l.sleepers.at) != 0 {
			t.Fatalf("unload %v: the old ticker or its watchers survived", unload)
		}
		(&yard{scene: s}).checkBeds()
	}
}

func TestTickerOrderOnWakeAndAppend(t *testing.T) {
	s := newScene(t).floor()
	spot := func(i int) pos { return p3(int32(i%16)*2-16, 1, int32(i/16)*2-16) }
	for i := range 128 {
		s.put(spot(i), "furnace")
	}
	s.run(1)
	var ran []pos
	s.l.kind(s.l.get(spot(0))).run = func(l *level, p pos, _ state, _ blockEntity) {
		ran = append(ran, p)
		switch p {
		case spot(5):
			if len(l.tickers) != 128 {
				break
			}
			l.wakeAt(spot(19))
			l.wakeAt(spot(91))
			s.put(spot(128), "furnace")
		case spot(91):
			l.wakeAt(spot(4))
			l.wakeAt(spot(19))
		}
		l.waitForChange()
	}
	s.l.wakeAt(spot(5))
	s.run(1)
	// The compulsory checks are slots 62 and 126 at game time 2.
	if want := []pos{spot(5), spot(19), spot(62), spot(91), spot(126), spot(128)}; !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
	ran = nil
	s.run(1)
	// 5 changed the world, so it did not go back to sleep.
	if want := []pos{spot(4), spot(5), spot(19), spot(61), spot(125)}; !slices.Equal(ran, want) {
		t.Fatalf("next tick ran %v, want %v", ran, want)
	}
}

func TestUnsupportedFireStopsAfterRemoval(t *testing.T) {
	a, b := newScene(t), newScene(t)
	p := p3(-16, 2, 15)
	a.raw(p, "fire")
	b.raw(p, "fire")
	tickFire(a.l, p, a.l.get(p))
	b.l.fireDelay()
	b.l.remove(p, notify)
	a.expect(p, "air")
	if a.b.rand.Uint64() != b.b.rand.Uint64() {
		t.Fatal("removed fire still tried to grow older")
	}
}

func TestFertilityOfNeighbours(t *testing.T) {
	s := newScene(t)
	r := rand.New(rand.NewPCG(77, 21))
	for _, p := range []pos{p3(2, 1, 4), p3(-16, 1, 15), p3(15, 1, -16), p3(0, 1, 0)} {
		for range 80 {
			fertile := float32(1)
			var row, column, diagonal bool
			for x := int32(-1); x <= 1; x++ {
				for z := int32(-1); z <= 1; z++ {
					soil := r.IntN(3)
					s.raw(block.Add(p, x, -1, z), []string{"stone", "farmland[moisture=0]", "farmland[moisture=7]"}[soil])
					worth := []float32{0, 1, 3}[soil]
					if x == 0 && z == 0 {
						fertile += worth
						continue
					}
					fertile += worth / 4
					same := r.IntN(4) == 0
					if same {
						s.raw(block.Add(p, x, 0, z), "wheat[age=3]")
						row = row || x == 0
						column = column || z == 0
						diagonal = diagonal || x != 0 && z != 0
					} else {
						s.raw(block.Add(p, x, 0, z), "air")
					}
				}
			}
			if row && column || diagonal {
				fertile /= 2
			}
			if got := s.l.fertility(p, s.state("wheat")); got != fertile {
				t.Fatalf("%v: got %g, want %g", p, got, fertile)
			}
		}
	}
}

func TestSoilAfterTagChange(t *testing.T) {
	d := blocktest.New()
	s := sceneOf(t, d, "minecraft:overworld").floor()
	p := p3(1, 1, 1)
	wheat := s.state("wheat")
	if got := s.l.fertility(p, wheat); got != 1 {
		t.Fatalf("before: %g", got)
	}
	tags := maps.Clone(d.AllTags())
	blocks := d.Tags["minecraft:block"] // as if the version had these tags
	stone := d.ID("minecraft:block", "minecraft:stone")
	blocks["minecraft:grows_crops"] = []registry.ID{stone}
	blocks["minecraft:prevents_nearby_leaf_decay"] = []registry.ID{stone}
	blocks["minecraft:washed_away_by_fluids"] = []registry.ID{stone}
	if s.l.fromLog(s.state("stone")) != farFromLog || !s.b.rates[s.state("stone")].dam {
		t.Fatal("expected stone to stop water but not leaf decay")
	}
	tags["minecraft:block"] = blocks
	d.Renew(&registry.Fresh{Tags: tags, File: d.Files, List: d.Dir})
	s.b.Renew()
	if got := s.l.fertility(p, wheat); got != 4 {
		t.Fatalf("after: %g", got)
	}
	if s.l.fromLog(s.state("stone")) != 0 || s.b.rates[s.state("stone")].dam {
		t.Fatal("did not refresh leaf or fluid checks")
	}
}

func TestFireOddsOfEveryState(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		for i, r := range s.b.rates {
			v := state(i)
			info := d.BlockOf(v)
			ignite, burn := info.IgniteOdds, info.BurnOdds
			if s.b.table.Is(v, block.Waterlogged) {
				ignite, burn = 0, 0
			}
			if r.ignite != ignite || r.burn != burn || r.air != s.b.table.Any(v, registry.Air) {
				t.Fatalf("wrong rates at state %d", i)
			}
		}
	})
}
