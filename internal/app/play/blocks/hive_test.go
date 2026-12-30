package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func eachHive(t *testing.T, test func(t *testing.T, s *scene, at pos)) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:beehive") == registry.None {
			t.Skip("no hives")
		}
		s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(2, 3, 2)
		s.put(at, "beehive[facing=north]")
		test(t, s, at)
	})
}

func (s *scene) enter(at pos, nectar bool, stays int32) bool {
	return s.b.EnterHive(s.l.Level, at, nbt.NewCompound().Put("id", "minecraft:bee").PutBool("HasNectar", nectar), stays)
}

func TestBeesMakeHoney(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		for i, want := range []bool{true, true, true, false} {
			if s.enter(at, i == 0, 20) != want {
				t.Fatalf("bee %d", i)
			}
		}
		s.run(20)
		if len(s.crowd.flown) != 0 {
			t.Fatal("a bee left too early")
		}
		s.sky.dark = 11
		s.run(5)
		s.sky.dark, s.sky.rain = 0, true
		s.run(5)
		s.sky.rain, s.crowd.walled = false, true
		s.run(5)
		if len(s.crowd.flown) != 0 || len(beesIn(s.l.entity(at))) != 3 {
			t.Fatalf("%d bees flew out at night, in rain or through a wall", len(s.crowd.flown))
		}
		s.crowd.walled = false
		s.run(1)
		if honey := s.b.table.Get(s.l.get(at), block.Honey); len(s.crowd.flown) != 3 || honey < 1 || honey > 2 {
			t.Errorf("%d bees flew out and left %d honey", len(s.crowd.flown), honey)
		}
		s.put(block.Next(at, geom.Up), "fire")
		if s.enter(at, false, 20) {
			t.Error("a bee went into a hive beside a fire")
		}
		if s.enter(p3(5, 3, 5), false, 20) {
			t.Error("a bee went into the air")
		}
	})
}

func TestRobbedAndBrokenHives(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		p := s.player()
		for _, c := range []struct {
			what          string
			below         string
			do            func()
			flown, chased int
			angered       int
		}{
			{"robbed", "stone", func() { p.hold("shears", 1); p.click(at, geom.North) }, 2, 2, 1},
			{"robbed in smoke", "campfire", func() { p.hold("shears", 1); p.click(at, geom.North) }, 0, 0, 0},
			{"broken", "stone", func() { s.b.breakBy(p, at) }, 2, 2, 1},
			{"broken in smoke", "campfire", func() { s.b.breakBy(p, at) }, 2, 0, 1},
			{"blown up", "stone", func() { s.l.explode(&explosion{at: block.Middle(at), power: 4}) }, 2, 0, 0},
			{"burnt", "stone", func() { s.put(block.Next(at, geom.Up), "fire") }, 2, 0, 0},
		} {
			t.Run(c.what, func(t *testing.T) {
				s.put(block.Next(at, geom.Up), "air")
				s.put(block.Next(at, geom.Down), c.below)
				s.put(at, "air")
				s.put(at, "beehive[facing=north,honey_level=5]")
				*s.crowd = crowd{scene: s, store: s.crowd.store, types: s.crowd.types, last: s.crowd.last, dropped: map[string]int32{}}
				s.enter(at, false, 600)
				s.enter(at, false, 600)
				p.hands[0].Count = 0
				c.do()
				chased := 0
				for _, who := range s.crowd.chased {
					if who == p.body {
						chased++
					}
				}
				if len(s.crowd.flown) != c.flown || chased != c.chased || s.crowd.angered != c.angered {
					t.Errorf("%d bees flew out, %d chase the player, %d times others got angry", len(s.crowd.flown), chased, s.crowd.angered)
				}
			})
		}
	})
}

// TestHivesAreKept lets nobody lose bees, and no hive be written when nothing happens in it.
func TestHivesAreKept(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		p := s.player()
		fresh := func(what string) {
			s.put(at, "air")
			s.put(at, what)
			*s.crowd = crowd{scene: s, store: s.crowd.store, types: s.crowd.types, last: s.crowd.last, dropped: map[string]int32{}}
			s.enter(at, false, 600)
			s.enter(at, true, 600)
		}
		fresh("beehive[facing=north]")
		c := s.l.world.Column(at.Chunk())
		c.Dirty = false
		if s.run(10); c.Dirty {
			t.Error("a hive in which bees rest is written")
		}

		p.creative = true
		s.b.breakBy(p, at)
		if n := s.crowd.dropped["beehive"]; n != 2 {
			t.Errorf("%d bees are in the hive that a player broke in creative mode", n)
		}
		s.put(at, "beehive[facing=north]")
		s.crowd.dropped = map[string]int32{}
		if s.b.breakBy(p, at); len(s.crowd.dropped) != 0 {
			t.Errorf("an empty hive leaves %v in creative mode", s.crowd.dropped)
		}

		from := block.Next(at, geom.Down)
		s.put(from, "dispenser[facing=up]")
		for _, tool := range []string{"shears", "glass_bottle"} {
			for _, dark := range []uint8{0, 11} {
				fresh("beehive[facing=north,honey_level=5]")
				s.sky.dark = dark
				s.stock(from, 0, tool, 1)
				s.put(block.Next(from, geom.Down), "redstone_block")
				s.run(6)
				s.put(block.Next(from, geom.Down), "stone")
				s.run(6)
				inside := 0
				if dark > 0 {
					inside = 2
				}
				if left := len(beesIn(s.l.entity(at))); left != inside || len(s.crowd.flown) != 2-inside || s.b.table.Get(s.l.get(at), block.Honey) != 0 {
					t.Errorf("%s in darkness %d: %d bees flew out, %d are inside", tool, dark, len(s.crowd.flown), left)
				}
			}
		}
	})
}

func TestCopperGolemsUseChests(t *testing.T) {
	s := newScene(t).floor()
	at, by, other := p3(1, 1, 3), s.crowd.add("cow", geom.Vec3{X: 1, Y: 1, Z: 1}), s.crowd.add("cow", geom.Vec3{X: 2, Y: 1, Z: 1})
	s.put(at, "chest[facing=north,type=left]")
	s.put(p3(2, 1, 3), "chest[facing=north,type=right]")
	l := s.l.Level
	if n := s.b.ChestSlots(l, at); n != 54 {
		t.Fatalf("%d slots", n)
	}
	if s.b.ChestSlots(l, p3(5, 1, 5)) != 0 || s.b.OpenChest(l, p3(5, 1, 5), by, true) {
		t.Error("air is a chest")
	}
	none, dirt := s.item("stone", 0), s.item("dirt", 7)
	if !s.b.SwapChestSlot(l, at, 30, s.b.ChestSlot(l, at, 30), dirt) || s.b.SwapChestSlot(l, at, 30, none, none) {
		t.Error("a slot was swapped wrongly")
	}
	if s.count(at) != 7 || s.b.ChestSlot(l, p3(2, 1, 3), 30) != dirt {
		t.Error("slot 30 is not in the second half")
	}
	if !s.b.OpenChest(l, at, by, true) || s.b.OpenChest(l, p3(2, 1, 3), other, true) {
		t.Error("two use a chest")
	}
	open := func() bool { return s.l.peek(at).viewers > 0 }
	if s.run(20); !open() {
		t.Error("the chest did not stay open")
	}
	if s.b.OpenChest(l, at, by, false); open() || !s.b.OpenChest(l, at, other, true) {
		t.Error("the chest was not left")
	}
	s.crowd.Remove(l, other)
	if s.run(6); open() {
		t.Error("the chest of a dead one stays open")
	}
	s.crowd.cats = map[pos]bool{p3(2, 1, 3): true}
	p := s.player()
	if p.click(at, geom.North); len(p.windows) != 0 || s.b.OpenChest(l, at, by, true) {
		t.Error("a chest opens below a cat")
	}
}

func TestBucketsWithBeings(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct{ item, leaves string }{
			{"cod_bucket", "water"}, {"axolotl_bucket", "water"}, {"tadpole_bucket", "water"}, {"sulfur_cube_bucket", "air"},
		} {
			if d.ID("minecraft:item", key.MC(c.item)) == registry.None {
				continue
			}
			s := sceneOf(t, d, "minecraft:overworld").floor()
			p, at := s.player(), p3(0, 1, 3)
			p.stand(0.5, 1, 0.5, south, 32)
			p.hold(c.item, 1)
			if !s.b.Use(p, false) || p.holds() != "1 bucket" || s.crowd.poured != 1 {
				t.Fatalf("%s: poured %d, hand %q", c.item, s.crowd.poured, p.holds())
			}
			if s.name(at) != c.leaves {
				t.Errorf("%s left %s", c.item, s.name(at))
			}
			s.put(p3(4, 1, 4), "dispenser[facing=up]")
			s.stock(p3(4, 1, 4), 0, c.item, 1)
			s.put(p3(4, 0, 4), "redstone_block")
			if s.run(6); s.crowd.poured != 2 || s.name(p3(4, 2, 4)) != c.leaves || s.count(p3(4, 1, 4)) != 1 {
				t.Errorf("a dispenser does not empty %s: %d", c.item, s.crowd.poured)
			}
		}
	})
}

func TestWhoBreaksEggs(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(1, 1, 1)
		p, cow := s.player(), s.crowd.add("cow", geom.Vec3{X: 1.5, Y: 1, Z: 1.5})
		for _, c := range []struct {
			who    being
			griefs int32
			breaks bool
		}{{p.body, 0, true}, {cow, 1, true}, {cow, 0, false}} {
			s.rules["minecraft:mob_griefing"] = c.griefs
			s.put(at, "turtle_egg[eggs=2]")
			s.l.crackEggs(at, s.l.get(at), c.who, 1)
			if broke := s.b.table.Get(s.l.get(at), block.Eggs) == 1; broke != c.breaks {
				t.Errorf("%s with the rule %d: broke %v", d.Entities[c.who.Type].Key, c.griefs, broke)
			}
		}
	})
}

func TestNotesAreHeard(t *testing.T) {
	s := newScene(t).floor()
	p, at := s.player(), p3(1, 1, 2)
	p.stand(0.5, 1, 0.5, south, 40)
	s.put(at, "note_block")
	if p.click(at, geom.Up); s.crowd.notes != 1 {
		t.Errorf("%d notes heard", s.crowd.notes)
	}
	s.put(block.Next(at, geom.Up), "stone")
	if p.click(at, geom.Up); s.crowd.notes != 1 {
		t.Error("a note is heard below a stone")
	}
}

// A chest whose half goes or whose data is replaced shuts all the same when nobody looks into it any more.
func TestLidsOfChangedChests(t *testing.T) {
	for _, golem := range []bool{true, false} {
		for _, what := range []string{"data", "left", "right"} {
			s := newScene(t).floor()
			left, right := p3(1, 1, 3), p3(2, 1, 3)
			s.put(left, "chest[facing=north,type=left]")
			s.put(right, "chest[facing=north,type=right]")
			l, by := s.l.Level, s.crowd.add("cow", geom.Vec3{X: 1, Y: 1, Z: 1})
			if golem {
				s.b.OpenChest(l, left, by, true)
			} else {
				s.b.Opened(l, left)
			}
			if s.l.peek(left).viewers != 1 || s.l.peek(right).viewers != 1 {
				t.Fatal("the chest is not open")
			}
			switch what {
			case "data":
				for _, at := range []pos{left, right} {
					s.b.SetEntityData(l, at, s.b.EntityData(l, at))
				}
			case "left":
				s.put(left, "air")
			case "right":
				s.put(right, "air")
			}
			if s.run(10); golem {
				s.b.OpenChest(l, left, by, false)
			} else {
				s.b.Closed(l, left)
			}
			s.run(10)
			for _, at := range []pos{left, right} {
				if d := s.l.peek(at); d != nil && d.viewers != 0 {
					t.Errorf("golem %v, %s: %d still look into the chest at %v", golem, what, d.viewers, at)
				}
			}
		}
	}
}
