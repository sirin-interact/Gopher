package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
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

func TestLockedBeesStayYoungInHives(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(2, 3, 2)
		s.put(at, "bee_nest[facing=north]")
		lock := func(locked, aged int32) int32 {
			if s.data.Version.Protocol < 775 {
				return aged
			}
			return locked
		}
		for _, c := range []struct {
			age, want int32
			locked    bool
		}{{-5000, -4400, false}, {-100, 0, false}, {5000, 4400, false}, {-5000, lock(-5000, -4400), true}, {-100, lock(-100, 0), true}, {5000, lock(5000, 4400), true}} {
			inside := nbt.NewCompound().Put("ticks_in_hive", int32(600))
			bee := nbt.NewCompound().Put("id", "minecraft:bee").Put("Age", c.age)
			if c.locked {
				bee.PutBool("AgeLocked", true)
			}
			if got, _ := s.l.outOf(at, s.l.entity(at), inside, bee).Int32("Age"); got != c.want {
				t.Errorf("a bee of age %d, locked %v, leaves with %d, want %d", c.age, c.locked, got, c.want)
			}
		}
	})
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
		s.sky.time = 18000
		s.run(5)
		s.sky.time, s.sky.rain = 6000, true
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

// TestRoomInHives has hives that a plugin made smaller and larger, and bees whose kind is written without its namespace.
func TestRoomInHives(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		room := func(n int32) {
			s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at).Put("Gopher.MaxEntities", n))
		}
		enter := func() bool { return s.b.EnterHive(s.l.Level, at, nbt.NewCompound().Put("id", "bee"), 20) }
		if room(1); !enter() || enter() {
			t.Error("a hive for one bee does not take exactly one")
		}
		if room(5); !enter() || !enter() || !enter() || !enter() || enter() {
			t.Error("a hive for five bees does not take exactly five")
		}
		if s.run(25); len(s.crowd.flown) != 5 {
			t.Errorf("%d of five bees flew out", len(s.crowd.flown))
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
			barred        int32 // ticks
		}{
			{"robbed", "stone", func() { p.hold("shears", 1); p.click(at, geom.North) }, 2, 2, 1, 0},
			{"robbed in smoke", "campfire", func() { p.hold("shears", 1); p.click(at, geom.North) }, 0, 0, 0, 0},
			{"broken", "stone", func() { s.b.breakBy(p, at) }, 2, 2, 1, 0},
			{"broken in smoke", "campfire", func() { s.b.breakBy(p, at) }, 2, 2, 1, hiveShuns},
			{"blown up", "stone", func() { s.l.explode(&explosion{at: block.Middle(at), power: 4}) }, 2, 0, 1, 0},
			{"blown up in smoke", "campfire", func() { s.l.explode(&explosion{at: block.Middle(at), power: 4}) }, 2, 0, 1, 0},
			{"burnt", "stone", func() { s.put(block.Next(at, geom.Up), "fire") }, 2, 0, 0, 0},
			{"burnt from below", "stone", func() { s.put(block.Next(at, geom.Down), "fire") }, 2, 0, 0, 0},
			{"above a fire of souls", "air", func() { s.put(p3(2, 1, 2), "soul_sand"); s.put(p3(2, 2, 2), "soul_fire") }, 0, 0, 0, 0},
		} {
			t.Run(c.what, func(t *testing.T) {
				s.put(block.Next(at, geom.Up), "air")
				s.put(block.Next(at, geom.Down), c.below)
				s.put(at, "air")
				s.put(at, "beehive[facing=north,honey_level=5]")
				*s.crowd = crowd{scene: s, store: s.crowd.store, types: s.crowd.types, last: s.crowd.last, dropped: map[string]int32{}}
				s.enter(at, true, 600)
				s.enter(at, true, 600)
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
				for _, bee := range s.crowd.flown {
					nectar, _ := bee.Bool("HasNectar")
					if barred, _ := bee.Int32("CannotEnterHiveTicks"); !nectar || barred != c.barred {
						t.Errorf("a bee with nectar %v stays away for %d ticks", nectar, barred)
					}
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
			for _, time := range []int64{6000, 18000} {
				fresh("beehive[facing=north,honey_level=5]")
				s.sky.time = time
				s.stock(from, 0, tool, 1)
				s.put(block.Next(from, geom.Down), "redstone_block")
				s.run(6)
				s.put(block.Next(from, geom.Down), "stone")
				s.run(6)
				inside := 0
				if time == 18000 {
					inside = 2
				}
				if left := len(beesIn(s.l.entity(at))); left != inside || len(s.crowd.flown) != 2-inside || s.b.table.Get(s.l.get(at), block.Honey) != 0 {
					t.Errorf("%s at %d: %d bees flew out, %d are inside", tool, time, len(s.crowd.flown), left)
				}
			}
		}
	})
}

// A plugin is asked once for each bee, also when it says no.
func TestDoorsOfHives(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		p, front, side := s.player(), block.Next(at, geom.North), block.Next(at, geom.East)
		s.raw(block.Next(front, geom.Down), "stone") // for the carpet
		for before, door := range map[string]pos{"air": front, "cobweb": front, "stone": at, "white_carpet": at} {
			for what, do := range map[string]func(){
				"robbed": func() { p.hold("shears", 1); p.click(at, geom.South) }, "broken": func() { s.b.breakBy(p, at) }, "beside a fire": func() { s.put(side, "fire") },
			} {
				for _, refused := range []bool{false, true} {
					s.put(side, "air")
					s.put(at, "air")
					s.put(at, "beehive[facing=north,honey_level=5]")
					s.put(front, before)
					*s.crowd = crowd{scene: s, store: s.crowd.store, types: s.crowd.types, last: s.crowd.last, dropped: map[string]int32{}, walled: refused}
					s.enter(at, true, 600)
					s.enter(at, true, 600)
					if do(); !slices.Equal(s.crowd.doors, []pos{door, door}) {
						t.Errorf("%s with %s in front, refused %v: tried %v", what, before, refused, s.crowd.doors)
					}
				}
			}
		}
	})
}

// Nobody minds when a hive without bees is robbed, whose smoke comes from a campfire or a fire right below.
func TestEmptyHives(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		p := s.player()
		for _, tool := range []string{"shears", "glass_bottle"} {
			s.put(at, "beehive[facing=north,honey_level=5]")
			p.hold(tool, 1)
			if p.click(at, geom.North); s.crowd.angered != 0 || s.b.table.Get(s.l.get(at), block.Honey) != 0 {
				t.Errorf("%s: %d times others got angry", tool, s.crowd.angered)
			}
			if m := s.l.b.messages.sound; m.At != p.body.Body.Pos {
				t.Errorf("%s are heard at %v", tool, m.At)
			}
		}
		for below, calm := range map[string]bool{"fire": true, "soul_fire": false, "campfire[lit=true]": true, "campfire[lit=false]": false, "air": false} {
			s.put(block.Next(at, geom.Down), "air")
			if s.put(block.Next(at, geom.Down), below); s.l.smoky(at) != calm {
				t.Errorf("%s below: smoky %v", below, !calm)
			}
		}
		s.put(block.Next(at, geom.Down), "stone")
		for deep, calm := range map[int32]bool{5: true, 6: false} {
			under := pos{X: at.X, Y: at.Y - deep, Z: at.Z}
			if s.put(under, "campfire[lit=true]"); s.l.smoky(at) != calm {
				t.Errorf("a campfire %d below, under stone: smoky %v", deep, !calm)
			}
			s.put(under, "stone")
		}
	})
}

func TestDispensersRobHives(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		by := block.Next(at, geom.Up)
		for _, c := range []struct {
			what   string
			time   int64
			rain   bool
			walled bool
			below  string
			flown  int
		}{
			{"by day", 6000, false, false, "stone", 2}, {"in smoke", 6000, false, false, "campfire", 2}, {"at night", 18000, false, false, "stone", 0},
			{"in rain", 6000, true, false, "stone", 0}, {"without a way out", 6000, false, true, "stone", 0},
		} {
			for _, tool := range []string{"shears", "glass_bottle"} {
				s.put(at, "air")
				s.put(block.Next(at, geom.Down), c.below)
				s.put(at, "beehive[facing=north,honey_level=5]")
				s.put(by, "dispenser[facing=down]")
				s.stock(by, 0, tool, 1)
				*s.crowd = crowd{scene: s, store: s.crowd.store, types: s.crowd.types, last: s.crowd.last, dropped: map[string]int32{}, walled: c.walled}
				s.enter(at, true, 600)
				s.enter(at, true, 600)
				s.sky.time, s.sky.rain = c.time, c.rain
				tickDispenser(s.l, by, s.l.get(by))
				if left := len(beesIn(s.l.entity(at))); len(s.crowd.flown) != c.flown || left != 2-c.flown || s.crowd.angered != 0 || s.b.table.Get(s.l.get(at), block.Honey) != 0 {
					t.Errorf("%s %s: %d bees flew out, %d stay, %d times others got angry", tool, c.what, len(s.crowd.flown), left, s.crowd.angered)
				}
				for i, bee := range s.crowd.flown {
					if nectar, _ := bee.Bool("HasNectar"); !nectar || s.crowd.chased[i] != nil {
						t.Errorf("%s %s: a bee with nectar %v chases %v", tool, c.what, nectar, s.crowd.chased[i])
					}
				}
			}
		}
	})
}

// TestBeesInCommands has the bees that commands put into a hive, without those that cannot come out again.
func TestBeesInCommands(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		in := func(id string) *nbt.Compound {
			return nbt.NewCompound().Put("entity_data", nbt.NewCompound().Put("id", id)).Put("ticks_in_hive", int32(0)).Put("min_ticks_in_hive", int32(600))
		}
		late, rider := in("bee"), in("minecraft:bee")
		late.Delete("ticks_in_hive")
		mount, _ := rider.Compound("entity_data")
		mount.Put("Passengers", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "bee")))
		nobody := nbt.NewCompound().Put("ticks_in_hive", int32(0)).Put("min_ticks_in_hive", int32(600))
		bees := nbt.NewList(nbt.CompoundKind, in("bee"), in("x:bee"), in("Bee"), late, nobody, nobody.Clone().Put("entity_data", nbt.NewCompound()), rider, in("cow"))
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("bees", bees))
		var names []string
		for _, x := range beesIn(s.l.entity(at)) {
			bee, _ := x.(*nbt.Compound).Compound("entity_data")
			name, _ := bee.String("id")
			names = append(names, name)
			if riders, ok := bee.List("Passengers"); ok {
				name, _ = riders.Items[0].(*nbt.Compound).String("id")
				names = append(names, name)
			}
		}
		if want := []string{"minecraft:bee", "minecraft:bee", "bee", "minecraft:cow"}; !slices.Equal(names, want) {
			t.Errorf("inside are %v, want %v", names, want)
		}
	})
}

func TestWhatHivesKeep(t *testing.T) {
	eachHive(t, func(t *testing.T, s *scene, at pos) {
		flower, others := []int32{1, 2, 3}, []int32{4, 5, 6}
		bee := nbt.NewCompound().Put("id", "minecraft:bee").PutBool("HasNectar", true).Put("CustomName", "Hum").Put("Age", int32(-100)).Put("InLove", int32(30))
		for _, name := range hiveForgets {
			bee.Put(name, int32(1))
		}
		s.b.EnterHive(s.l.Level, at, bee.Clone().Put("flower_pos", flower), 40)
		inside, _ := beesIn(s.l.entity(at))[0].(*nbt.Compound).Compound("entity_data")
		for _, name := range hiveForgets {
			if inside.Has(name) {
				t.Errorf("a hive keeps %s", name)
			}
		}
		if own, _ := s.l.entity(at).Extra.Get("flower_pos"); !slices.Equal(own.([]int32), flower) {
			t.Errorf("the hive knows the flower %v", own)
		}
		s.run(41)
		if len(s.crowd.flown) != 0 {
			t.Error("a bee left too early")
		}
		s.run(1)
		if len(s.crowd.flown) != 1 {
			t.Fatal("no bee left")
		}
		for name, want := range map[string]any{"CustomName": "Hum", "Age": int32(-58), "InLove": int32(0), "HasNectar": int8(0)} {
			if got, _ := s.crowd.flown[0].Get(name); got != want {
				t.Errorf("%s is %v", name, got)
			}
		}
		if got, _ := s.crowd.flown[0].Get("hive_pos"); !slices.Equal(got.([]int32), []int32{at.X, at.Y, at.Z}) {
			t.Errorf("its hive is %v", got)
		}
		s.crowd.flown = nil
		const bees = 300
		for i := range bees {
			young := nbt.NewCompound().Put("id", "minecraft:bee").Put("Age", int32(5000))
			if i == 0 {
				young.Put("flower_pos", others)
			}
			s.b.EnterHive(s.l.Level, at, young, 0)
			if i == 0 {
				s.l.entity(at).Extra.Put("flower_pos", flower)
			}
			s.run(2)
		}
		told := 0
		for i, bee := range s.crowd.flown {
			got, ok := bee.Get("flower_pos")
			if i == 0 && !slices.Equal(got.([]int32), others) {
				t.Errorf("a bee forgot its flower for %v", got)
			} else if ok {
				told++
			}
		}
		if age, _ := s.crowd.flown[0].Int32("Age"); age != 4998 || len(s.crowd.flown) != bees || told < bees*8/10 || told == bees {
			t.Errorf("%d bees left, %d know a flower, the first is %d ticks old", len(s.crowd.flown), told, age)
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
	taken := func(at pos, by *entity.Entity) bool { return s.b.ChestTaken(l, at, by) }
	if !taken(at, other) || !taken(p3(2, 1, 3), other) || taken(at, by) || taken(p3(5, 1, 5), other) {
		t.Error("it is not known who uses the chest")
	}
	open := func() bool { return s.l.peek(at).viewers > 0 }
	if s.run(20); !open() {
		t.Error("the chest did not stay open")
	}
	if s.b.OpenChest(l, at, by, false); open() || taken(at, other) || !s.b.OpenChest(l, at, other, true) {
		t.Error("the chest was not left")
	}
	s.crowd.Remove(l, other)
	if taken(at, by) {
		t.Error("a dead one uses the chest")
	}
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
