package entities

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// dispense uses one of two items with a dispenser at 0 64 0 that looks to the south, and returns how many are left.
func (b *lab) dispense(kind string, st item.Stack) (left int32, ok bool) {
	d := Dispenser{Level: b.level, At: geom.BlockPos{Y: 64}, Way: geom.South, Item: st.WithCount(2), How: &registry.Dispense{Power: 1.1, Uncertainty: 6, Scale: 0.7}}
	rest, ok := b.Dispense(kind, d)
	return rest.Count, ok
}

func TestDispensersMakeEntities(t *testing.T) {
	b := newMeadow(t, nil)
	left, ok := b.dispense("shoot_projectile", b.stack("arrow", 1))
	arrows := b.of("arrow")
	if !ok || left != 1 || len(arrows) != 1 {
		t.Fatalf("%v, %d items left, %d arrows", ok, left, len(arrows))
	}
	if v := arrows[0].Body.Vel; v.Z < 0.9 || math.Abs(v.X) > 0.2 || arrows[0].Logic.(*Projectile).Pickup != Anybody {
		t.Errorf("an arrow flies with %+v", v)
	}
	if _, ok := b.dispense("shoot_projectile", b.stack("stone", 1)); ok {
		t.Error("shoots a stone")
	}

	left, ok = b.dispense("spawn_mob", b.stack("cow_spawn_egg", 1))
	if cows := b.of("cow"); !ok || left != 1 || len(cows) != 1 || cows[0].Body.Pos != (geom.Vec3{X: 0.5, Y: 64, Z: 1.5}) {
		t.Errorf("%v, %d eggs left, the cows are %+v", ok, left, cows)
	}

	if _, ok := b.dispense("place_boat", b.stack("oak_boat", 1)); ok {
		t.Error("a boat on the ground")
	}
	b.blocks.Put(0, 63, 1, "water")
	left, ok = b.dispense("place_boat", b.stack("oak_boat", 1))
	if boats := b.of("oak_boat"); !ok || left != 1 || len(boats) != 1 || boats[0].Body.Pos != (geom.Vec3{X: 0.5, Y: 64.5, Z: 1.75}) {
		t.Errorf("%v, %d boats left, those in the water are %+v", ok, left, boats)
	}

	if _, ok := b.dispense("place_minecart", b.stack("minecart", 1)); ok {
		t.Error("a minecart without rails")
	}
	b.blocks.Put(0, 64, 1, "rail[shape=east_west]")
	left, ok = b.dispense("place_minecart", b.stack("minecart", 1))
	if carts := b.of("minecart"); !ok || left != 1 || len(carts) != 1 || carts[0].Body.Pos != (geom.Vec3{X: 0.5, Y: 64.1, Z: 1.625}) {
		t.Errorf("%v, %d minecarts left, those on the rails are %+v", ok, left, carts)
	}
}

func TestShearsCutHeldLeads(t *testing.T) {
	b, c, _ := newGallery(t)
	b.blocks.Fill(-8, 64, -8, 8, 70, 8, "air")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "shears", 1)
	sheep, wool := b.put("sheep", 0.5, 64, 1.5)
	cow, _ := b.put("cow", 3.5, 64, 3.5)
	pig, _ := b.put("pig", -2.5, 64, 3.5)
	equal(t, "tied", b.Lead(cow, sheep), true)
	equal(t, "tied, too", b.Lead(pig, sheep), true)
	b.used()
	b.audience.near = nil
	equal(t, "a click", b.Interact(p, sheep, Touch{}), true)
	equal(t, "leads", len(b.of("item")), 2)
	equal(t, "wear", b.used(), 1)
	c.heard(t, "untie SHEAR", "untie SHEAR")
	if list := b.soundsOf("item.shears.snip"); wool.Nature.(*Sheep).Sheared || len(list) != 1 || list[0].Source != sourcePlayers {
		t.Errorf("shorn %t, sounds %+v", wool.Nature.(*Sheep).Sheared, list)
	}
	equal(t, "the next click", b.Interact(p, sheep, Touch{}), true)
	equal(t, "shorn", wool.Nature.(*Sheep).Sheared, true)
}

// As recorded on the official server.
func TestDispensersPlaces(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			kind, item string
			way        geom.Face
			state      string
			below      bool // the state is below the block in front
			want       geom.Vec3
		}{
			{"place_boat", "oak_boat", geom.South, "water", true, geom.Vec3{X: 0.5, Y: 80.5, Z: 1.75}},
			{"place_boat", "oak_boat", geom.Down, "water", false, geom.Vec3{X: 0.5, Y: 80.375, Z: 0.5}},
			{"place_boat", "oak_boat", geom.Up, "water", false, geom.Vec3{X: 0.5, Y: 82.625, Z: 0.5}},
			{"place_minecart", "minecart", geom.South, "rail", true, geom.Vec3{X: 0.5, Y: 79.1, Z: 1.625}},
			{"place_minecart", "minecart", geom.South, "rail[shape=ascending_south]", false, geom.Vec3{X: 0.5, Y: 80.6, Z: 1.625}},
			{"place_minecart", "minecart", geom.Down, "rail", false, geom.Vec3{X: 0.5, Y: 79.1, Z: 0.5}},
			{"place_minecart", "minecart", geom.Up, "rail", false, geom.Vec3{X: 0.5, Y: 81.1, Z: 0.5}},
			{"spawn_mob", "cow_spawn_egg", geom.South, "smooth_stone_slab", false, geom.Vec3{X: 0.5, Y: 80.5, Z: 1.5}},
			{"spawn_mob", "cow_spawn_egg", geom.South, "oak_fence", false, geom.Vec3{X: 0.5, Y: 80, Z: 1.5}},
			{"spawn_mob", "cow_spawn_egg", geom.South, "stone", false, geom.Vec3{X: 0.5, Y: 81, Z: 1.5}},
			{"spawn_mob", "cow_spawn_egg", geom.South, "oak_fence", true, geom.Vec3{X: 0.5, Y: 80.5, Z: 1.5}},
			{"spawn_mob", "cow_spawn_egg", geom.Down, "smooth_stone_slab", false, geom.Vec3{X: 0.5, Y: 79.5, Z: 0.5}},
			{"spawn_mob", "cow_spawn_egg", geom.Up, "smooth_stone_slab", false, geom.Vec3{X: 0.5, Y: 81, Z: 0.5}},
		} {
			up := int32(i) * 10
			d := Dispenser{Level: b.level, At: geom.BlockPos{Y: 80 + up}, Way: c.way, Item: b.stack(c.item, 1), How: &registry.Dispense{}}
			at := beside(d.At, c.way)
			if c.below {
				at = beside(at, geom.Down)
			}
			b.blocks.Fill(at.X-1, at.Y, at.Z-1, at.X+1, at.Y, at.Z+1, "stone") // no room is asked for
			b.blocks.Put(at.X, at.Y, at.Z, c.state)
			_, ok := b.Dispense(c.kind, d)
			c.want.Y += float64(up)
			var got geom.Vec3
			for _, e := range b.of(strings.TrimSuffix(c.item, "_spawn_egg")) {
				if math.Abs(e.Body.Pos.Y-c.want.Y) < 4 {
					got = e.Body.Pos
				}
			}
			if !ok || math.Abs(got.X-c.want.X)+math.Abs(got.Y-c.want.Y)+math.Abs(got.Z-c.want.Z) > 1e-6 {
				t.Errorf("%s with %s to the side %v: %v, at %v, want %v", c.item, c.state, c.way, ok, got, c.want)
			}
		}
	})
}

// Since 26.4 the component tells the kind, on any item. Before that only the item does.
func TestDispensersMakeVehiclesOfAnyItem(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		told := b.data.Version.Protocol >= toldKinds
		of := func(name, id string) item.Stack {
			return b.env.Items.With(b.stack(name, 1), b.data.ID(components, "minecraft:entity_data"), nbt.NewCompound().Put("id", id))
		}
		b.blocks.Put(0, 63, 1, "water")
		_, ok := b.dispense("place_boat", of("stick", "minecraft:oak_boat"))
		if boats := len(b.of("oak_boat")); ok != told || (boats == 1) != told {
			t.Errorf("a stick makes %d boats: %v", boats, ok)
		}
		if _, ok := b.dispense("place_boat", of("stick", "minecraft:cow")); ok {
			t.Error("a stick makes a boat that is a cow")
		}
		bare := b.stack("oak_boat", 1)
		bare.Patch = &item.Patch{Removed: []registry.ID{b.data.ID(components, "minecraft:entity_data")}}
		if _, ok := b.dispense("place_boat", bare); ok == told {
			t.Errorf("a boat without the component makes one: %v", ok)
		}
		b.blocks.Put(0, 64, 1, "rail[shape=east_west]")
		_, ok = b.dispense("place_minecart", of("stick", "minecraft:chest_minecart"))
		if carts := len(b.of("chest_minecart")); ok != told || (carts == 1) != told {
			t.Errorf("a stick makes %d minecarts: %v", carts, ok)
		}
	})
}

func TestShotsLeaveDispensersWhereTheyShould(t *testing.T) {
	b := newMeadow(t, nil)
	for way, want := range map[geom.Face]geom.Vec3{geom.South: {X: 0.75, Y: 64.6, Z: 1.4}, geom.Up: {X: 0.75, Y: 65.3, Z: 0.7}} {
		how := &registry.Dispense{Scale: 0.7, OffsetX: 0.25, OffsetY: 0.1, OffsetZ: 0.2}
		before := len(b.of("snowball"))
		if _, ok := b.Dispense("shoot_projectile", Dispenser{Level: b.level, At: geom.BlockPos{Y: 64}, Way: way, Item: b.stack("snowball", 1), How: how}); !ok {
			t.Fatal("nothing is shot")
		}
		balls := b.of("snowball")
		if at := balls[before].Body.Pos; math.Abs(at.X-want.X)+math.Abs(at.Y-want.Y)+math.Abs(at.Z-want.Z) > 1e-6 {
			t.Errorf("a shot to the side %v starts at %v, want %v", way, at, want)
		}
	}
}

// A behaviour of a file tells the force of each of its steps.
func TestWhatFallsHasTheForceOfItsStep(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		how := &registry.Dispense{Kinds: []string{"grow_plant", "shoot_projectile"}, Steps: []registry.Dispense{{}, {Power: 2.5}}}
		from := b.HangItem(b.level, geom.Vec3{X: 0.5, Y: 90, Z: 0.5}, b.stack("arrow", 1), 5)
		equal(t, "it goes", b.LetGo(from, func(item.Stack) *registry.Dispense { return how }), true)
		arrows := b.of("arrow")
		if len(arrows) != 1 || math.Abs(arrows[0].Body.Vel.Y+2.5) > 1e-6 {
			t.Errorf("%d arrows, want one that falls with 2.5", len(arrows))
		}
	})
}

func TestDispensersReachEntities(t *testing.T) {
	b := newMeadow(t, nil)
	plate := b.stack("iron_chestplate", 1)
	if _, ok := b.dispense("equip", plate); ok {
		t.Error("nobody wears a chestplate")
	}
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	left, ok := b.dispense("equip", plate)
	if !ok || left != 1 || p.Inventory.Get(inventorySlots[Chest]) != plate {
		t.Errorf("%v, %d left, Anna wears %+v", ok, left, p.Inventory.Get(inventorySlots[Chest]))
	}
	if _, ok := b.dispense("equip", plate); ok {
		t.Error("a second chestplate for Anna")
	}
	e, z := b.put("zombie", 0.5, 64, 1.5)
	if _, ok := b.dispense("equip", plate); ok {
		t.Error("a zombie that picks nothing up wears a chestplate")
	}
	e.Extra.PutBool(mayGather, true)
	if _, ok := b.dispense("equip", plate); !ok || z.Gear[Chest] != plate || !z.Stays {
		t.Errorf("a zombie wears %+v", z.Gear[Chest])
	}

	shears := b.stack("shears", 1)
	if _, ok := b.dispense("shear", shears); ok {
		t.Error("a zombie is shorn")
	}
	_, s := b.put("sheep", 0.5, 64, 1.5)
	if _, ok := b.dispense("shear", shears); !ok || !s.Nature.(*Sheep).Sheared {
		t.Error("a sheep keeps its wool")
	}
	equal(t, "wear of the shears", b.used(), 1)
	if _, ok := b.dispense("shear", shears); ok {
		t.Error("a sheep is shorn twice")
	}
	if _, ok := b.dispense("unheard_of", shears); ok {
		t.Error("something unknown happens")
	}
}

func TestDispensersDressMobsThatPickThingsUp(t *testing.T) {
	const always, never = "always", "never"
	everyVersion(t, func(t *testing.T, b *lab) {
		kinds := map[string]string{
			"zombie": "", "skeleton": "", "creeper": "", "enderman": "", "cow": "", "villager": "", "piglin": "", "bat": "", "iron_golem": "", "horse": "", "llama": "", "wolf": "", "nautilus": "",
			"pillager": always, "allay": never, "panda": never, "dolphin": never, "fox": never, "happy_ghast": never,
		}
		if b.Types.ID("minecraft:sulfur_cube") != registry.None {
			kinds["sulfur_cube"] = never
		}
		for kind, when := range kinds {
			for _, may := range []bool{false, true} {
				for name, slot := range map[string]uint8{"iron_helmet": Head, "elytra": Chest, "shield": OffHand} {
					e, m := b.put(kind, 0.5, 64, 1.5)
					e.Extra.PutBool(mayGather, may)
					m.Stays = false
					_, ok := b.dispense("equip", b.stack(name, 1))
					want := when == always || may && when != never
					if ok != want || m.Gear[slot].Count > 0 != want || want && !m.Stays {
						t.Errorf("%s on a %s that picks things up (%v): %v, it wears %+v", name, kind, may, ok, m.Gear[slot])
					}
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}

// Armor that is only for some kinds makes a difference for mounts alone. Not even tame wolves are dressed.
func TestDispensersDressWolvesThatPickThingsUp(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		only := b.with(b.stack("iron_helmet", 1), "minecraft:equippable", nbt.NewCompound().Put("slot", "head").Put("allowed_entities", nbt.NewList(nbt.String, "minecraft:zombie", "minecraft:horse")))
		for _, x := range []struct {
			kind string
			st   item.Stack
			slot uint8
		}{{"wolf", b.stack("wolf_armor", 1), BodyArmor}, {"zombie", only, Head}, {"horse", only, Head}} {
			for _, tame := range []bool{false, true} {
				for _, may := range []bool{false, true} {
					e, m := b.put(x.kind, 0.5, 64, 1.5)
					switch n := m.Nature.(type) {
					case *Wolf:
						if tame {
							n.Owner = b.newUUID()
						}
					case interface{ self() *Steed }:
						n.self().Tamed = tame
					}
					e.Extra.PutBool(mayGather, may)
					if _, ok := b.dispense("equip", x.st); ok != may || m.Gear[x.slot].Count > 0 != may {
						t.Errorf("%s, tame %v, that picks things up (%v): %v, it wears %+v", x.kind, tame, may, ok, m.Gear[x.slot])
					}
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}

// Shears cut everything that is tied to the first being in front, and leave its wool alone.
func TestDispensersCutLeads(t *testing.T) {
	b, c, _ := newGallery(t)
	b.blocks.Fill(-8, 64, -8, 8, 70, 8, "air")
	shears := b.stack("shears", 1)
	tie := func(e, to *entity.Entity) {
		t.Helper()
		equal(t, "tied", b.Lead(e, to), true)
	}
	clear := func() {
		for _, e := range b.of("item") {
			b.exit(e, entity.Discarded)
		}
	}
	cut := func(what string, leads int, ok bool) {
		t.Helper()
		b.used()
		_, did := b.dispense("shear", shears)
		equal(t, what+" works", did, ok)
		equal(t, what+" leaves leads", len(b.of("item")), leads)
		equal(t, what+" wears", b.used(), map[bool]int32{true: 1}[ok])
		clear()
	}
	sheep, wool := b.put("sheep", 0.5, 64, 1.5)
	cow, _ := b.put("cow", 3.5, 64, 3.5)
	pig, _ := b.put("pig", -2.5, 64, 3.5)
	tie(sheep, cow)
	tie(pig, sheep)
	cut("a sheep between two others", 2, true)
	if wool.Nature.(*Sheep).Sheared || b.HolderOf(sheep) != nil || b.HolderOf(pig) != nil {
		t.Error("the sheep is shorn or still tied")
	}
	if _, ok := b.dispense("shear", shears); !ok || !wool.Nature.(*Sheep).Sheared {
		t.Error("the sheep keeps its wool")
	}
	clear()
	cut("a bare sheep", 0, false)
	b.exit(sheep, entity.Discarded)

	other, _ := b.put("cow", 0.4, 64, 1.5)
	next, _ := b.put("pig", 0.6, 64, 1.5)
	tie(other, cow)
	tie(next, cow)
	cut("the first of two", 1, true)
	cut("the second of two", 1, true)
	b.exit(other, entity.Discarded)
	b.exit(next, entity.Discarded)

	anna, _ := b.join("Anna", 0.5, 64, 1.5)
	tie(cow, anna.Entity)
	b.audience.near = nil
	cut("a player who leads a cow", 1, true)
	snips := 0
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == "minecraft:item.shears.snip" {
			snips++
			equal(t, "a player sounds as", x.Source, sourcePlayers)
		}
	}
	equal(t, "snips at a player", snips, 1)
	b.exit(anna.Entity, entity.Discarded)

	b.blocks.Put(0, 64, 1, "oak_fence")
	knot := b.knotAt(b.rooms[0], geom.BlockPos{Y: 64, Z: 1})
	tie(cow, knot)
	tie(pig, knot)
	cut("a knot", 2, true)
	if alive(knot) {
		t.Error("the knot stays")
	}
	b.blocks.Put(0, 64, 1, "air")

	boat := b.launch("oak_boat", 0.5, 64, 1.5)
	tie(boat, cow)
	cut("a boat", 1, true)
	c.heard(t, "untie SHEAR", "untie SHEAR", "untie SHEAR", "untie SHEAR", "untie SHEAR", "untie SHEAR", "untie SHEAR", "untie SHEAR")
	for range 50 {
		tie(boat, cow)
		b.dispense("shear", shears)
	}
	for _, e := range b.of("item") { // as fast as 30 of them on the official server
		if v := e.Body.Vel; math.Abs(v.X) > 0.1 || math.Abs(v.Z) > 0.1 || v.Y != 0.2 {
			t.Errorf("a lead flies off with %v", v)
		}
	}
	clear()
	tie(boat, cow)
	c.forbids = true
	cut("a boat that a plugin wants tied", 0, false)
	equal(t, "holder", b.HolderOf(boat), cow)
}

func TestDispensersSoundOfEntities(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		front := geom.Vec3{X: 0.5, Y: 64, Z: 1.5}
		heard := func(name string) (list []*out.Sound) {
			for _, m := range b.audience.near {
				if x, ok := m.(*out.Sound); ok && strings.HasSuffix(string(x.Name), name) {
					list = append(list, x)
				}
			}
			b.audience.near = nil
			return list
		}

		b.blocks.Put(0, 64, 1, "stone")
		_, ok := b.dispense("spawn_mob", b.stack("cow_spawn_egg", 1))
		if cows := b.of("cow"); !ok || len(cows) != 1 || cows[0].Body.Pos != (geom.Vec3{X: 0.5, Y: 65, Z: 1.5}) {
			t.Errorf("an egg in front of stone: %v, %+v", ok, cows)
		}
		if n := len(heard(".ambient")); n != 1 {
			t.Errorf("a cow out of an egg calls %d times", n)
		}
		b.blocks.Put(0, 64, 1, "air")

		if e := b.Hatch(b.level, nil, b.stack("cod_bucket", 1), front, FromBucket); e == nil {
			t.Error("no cod")
		}
		if n := len(heard("cod.ambient")); n != 1 {
			t.Errorf("a cod out of a bucket calls %d times", n)
		}

		_, ok = b.dispense("place_armor_stand", b.stack("armor_stand", 1))
		want := 0
		if b.has("minecraft:frostbite") {
			want = 1
		}
		sheep, _ := b.put("sheep", 0.5, 64, 1.5)
		sheep.Set(b.known.silent, true)
		if _, ok := b.dispense("shear", b.stack("shears", 1)); !ok {
			t.Error("the sheep keeps its wool")
		}
		near := b.audience.near
		if list := heard("sheep.shear"); len(list) != 1 || list[0].Source != sourceBlocks {
			t.Errorf("shearing a silent sheep makes the sounds %+v", list)
		}
		wool, _ := b.put("sheep", 4.5, 64, 4.5)
		b.Shear(wool, &Shears{}) // by a plugin
		if list := heard("sheep.shear"); len(list) != 1 || list[0].Source == sourceBlocks {
			t.Errorf("shearing by a plugin makes the sounds %+v", list)
		}
		b.audience.near = near
		if list := heard("armor_stand.place"); !ok || len(list) != want || want > 0 && list[0].Source != sourceBlocks {
			t.Errorf("%v, an armor stand makes the sounds %+v, want %d", ok, list, want)
		}
	})
}

// As recorded on the official server.
func TestSulfurCubesDropBlocksFromTheirTop(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for kind, tool := range map[string]string{"equip_sulfur_cube": "dirt", "shear": "shears"} {
			e, _, _ := b.sulfur("stone", 0.5, 64, 1.5)
			if _, ok := b.dispense(kind, b.stack(tool, 1)); !ok {
				t.Errorf("%s does nothing", kind)
			}
			if list := b.of("item"); len(list) != 1 || math.Abs(list[0].Body.Pos.Y-64.98) > 0.001 {
				t.Errorf("%s: %d items, a cube of %v", kind, len(list), e.Body.Size)
			} else {
				b.Vanish(list[0])
			}
			b.Vanish(e)
		}
	}, "sulfur_cube")
}
