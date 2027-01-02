package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestChiseledBookshelf(t *testing.T) {
	whereKnown(t, "minecraft:chiseled_bookshelf", func(t *testing.T, s *scene) {
		at := p3(0, 1, 0)
		s.put(at, "chiseled_bookshelf[facing=north]")
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		p.hold("apple", 1)
		p.clickAt(at, geom.North, 0.9, 0.9, 0)
		s.expect(at, "chiseled_bookshelf[slot_0_occupied=false]")
		p.hold("book", 5)
		p.clickAt(at, geom.North, 0.9, 0.9, 0) // left for somebody who looks to the south
		p.clickAt(at, geom.North, 0.1, 0.1, 0)
		p.clickAt(at, geom.East, 0, 0.5, 0.5)
		s.expect(at, "chiseled_bookshelf[slot_0_occupied=true,slot_1_occupied=false,slot_5_occupied=true]")
		if p.holds() != "3 book" || s.l.kind(s.l.get(at)).measure(s.l, at, s.l.get(at)) != 6 {
			t.Errorf("%s in the hand, last slot %d", p.holds(), booksMeasure(s.l, at, 0))
		}
		// Hoppers fill the free slots one by one and take no apples.
		s.put(p3(0, 2, 0), "hopper[facing=down]")
		from := s.l.storageAt(p3(0, 2, 0)).Inventory
		from.Set(0, one(s.data.ID("minecraft:item", "minecraft:apple")))
		from.Set(1, one(s.data.ID("minecraft:item", "minecraft:book")).WithCount(9))
		s.run(80)
		s.expect(at, "chiseled_bookshelf[slot_1_occupied=true,slot_2_occupied=true,slot_3_occupied=true,slot_4_occupied=true]")
		if n := from.Get(1).Count; n != 5 {
			t.Errorf("%d books are left in the hopper", n)
		}
		s.put(p3(0, 2, 0), "air")
		s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at))
		p.hands[0].Count = 0
		p.clickAt(at, geom.North, 0.9, 0.9, 0)
		s.expect(at, "chiseled_bookshelf[slot_0_occupied=false,slot_5_occupied=true]")
		if p.holds() != "1 book" {
			t.Errorf("%s in the hand", p.holds())
		}
		s.crowd.dropped = nil
		s.b.Break(s.l.Level, at)
		if s.crowd.dropped["book"] != 5 {
			t.Errorf("dropped %v", s.crowd.dropped)
		}
	})
}

func TestDecoratedPot(t *testing.T) {
	whereKnown(t, "minecraft:decorated_pot", func(t *testing.T, s *scene) {
		at := p3(0, 1, 0)
		s.put(at, "decorated_pot[facing=north]")
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		p.hold("apple", 3)
		p.click(at, geom.North)
		p.click(at, geom.North)
		other := one(s.data.ID("minecraft:item", "minecraft:book"))
		p.hands[0] = other
		p.click(at, geom.North)
		if d := s.l.storageAt(at); d.Inventory.Get(0).Count != 2 || p.holds() != "1 book" {
			t.Errorf("%d in the pot, %s in the hand", d.Inventory.Get(0).Count, p.holds())
		}
		saved := s.b.EntityData(s.l.Level, at)
		if _, ok := saved.Compound("item"); !ok {
			t.Error("the content is not saved")
		}
		s.b.SetEntityData(s.l.Level, at, saved)
		if n := s.l.storageAt(at).Inventory.Get(0).Count; n != 2 {
			t.Errorf("%d in the pot after loading", n)
		}
		s.crowd.dropped = nil
		s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{}, s.crowd.add("arrow", geom.Vec3{}))
		if s.expect(at, "air"); s.crowd.dropped["apple"] != 2 {
			t.Errorf("dropped %v", s.crowd.dropped)
		}
	})
}

func TestOnlySomeProjectilesSmash(t *testing.T) {
	for _, name := range []string{"decorated_pot", "chorus_flower"} {
		whereKnown(t, key.MC(name), func(t *testing.T, s *scene) {
			at := p3(0, 1, 0)
			s.put(p3(0, 0, 0), "end_stone")
			s.put(at, name)
			s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{}, s.crowd.add("fishing_bobber", geom.Vec3{}))
			s.expect(at, name)
			arrow := s.crowd.add("arrow", geom.Vec3{})
			s.crowd.shot = item.Stack{Item: s.data.ID("minecraft:item", "minecraft:book"), Count: 1} // must not break anything
			s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{}, arrow)
			s.expect(at, name)
			s.crowd.shot.Item = s.data.ID("minecraft:item", "minecraft:apple")
			s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{}, arrow)
			s.expect(at, "air")
			s.put(at, name)
			s.crowd.shot = item.Stack{}
			s.b.Strike(s.l.Level, at, geom.North, geom.Vec3{}, arrow)
			s.expect(at, "air")
		})
	}
}

// A comparator reads a shelf only at its back, also through a block.
func TestComparatorsReadShelvesAtTheBack(t *testing.T) {
	whereKnown(t, "minecraft:oak_shelf", func(t *testing.T, s *scene) {
		at, names := p3(0, 1, 0), [...]string{geom.North: "north", geom.South: "south", geom.West: "west", geom.East: "east"}
		for _, facing := range block.Sides {
			s.put(at, "oak_shelf[facing="+names[facing]+"]")
			s.stock(at, 0, "stone", 1)
			s.stock(at, 2, "stone", 1)
			for _, side := range block.Sides {
				want := 0
				if side == block.Opposite(facing) {
					want = 5
				}
				beside, behind := block.Next(at, side), block.Far(at, side, 2)
				look := "comparator[facing=" + names[block.Opposite(side)] + "]"
				s.put(beside, look)
				if n, _ := s.l.measuredInput(beside, s.l.get(beside)); n != want {
					t.Errorf("a shelf that faces %s gives %d to the %s, not %d", names[facing], n, names[side], want)
				}
				s.put(beside, "stone")
				s.put(behind, look)
				if n, _ := s.l.measuredInput(behind, s.l.get(behind)); n != want {
					t.Errorf("a shelf that faces %s gives %d through the stone to the %s, not %d", names[facing], n, names[side], want)
				}
				for _, p := range []pos{behind, beside} {
					s.put(p, "air")
				}
			}
		}
	})
}

func TestShelves(t *testing.T) {
	whereKnown(t, "minecraft:oak_shelf", func(t *testing.T, s *scene) {
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		at := p3(0, 1, 0)
		s.put(at, "oak_shelf[facing=north]")
		p.hold("apple", 7)
		p.clickAt(at, geom.North, 0.5, 0.5, 0.7)
		if p.holds() != "" || shelfMeasure(s.l, at, 0) != 2 {
			t.Errorf("%q in the hand, %b on the shelf", p.holds(), shelfMeasure(s.l, at, 0))
		}
		p.hold("book", 1)
		p.clickAt(at, geom.North, 0.5, 0.5, 0.7)
		if p.holds() != "7 apple" {
			t.Errorf("%q in the hand", p.holds())
		}
		// Four powered shelves are a group of three and a single one. The first is on the left of whoever looks at them.
		for x := int32(-1); x <= 2; x++ {
			s.put(p3(x, 1, 0), "oak_shelf[facing=north]")
			s.put(p3(x, 1, 1), "redstone_block")
		}
		s.expect(p3(2, 1, 0), "oak_shelf[powered=true,side_chain=left]")
		s.expect(p3(1, 1, 0), "oak_shelf[powered=true,side_chain=center]")
		s.expect(p3(0, 1, 0), "oak_shelf[powered=true,side_chain=right]")
		s.expect(p3(-1, 1, 0), "oak_shelf[powered=true,side_chain=unconnected]")
		apple := one(s.data.ID("minecraft:item", "minecraft:apple"))
		p.bar[8], p.hands[0].Count = apple, 0
		p.click(p3(1, 1, 0), geom.North)
		if s.l.storageAt(p3(0, 1, 0)).Inventory.Get(2).Item != apple.Item || p.bar[8].Count != 0 || p.bar[7].Count != 1 {
			t.Errorf("the hotbar holds %v", p.bar)
		}
		s.put(p3(1, 1, 1), "air")
		s.expect(p3(1, 1, 0), "oak_shelf[powered=false,side_chain=unconnected]")
		s.expect(p3(2, 1, 0), "oak_shelf[side_chain=unconnected]")
		s.expect(p3(0, 1, 0), "oak_shelf[side_chain=left]")
		s.expect(p3(-1, 1, 0), "oak_shelf[side_chain=right]")
	})
}

func TestCampfiresCook(t *testing.T) {
	whereKnown(t, "minecraft:campfire", func(t *testing.T, s *scene) {
		at := p3(0, 1, 0)
		s.put(at, "campfire[lit=true]")
		p := s.player()
		p.stand(0.5, 1, -1.5, 0, 0)
		p.hold("apple", 6)
		for range 6 {
			p.click(at, geom.North)
		}
		if p.holds() != "2 apple" {
			t.Fatalf("%s in the hand", p.holds())
		}
		s.run(5)
		s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at))
		s.run(4)
		if s.crowd.popped != 0 {
			t.Errorf("done too early: %v", s.crowd.dropped)
		}
		s.run(1)
		if s.crowd.popped != 4 || s.crowd.dropped["apple"] != 0 {
			t.Errorf("the campfire gives %v", s.crowd.dropped)
		}
		p.click(at, geom.North)
		s.crowd.dropped = nil
		s.b.Break(s.l.Level, at)
		if s.crowd.dropped["apple"] != 1 {
			t.Errorf("dropped %v", s.crowd.dropped)
		}
	})
}

func TestBeacons(t *testing.T) {
	whereKnown(t, "minecraft:beacon", func(t *testing.T, s *scene) {
		at, lit := p3(0, 5, 0), 0
		s.b.env.Feat = func(at Place, what Feat, _ *entity.Entity, _ key.Key, n int, _ []item.Stack) {
			if what == BeaconLit && at.Pos == p3(0, 5, 0) {
				lit = n
			}
		}
		s.fill(p3(-1, 4, -1), p3(1, 4, 1), "iron_block")
		s.fill(p3(-2, 3, -2), p3(2, 3, 2), "iron_block")
		s.raw(p3(2, 3, 2), "stone")
		s.put(at, "beacon")
		s.player()
		place := Place{Level: s.l.Level, Pos: at, State: s.l.get(at)}
		s.run(beaconEvery)
		if n, _, _ := s.b.Beacon(place); n != 1 {
			t.Errorf("%d layers", n)
		}
		s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at).Put("primary_effect", "minecraft:speed"))
		s.run(beaconEvery)
		if len(s.crowd.ailing) != 1 || s.crowd.ailing[0] != "minecraft:speed" {
			t.Errorf("the beacon gives %v", s.crowd.ailing)
		}
		s.put(p3(0, 9, 0), "stone")
		s.run(beaconEvery)
		if n, _, _ := s.b.Beacon(place); n != 0 || len(s.crowd.ailing) != 1 {
			t.Errorf("%d layers below a roof", n)
		}
		if lit != 1 {
			t.Errorf("the beacon was lit with %d layers", lit)
		}
	})
}

// conduit builds a whole frame in water with a conduit in the middle.
func (s *scene) conduit() (at pos) {
	s.fill(p3(-2, 1, -2), p3(2, 5, 2), "water")
	for a := int32(-2); a <= 2; a++ {
		for b := int32(-2); b <= 2; b++ {
			if max(a, -a, b, -b) == 2 {
				s.raw(p3(0, 3+a, b), "prismarine")
				s.raw(p3(a, 3, b), "prismarine")
				s.raw(p3(a, 3+b, 0), "prismarine")
			}
		}
	}
	s.put(p3(0, 3, 0), "conduit[waterlogged=true]")
	return p3(0, 3, 0)
}

func TestConduitsFight(t *testing.T) {
	whereKnown(t, "minecraft:conduit", func(t *testing.T, s *scene) {
		at := s.conduit()
		plains := s.data.ID("minecraft:worldgen/biome", "minecraft:plains")
		for x := range int32(16) {
			for z := range int32(16) {
				s.l.world.Column(geom.ChunkPos{}).SetBiome(x, 1, z, plains)
			}
		}
		target := func() entity.UUID { return s.l.entity(at).Data.(*conduit).prey }
		blows := func(rounds int) int {
			was := s.crowd.hurt["minecraft:magic"]
			s.run(rounds * conduitEvery)
			return int(s.crowd.hurt["minecraft:magic"]-was) / 4
		}
		s.crowd.add("cow", geom.Vec3{X: 1.5, Y: 3, Z: 1.5})
		dry := s.crowd.add("stray", geom.Vec3{X: 5.5, Y: 1, Z: 0.5})
		if n := blows(2); n != 0 || target() != (entity.UUID{}) {
			t.Fatalf("%d blows for a cow and somebody on dry land", n)
		}
		s.sky.rain = true
		if n := blows(2); n != 2 || target() != dry.UUID {
			t.Errorf("%d blows in the rain", n)
		}
		s.sky.rain = false
		wet := s.crowd.add("stray", geom.Vec3{X: 1.5, Y: 3, Z: 1.5})
		if n := blows(3); n != 3 || target() != dry.UUID {
			t.Errorf("%d blows after the rain, and the target is %v", n, target())
		}
		saved := nbt.NewCompound()
		s.l.entity(at).Data.(*conduit).Save(saved)
		if again := readConduit(s.b, saved).(*conduit); again.prey != dry.UUID {
			t.Errorf("saved as %v", saved)
		}
		dry.Body.Pos.X = 7.9
		s.l.Ents.Moved(dry)
		if n := blows(1); n != 1 {
			t.Error("it follows less than 8 blocks far")
		}
		dry.Body.Pos.X = 8.1
		s.l.Ents.Moved(dry)
		if n := blows(1); n != 0 || target() != (entity.UUID{}) {
			t.Error("it follows farther than 8 blocks")
		}
		if n := blows(1); n != 1 || target() != wet.UUID {
			t.Errorf("%d blows for the next one", n)
		}
		s.crowd.dead = wet
		if n := blows(3); n != 0 || target() != (entity.UUID{}) {
			t.Errorf("%d blows for a dead one", n)
		}
		s.crowd.dead = nil
		if n := blows(1); n != 1 {
			t.Error("nobody is hurt any more")
		}
		s.raw(p3(0, 1, 0), "water")
		if n := blows(2); n != 0 || target() != (entity.UUID{}) {
			t.Errorf("%d blows without a whole frame", n)
		}
	})
}

// A conduit can be heard when it wakes and falls asleep, but not when its chunk is loaded again.
func TestConduitsWake(t *testing.T) {
	whereKnown(t, "minecraft:conduit", func(t *testing.T, s *scene) {
		on, off := s.b.soundNamed("minecraft:block.conduit.activate"), s.b.soundNamed("minecraft:block.conduit.deactivate")
		if on == registry.None {
			t.Skip("no sounds")
		}
		hear := func(what string, want ...registry.ID) {
			t.Helper()
			s.news.sounds = nil
			s.run(2 * conduitEvery)
			if heard := slices.DeleteFunc(s.news.sounds, func(id registry.ID) bool { return id != on && id != off }); !slices.Equal(heard, want) {
				t.Errorf("%s is heard as %v, not as %v", what, heard, want)
			}
		}
		at := s.conduit()
		change := func() {
			s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("components", nbt.NewCompound().Put("minecraft:custom_name", "Heart")))
		}
		change() // the item had a name
		hear("a new conduit", on)
		change()
		if hear("one with other data"); !s.l.entity(at).Data.(*conduit).awake {
			t.Error("other data let it fall asleep")
		}
		s.l.entity(at).Data = readConduit(s.b, nbt.NewCompound())
		hear("one that is loaded")
		s.fill(p3(0, 1, -2), p3(0, 1, 2), "water")
		s.fill(p3(-2, 3, -2), p3(2, 3, -2), "water")
		s.fill(p3(-2, 3, 2), p3(2, 3, 2), "water")
		s.fill(p3(-2, 5, 0), p3(2, 5, 0), "water")
		s.fill(p3(-2, 1, 0), p3(2, 1, 0), "water")
		s.fill(p3(-2, 1, 0), p3(-2, 5, 0), "water")
		hear("one without a frame", off)
		s.conduit()
		hear("one with a frame again", on)
	})
}

func TestConduitsTellOfTheirFrame(t *testing.T) {
	whereKnown(t, "minecraft:conduit", func(t *testing.T, s *scene) {
		at := s.conduit()
		tells := func(what string, blocks, reach int32, active, hunting bool) {
			t.Helper()
			answer, _ := s.b.Order(s.l.Level, at, "conduit", nil)
			about, _ := answer.(*nbt.Compound)
			frame, _ := about.Get("frame")
			list, _ := frame.([]int32)
			far, _ := about.Int32("range")
			on, _ := about.Bool("active")
			hunts, _ := about.Bool("hunting")
			if int32(len(list)) != blocks*3 || far != reach || on != active || hunts != hunting {
				t.Errorf("%s: %s, want %d blocks, a range of %d, %v, %v", what, nbt.Format(about), blocks, reach, active, hunting)
			}
			for i := 0; i+2 < len(list); i += 3 {
				if p := p3(list[i], list[i+1], list[i+2]); p != p3(0, 1, 0) && !s.l.b.table.In(s.l.get(p), s.b.tags.ConduitFrame) {
					t.Errorf("%s: %s is no frame", what, s.text(p))
				}
			}
		}
		tells("not yet awake", 0, 0, false, false) // measured on Paper: it tells what it has found at its last look
		s.run(2 * conduitEvery)
		tells("a whole frame", 42, 96, true, true)
		s.b.SetEntityData(s.l.Level, at, s.b.Saved(s.l.Level, at))
		tells("with data of a plugin", 42, 96, true, true)
		s.raw(p3(0, 1, 0), "water")
		tells("just one block less", 42, 96, true, true)
		s.run(2 * conduitEvery)
		tells("one block less", 41, 80, true, false)
		n := 41
		framing(at, func(_ int, p pos) {
			if n > 15 && p != p3(0, 1, 0) {
				s.raw(p, "water")
				n--
			}
		})
		s.run(2 * conduitEvery)
		tells("too few", 15, 32, false, false)
		s.put(p3(1, 3, 0), "stone")
		s.run(2 * conduitEvery)
		tells("without water", 0, 0, false, false)
		if _, ok := s.b.Order(s.l.Level, p3(0, 1, 0), "conduit", nil); ok {
			t.Error("water is a conduit")
		}
	})
}

// Nobody of the crowd is always the target of a new conduit.
func TestConduitsChooseAnybody(t *testing.T) {
	whereKnown(t, "minecraft:conduit", func(t *testing.T, s *scene) {
		at := s.conduit()
		for _, x := range []float64{-0.5, 1.5} {
			s.crowd.add("stray", geom.Vec3{X: x, Y: 3, Z: 1.5})
		}
		chosen := map[entity.UUID]int{}
		for range 40 {
			s.l.entity(at).Data = &conduit{}
			s.run(conduitEvery)
			chosen[s.l.entity(at).Data.(*conduit).prey]++
		}
		if len(chosen) != 2 || chosen[entity.UUID{}] != 0 {
			t.Errorf("chosen are %v", chosen)
		}
	})
}

// Some beings appear like monsters, but no conduit fights them.
func TestConduitsKnowMonsters(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld")
		for name, fights := range map[string]bool{
			"zombie": true, "drowned": true, "guardian": true, "ender_dragon": true, "slime": true, "zombified_piglin": true, "creaking": true, "enderman": true, "hoglin": true, "frostbite": true,
			"camel_husk": false, "zombie_horse": false, "zombie_nautilus": false, "sulfur_cube": false, "cow": false, "player": false, "iron_golem": false, "armor_stand": false, "strider": false,
		} {
			if id := d.ID("minecraft:entity_type", key.MC(name)); id != registry.None && s.b.known.monsters[id] != fights {
				t.Errorf("%s: %v", name, !fights)
			}
		}
	})
}

func TestConduits(t *testing.T) {
	whereKnown(t, "minecraft:conduit", func(t *testing.T, s *scene) {
		s.fill(p3(-2, 1, -2), p3(2, 5, 2), "water")
		for y := int32(1); y <= 5; y++ {
			for z := int32(-2); z <= 2; z++ {
				if y == 1 || y == 5 || z == -2 || z == 2 {
					s.raw(p3(0, y, z), "prismarine")
				}
			}
		}
		s.put(p3(0, 3, 0), "conduit[waterlogged=true]")
		p := s.player()
		p.stand(1.5, 3, 1.5, 0, 0)
		s.run(conduitEvery)
		if len(s.crowd.ailing) != 1 || s.crowd.ailing[0] != "minecraft:conduit_power" {
			t.Errorf("the conduit gives %v", s.crowd.ailing)
		}
		s.raw(p3(0, 1, 0), "stone")
		s.run(conduitEvery)
		if len(s.crowd.ailing) != 1 {
			t.Error("a frame of 15 blocks is enough")
		}
	})
}

// Measured with the command for block data in two versions.
func TestNamesInBlockData(t *testing.T) {
	c := func(pairs ...any) *nbt.Compound {
		c := nbt.NewCompound()
		for i := 0; i < len(pairs); i += 2 {
			c.Put(pairs[i].(string), pairs[i+1])
		}
		return c
	}
	list := func(x ...any) *nbt.List { return nbt.NewList(nbt.CompoundKind, x...) }
	whereKnown(t, "minecraft:trial_spawner", func(t *testing.T, s *scene) {
		at := p3(0, 1, 0)
		for _, x := range []struct {
			block     string
			set, want *nbt.Compound
		}{
			{"barrel", c("LootTable", "chests/igloo_chest"), c("LootTable", "minecraft:chests/igloo_chest")},
			{"hopper", c("LootTable", "x:y"), c("LootTable", "x:y")},
			{"dispenser", c("LootTable", "A b"), c()},
			{"skeleton_skull", c("note_block_sound", "block.stone.break"), c("note_block_sound", "minecraft:block.stone.break")},
			{"beacon", c("primary_effect", "speed", "secondary_effect", "regeneration"), c("primary_effect", "minecraft:speed", "secondary_effect", "minecraft:regeneration")},
			{
				"spawner", c("SpawnData", c("entity", c("id", "pig", "Passengers", list(c("id", "cow"))), "equipment", c("loot_table", "equipment/trial_chamber"))),
				c("SpawnData", c("entity", c("id", "minecraft:pig", "Passengers", list(c("id", "cow"))), "equipment", c("loot_table", "minecraft:equipment/trial_chamber"))),
			},
			{"spawner", c("SpawnData", c("entity", c("id", "Pig"))), c("SpawnData", c("entity", c()))},
			{"spawner", c("SpawnPotentials", list(c("weight", int32(1), "data", c("entity", c("id", "pig"))))), c("SpawnPotentials", list(c("weight", int32(1), "data", c("entity", c("id", "minecraft:pig")))))},
			{"trial_spawner", c("normal_config", "trial_chamber/breeze/normal"), c("normal_config", "minecraft:trial_chamber/breeze/normal")},
			{
				"trial_spawner", c("normal_config", c("loot_tables_to_eject", list(c("data", "chests/igloo_chest", "weight", int32(1))))),
				c("normal_config", c("loot_tables_to_eject", list(c("data", "minecraft:chests/igloo_chest", "weight", int32(1))))),
			},
			{"vault", c("config", c("loot_table", "chests/igloo_chest")), c("config", c("loot_table", "minecraft:chests/igloo_chest"))},
			{"white_banner", c("patterns", list(c("pattern", "creeper", "color", "red"))), c("patterns", list(c("pattern", "minecraft:creeper", "color", "red")))},
		} {
			if s.data.ID("minecraft:block", key.MC(x.block)) == registry.None {
				continue // of the facts made by hand
			}
			s.put(at, "air")
			s.put(at, x.block)
			before := x.set.Clone()
			s.b.SetEntityData(s.l.Level, at, x.set)
			saved := s.b.EntityData(s.l.Level, at)
			for name, want := range x.want.All() {
				if got, _ := saved.Get(name); !nbt.Equal(got, want) {
					t.Errorf("%s: %s is %v, want %v", x.block, name, got, want)
				}
			}
			if x.want.Len() == 0 && saved.Has("LootTable") {
				t.Errorf("%s: %v", x.block, saved)
			}
			if !nbt.Equal(before, x.set) {
				t.Errorf("%s: the data of the command have changed", x.block)
			}
		}
	})
}
