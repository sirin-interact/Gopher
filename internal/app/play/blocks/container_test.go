package blocks

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (s *scene) item(name string, count int32) item.Stack {
	return item.Stack{Item: s.data.ID("minecraft:item", key.MC(name)), Count: count}
}

func (s *scene) stock(p pos, slot int, name string, count int32) {
	s.t.Helper()
	d := s.l.storageAt(p)
	if d == nil {
		s.t.Fatalf("%s at %v holds nothing", s.text(p), p)
	}
	d.Inventory.Set(slot, s.item(name, count))
}

func (s *scene) count(p pos) (n int32) {
	if d := s.l.storageAt(p); d != nil {
		for i := range d.Inventory.Len() {
			n += d.Inventory.Get(i).Count
		}
	}
	return n
}

func TestDoubleChest(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(0.5, 1, 0.5, south, 40)
	p.hold("chest", 5)
	p.click(p3(2, 0, 3), geom.Up)
	p.click(p3(3, 0, 3), geom.Up)
	s.expect(p3(2, 1, 3), "chest[facing=north,type=left]")
	s.expect(p3(3, 1, 3), "chest[facing=north,type=right]")
	p.hands[0] = item.Stack{}
	p.click(p3(3, 1, 3), geom.North)
	if len(p.windows) != 1 || p.windows[0].Entities[0].Pos != p3(3, 1, 3) || p.windows[0].Entities[1].Pos != p3(2, 1, 3) {
		t.Fatalf("windows %+v", p.windows)
	}
	s.b.Opened(s.l.Level, p3(3, 1, 3))
	s.run(1)
	if n := len(s.news.events); n != 2 || s.news.events[0].B != 1 {
		t.Errorf("events %+v", s.news.events)
	}
	s.b.Closed(s.l.Level, p3(3, 1, 3))
	s.stock(p3(3, 1, 3), 5, "stone", 64)
	s.put(p3(2, 2, 3), "stone")
	p.click(p3(3, 1, 3), geom.North)
	if len(p.windows) != 1 {
		t.Error("a chest below a block opens")
	}
	s.b.breakBy(p, p3(3, 1, 3))
	s.expect(p3(2, 1, 3), "chest[type=single]")
	if s.crowd.dropped["stone"] != 64 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
}

// TestMixedCopperChests puts a chest of copper beside one that is older or newer, or has wax.
func TestMixedCopperChests(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:copper_chest") == registry.None {
			t.Skip("no copper chests")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p := s.player()
		p.stand(0.5, 1, -2.5, 0, 0)
		for _, c := range [...]struct{ there, placed, want string }{
			{"exposed_copper_chest", "oxidized_copper_chest", "exposed_copper_chest"},
			{"waxed_weathered_copper_chest", "exposed_copper_chest", "exposed_copper_chest"},
			{"waxed_weathered_copper_chest", "waxed_copper_chest", "waxed_copper_chest"},
		} {
			s.put(p3(1, 1, 0), c.there+"[facing=north]")
			p.hold(c.placed, 1)
			p.click(p3(0, 0, 0), geom.Up)
			s.expect(p3(0, 1, 0), c.want+"[facing=north,type=left]")
			s.expect(p3(1, 1, 0), c.want+"[facing=north,type=right]")
			s.put(p3(0, 1, 0), "air")
		}
	})
}

// TestWaxedChestsKeepWhatTheyHold is about both halves: wax on one of them is on the other, too.
func TestWaxedChestsKeepWhatTheyHold(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:copper_chest") == registry.None {
			t.Skip("no copper chests")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		left, right := p3(0, 1, 0), p3(1, 1, 0)
		s.put(left, "exposed_copper_chest[facing=north,type=left]")
		s.put(right, "exposed_copper_chest[facing=north,type=right]")
		s.l.storageAt(left).Inventory.Set(0, s.item("diamond", 1))
		s.l.storageAt(right).Inventory.Set(26, s.item("diamond", 2))
		p := s.player()
		p.stand(0.5, 1, -2.5, 0, 0)
		p.sneaking = true // or the chest opens
		for _, c := range [...]struct{ tool, want string }{{"honeycomb", "waxed_exposed_copper_chest"}, {"iron_axe", "exposed_copper_chest"}, {"iron_axe", "copper_chest"}} {
			p.hold(c.tool, 1)
			p.click(left, geom.North)
			s.expect(left, c.want+"[facing=north,type=left]")
			s.expect(right, c.want+"[facing=north,type=right]")
			if a, b := s.l.storageAt(left).Inventory.Get(0), s.l.storageAt(right).Inventory.Get(26); !item.Equal(a, s.item("diamond", 1)) || !item.Equal(b, s.item("diamond", 2)) {
				t.Errorf("after %s the chest holds %v and %v", c.tool, a, b)
			}
		}
	})
}

func TestWaxedStatuesKeepTheirName(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:copper_golem_statue") == registry.None {
			t.Skip("no statues")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 0)
		s.put(at, "copper_golem_statue")
		was := s.l.entity(at)
		if s.l.set(at, s.state("waxed_copper_golem_statue"), notify); was == nil || s.l.entity(at) != was {
			t.Error("the statue has forgotten everything")
		}
	})
}

func TestComparatorMeasuresContent(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "chest[facing=north]")
	s.put(p3(1, 1, 0), "comparator[facing=west]")
	s.put(p3(2, 1, 0), "redstone_wire")
	for _, c := range []struct {
		slots int
		count int32
		want  string
	}{{0, 0, "0"}, {1, 1, "1"}, {1, 64, "1"}, {2, 64, "2"}, {14, 64, "8"}, {27, 64, "15"}} {
		for i := range 27 {
			if i < c.slots {
				s.stock(at, i, "stone", c.count)
			} else {
				s.stock(at, i, "stone", 0)
			}
		}
		s.run(2)
		s.expect(p3(2, 1, 0), "redstone_wire[power="+c.want+"]")
	}
}

func TestHopperLine(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 3, 0), "chest")
	s.put(p3(0, 2, 0), "hopper[facing=east]")
	s.put(p3(1, 2, 0), "hopper[facing=east]")
	s.put(p3(2, 2, 0), "hopper[facing=down]")
	s.put(p3(2, 1, 0), "chest")
	s.stock(p3(0, 3, 0), 0, "stone", 20)
	first := s.until(200, "one item at the end", func() bool { return s.count(p3(2, 1, 0)) == 1 })
	second := s.until(200, "the next one", func() bool { return s.count(p3(2, 1, 0)) == 2 })
	if first > 40 || second != 8 {
		t.Errorf("the first item takes %d ticks, the next one comes after %d", first, second)
	}
	s.until(400, "everything at the end", func() bool { return s.count(p3(2, 1, 0)) == 20 })
	s.run(50)
	if n := s.count(p3(0, 2, 0)) + s.count(p3(1, 2, 0)) + s.count(p3(2, 2, 0)) + s.count(p3(0, 3, 0)); n != 0 {
		t.Errorf("%d items are on their way", n)
	}
	s.stock(p3(0, 3, 0), 0, "stone", 5)
	s.put(p3(0, 2, 1), "redstone_block")
	s.expect(p3(0, 2, 0), "hopper[enabled=false]")
	s.run(100)
	if n := s.count(p3(0, 3, 0)); n != 5 {
		t.Errorf("a hopper with power left %d items, want 5", n)
	}
}

func TestHopperWaitsForRoom(t *testing.T) {
	for _, waits := range []bool{true, false} {
		s := newScene(t).floor()
		s.l.settings.HopperWaits = waits
		s.put(p3(0, 1, 0), "dropper")
		for i := range 9 {
			s.stock(p3(0, 1, 0), i, "stone", 64)
		}
		s.put(p3(0, 2, 0), "hopper[facing=down]")
		s.stock(p3(0, 2, 0), 0, "stone", 5)
		longest := 0
		for range 8 {
			s.run(1)
			s.stock(p3(0, 1, 0), 0, "stone", 63)
			longest = max(longest, s.until(20, "one more", func() bool { return s.count(p3(0, 2, 0)) == 4 }))
			s.stock(p3(0, 2, 0), 0, "stone", 5)
			s.run(9) // the pause after moving ends
		}
		if slow := longest > 2; slow != waits {
			t.Errorf("waits %v: it took %d ticks until the hopper saw the room", waits, longest)
		}
	}
}

func TestHopperCollectsAndFeedsFurnace(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 3, 0), "hopper[facing=down]")
	s.put(p3(0, 2, 0), "furnace")
	s.put(p3(0, 1, 0), "hopper[facing=east]")
	s.put(p3(1, 1, 0), "barrel")
	e := s.crowd.Spawn(nil, s.data.ID("minecraft:entity_type", "minecraft:item"), geom.Vec3{X: 0.5, Y: 4, Z: 0.5}, geom.Vec3{}, &lying{s.item("cobblestone", 3)})
	s.run(10)
	if e.Removed == 0 {
		t.Fatal("the item still lies there")
	}
	s.expect(p3(0, 2, 0), "furnace[lit=true]")
	s.until(400, "three bars in the barrel", func() bool { return s.count(p3(1, 1, 0)) == 3 })
	s.expect(p3(0, 2, 0), "furnace[lit=false]")
}

func TestFurnaceLitByABuilder(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 2, 0)
	s.put(at, "furnace[lit=true]")
	s.run(20)
	s.expect(at, "furnace[lit=true]")
	s.stock(at, 0, "cobblestone", 1)
	s.run(30)
	s.expect(at, "furnace[lit=false]")
}

func TestHoppersNeitherLoseNorMakeItems(t *testing.T) {
	r := dice(5)
	for round := range 30 {
		s := newScene(t).floor()
		var places []pos
		for x := int32(0); x < 4; x++ {
			for y := int32(1); y < 5; y++ {
				p := p3(x, y, 0)
				places = append(places, p)
				if r.IntN(3) == 0 {
					s.put(p, "chest")
				} else {
					s.put(p, "hopper[facing="+[]string{"down", "east", "west", "north", "south"}[r.IntN(5)]+"]")
				}
			}
		}
		total := int32(0)
		for _, p := range places {
			n := r.Int32N(100)
			if n > 64 {
				n = 0
			}
			s.stock(p, r.IntN(5), []string{"stone", "dirt"}[r.IntN(2)], n)
			total += n
		}
		s.run(600)
		now := int32(0)
		for _, p := range places {
			now += s.count(p)
		}
		if now != total {
			t.Fatalf("round %d: %d items became %d", round, total, now)
		}
	}
}

func TestDispenser(t *testing.T) {
	s := newScene(t).floor()
	at, front := p3(0, 1, 0), p3(1, 1, 0)
	fire := func(name string, count int32) {
		t.Helper()
		s.put(at, "dispenser[facing=east]")
		s.stock(at, 0, name, count)
		s.put(p3(-1, 1, 0), "redstone_block")
		s.run(3)
		if s.l.storageAt(at).Inventory.Get(0).Count != count {
			t.Error("the dispenser works at once")
		}
		s.run(1)
		s.put(p3(-1, 1, 0), "air")
		s.expect(at, "dispenser[triggered=false]")
	}
	fire("stone", 2)
	if s.crowd.dropped["stone"] != 1 || s.count(at) != 1 {
		t.Errorf("dropped %v, %d left", s.crowd.dropped, s.count(at))
	}
	fire("water_bucket", 1)
	s.expect(front, "water[level=0]")
	if got := s.l.storageAt(at).Inventory.Get(0); got != s.item("bucket", 1) {
		t.Errorf("left is %v", got)
	}
	fire("bucket", 1)
	s.expect(front, "air")
	if got := s.l.storageAt(at).Inventory.Get(0); got != s.item("water_bucket", 1) {
		t.Errorf("left is %v", got)
	}
	s.put(front, "water")
	fire("bucket", 3)
	if v := s.l.storageAt(at).Inventory; v.Get(0) != s.item("bucket", 2) || v.Get(1) != s.item("water_bucket", 1) || s.crowd.dropped["water_bucket"] != 0 {
		t.Errorf("three buckets became %v and %v, dropped %v", v.Get(0), v.Get(1), s.crowd.dropped)
	}
	s.stock(at, 1, "stone", 0)
	fire("flint_and_steel", 1)
	s.expect(front, "fire")
	s.put(front, "air")
	fire("tnt", 1)
	if len(s.l.bodies) != 1 {
		t.Error("no TNT")
	}
	fire("fire_charge", 4)
	if s.crowd.shots != 1 || s.count(at) != 3 {
		t.Errorf("%d shots, %d left", s.crowd.shots, s.count(at))
	}
}

// Since 26.4 the filling is heard at the mouth of the dispenser instead of its click. Before, nobody hears it, not even out of a hive.
func TestDispenserFillsBottles(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			blocktest.Register(d, "sound_event", "item.bottle.fill")
			d.Dispense[d.ID("minecraft:item", "minecraft:glass_bottle")].Kinds = []string{"fill_bottle", "drop_item"}
			d.LevelEvents = map[string]registry.LevelEvent{"SOUND_DISPENSER_DISPENSE": {Number: 1}, "PARTICLES_SHOOT_SMOKE": {Number: 2}}
		}
		fill, quiet := d.ID("minecraft:sound_event", "minecraft:item.bottle.fill"), d.Version.Data <= 5023
		for _, c := range []struct {
			way, front string
			to         pos
			filled     bool
			mouth      geom.Vec3
		}{
			{"east", "water", p3(1, 1, 0), true, geom.Vec3{X: 1, Y: 1.5, Z: 0.5}},
			{"down", "water", p3(0, 0, 0), true, geom.Vec3{X: 0.5, Y: 1, Z: 0.5}},
			{"east", "beehive[honey_level=5]", p3(1, 1, 0), true, geom.Vec3{X: 1, Y: 1.5, Z: 0.5}},
			{"up", "beehive[honey_level=5]", p3(0, 2, 0), true, geom.Vec3{X: 0.5, Y: 2, Z: 0.5}},
			{"east", "beehive[honey_level=4]", p3(1, 1, 0), false, geom.Vec3{}},
		} {
			if c.front != "water" && d.ID("minecraft:block", "minecraft:beehive") == registry.None {
				continue
			}
			s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
			s.put(at, "dispenser[facing="+c.way+"]")
			s.put(c.to, c.front)
			s.stock(at, 0, "glass_bottle", 1)
			tickDispenser(s.l, at, s.l.get(at))
			if got := s.crowd.dropped["glass_bottle"] == 0; got != c.filled {
				t.Errorf("%s: filled %v", c.front, got)
			}
			heard := c.filled && !quiet
			if got := slices.Contains(s.news.sounds, fill); got != heard {
				t.Errorf("%s: heard %v", c.front, got)
			} else if m := s.l.b.messages.sound; heard && (m.At != c.mouth || m.Source != blockSounds || m.Volume != 1 || m.Pitch != 1) {
				t.Errorf("%s to the %s: %+v", c.front, c.way, m)
			}
			told := func(name string) (n int) {
				for _, e := range s.news.happens {
					if e.Code == d.LevelEvents[name] {
						n++
					}
				}
				return n
			}
			if clicks, smoke := told("SOUND_DISPENSER_DISPENSE"), told("PARTICLES_SHOOT_SMOKE"); clicks != 1 && !heard || clicks != 0 && heard || smoke != 1 {
				t.Errorf("%s: %d clicks and %d times smoke", c.front, clicks, smoke)
			}
		}
	})
}

// The item that is thrown must not be among those that fall out of the broken block.
func TestDispenserBreaksWhileItThrows(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.crowd.hear = func() { s.b.BreakAt(s.l.Level, at, false, nil) }
	for _, kind := range []string{"dispenser", "dropper"} {
		for _, n := range []int32{1, 3} {
			s.put(at, kind)
			s.stock(at, 0, "stone", n)
			s.put(p3(-1, 1, 0), "redstone_block")
			s.run(4)
			s.expect(at, "air")
			if got := s.crowd.dropped["stone"]; got != n {
				t.Errorf("a %s turns %d stones into %d", kind, n, got)
			}
			s.put(p3(-1, 1, 0), "air")
			s.crowd.dropped = nil
		}
	}
}

func TestFullDispenserThrowsWhatIsLeft(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "dispenser[facing=east]")
	for i := range 9 {
		s.stock(at, i, "bucket", 2)
	}
	s.put(p3(1, 1, 0), "water")
	tickDispenser(s.l, at, s.l.get(at))
	if n := s.count(at); n != 17 || s.crowd.dropped["water_bucket"] != 1 {
		t.Errorf("%d buckets are left, dropped %v", n, s.crowd.dropped)
	}
}

func TestDropperFillsChest(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "dropper[facing=east]")
	s.put(p3(1, 1, 0), "chest")
	s.stock(p3(0, 1, 0), 3, "stone", 2)
	for range 3 {
		s.put(p3(0, 2, 0), "redstone_block")
		s.run(4)
		s.put(p3(0, 2, 0), "air")
		s.run(4)
	}
	if s.count(p3(1, 1, 0)) != 2 || len(s.crowd.dropped) != 0 {
		t.Errorf("%d in the chest, dropped %v", s.count(p3(1, 1, 0)), s.crowd.dropped)
	}
}

func TestSavedContainer(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "hopper")
	s.stock(at, 2, "dirt", 7)
	s.l.entity(at).Extra = nbt.NewCompound().Put("CustomName", "Funnel")
	saved := s.b.Saved(s.l.Level, at)
	if name, _ := saved.String("CustomName"); name != "Funnel" {
		t.Errorf("saved as %v", saved)
	}
	other := newScene(t).floor()
	other.raw(at, "hopper")
	c := other.l.world.Column(at.Chunk())
	c.PutEntity(entityOf(other, at, saved))
	other.b.Attach(other.l.Level, c)
	if got := other.l.storageAt(at).Inventory.Get(2); got != s.item("dirt", 7) {
		t.Errorf("loaded %v", got)
	}
	if name, _ := other.b.Saved(other.l.Level, at).String("CustomName"); name != "Funnel" {
		t.Error("the name is lost")
	}
	other.put(p3(0, 0, 0), "chest")
	other.run(8)
	if other.count(p3(0, 0, 0)) == 0 {
		t.Error("a loaded hopper does not work")
	}
	// Loot is laid out when somebody looks.
	other.raw(p3(5, 1, 5), "chest")
	c.PutEntity(entityOf(other, p3(5, 1, 5), nbt.NewCompound().Put("LootTable", "minecraft:chests/simple_dungeon").Put("LootTableSeed", int64(4))))
	other.b.Attach(other.l.Level, c)
	if table, _ := other.b.Saved(other.l.Level, p3(5, 1, 5)).String("LootTable"); table != "minecraft:chests/simple_dungeon" {
		t.Error("the loot table is lost")
	}
	if other.count(p3(5, 1, 5)) != 1 {
		t.Error("no loot")
	}
	if other.b.Saved(other.l.Level, p3(5, 1, 5)).Has("LootTable") || other.l.entity(p3(5, 1, 5)).Extra.Has("LootTable") {
		t.Error("the loot comes twice")
	}
}

func TestComposter(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 1, 2)
	s.put(at, "composter")
	p.hold("wheat_seeds", 64)
	p.click(at, geom.Up)
	s.expect(at, "composter[level=1]")
	for range 60 {
		p.click(at, geom.Up)
	}
	s.expect(at, "composter[level=7]")
	s.run(20)
	s.expect(at, "composter[level=8]")
	s.put(p3(0, 0, 2), "hopper")
	s.run(10)
	s.expect(at, "composter[level=0]")
	if s.count(p3(0, 0, 2)) != 1 {
		t.Error("the hopper got no bone meal")
	}
	s.put(p3(0, 2, 2), "hopper")
	s.stock(p3(0, 2, 2), 0, "wheat_seeds", 1)
	s.run(10)
	s.expect(at, "composter[level=1]")
}

func TestTrappedChest(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "trapped_chest")
	s.put(p3(1, 1, 0), "redstone_wire")
	s.b.Opened(s.l.Level, p3(0, 1, 0))
	s.b.Opened(s.l.Level, p3(0, 1, 0))
	s.expect(p3(1, 1, 0), "redstone_wire[power=2]")
	s.b.Closed(s.l.Level, p3(0, 1, 0))
	s.b.Closed(s.l.Level, p3(0, 1, 0))
	s.expect(p3(1, 1, 0), "redstone_wire[power=0]")
	s.put(p3(5, 1, 5), "barrel")
	s.b.Opened(s.l.Level, p3(5, 1, 5))
	if !s.is(p3(5, 1, 5), block.Open) {
		t.Error("the barrel is shut")
	}
}

// Plugins and commands write what a container has while others hold it. They go on with the same one.
func TestWrittenContentIsWatched(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "chest")
	s.put(p3(1, 1, 0), "comparator[facing=west]")
	s.stock(at, 0, "stone", 64)
	held := s.l.storageAt(at)
	s.b.SetEntityData(s.l.Level, at, s.b.Saved(s.l.Level, at))
	if n := held.Inventory.Get(0).Count; n != 64 || s.count(at) != 64 {
		t.Errorf("%d items for who holds the chest, %d in the world", n, s.count(at))
	}
	held.Inventory.Set(1, s.item("stone", 1))
	if n := s.count(at); n != 65 {
		t.Errorf("%d items in the chest after one more came", n)
	}
	c := s.l.world.Column(at.Chunk())
	c.Dirty = false
	for i := range 27 {
		s.stock(at, i, "stone", 64)
	}
	if !c.Dirty {
		t.Error("the chunk is not saved again")
	}
	s.run(2)
	if n := s.l.comparatorOutput(p3(1, 1, 0)); n != 15 {
		t.Errorf("the comparator reads %d", n)
	}
}

func TestContentOfLostContainers(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.rules["minecraft:block_drops"] = 0
	s.put(at, "chest")
	s.stock(at, 0, "stone", 5)
	d := s.l.storageAt(at)
	s.b.BreakAt(s.l.Level, at, true, nil)
	if n := s.crowd.dropped["stone"]; n != 5 || s.crowd.dropped["chest"] != 0 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
	if n := d.Inventory.Get(0).Count; n != 0 {
		t.Errorf("%d items are in the broken chest too", n)
	}
	// A plugin that sets a block takes care of the content itself.
	s.put(at, "chest")
	s.stock(at, 0, "stone", 5)
	s.b.Set(s.l.Level, at, s.state("dirt"), true)
	s.put(at, "chest")
	s.stock(at, 0, "stone", 5)
	s.b.SetAll(s.l.Level, []Change{{at, s.state("dirt")}}, true)
	if n := s.crowd.dropped["stone"]; n != 5 {
		t.Errorf("%d items dropped, want 5", n)
	}
	s.put(at, "furnace")
	s.stock(at, 0, "cobblestone", 2)
	s.run(25)
	s.b.BreakAt(s.l.Level, at, true, nil)
	if s.crowd.points != 2 {
		t.Errorf("%d points for two bars", s.crowd.points)
	}
}

// thief takes the items out of a hopper or removes blocks while it is asked about the transfer.
type thief struct {
	Quiet
	act func(from, to Place)
}

func (*thief) Wants() Frequent { return Transfers }

func (h *thief) Transferring(from, to Place, _ *item.Stack, _ bool) bool {
	h.act(from, to)
	return true
}

func TestListenerChangesContainersDuringTransfer(t *testing.T) {
	h := &thief{}
	s := newScene(t, func(e *Env) { e.Listener = h }).floor()
	up, down := p3(0, 2, 0), p3(0, 1, 0)
	stolen := int32(0)
	for what, act := range map[string]func(from, to Place){
		"empties the hopper": func(from, _ Place) {
			d := s.l.storageAt(from.Pos)
			stolen += d.Inventory.Get(0).Count
			d.Inventory.Set(0, item.Stack{})
		},
		"breaks the hopper": func(from, _ Place) { s.b.BreakAt(s.l.Level, from.Pos, false, nil) },
		"breaks the chest":  func(_, to Place) { s.b.BreakAt(s.l.Level, to.Pos, false, nil) },
	} {
		h.act = func(Place, Place) {}
		s.put(up, "air")
		s.put(down, "air")
		s.put(down, "chest")
		s.put(up, "hopper[facing=down]")
		s.stock(up, 0, "stone", 3)
		stolen, s.crowd.dropped = 0, nil
		h.act = act
		s.run(1)
		if n := s.count(up) + s.count(down) + stolen + s.crowd.dropped["stone"]; n != 3 {
			t.Errorf("a plugin %s: 3 items became %d", what, n)
		}
	}
}

func TestIdleHoppersDoNotAllocate(t *testing.T) {
	s := newScene(t).floor()
	for x := int32(0); x < 5; x++ {
		s.put(p3(x, 1, 0), "hopper")
	}
	s.put(p3(1, 2, 0), "chest")
	s.put(p3(2, 2, 0), "chest")
	s.stock(p3(3, 1, 0), 0, "stone", 1)
	s.run(1)
	if n := testing.AllocsPerRun(100, func() { s.b.runBlockEntities(nil) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestBusyBlocksDoNotAllocateWithoutListeners(t *testing.T) {
	s := newScene(t).floor()
	west, east, water := p3(0, 1, 0), p3(1, 1, 0), p3(5, 1, 5)
	s.put(west, "hopper[facing=east]")
	s.put(east, "hopper[facing=west]")
	s.stock(west, 0, "stone", 1)
	s.run(20)
	if n := testing.AllocsPerRun(100, func() { s.b.runBlockEntities(nil) }); n != 0 {
		t.Errorf("a stone that hoppers pass to each other costs %v allocations", n)
	}
	if n := s.count(west) + s.count(east); n != 1 {
		t.Errorf("%d stones", n)
	}
	thin := s.state("water[level=5]")
	n := testing.AllocsPerRun(100, func() {
		s.l.set(water, thin, 0)
		s.l.spreadFluid(water, thin)
	})
	if s.l.get(water) == thin || n != 0 {
		t.Errorf("water that dries up costs %v allocations", n)
	}
}

// swapper changes what dispensers give.
type swapper struct {
	Quiet
	act func(at Place, s *item.Stack)
}

func (w *swapper) Dispensing(at Place, _ *entity.Entity, s *item.Stack, _ *geom.Vec3) bool {
	w.act(at, s)
	return true
}

func TestListenerChangesWhatIsDispensed(t *testing.T) {
	w := &swapper{}
	s := newScene(t, func(e *Env) { e.Listener = w }).floor()
	at := p3(0, 1, 0)
	content := func(at Place) Inventory { return s.l.storageAt(at.Pos).Inventory }
	for _, c := range []struct {
		what          string
		act           func(at Place, s *item.Stack)
		stone, others int32 // that lie there or are left
	}{
		{"nothing", func(Place, *item.Stack) {}, 3, 0},
		{"gives something else", func(_ Place, st *item.Stack) { *st = s.item("dirt", 5) }, 2, 1},
		{"gives nothing", func(_ Place, st *item.Stack) { *st = item.Stack{} }, 3, 0},
		{"takes everything", func(at Place, _ *item.Stack) { content(at).Set(0, item.Stack{}) }, 0, 0},
		{"fills up", func(at Place, _ *item.Stack) { content(at).Set(0, s.item("stone", 10)) }, 10, 0},
		{"breaks it", func(at Place, _ *item.Stack) { s.b.BreakAt(s.l.Level, at.Pos, false, nil) }, 3, 0},
		{"gives something without use", func(_ Place, st *item.Stack) { *st = s.item("bone_meal", 1) }, 3, 0},
		{"gives something that leaves a bucket", func(_ Place, st *item.Stack) { *st = s.item("water_bucket", 1) }, 2, 0},
	} {
		w.act = func(Place, *item.Stack) {}
		s.put(at, "dispenser[facing=east]")
		s.stock(at, 0, "stone", 3)
		s.crowd.dropped = nil
		w.act = c.act
		tickDispenser(s.l, at, s.l.get(at))
		s.b.BreakAt(s.l.Level, at, false, nil)
		if n := s.crowd.dropped["stone"]; n != c.stone || s.crowd.dropped["dirt"] != c.others {
			t.Errorf("a plugin %s: %d stones and %d dirt, want %d and %d", c.what, n, s.crowd.dropped["dirt"], c.stone, c.others)
		}
	}
}

func TestClientsSeeOnlyWhatTheyDraw(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 0)
		for name, shown := range map[string]bool{
			"command_block": false, "lectern": false, "chest": false, "jukebox": false, "white_banner": true, "decorated_pot": true, "player_head": true,
		} {
			s.put(at, "air")
			s.put(at, name)
			s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("Secret", "word").Put("LootTable", "minecraft:x"))
			var seen *nbt.Compound
			if data, ok := s.l.entity(at).Data.(interface{ ClientData() *nbt.Compound }); ok {
				seen = data.ClientData()
			}
			if word, _ := seen.String("Secret"); (word != "") != shown || seen.Len() > 1 {
				t.Errorf("clients see %v of %s", seen, name)
			}
		}
	})
}

// The official servers tell clients of these blocks as they are put down, and up to 26.1.2 beds have data.
func TestWhichBlocksAreShownWithoutData(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 0)
		for name, want := range map[string]bool{
			"command_block": false, "chest": false, "jukebox": false, "jigsaw": false, "player_head": true, "white_banner": true, "decorated_pot": true, "skeleton_skull": true,
			"copper_golem_statue": true, "red_bed": d.Version.Protocol <= 775,
		} {
			s.put(at, "air")
			s.put(at, name)
			shown := false
			if e := s.l.entity(at); e != nil {
				x, ok := e.Data.(interface{ Shown() bool })
				shown = ok && x.Shown()
			}
			if shown != want {
				t.Errorf("%s: %v, want %v", name, shown, want)
			}
		}
	})
}

// Chunks of other generators may lack the block entities of their blocks.
func TestClickMakesAMissingBlockEntity(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 1, 2)
	s.raw(at, "chest")
	if p.click(at, geom.Up); len(p.windows) != 1 || s.l.storageAt(at) == nil {
		t.Errorf("%d windows", len(p.windows))
	}
}

func TestFullBoxSurvivesCreativeMode(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.creative = true
	at := p3(0, 1, 2)
	for _, n := range []int32{0, 5} {
		s.put(at, "shulker_box")
		s.stock(at, 0, "stone", n)
		s.crowd.dropped = nil
		s.b.breakBy(p, at)
		if got := s.crowd.dropped["shulker_box"]; (got == 1) != (n > 0) || len(s.crowd.dropped) > 1 {
			t.Errorf("a box with %d items leaves %v", n, s.crowd.dropped)
		}
	}
}

// Measured: the lid of a shulker box needs the half of the next block that is nearer to it, and minds boats and shulkers of all beings.
func TestShulkerBoxesNeedRoomForTheirLids(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if _, err := d.ParseState("cobweb"); err != nil {
			t.Skip("needs a real version")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		b, at := s.player(), p3(0, 1, 2)
		opens := func(what string, want bool) {
			t.Helper()
			b.windows = nil
			if b.click(at, geom.South); len(b.windows) == 1 != want {
				t.Errorf("%s: opens %v, want %v", what, !want, want)
			}
		}
		for way, x := range map[string]struct {
			front      pos
			free, shut []string
		}{
			"up": {p3(0, 2, 2), []string{
				"air", "oak_slab[type=top]", "oak_trapdoor[half=top]", "torch", "snow[layers=1]", "cobweb", "water", "powder_snow", "oak_pressure_plate", "oak_sign", "light",
			}, []string{
				"stone", "oak_slab", "chest", "oak_fence", "iron_bars", "glass_pane", "oak_trapdoor", "oak_trapdoor[open=true]", "white_carpet", "snow[layers=2]", "end_rod", "lantern",
				"lantern[hanging=true]", "candle", "flower_pot", "ladder", "scaffolding", "hopper", "oak_stairs", "oak_stairs[half=top]", "repeater", "cake", "glass", "farmland",
			}},
			"east": {p3(1, 1, 2), []string{"air", "ladder[facing=west]", "oak_door[facing=west]", "oak_trapdoor[open=true,facing=west]", "water", "snow[layers=1]"}, []string{
				"oak_slab", "oak_slab[type=top]", "ladder[facing=east]", "oak_door[facing=east]", "oak_trapdoor[open=true,facing=east]", "chest", "white_carpet", "oak_fence", "glass",
			}},
		} {
			s.put(at, "shulker_box[facing="+way+"]")
			for i, blocks := range [][]string{x.free, x.shut} {
				for _, name := range blocks {
					s.put(x.front, name)
					opens(way+", "+name, i == 0)
				}
			}
			s.put(x.front, "air")
			if under := block.Next(x.front, geom.Down); under != at {
				for _, name := range []string{"oak_fence", "stone_brick_wall", "stone"} {
					s.put(under, name)
					opens(way+", above "+name, name == "stone")
				}
			}
			middle := block.Middle(x.front)
			middle.Y = float64(x.front.Y)
			for kind, free := range map[string]bool{"oak_boat": false, "spruce_chest_boat": false, "shulker": false, "pig": true, "minecart": true, "villager": true, "armor_stand": true} {
				e := s.crowd.add(kind, middle)
				opens(way+", "+kind, free)
				if kind == "shulker" {
					s.crowd.dead = e
					opens(way+", dying shulker", true)
				}
				s.crowd.Remove(s.l.Level, e)
			}
			opens(way+", all gone", true)
		}
	})
}

// Measured: an open shulker box holds only what is at its back.
func TestOpenShulkerBoxesLetGo(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := p3(4, 8, 4)
		for _, x := range []struct {
			facing string
			side   face
			falls  bool
			what   string
		}{
			{"up", geom.Up, true, "torch soul_torch redstone_torch redstone_wire rail powered_rail stone_pressure_plate light_weighted_pressure_plate stone_button[face=floor] lever[face=floor]"},
			{"up", geom.Up, false, "snow oak_sign white_banner tripwire"},
			{"up", geom.East, true, "wall_torch[facing=east] ladder[facing=east] stone_button[face=wall,facing=east] lever[face=wall,facing=east] tripwire_hook[facing=east] glow_lichen[west=true] " +
				"vine[west=true] sculk_vein[west=true] amethyst_cluster[facing=east] dead_tube_coral_wall_fan[facing=east,waterlogged=false]"},
			{"up", geom.East, false, "oak_wall_sign[facing=east] white_wall_banner[facing=east] oak_fence[west=true] glass_pane[west=true]"},
			{"up", geom.Down, false, "lantern[hanging=true] oak_hanging_sign spore_blossom hanging_roots stone_button[face=ceiling] lever[face=ceiling] glow_lichen[up=true] bell[attachment=ceiling] " +
				"pointed_dripstone[vertical_direction=down] weeping_vines cave_vines amethyst_cluster[facing=down]"},
			{"east", geom.Up, true, "torch redstone_wire rail stone_pressure_plate stone_button[face=floor] lever[face=floor] repeater snow lantern"},
			{"east", geom.Up, false, "white_carpet candle flower_pot"},
		} {
			for _, name := range strings.Fields(x.what) {
				if _, err := d.ParseState(name); err != nil {
					continue
				}
				s := sceneOf(t, d, "minecraft:overworld")
				s.put(at, "shulker_box[facing="+x.facing+"]")
				beside := block.Next(at, x.side)
				if s.put(beside, name); s.l.air(beside) {
					t.Errorf("a shut box does not hold %s", name)
				}
				s.b.Opened(s.l.Level, at)
				if s.run(2); s.l.air(beside) != x.falls {
					t.Errorf("open %s, at its side %v: %s, want that it falls: %v", x.facing, x.side, name, x.falls)
				}
			}
		}
	})
}

func TestLidsTakeDownWhatLiesOnThem(t *testing.T) {
	s, at := newScene(t).floor(), p3(4, 1, 4)
	s.put(at, "shulker_box[facing=up]")
	on, far := s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 2, Z: 4.5}), s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 2.6, Z: 4.5})
	s.crowd.loose = []*entity.Entity{on, far}
	if s.b.Opened(s.l.Level, at); !slices.Equal(s.crowd.fallen, []*entity.Entity{on}) {
		t.Errorf("fell: %v", s.crowd.fallen)
	}
}

func TestComparatorReadsFrames(t *testing.T) {
	s := newScene(t).floor()
	s.crowd.frames = map[pos]int{p3(3, 1, 0): 5}
	s.put(p3(2, 1, 0), "stone")
	s.put(p3(1, 1, 0), "comparator[facing=east]")
	s.put(p3(0, 1, 0), "redstone_wire")
	s.run(3)
	s.expect(p3(0, 1, 0), "redstone_wire[power=5]")
	s.crowd.frames[p3(3, 1, 0)] = 8
	s.b.Measured(s.l.Level, p3(3, 1, 0))
	s.run(3)
	s.expect(p3(0, 1, 0), "redstone_wire[power=8]")
}

// Measured: a chest that something keeps shut reads as empty from the next change on, and goes on so until another one after it is free.
func TestComparatorsReadChestsThatAreShutAsEmpty(t *testing.T) {
	for _, kind := range []string{"chest", "trapped_chest", "barrel"} {
		s := newScene(t).floor()
		s.crowd.cats = map[pos]bool{}
		at := p3(0, 1, 0)
		s.put(at, kind)
		s.put(p3(0, 1, -1), "comparator[facing=south]")
		reads := func(want int) {
			t.Helper()
			for i := range 2 { // something in the chest changes
				s.stock(at, 20, "stone", int32(i*64))
				s.run(3)
			}
			if got := s.l.comparatorOutput(p3(0, 1, -1)); got != want {
				t.Errorf("the comparator at a %s reads %d, want %d", kind, got, want)
			}
		}
		for i := range 9 {
			s.stock(at, i, "stone", 64)
		}
		shut := map[bool]int{false: 0, true: 6}[kind == "barrel"]
		reads(6)
		s.put(p3(0, 2, 0), "stone")
		reads(shut)
		s.put(p3(0, 2, 0), "glass")
		reads(6)
		s.crowd.cats[at] = true
		reads(shut)
		if s.crowd.cats[at] = false; kind == "barrel" {
			continue
		}
		s.put(at, kind+"[type=right,facing=south]")
		s.put(p3(1, 1, 0), kind+"[type=left,facing=south]")
		reads(3)
		s.put(p3(1, 2, 0), "stone")
		reads(0)
	}
}

// Measured in 1.21.11 and 26.4.1.
func TestEnderChestsOpenBelowCats(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:ender_chest") == registry.None {
			t.Skip("no ender chest")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 0)
		s.put(at, "ender_chest")
		s.crowd.cats = map[pos]bool{at: true}
		for i, above := range []string{"air", "oak_slab[type=bottom]", "glass", "stone", "oak_slab[type=double]"} {
			s.put(p3(0, 2, 0), above)
			b := s.player()
			useEnderChest(s.l, at, s.l.get(at), &Click{By: b})
			if opens := len(b.windows) == 1; opens != (i < 3) {
				t.Errorf("below a cat and %s it opens: %v", above, opens)
			}
		}
	})
}

func TestComparatorsReadEmptyCauldronsAsEmpty(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "comparator[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(1, 2, 0), "redstone_wire[power=5]")
	for _, x := range []struct {
		behind string
		want   int
	}{{"stone", 5}, {"cauldron", 0}, {"water_cauldron[level=2]", 2}, {"cauldron", 0}, {"stone", 5}} {
		s.put(p3(2, 1, 0), x.behind)
		s.put(p3(1, 2, 0), "redstone_wire[power=5]")
		s.l.tell(p3(0, 1, 0), registry.None, p3(0, 1, 0))
		s.run(4)
		if got := s.l.comparatorOutput(p3(0, 1, 0)); got != x.want {
			t.Errorf("through a stone with power before a %s: %d, want %d", x.behind, got, x.want)
		}
	}
}

// Measured: the command of a minecart comes before what others on the rail carry.
func TestComparatorsReadCommandsOfMinecarts(t *testing.T) {
	s := newScene(t).floor()
	at, by := p3(1, 1, 0), p3(0, 1, 0)
	s.put(at, "detector_rail")
	s.put(by, "comparator[facing=east]")
	middle := geom.Vec3{X: 1.5, Y: 1, Z: 0.5}
	chest, cart := s.crowd.add("minecart", middle), s.crowd.add("minecart", middle)
	full := goods{}.Inventory(27)
	for i := range 27 {
		full.Set(i, item.Stack{Item: s.data.ID("minecraft:item", "minecraft:stone"), Count: 64})
	}
	s.crowd.cargo = map[*entity.Entity]Inventory{chest: full}
	s.crowd.orders = map[*entity.Entity]int32{}
	s.b.Inside(s.l.Level, cart)
	reads := func(want int) {
		t.Helper()
		if s.run(24); s.l.comparatorOutput(by) != want {
			t.Errorf("reads %d, want %d", s.l.comparatorOutput(by), want)
		}
	}
	reads(15)
	for _, n := range []int32{7, 0, 3, -3} {
		s.crowd.orders[cart] = n
		reads(int(max(n, 0)))
	}
	s.crowd.Remove(s.l.Level, cart)
	reads(15)
}

// A hopper in a chunk full of beings, as below a farm, takes what lies on it, the oldest thing first, and wakes up for it. A plate
// in the same chunk feels who stands on it and who has gone.
func TestHopperBelowACrowd(t *testing.T) {
	s := newScene(t).floor()
	at := p3(2, 1, 2)
	s.put(at, "hopper[facing=down]")
	plate := p3(13, 1, 2)
	s.put(plate, "stone_pressure_plate")
	var cows []*entity.Entity
	for i := range 90 {
		cows = append(cows, s.crowd.add("cow", geom.Vec3{X: 4.5 + float64(i%9), Y: 1, Z: 5.5 + float64(i/9)}))
	}
	s.run(60)
	if s.count(at) != 0 {
		t.Fatalf("the hopper has %d things, and nothing lies on it", s.count(at))
	}
	lie := func(name string, n int32, x, z float64) *entity.Entity {
		return s.crowd.Spawn(nil, s.data.ID("minecraft:entity_type", "minecraft:item"), geom.Vec3{X: x, Y: 2, Z: z}, geom.Vec3{}, &lying{s.item(name, n)})
	}
	beside := lie("dirt", 5, 4.5, 2.5)
	first, second := lie("stone", 2, 2.5, 2.5), lie("cobblestone", 1, 2.25, 2.75)
	s.run(1)
	if d := s.l.storageAt(at); d.Inventory.Get(0) != s.item("stone", 2) || s.count(at) != 2 || first.Removed == 0 || second.Removed != 0 {
		t.Fatalf("after a tick the hopper has %d things, the first of them %v", s.count(at), d.Inventory.Get(0))
	}
	// Some of the crowd go, and the hopper still knows what is left on it.
	for _, e := range cows[:30] {
		s.crowd.Remove(s.l.Level, e)
	}
	s.until(60, "all that lay on the hopper is in it", func() bool { return first.Removed != 0 && second.Removed != 0 })
	if d := s.l.storageAt(at); d.Inventory.Get(0) != s.item("stone", 2) || d.Inventory.Get(1) != s.item("cobblestone", 1) || s.count(at) != 3 {
		t.Errorf("the hopper has %v and %v, %d things in all", d.Inventory.Get(0), d.Inventory.Get(1), s.count(at))
	}
	if beside.Removed != 0 {
		t.Error("the hopper took what lay beside it")
	}
	for _, e := range cows[30:] {
		if e.Removed != 0 {
			t.Fatal("a cow is gone")
		}
	}
	cow := cows[89]
	cow.Body.Pos = geom.Vec3{X: 13.5, Y: 1, Z: 2.5}
	s.crowd.store.Moved(cow)
	s.b.Inside(s.l.Level, cow)
	s.expect(plate, "stone_pressure_plate[powered=true]")
	s.run(40)
	s.expect(plate, "stone_pressure_plate[powered=true]")
	cow.Body.Pos = geom.Vec3{X: 9.5, Y: 1, Z: 9.5}
	s.crowd.store.Moved(cow)
	s.run(24)
	s.expect(plate, "stone_pressure_plate[powered=false]")
}
