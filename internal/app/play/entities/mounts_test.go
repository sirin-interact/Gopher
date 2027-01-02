package entities

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

var allMounts = []string{"horse", "donkey", "mule", "skeleton_horse", "zombie_horse", "llama", "trader_llama", "camel", "camel_husk", "pig", "strider"}

// everyVersion runs a test with the data of all versions.
func everyVersion(t *testing.T, f func(t *testing.T, b *lab)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) { f(t, newPackLab(t, v, &testSky{})) })
	}
}

// tamely puts a tame mount into the world, with a saddle where it wears one.
func (b *lab) tamely(name string, x, z float64) (*entity.Entity, *Mob) {
	e, m := b.put(name, x, 64, z)
	if x, ok := m.Nature.(interface{ self() *Steed }); ok {
		x.self().Tamed = true
	}
	if b.data.Tagged(entityTypes, "minecraft:can_equip_saddle", e.Type) {
		m.Gear[Saddle] = b.stack("saddle", 1)
	}
	return e, m
}

// packStores gives beings the same slots as the server does.
type packStores struct {
	*testStores
	items *item.Catalog
}

func (s packStores) Hold(slots int) Hold { return inventory.New(s.items, slots) }

// bagged lists what a being carries besides its gear.
func (b *lab) bagged(e *entity.Entity) (list []item.Stack) {
	if v := b.Bag(e); v != nil {
		for i := range v.Len() {
			if st := v.Get(i); st.Count > 0 {
				list = append(list, st)
			}
		}
	}
	return list
}

// offers lets a player use some items on a being, and returns how many are left.
func (b *lab) offers(p *Player, e *entity.Entity, name string, n int32, sneaks bool) int32 {
	if name == "" {
		p.Inventory.Set(p.Held, item.Stack{})
		p.wear(b.Entities)
	} else {
		b.hold(p, name, n)
	}
	b.Interact(p, e, Touch{Sneaks: sneaks})
	return p.Inventory.Get(p.Held).Count
}

// hears reports whether players have heard a sound since the last call.
func (b *lab) hears(name string) bool {
	list := b.audience.near
	b.audience.near = nil
	return slices.ContainsFunc(list, func(m out.Message) bool {
		x, ok := m.(*out.Sound)
		return ok && x.Name == key.MC(name) && x.ID != registry.None
	})
}

func TestMountsOfEveryVersion(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		for i, name := range allMounts {
			for _, why := range []Reason{Naturally, Hatched} {
				e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: float64(i*3) - 15, Y: 64, Z: 4.5}, why)
				if m := e.Logic.(*Mob); m.kind == nil || m.kind.diet != "" && len(m.kind.food) == 0 {
					t.Fatalf("%s has no mind or no food", name)
				}
				for _, sound := range []string{"ambient", "hurt", "death"} {
					b.audience.near = nil
					b.call(e, sound)
					if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None {
						t.Errorf("no sound %s for %s: %v", sound, name, x)
					}
				}
				b.again(e)
			}
		}
		b.pass(1)
		for _, e := range b.of("zombie") { // that ride on horses and strike back at llamas
			b.exit(e, entity.Discarded)
		}
		b.pass(200)
		for _, name := range allMounts {
			if name == "strider" { // it freezes, but lives
				equal(t, "cold striders", b.of(name)[0].Logic.(*Mob).Nature.(*Strider).cold, true)
			}
			if name != "zombie_horse" && len(b.of(name)) < 2 {
				t.Errorf("%d of type %s are left", len(b.of(name)), name)
			}
		}
	})
}

func TestMountsKeepTheirFile(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		stack := func(id string, slot int8) *nbt.Compound {
			return nbt.NewCompound().Put("id", id).Put("count", int32(2)).Put("Slot", slot)
		}
		for _, name := range allMounts {
			c := nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 64, Z: 2.5})).
				Put("Temper", int32(12)).PutBool("Bred", true).PutBool("Tame", true).
				Put("Variant", int32(2)).Put("Strength", int32(4)).PutBool("ChestedHorse", slices.Contains([]string{"donkey", "mule", "llama", "trader_llama"}, name)).
				Put("SkeletonTrapTime", int32(77)).PutBool("SkeletonTrap", true).
				Put("DespawnDelay", int32(500)).
				Put("LastPoseTick", int64(-900)).PutBool("EatingHaystack", false).
				Put("Items", nbt.NewList(nbt.CompoundKind, stack("minecraft:stone", 0), stack("minecraft:dirt", 9), stack("other:thing", 11)))
			if b.has("minecraft:frostbite") {
				c.Put("item_based_steering", nbt.NewCompound().PutBool("boosting", true).Put("boost_time", int32(20)).Put("boost_time_total", int32(300)))
			}
			e, err := b.Load(c.Clone())
			if err != nil {
				t.Fatal(err)
			}
			saved := b.again(e)
			for k, want := range c.All() {
				if got, _ := saved.Get(k); !nbt.Equal(got, want) {
					t.Errorf("%s: %s is %s, want %s", name, k, nbt.Format(got), nbt.Format(want))
				}
			}
		}
	})
}

// TestSavedRuns loads animals that run faster. Files tell of it since 26.4, and it goes on as soon as somebody steers them.
func TestSavedRuns(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, stick := range map[string]string{"pig": "carrot_on_a_stick", "strider": "warped_fungus_on_a_stick"} {
			run := func(on bool, over, lasts int32) string {
				return nbt.Format(nbt.NewCompound().PutBool("boosting", on).Put("boost_time", over).Put("boost_time_total", lasts))
			}
			saved := func(e *entity.Entity) string {
				v, _ := b.Save(e).Get("item_based_steering")
				return nbt.Format(v)
			}
			plain, _ := b.tamely(name, 9.5, 0.5)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e := b.load(t, name, geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, "item_based_steering", nbt.NewCompound().PutBool("boosting", true).Put("boost_time", int32(20)).Put("boost_time_total", int32(60)))
			m := e.Logic.(*Mob)
			m.Gear[Saddle] = b.stack("saddle", 1)
			b.hold(p, stick, 1)
			b.Mount(p.Entity, e)
			told := b.Types.Of(e.Type, b.data.Entities[e.Type].Class, "DATA_BOOST_TIME")
			if !b.has("minecraft:frostbite") {
				equal(t, name+": runs at once", b.UseItem(p, false), true)
				m.dash = dash{over: 59, lasts: 60}
				b.pass(2)
				equal(t, name+": runs on", m.dash.lasts, int32(60))
				b.pass(1)
				equal(t, name+": ends", m.dash.lasts, int32(0))
				b.pass(1)
				equal(t, name+": its rider hears of the end", e.Meta[told] == any(int32(0)), false)
				b.SetDash(e, math.MaxInt32)
				b.pass(1)
				equal(t, name+": runs for ever", m.dash, dash{over: 1, lasts: math.MaxInt32})
				b.exit(e, entity.Discarded)
				b.exit(p.Entity, entity.Discarded)
				continue
			}
			equal(t, name+": without a run", saved(plain), run(false, 0, 0))
			equal(t, name+": what its rider hears", e.Meta[told], any(int32(60)))
			equal(t, name+": runs twice", b.UseItem(p, false), false)
			rides := func(ticks int) string {
				for range ticks {
					b.ride(p, 0, 0, 0)
					b.pass(1)
				}
				return saved(e)
			}
			equal(t, name+": later", rides(10), run(true, 30, 60))
			b.hold(p, "stone", 1)
			equal(t, name+": without the stick", rides(10), run(true, 30, 60))
			b.hold(p, stick, 1)
			equal(t, name+": in the end", rides(31), run(true, 61, 60))
			equal(t, name+": after the end", rides(3), run(false, 62, 0))
			equal(t, name+": what its rider hears then", e.Meta[told], any(int32(0)))
			equal(t, name+": runs again", b.UseItem(p, false), true)
			b.SetDash(e, math.MaxInt32)
			equal(t, name+": for ever", rides(1), run(true, 1, math.MaxInt32))
			for _, e := range []*entity.Entity{e, plain, p.Entity} {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// newPlains is a lab with the data of a version and a real world with grass and biomes, where it can rain.
func newPlains(t *testing.T, version string, sky *testSky) *lab {
	const side = 48
	b := newPackLab(t, version, sky)
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	w, plains := world.New(dim), b.data.ID(biomes, "minecraft:plains")
	for i := range int32(4 * side * side / 256) {
		c := dim.NewColumn(geom.ChunkPos{X: i%(side/8) - side/16, Z: i/(side/8) - side/16})
		if err := w.Add(c); err != nil {
			t.Fatal(err)
		}
		for j := range int32(16 * 16 * 16) {
			c.SetBiome(j&15, 60+j>>8, j>>4&15, plains)
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.place(-side, 63, -side, side-1, 63, side-1, "grass_block")
	b.light(64)
	return b
}

// passTogether runs ticks like pass, with the regions shared out to some workers.
func (b *lab) passTogether(n, workers int) {
	b.workers = make([]worker, workers)
	tk := &tick.Tick{}
	for range n {
		b.tickLeads(tk)
		m := motion{b.Entities}
		regions := m.Regions(tk, nil)
		slices.SortFunc(regions, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
		regions = slices.Compact(regions)
		intents := make([][]tick.Intent, len(regions))
		var all sync.WaitGroup
		for w := range workers {
			all.Go(func() {
				for i := w; i < len(regions); i += workers {
					var chunks [16]geom.ChunkPos
					for j := range int32(16) {
						chunks[j] = geom.ChunkPos{X: regions[i].X<<2 + j&3, Z: regions[i].Z<<2 + j>>2}
					}
					intents[i] = m.Compute(tk, w, regions[i], chunks[:], nil)
				}
			})
		}
		all.Wait()
		list := slices.Concat(intents...)
		for i := range list {
			if in := &list[i]; in.Kind == tick.MoveEntity && b.applyMove(tk, b.level, in) {
				in.Entity = 0
			}
		}
		for i := range list {
			b.commit(tk, b.level, &list[i])
		}
		b.tickPlayers(tk)
		b.tickRiders(tk)
		b.tickEffects(tk)
		b.sweep(tk)
	}
}

func TestMountsOnManyWorkers(t *testing.T) {
	for _, v := range versions {
		var want string
		for _, workers := range []int{1, 5} {
			b := newPlains(t, v, &testSky{raining: true})
			b.place(-20, 63, -20, -6, 63, 20, "lava")
			for i := range 4 {
				p, _ := b.join(fmt.Sprint("Player", i), float64(i*12-18), 64, 10.5)
				e, _ := b.tamely("llama", float64(i*12-18), 9.5)
				b.Lead(e, p.Entity)
				b.hold(p, []string{"warped_fungus", "cactus", "hay_block", "golden_carrot"}[i], 1)
			}
			names := append([]string{"llama", "trader_llama", "wolf", "zombie"}, allMounts...)
			for i := range 150 {
				x, z := float64(i%25)*1.7-20, float64(i/25)*6-18
				e, m := b.tamely(names[i%len(names)], x, z)
				if i%4 == 0 {
					b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: b.Players()[i%4].Entity}, 1)
				}
				if m.kind != nil && m.kind.breeds && i%3 == 0 {
					b.Breed(e)
				}
			}
			b.passTogether(200, workers)
			got := b.hash()
			if want == "" {
				want = got
			}
			equal(t, fmt.Sprint(v, " with ", workers, " workers"), got, want)
		}
	}
}

func TestMountsDoNotAllocate(t *testing.T) {
	b := newPlains(t, "26.4.1", &testSky{raining: true})
	b.place(-40, 63, -40, -20, 63, 40, "lava")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for i := range 150 {
		e, _ := b.tamely(allMounts[i%len(allMounts)], float64(i%25)*3-36, float64(i/25)*8-20)
		if i == 5 {
			b.Lead(e, p.Entity)
		}
	}
	b.habitats = nil
	m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
	b.pass(200)
	var chunks []geom.ChunkPos
	for i := range int32(36) {
		chunks = append(chunks, geom.ChunkPos{X: i%6 - 3, Z: i/6 - 3})
	}
	var intents []tick.Intent
	round := func() {
		intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
		for e := range b.level.Ents.(*entity.Index).All() {
			if m, ok := e.Logic.(*Mob); ok {
				m.deeds = m.deeds[:0]
			}
		}
	}
	for range 200 {
		round()
	}
	equal(t, "allocations", testing.AllocsPerRun(300, round), 0.0)
}

// --- gear ---------------------------------------------------------------------------------------------------------------

func TestMountsWearSaddles(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range b.data.Tags[entityTypes]["minecraft:can_equip_saddle"] {
			name := string(b.data.Entities[kind].Key)[len("minecraft:"):]
			if !slices.Contains(allMounts, name) {
				continue
			}
			young, _ := b.put(name, 1.5, 64, 0.5)
			b.SetGrowth(young, -childhood)
			equal(t, name+": saddles left by a baby", b.offers(p, young, "saddle", 2, false), map[bool]int32{true: 1, false: 2}[name == "skeleton_horse"])
			b.exit(young, entity.Discarded)
			e, m := b.tamely(name, 1.5, 0.5)
			m.Gear[Saddle] = item.Stack{}
			b.audience.near = nil
			equal(t, name+": saddles left", b.offers(p, e, "saddle", 2, true), 1)
			equal(t, name+": wears one, and stays", [2]bool{m.Gear[Saddle].Count == 1, m.Stays}, [2]bool{true, m.kind.clings})
			if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None {
				t.Errorf("%s: sound %v", name, x)
			}
			equal(t, name+": saddles left by one with a saddle", b.offers(p, e, "saddle", 2, true), 2)
			b.Kill(e)
			equal(t, name+": saddles that fell", b.dropped()["minecraft:saddle"], 1)
			b.pass(30)
			for _, o := range b.of("item") {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestSaddlesWithTheirOwnSound puts on one that a data pack has given another sound.
func TestSaddlesWithTheirOwnSound(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		about, _ := b.compoundPart(b.stack("saddle", 1), wornPart).Get("allowed_entities")
		st, err := b.env.Items.Decode(nbt.NewCompound().Put("id", "minecraft:saddle").Put("count", int32(1)).Put("components", nbt.NewCompound().Put("minecraft:equippable",
			nbt.NewCompound().Put("slot", "saddle").PutBool("equip_on_interact", true).Put("equip_sound", "minecraft:item.armor.equip_wolf").Put("allowed_entities", about))))
		if err != nil {
			t.Fatal(err)
		}
		e, m := b.put("pig", 1.5, 64, 0.5)
		p.Inventory.Set(p.Held, st)
		b.audience.near = nil
		b.Interact(p, e, Touch{})
		want := key.Key("minecraft:entity.pig.saddle")
		if b.has("minecraft:frostbite") {
			want = "minecraft:item.armor.equip_wolf"
		}
		x, _ := last[*out.Sound](b.audience.near)
		equal(t, "sound", x != nil && m.Gear[Saddle].Count == 1 && x.Name == want, true)
	})
}

func TestUntamedMountsWearNothing(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, things := range map[string][]string{
			"horse": {"saddle", "iron_horse_armor"}, "zombie_horse": {"saddle", "iron_horse_armor"}, "donkey": {"saddle", "chest"}, "llama": {"white_carpet", "chest"},
		} {
			e, m := b.put(name, 1.5, 64, 0.5)
			for _, thing := range things {
				b.audience.near = nil
				equal(t, name+": left "+thing, b.offers(p, e, thing, 1, false), 1)
				x, _ := last[*out.Sound](b.audience.near)
				equal(t, name+": sound", x != nil && x.Name == key.Key("minecraft:entity."+name+".angry"), true)
				equal(t, name+": rides", p.Vehicle, 0)
				equal(t, name+": rears", steedOf(m).rears > e.Age, name != "llama")
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestMountsAreDressed(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			mob, thing string
			slot       uint8
			sound      key.Key
		}{
			{"horse", "saddle", Saddle, "entity.horse.saddle"}, {"horse", "iron_horse_armor", BodyArmor, "entity.horse.armor"}, {"llama", "white_carpet", BodyArmor, "entity.llama.swag"},
			{"pig", "saddle", Saddle, "entity.pig.saddle"}, {"camel", "saddle", Saddle, "entity.camel.saddle"}, {"strider", "saddle", Saddle, "entity.strider.saddle"},
		} {
			for _, young := range []bool{true, false} {
				e, m := b.put(c.mob, 1.5, 64, 0.5)
				if x, ok := m.Nature.(interface{ self() *Steed }); ok {
					x.self().Tamed = true
				}
				if young {
					b.SetGrowth(e, -childhood)
				}
				b.audience.near = nil
				b.offers(p, e, c.thing, 2, false)
				var sounds []key.Key
				for _, m := range b.audience.near {
					if x, ok := m.(*out.Sound); ok {
						sounds = append(sounds, x.Name)
					}
				}
				worn := m.Gear[c.slot].Count == 1 && p.Inventory.Get(p.Held).Count == 1 && slices.Equal(sounds, []key.Key{"minecraft:" + c.sound})
				equal(t, fmt.Sprint(c.mob, " wears ", c.thing, ", young ", young, " ", sounds), worn, !young || c.mob == "horse" && c.thing == "saddle")
				equal(t, fmt.Sprint(c.mob, " stays with ", c.thing), m.Stays, worn && c.slot == BodyArmor && !b.has("minecraft:sulfur_cube"))
				b.Dismount(p.Entity)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestMountsRefuseForeignGear(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, thing := range map[string]string{"horse": "white_carpet", "llama": "iron_horse_armor", "donkey": "iron_horse_armor", "camel": "iron_horse_armor"} {
			e, m := b.tamely(name, 1.5, 0.5)
			b.offers(p, e, thing, 1, false)
			equal(t, name+" wears "+thing, m.Gear[BodyArmor].Count, 0)
			b.Dismount(p.Entity)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestMountsAreShorn(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		var told []feat.Feat
		b.env.Feats = func(_ *entity.Entity, f feat.Feat) {
			if f.Kind == "minecraft:player_sheared_equipment" {
				told = append(told, f)
			}
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.tamely("horse", 1.5, 0.5)
		m.Gear[BodyArmor] = b.stack("iron_horse_armor", 1)
		b.Mount(p.Entity, e)
		q, _ := b.join("Ben", 1.5, 64, 1.5)
		b.offers(q, e, "shears", 1, false)
		equal(t, "ridden and shorn", len(b.dropped()), 0)
		b.Dismount(p.Entity)
		equal(t, "a dispenser", b.Shear(e, &Shears{Tool: b.stack("shears", 1)}), false)
		b.offers(q, e, "shears", 1, false)
		equal(t, "still wears its saddle and its armor", [2]int32{m.Gear[Saddle].Count, m.Gear[BodyArmor].Count}, [2]int32{1, 0})
		b.Interact(q, e, Touch{})
		equal(t, "armor and saddles on the ground", [2]int32{b.dropped()["minecraft:iron_horse_armor"], b.dropped()["minecraft:saddle"]}, [2]int32{1, 1})
		equal(t, "wear of the shears", b.env.Items.Damage(q.Inventory.Get(q.Held)), 2)
		equal(t, "told", len(told), 2)
		pig, _ := b.tamely("pig", 1.5, 2.5)
		b.Interact(q, pig, Touch{})
		equal(t, "saddles", b.dropped()["minecraft:saddle"], 2)
	})
}

func TestDispensersDressMounts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			mob, kind, thing string
			tame, baby, want bool
		}{
			{"horse", "equip", "saddle", true, false, true}, {"horse", "equip", "saddle", false, false, false}, {"horse", "equip", "saddle", true, true, true}, {"horse", "equip", "saddle", false, true, false},
			{"horse", "equip", "iron_horse_armor", true, true, true}, {"llama", "equip", "white_carpet", true, true, true}, {"donkey", "equip", "saddle", true, true, false},
			{"horse", "equip", "iron_horse_armor", true, false, true}, {"donkey", "equip", "iron_horse_armor", true, false, false}, {"horse", "equip", "white_carpet", true, false, false},
			{"llama", "equip", "white_carpet", true, false, true}, {"llama", "equip", "white_carpet", false, false, false}, {"llama", "equip", "saddle", true, false, false},
			{"pig", "equip", "saddle", false, false, true}, {"pig", "equip", "saddle", false, true, false}, {"strider", "equip", "saddle", false, false, true},
			{"camel", "equip", "saddle", false, false, true}, {"camel_husk", "equip", "saddle", false, false, true},
			{"donkey", "equip_chest", "chest", true, false, true}, {"mule", "equip_chest", "chest", true, false, true}, {"llama", "equip_chest", "chest", true, false, true},
			{"donkey", "equip_chest", "chest", false, false, false}, {"donkey", "equip_chest", "chest", true, true, true}, {"horse", "equip_chest", "chest", true, false, false},
			{"camel", "equip_chest", "chest", false, false, false},
			{"nautilus", "equip", "iron_nautilus_armor", true, false, true}, {"nautilus", "equip", "iron_nautilus_armor", false, false, false},
			{"happy_ghast", "equip", "white_harness", false, false, true}, {"happy_ghast", "equip", "white_harness", false, true, false},
		} {
			e, m := b.put(c.mob, 0.5, 64, 1.5)
			if x, ok := m.Nature.(interface{ self() *Steed }); ok {
				x.self().Tamed = c.tame
			} else if x, ok := m.Nature.(*Nautilus); ok && c.tame {
				x.Owner = b.newUUID()
			}
			if c.baby {
				b.SetGrowth(e, -childhood)
			}
			b.audience.near = nil
			_, ok := b.dispense(c.kind, b.stack(c.thing, 1))
			if ok != c.want {
				t.Errorf("%s on %s, tame %v, baby %v: %v", c.thing, c.mob, c.tame, c.baby, ok)
			}
			if c.kind == "equip_chest" && ok {
				_, again := b.dispense(c.kind, b.stack(c.thing, 1))
				equal(t, "a second chest", again, false)
				equal(t, "the sound of a chest", count[*out.Sound](b.audience.near) > 0, b.has("minecraft:frostbite"))
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestMountsDropTheirBagsOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, room := range map[string]int{"donkey": donkeySlots, "mule": donkeySlots, "llama": 4 * llamaRows, "trader_llama": 4 * llamaRows} {
			e, m := b.tamely(name, 1.5, 0.5)
			e.Extra.Put("Strength", int32(4))
			b.audience.near = nil
			equal(t, name+": chests left", b.offers(p, e, "chest", 2, false), 1)
			equal(t, name+": sound of a chest", b.hears("entity."+m.kind.voice+".chest"), true)
			equal(t, name+": stays", m.Stays, false)
			if b.data.Tagged(entityTypes, "minecraft:can_equip_saddle", e.Type) {
				m.Gear[Saddle] = b.stack("saddle", 1)
				SetDropChance(e, Saddle, alwaysDropped)
			}
			saddles := m.Gear[Saddle].Count
			equal(t, name+": room", b.Bag(e).Len(), room)
			equal(t, name+": its chest is seen", e.Meta[b.Types.Of(e.Type, "AbstractChestedHorse", "DATA_ID_CHEST")], any(true))
			b.offers(p, e, "chest", 1, true)
			b.Bag(e).Set(room-1, b.stack("diamond", 7))
			b.Kill(e)
			equal(t, name+": is empty", len(b.holdings(e, m)), 0)
			b.pass(pickedAfter - 1)
			got := b.dropped()
			equal(t, name+": saddles", got["minecraft:saddle"], saddles)
			equal(t, name+": chests and diamonds", [2]int32{got["minecraft:chest"], got["minecraft:diamond"]}, [2]int32{1, 7})
			for _, o := range b.of("item") {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestMountsKeepGearOfCommands kills horses that got their saddles and armor with their data. They leave as little as other mobs.
func TestMountsKeepGearOfCommands(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		const many = 400
		for range many {
			e, m := b.tamely("horse", 1.5, 0.5)
			m.Gear[BodyArmor] = b.stack("iron_horse_armor", 1)
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
		}
		b.pass(1)
		got := b.dropped()
		for _, name := range []string{"minecraft:saddle", "minecraft:iron_horse_armor"} {
			if share := float64(got[name]) / many; share < 0.04 || share > 0.14 {
				t.Errorf("%.3f of the horses leave their %s, want %.3f", share, name, usualDrop)
			}
		}
		points := int32(0)
		for _, o := range b.of("experience_orb") {
			points += o.Logic.(*Orb).Value * max(o.Logic.(*Orb).Count, 1)
		}
		if share := float64(points) / many; share < 1.7 || share > 2.3 { // from 1 to 3, whatever they wear
			t.Errorf("%.2f points for a horse", share)
		}
	})
}

// TestBagsLeaveWithTheirRider lets a player leave the game on a donkey and come back.
func TestBagsLeaveWithTheirRider(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.tamely("donkey", 1.5, 0.5)
		steedOf(m).packs(b.Entities, e, m)
		b.Bag(e).Set(3, b.stack("diamond", 7))
		equal(t, "mounts", b.Mount(p.Entity, e), true)
		file := b.SavePlayer(p)
		b.TakeVehicle(p, file)
		b.exit(p.Entity, entity.Unloaded)
		b.pass(2)
		equal(t, "donkeys and things that stay", len(b.of("donkey"))+len(b.dropped()), 0)
		q := b.NewPlayer(p.UUID, "Anna", &testInventory{s: b.Entities}, Survival)
		b.Join(q, b.LoadPlayer(q, file))
		b.pass(2)
		back := b.of("donkey")
		if len(back) != 1 || q.Vehicle != back[0].ID {
			t.Fatalf("%d donkeys, Anna rides on %d", len(back), q.Vehicle)
		}
		x := steedOf(back[0].Logic.(*Mob))
		equal(t, "diamonds", b.Bag(back[0]).Get(3).Count, 7)
		equal(t, "is tame", x.tame(), true)
		b.Kill(back[0])
		b.pass(1)
		equal(t, "diamonds that fall", b.dropped()["minecraft:diamond"], 7)
	})
}

// TestMountWindow opens the window of a mount, once there is one.
func TestMountWindow(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	shown := 0
	for _, name := range []string{"horse", "llama", "camel"} {
		wild, _ := b.put(name, 1.5, 64, 0.5)
		b.env.Saddle = nil
		b.offers(p, wild, "", 0, true)
		equal(t, "sneaks and rides", p.Vehicle, 0)
		b.env.Saddle = func(*Player, *entity.Entity, Hold) bool { shown++; return true }
		b.exit(wild, entity.Discarded)
		e, _ := b.tamely(name, 1.5, 0.5)
		b.offers(p, e, "", 0, true)
		b.Mount(p.Entity, e)
		equal(t, name+" shows its bags", b.OpenBags(p), true)
		b.Dismount(p.Entity)
		b.exit(e, entity.Discarded)
	}
	equal(t, "windows", shown, 6)
}

// --- meals and taming ---------------------------------------------------------------------------------------------------

func TestMealsOfMounts(t *testing.T) {
	meals := []struct {
		mob, food     string
		heals         float32
		grows, temper int32 // ticks and points
		love          bool
	}{
		{"horse", "sugar", 1, 600, 3, false}, {"horse", "wheat", 2, 400, 3, false}, {"horse", "apple", 3, 1200, 3, false}, {"horse", "carrot", 3, 1200, 3, false},
		{"horse", "golden_carrot", 4, 1200, 5, true}, {"horse", "golden_apple", 10, 4800, 10, true}, {"donkey", "enchanted_golden_apple", 10, 4800, 10, true},
		{"horse", "hay_block", 20, 3600, 0, false}, {"mule", "golden_carrot", 4, 1200, 5, true}, {"zombie_horse", "red_mushroom", 3, 0, 3, false},
		{"llama", "wheat", 2, 200, 3, false}, {"trader_llama", "hay_block", 10, 1800, 6, true}, {"camel", "cactus", 2, 200, 0, true}, {"camel_husk", "rabbit_foot", 2, 200, 0, false},
	}
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range meals {
			name := c.mob + " with " + c.food
			e, m := b.put(c.mob, 1.5, 64, 0.5)
			x := steedOf(m)
			b.SetHealth(e, 5)
			equal(t, name+": left", b.offers(p, e, c.food, 1, true), 0)
			b.pass(1)
			equal(t, name+": its mouth moves", e.Meta[b.Types.Of(e.Type, "AbstractHorse", "DATA_ID_FLAGS")].(int8)&steedChews != 0, !m.kind.stiff)
			equal(t, name+": health and temper", [2]float32{m.Health, float32(x.Temper)}, [2]float32{5 + c.heals, float32(c.temper)})
			equal(t, name+": love of a wild one", m.Love > 0, c.love && x.ever)
			m.Love, x.Tamed, x.Temper = 0, true, 0
			b.SetHealth(e, float32(m.Value(b.known.maxHealth)))
			left := b.offers(p, e, c.food, 1, true)
			equal(t, name+": love of a tame one", [2]bool{m.Love > 0, left == 0}, [2]bool{c.love, c.love})
			equal(t, name+": left by one that needs nothing", b.offers(p, e, c.food, 1, true), 1)
			b.offers(p, e, c.food, 1, false)
			equal(t, name+": rides with food in the hand", p.Vehicle, 0)
			b.Dismount(p.Entity)
			m.Love = 0
			b.SetGrowth(e, -20000)
			if c.mob == "camel_husk" && b.modernMounts(e) {
				c.grows = 0
			}
			left = b.offers(p, e, c.food, 1, false)
			equal(t, name+": growth", [2]int32{m.Growth, left}, [2]int32{-20000 + c.grows, map[bool]int32{true: 0, false: 1}[c.grows > 0]})
			equal(t, name+": rides a baby", p.Vehicle, 0)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestMealsOfMountsThatCarry(t *testing.T) {
	meals := []struct {
		mob, food string
		love      bool
		heals     float32
		ages      int32 // what one meal takes off the time of a foal
	}{
		{"horse", "sugar", true, 0, 2400}, {"horse", "golden_carrot", true, 0, 2400}, {"donkey", "wheat", true, 0, 2400}, {"mule", "apple", true, 0, 2400},
		{"llama", "wheat", true, 0, 2400}, {"llama", "hay_block", true, 0, 2400}, {"trader_llama", "wheat", true, 0, 2400},
		{"skeleton_horse", "wheat", true, 0, 2400}, {"zombie_horse", "red_mushroom", false, 0, 2400}, {"camel", "cactus", true, 2, 200},
	}
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range meals {
			for _, rides := range []bool{true, false} {
				name := fmt.Sprint(c.mob, " with ", c.food, ", under the player: ", rides)
				p, _ := b.join("Anna", 0.5, 64, 0.5)
				e, m := b.put(c.mob, 1.5, 64, 0.5)
				rider := p.Entity
				if !rides {
					rider, _ = b.put("chicken", 1.5, 64, 0.5)
				}
				b.Mount(rider, e)
				equal(t, name+": carries", rider.Vehicle, e.ID)
				b.SetHealth(e, 5)
				left := b.offers(p, e, c.food, 1, false)
				equal(t, name+": love, and what is left", [2]bool{m.Love > 0, left == 0}, [2]bool{c.love, c.love})
				equal(t, name+": health and temper", [2]float32{m.Health, float32(steedOf(m).Temper)}, [2]float32{5 + c.heals, 0})
				equal(t, name+": still carries", rider.Vehicle, e.ID)
				b.SetHealth(e, float32(m.Value(b.known.maxHealth)))
				equal(t, name+": left by one in love", b.offers(p, e, c.food, 1, false), 1)
				m.Love = 0
				b.SetGrowth(e, -24000)
				ages := c.ages
				if (c.mob == "skeleton_horse" || c.mob == "zombie_horse") && b.modernMounts(e) {
					ages = 0
				}
				b.offers(p, e, c.food, 1, false)
				equal(t, name+": growth", m.Growth, -24000+ages)
				b.exit(e, entity.Discarded)
				if !rides {
					b.exit(rider, entity.Discarded)
				}
				b.Leave(p)
			}
		}
	})
}

// taker removes an animal that a player wants to feed.
type taker struct {
	Quiet
	b *lab
}

func (x taker) Courting(e *entity.Entity, _ *Player, _ *int32) bool {
	x.b.exit(e, entity.Discarded)
	return true
}

func TestMealsForNobody(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.env.Listener = taker{b: b}
		e, _ := b.tamely("horse", 1.5, 0.5)
		b.SetHealth(e, 5)
		equal(t, "carrots left", b.offers(p, e, "golden_carrot", 1, false), 1)
	})
}

func TestTamingByRiding(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		told := 0
		b.env.Feats = func(_ *entity.Entity, f feat.Feat) {
			if f.Kind == "minecraft:tame_animal" {
				told++
			}
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, name := range []string{"horse", "donkey", "mule", "zombie_horse", "llama", "trader_llama"} {
			e, m := b.put(name, 1.5, 64, 0.5)
			x, most := steedOf(m), int32(100)
			if b.data.Entities[e.Type].Is("Llama") {
				most = 30
			}
			b.offers(p, e, "", 0, false)
			equal(t, name+": rides", p.Vehicle, e.ID)
			b.until(name+" throws its rider off", 4000, func() bool { return p.Vehicle == 0 })
			equal(t, name+": temper and tame", [2]int32{x.Temper, int32(switched(x.tame()))}, [2]int32{5, 0})
			b.Mount(p.Entity, e)
			x.Temper = most
			b.env.Taming = func(*entity.Entity, *Player) bool { return false }
			steedDecides(b.Entities, e, m, &deed{other: p.ID})
			equal(t, name+": when somebody objects", !x.tame() && p.Vehicle == e.ID && x.Temper == most, true)
			b.env.Taming, told = nil, 0
			b.Dismount(p.Entity)
			steedDecides(b.Entities, e, m, &deed{other: p.ID})
			equal(t, name+": is tamed by who is no longer on it", x.tame(), false)
			b.Mount(p.Entity, e)
			b.until(name+" is tame", 4000, x.tame)
			equal(t, name+": its owner rides on", x.Owner == p.UUID && p.Vehicle == e.ID && m.Stays && told == 1, true)
			equal(t, name+": others see it", e.Meta[b.Types.Of(e.Type, "AbstractHorse", "DATA_ID_FLAGS")].(int8)&2, 2)
			b.Dismount(p.Entity)
			b.exit(e, entity.Discarded)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		}
		e, _ := b.put("skeleton_horse", 1.5, 64, 0.5)
		b.offers(p, e, "", 0, false)
		equal(t, "rides a wild skeleton horse", p.Vehicle, 0)
	})
}

func TestWildMountsWantAnEmptyHand(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, name := range []string{"horse", "donkey", "mule", "zombie_horse", "llama"} {
			for thing, want := range map[string]bool{"": true, "iron_sword": false, "stone": false} {
				e, _ := b.put(name, 1.5, 64, 0.5)
				b.quiet()
				b.offers(p, e, thing, 1, false)
				equal(t, fmt.Sprintf("rides a wild %s with %q", name, thing), p.Vehicle == e.ID, want)
				equal(t, fmt.Sprintf("a wild %s is angry about %q", name, thing), b.hears("entity."+name+".angry"), !want)
				b.Dismount(p.Entity)
				b.exit(e, entity.Discarded)
			}
		}
		e, _ := b.tamely("horse", 1.5, 0.5)
		b.offers(p, e, "stone", 1, false)
		equal(t, "rides a tame horse", p.Vehicle, e.ID)
	})
}

// --- birth --------------------------------------------------------------------------------------------------------------

func TestFoalsAreLikeTheirParents(t *testing.T) {
	for luck, want := range map[float64][2]float64{0: {0.14625, 27.75}, 0.5: {0.225, 30}, 1: {0.30375, 27.75}} {
		near(t, "speed", horseSpeed.foal(0.1125, 0.3375, luck), want[0])
		near(t, "health", steedHealth.foal(30, 30, luck), want[1])
		near(t, "health after parents with more than any is born with", steedHealth.foal(53, 53, luck), want[1])
	}
	near(t, "health after one such parent", steedHealth.foal(22, 53, 0), 19.75)
	near(t, "health after parents with less than any is born with", steedHealth.foal(1, 1, 0.5), 15)
	b := newPackLab(t, "26.4.1", &testSky{})
	for _, r := range []steedRange{steedHealth, horseSpeed, horseJump} {
		for range 2000 {
			x, y := r.at(b.rand.Float64()), r.at(b.rand.Float64())
			if v := r.foal(x, y, b.luck()); v < r.least || v > r.most {
				t.Fatalf("%v of %v and %v", v, x, y)
			}
		}
	}
}

func TestNewMountsDiffer(t *testing.T) {
	ranges := map[string][3]steedRange{ // health, speed, jump
		"horse": {{15, 30}, {0.1125, 0.3375}, {0.4, 1}}, "donkey": {{15, 30}, {0.175, 0.175}, {0.5, 0.5}}, "mule": {{15, 30}, {0.175, 0.175}, {0.5, 0.5}},
		"skeleton_horse": {{15, 15}, {0.2, 0.2}, {0.4, 1}}, "zombie_horse": {{25, 25}, {0.2135, 0.2846}, {0.5, 0.7}},
		"llama": {{15, 30}, {0.175, 0.175}, {0.5, 0.5}}, "camel": {{32, 32}, {0.09, 0.09}, {0.42, 0.42}},
	}
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, r := range ranges {
			least, most := [3]float64{99, 99, 99}, [3]float64{}
			for range 300 {
				e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{Y: 64})
				b.finish(e, b.level, Hatched)
				m := e.Logic.(*Mob)
				if float64(m.Health) != m.Value(b.known.maxHealth) {
					t.Fatalf("a new %s has %v of %v health", name, m.Health, m.Value(b.known.maxHealth))
				}
				for i, id := range []registry.ID{b.known.maxHealth, b.known.speed, b.known.jumpStrength} {
					least[i], most[i] = min(least[i], m.Base(id)), max(most[i], m.Base(id))
				}
			}
			for i := range r {
				span := r[i].most - r[i].least
				if least[i] < r[i].least-1e-6 || most[i] > r[i].most+1e-6 || most[i]-least[i] < span/2 {
					t.Errorf("%s: value %d goes from %v to %v", name, i, least[i], most[i])
				}
			}
		}
	})
}

func TestHerdsShareAColor(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	horse := b.Types.ID("minecraft:horse")
	colors, markings := map[int32]int{}, map[int32]int{}
	all := map[int32]bool{}
	for herd := range 40 {
		clear(colors)
		for range 6 {
			e := b.newMob(horse, geom.Vec3{X: 1.5, Y: 64, Z: 1.5})
			b.finishOneOf(e, b.level, Naturally, float64(herd)/40)
			b.appear(e, b.level, Naturally)
			v := number(e.Extra, "Variant", -1)
			colors[v&255]++
			all[v&255] = true
			markings[v>>8]++
		}
		equal(t, "colors of a herd", len(colors), 1)
	}
	equal(t, "colors of herds that stand together", len(all), horseColors)
	equal(t, "markings", len(markings), horseMarkings)
	const one, two = 1 | 2<<8, 4 | 3<<8
	mine, own := 0, 0
	for color := range int32(9) {
		for marking := range int32(5) {
			v := foalLook(one, two, color, marking, 6, 0)
			if v&255 == 1 {
				mine++
			}
			if v>>8 == 0 {
				own++
			}
		}
	}
	equal(t, "of 45 foals with the color of the first parent, and with markings of their own", [2]int{mine, own}, [2]int{20, 9})
}

func TestSharesOfBabies(t *testing.T) {
	const many = 4000
	b := newPackLab(t, "26.4.1", &testSky{})
	for _, c := range []struct {
		name string
		why  Reason
		want float64
	}{
		{"horse", Hatched, 0}, {"zombie_horse", Hatched, 0}, {"zombie_horse", Naturally, 0}, {"mule", Dispensed, 0}, {"skeleton_horse", FromCage, 0}, {"pig", Hatched, 0},
		{"camel", Hatched, 0}, {"pig", ByPlugin, 0}, {"horse", ByPlugin, 0}, {"zombie_horse", ByPlugin, 0}, {"llama", ByPlugin, 0},
		{"fox", Hatched, 0}, {"ocelot", Hatched, 0}, {"ocelot", Naturally, 0.05},
	} {
		n := 0.0
		for range many {
			e := b.newMob(b.Types.ID(key.MC(c.name)), geom.Vec3{Y: 64})
			if b.finish(e, b.level, c.why); e.Logic.(*Mob).Baby() {
				n++
			}
		}
		if got := n / many; math.Abs(got-c.want) > c.want/4 {
			t.Errorf("%.3f of all of type %s by %s are babies, want %.3f", got, c.name, c.why, c.want)
		}
	}
	for name, want := range map[string]float64{"horse": 0.05, "llama": 0.05, "donkey": 0.2, "camel": 0} {
		first, others := 0, 0
		for i := range many {
			e := b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{Y: 64})
			b.finishOneOf(e, b.level, Naturally, float64(i/4)/many)
			if young := e.Logic.(*Mob).Baby(); young && i%4 == 0 {
				first++
			} else if young {
				others++
			}
		}
		equal(t, name+": young ones that are the first of their herd", first, 0)
		if got := float64(others) / (many * 3 / 4); math.Abs(got-want) > want/4 {
			t.Errorf("%.3f of the others in a herd of type %s are babies, want %.3f", got, name, want)
		}
	}
}

func TestStrengthOfLlamas(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	const many = 20000
	var n [6]float64
	for range many {
		e := b.newMob(b.Types.ID("minecraft:llama"), geom.Vec3{Y: 64})
		b.finish(e, b.level, Hatched)
		n[number(e.Extra, "Strength", 0)]++
	}
	for strength, want := range [6]float64{0, 0.328, 0.328, 0.328, 0.008, 0.008} {
		if got := n[strength] / many; math.Abs(got-want) > 0.01 {
			t.Errorf("%.3f of all llamas have a strength of %d, want %.3f", got, strength, want)
		}
	}
}

func TestChildrenOfWeakLlamas(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	const many = 20000
	a, _ := b.put("llama", 0.5, 64, 0.5)
	child, _ := b.put("llama", 1.5, 64, 0.5)
	a.Extra.Put("Strength", int32(1))
	stronger := 0.0
	for range many {
		llamaBears(b.Entities, child, a, a)
		stronger += float64(number(child.Extra, "Strength", 0) - 1)
	}
	if got := stronger / many; math.Abs(got-llamaGains) > 0.01 {
		t.Errorf("%.3f of all are stronger, want %.3f", got, llamaGains)
	}
}

// parents lets two mounts have a child.
func (b *lab) parents(one, two string) *entity.Entity {
	b.t.Helper()
	e, m := b.tamely(one, 1.5, 6.5)
	o, x := b.tamely(two, 3.5, 6.5)
	e.Extra.Put("Strength", int32(5))
	b.Breed(e)
	b.Breed(o)
	b.until("they have a child", 400, func() bool { return m.Growth > 0 && x.Growth > 0 })
	b.exit(e, entity.Discarded)
	b.exit(o, entity.Discarded)
	for _, o := range b.all() {
		if m, ok := o.Logic.(*Mob); ok && m.Baby() {
			return o
		}
	}
	return nil
}

func TestFamiliesOfMounts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range [][3]string{
			{"horse", "horse", "horse"}, {"horse", "donkey", "mule"}, {"donkey", "horse", "mule"}, {"donkey", "donkey", "donkey"}, {"llama", "llama", "llama"},
			{"llama", "trader_llama", "llama"}, {"trader_llama", "trader_llama", "trader_llama"}, {"camel", "camel", "camel"}, {"strider", "strider", "strider"}, {"pig", "pig", "pig"},
		} {
			child := b.parents(c[0], c[1])
			if child == nil || child.Type != b.Types.ID(key.MC(c[2])) {
				t.Fatalf("%s and %s have %+v", c[0], c[1], child)
			}
			m := child.Logic.(*Mob)
			if x, ok := m.Nature.(interface{ self() *Steed }); ok {
				equal(t, c[2]+": bred or tame", x.self().Bred || x.self().tame() && !x.self().ever, false)
			}
			if most := m.Value(b.known.maxHealth); math.Abs(float64(m.Health)-most) > 1e-4 || most > 32 {
				t.Errorf("%s: %v of %v health", c[2], m.Health, most)
			}
			b.exit(child, entity.Discarded)
		}
		for _, name := range []string{"zombie_horse", "camel_husk"} {
			e, _ := b.tamely(name, 1.5, 0.5)
			equal(t, name+" looks for a partner", b.Breed(e), false)
			b.exit(e, entity.Discarded)
		}
		for _, name := range []string{"mule", "skeleton_horse"} {
			for x := range 2 {
				e, _ := b.tamely(name, float64(2*x)+0.5, 0.5)
				equal(t, name+" falls in love", b.Breed(e), true)
			}
			b.pass(100)
			equal(t, name+", which has no young", len(b.of(name)), 2)
			for _, o := range b.of(name) {
				b.exit(o, entity.Discarded)
			}
		}
		egg := func(name string) int {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e, _ := b.put(name, 1.5, 64, 0.5)
			b.offers(p, e, name+"_spawn_egg", 1, false)
			n := len(b.of(name)) - 1
			for _, o := range b.of(name) {
				b.exit(o, entity.Discarded)
			}
			b.exit(p.Entity, entity.Discarded)
			return n
		}
		equal(t, "foals out of an egg", egg("horse"), 1)
		equal(t, "young camel husks out of an egg", egg("camel_husk"), 0)
	})
}

func TestUndeadFoalsStay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		old := b.locks[b.Types.ID("minecraft:horse")] == entity.NoSlot
		for _, name := range []string{"skeleton_horse", "zombie_horse", "horse"} {
			e, m := b.put(name, 5.5, 64, 0.5)
			m.kind.goals = slices.DeleteFunc(m.kind.goals, func(g goal) bool { return g.rank > 1 })
			b.SetGrowth(e, -3)
			b.pass(8)
			equal(t, name+" has grown up", !m.Baby(), old || name == "horse")
			m.scared = e.Age + 100
			runs := false
			for range 60 {
				b.pass(1)
				runs = runs || m.walks()
			}
			equal(t, name+" runs when it is hurt", runs, old || name == "horse")
			b.exit(e, entity.Discarded)
		}
	})
}

func (m *Mob) walks() bool { return m.mind.at < len(m.mind.way) }

func TestMountsMend(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	const n, ticks = 30, 1500
	for i := range n {
		e, m := b.put([]string{"horse", "llama", "camel"}[i%3], float64(i%6)*4-10, 64, float64(i/6)*4-10)
		m.kind.goals, m.kind.hunts = nil, nil
		b.SetHealth(e, 1)
	}
	b.pass(ticks)
	healed := float32(0)
	for _, e := range b.all() {
		healed += e.Logic.(*Mob).Health - 1
	}
	if want := float32(n) * ticks / 900; healed < want*0.6 || healed > want*1.4 {
		t.Errorf("%v points in %d ticks, want about %v", healed, n*ticks, want)
	}
}

func TestHorsesIdle(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-13, 64, -13, 13, 66, 13, "stone")
		b.blocks.Fill(-12, 64, -12, 12, 66, 12, "air")
		p, _ := b.join("Anna", 0.5, 64, 9.5)
		for _, name := range []string{"horse", "skeleton_horse", "zombie_horse"} {
			var all []*entity.Entity
			for i := range 12 {
				e, m := b.tamely(name, float64(i%4)*3-6, float64(i/4)*3-6)
				m.Gear[BodyArmor] = b.stack("iron_horse_armor", 1)
				all = append(all, e)
			}
			slot, seen := b.Types.Of(all[0].Type, "AbstractHorse", "DATA_ID_FLAGS"), int8(0)
			look := func() bool {
				for _, e := range all {
					seen |= e.Meta[slot].(int8)
				}
				return seen&steedGrazes != 0 && seen&steedRears != 0
			}
			b.until(name+" grazes and rears", 24000, look) // one of them rears about every 800 ticks
			b.blocks.Fill(-12, 63, -12, 12, 63, 12, "stone")
			for _, e := range all {
				b.SetGrowth(e, -childhood)
			}
			b.pass(horseGrazing + 5)
			seen = 0
			for range 1500 {
				b.pass(1)
				look()
			}
			equal(t, name+": foals on stone graze", seen&steedGrazes, 0)
			b.blocks.Fill(-12, 63, -12, 12, 63, 12, "grass_block")
			e := b.Move(all[0], Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			b.SetGrowth(e, 0)
			e.Logic.(*Mob).Gear[Saddle] = item.Stack{}
			b.until(name+" grazes again", 6000, func() bool { return e.Meta[slot].(int8)&steedGrazes != 0 })
			b.Mount(p.Entity, e)
			b.pass(2)
			equal(t, name+" eats with a rider", e.Meta[slot].(int8)&steedGrazes, 0)
			b.pass(steedRearing)
			seen = 0
			for range 1500 {
				b.pass(1)
				seen |= e.Meta[slot].(int8)
			}
			equal(t, name+" idles with a rider", p.Vehicle != e.ID || seen&(steedGrazes|steedRears) != 0, false)
			b.Dismount(p.Entity)
			for _, e := range all {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestMountVoices(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			mob, variant, sound string
			baby                bool
			old, now            string
		}{
			{"horse", "", "hurt", true, "horse.hurt", "baby_horse.hurt"}, {"horse", "", "hurt", false, "horse.hurt", "horse.hurt"}, {"donkey", "", "hurt", true, "donkey.hurt", "donkey.hurt"},
			{"pig", "", "hurt", true, "pig.hurt", "baby_pig.hurt"}, {"pig", "minecraft:big", "hurt", false, "pig.hurt", "pig_big.hurt"}, {"pig", "minecraft:classic", "hurt", false, "pig.hurt", "pig.hurt"},
		} {
			e, m := b.put(c.mob, 0.5, 64, 0.5)
			if c.baby {
				b.SetGrowth(e, -childhood)
			}
			e.Extra.Put("sound_variant", c.variant)
			m.Nature.show(b.Entities, e)
			want := c.old
			if b.modernMounts(e) {
				want = c.now
			}
			name, _, pitch := m.kind.sound(m, c.sound)
			equal(t, c.mob+": voice", name, key.MC("entity."+want))
			equal(t, c.mob+": pitch", pitch, 1)
			b.exit(e, entity.Discarded)
		}
		e, _ := b.put("horse", 0.5, 67, 0.5)
		b.join("Anna", 5.5, 64, 0.5)
		b.audience.near = nil
		b.until("it lands", 60, func() bool { return e.Body.OnGround })
		b.pass(2)
		equal(t, "a horse lands", b.hears("entity.horse.land"), true)
		b.SetGrowth(e, -childhood)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 67, Z: 0.5}})
		b.pass(30)
		equal(t, "a foal lands", b.hears(map[bool]string{true: "entity.baby_horse.land", false: "entity.horse.land"}[b.modernMounts(e)]), true)
	})
}

func TestSkeletonHorsesSink(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-6, 56, -6, 6, 63, 6, "water")
		b.blocks.Fill(-6, 55, -6, 6, 55, 6, "stone")
		p, _ := b.join("Anna", 0.5, 57, 0.5)
		e, m := b.tamely("skeleton_horse", 0.5, 0.5)
		m.SetBase(b.data.ID(attributes, "minecraft:movement_speed"), 0)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 60, Z: 0.5}})
		b.until("it is at the ground", 400, func() bool { return e.Body.Pos.Y == 56 })
		name, _, _ := m.kind.sound(m, "ambient")
		equal(t, "voice under water", name, "minecraft:entity.skeleton_horse.ambient_water")
		b.Mount(p.Entity, e)
		b.ride(p, 0, 0, 0)
		b.audience.near = nil
		equal(t, "leaps under water", b.Leap(p, 100) && b.hears("entity.skeleton_horse.jump_water"), true)
	})
}

// TestMountsObeyMonsters scares horses that a monster rides.
func TestMountsObeyMonsters(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 9.5)
		for _, ridden := range []bool{false, true} {
			e, m := b.put("horse", 0.5, 64, 0.5)
			m.kind.goals = slices.DeleteFunc(m.kind.goals, func(g goal) bool { return g.rank > 1 })
			o, x := b.put("skeleton", 0.5, 64, 0.5)
			x.Still = true
			if ridden {
				b.Mount(o, e)
			}
			m.scared = e.Age + 100
			runs := false
			for range 60 {
				b.pass(1)
				runs = runs || m.walks()
			}
			equal(t, "runs away", runs, !ridden)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// TestMountsSaveWhatChanges saves mounts that are no more as they were in their file.
func TestMountsSaveWhatChanges(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		file := nbt.NewCompound().Put("id", "minecraft:skeleton_horse").Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 64, Z: 2.5})).Put("Temper", int32(12)).PutBool("Tame", false).
			PutBool("Bred", true).PutBool("EatingHaystack", true).Put("Owner", uuidInts(entity.UUID{1}))
		e, err := b.Load(file)
		if err != nil {
			t.Fatal(err)
		}
		x := e.Logic.(*Mob).Nature.(*SkeletonHorse)
		equal(t, "is tame although it says it is not", x.tame(), false)
		equal(t, "eats", x.grazes > 0, true)
		x.Temper, x.Tamed, x.Bred, x.poses = 0, true, false, 0
		e, err = b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		y := e.Logic.(*Mob).Nature.(*SkeletonHorse)
		equal(t, "is what it was at last", y.Temper == 0 && y.Tamed && !y.Bred && y.grazes == 0, true)
	})
}

// --- riding -------------------------------------------------------------------------------------------------------------

// ride moves what a player steers by a way.
func (b *lab) ride(p *Player, x, y, z float64) bool {
	v := b.level.Ents.ByID(p.Vehicle)
	return b.Drive(p, plus(v.Body.Pos, geom.Vec3{X: x, Y: y, Z: z}), geom.Rot{}, true)
}

func TestWhoSteers(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(28, 64, -10, 28, 68, 10, "stone")
		tops := map[string]float64{ // blocks per second
			"horse": 43.17 * 0.225, "donkey": 43.17 * 0.175, "mule": 43.17 * 0.175, "skeleton_horse": 43.17 * 0.2, "zombie_horse": 43.17 * 0.225, "camel": 8.203, "camel_husk": 8.203,
		}
		for name, top := range tops {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e, m := b.tamely(name, 1.5, 0.5)
			b.offers(p, e, "", 0, false)
			equal(t, name+": rides", p.Vehicle, e.ID)
			near(t, name+": most blocks per tick", m.kind.rides.pace(b.Entities, e, m), mountPace(top))
			for range 40 {
				b.pass(1)
				equal(t, name+": at its top speed", b.ride(p, top/20, 0, 0), true)
			}
			b.pass(20)
			b.Teleport(e, Place{Level: b.level, Pos: geom.Vec3{X: 26.5, Y: 64, Z: 0.5}}, "PLUGIN")
			if p.Vehicle == 0 {
				b.Mount(p.Entity, e)
			}
			b.pass(3)
			equal(t, name+": through a wall", b.ride(p, 4, 0, 0), false)
			equal(t, name+": too far", b.ride(p, -9*top/20-20, 0, 0), false)
			m.Gear[Saddle] = item.Stack{}
			equal(t, name+": without a saddle", b.ride(p, -0.05, 0, 0), false)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Discarded)
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.tamely("llama", 1.5, 0.5)
		b.offers(p, e, "", 0, false)
		equal(t, "a llama obeys", p.Vehicle == e.ID && !b.ride(p, 0.05, 0, 0), true)
		b.exit(e, entity.Discarded)
		pig, m := b.tamely("pig", 1.5, 0.5)
		m.Gear[Saddle] = item.Stack{}
		b.offers(p, pig, "", 0, false)
		equal(t, "rides a pig without a saddle", p.Vehicle, 0)
	})
}

// TestRiddenPigsLive steers animals that go on to be hurt and to count.
func TestRiddenPigsLive(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, stick := range map[string]string{"pig": "carrot_on_a_stick", "strider": "warped_fungus_on_a_stick"} {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e, m := b.tamely(name, 1.5, 0.5)
			b.hold(p, stick, 1)
			equal(t, name+": rides", b.Interact(p, e, Touch{}) && p.Vehicle == e.ID, true)
			equal(t, name+": keeps the stick", p.Inventory.Get(p.Held).Count, int32(1))
			equal(t, name+": runs", b.UseItem(p, false), true)
			over, at := m.dash.over, e.Body.Pos
			for range 40 {
				equal(t, name+": moves", b.ride(p, 0.05, 0, 0), true)
				b.pass(1)
			}
			near(t, name+": way", e.Body.Pos.X-at.X, 2)
			equal(t, name+": ticks of the run", m.dash.over-over, int32(40))
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 1.5, Y: -200, Z: 0.5}})
			b.ride(p, 0, 0, 0)
			b.pass(20)
			equal(t, name+": hurt by the void", float64(m.Health) < m.Value(b.known.maxHealth), true)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Discarded)
		}
	})
}

func TestSteeredMountsHaveNoWill(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.tamely("horse", 1.5, 0.5)
		q, _ := b.join("Ben", 6.5, 64, 0.5)
		b.hold(q, "golden_carrot", 1)
		b.Mount(p.Entity, e)
		at := e.Body.Pos
		b.pass(100)
		equal(t, "ways and its place", len(m.mind.way) == 0 && e.Body.Pos == at, true)
		b.Dismount(p.Entity)
		b.until("it comes without a rider", 200, func() bool { return flat(e, q.Entity) < 4 })
	})
}

// counted counts how often somebody asks for a block.
type counted struct {
	world.Blocks
	asked int
}

func (x *counted) Get(p geom.BlockPos) (registry.State, bool) {
	x.asked++
	return x.Blocks.Get(p)
}

// TestLyingRiders has clients that say what cannot be.
func TestLyingRiders(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(2, 64, -20, 60, 65, 20, "stone")
		b.blocks.Fill(-9, 64, -60, 9, 64, -40, "stone")
		b.blocks.Fill(-9, 64, 40, 9, 65, 60, "stone")
		for _, name := range []string{"horse", "camel", "zombie_horse"} {
			mounts := func(y, z float64) (*Player, *entity.Entity) {
				p, _ := b.join("Anna", 0.5, y, z)
				e, _ := b.tamely(name, 0.5, z)
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: y, Z: z}})
				b.Mount(p.Entity, e)
				b.pass(3)
				return p, e
			}
			leaves := func(p *Player, e *entity.Entity) {
				b.exit(e, entity.Discarded)
				b.exit(p.Entity, entity.Discarded)
			}

			p, e := mounts(64, 0.5)
			equal(t, name+": stands", b.ride(p, 0, 0, 0), true)
			space := b.rooms[0].space
			blocks := &counted{Blocks: space.Blocks}
			space.Blocks = blocks
			for _, way := range [][3]float64{{50, 0, 50}, {100, 1, 100}, {-100, -3, 0}, {3e7, 0, 0}, {0, -60, 0}, {0, 3, 0}, {0, 200, 0}, {math.NaN(), 200, 0}} {
				equal(t, fmt.Sprint(name, ": goes ", way), b.ride(p, way[0], way[1], way[2]), false)
			}
			equal(t, name+": blocks looked at for all that", blocks.asked, 0)
			b.pass(spareTicks)
			for range 1000 {
				b.ride(p, 2, 0, 0)
			}
			if blocks.asked > 5000 {
				t.Errorf("%s: %d blocks looked at for 1000 moves into a wall", name, blocks.asked)
			}
			space.Blocks = blocks.Blocks
			equal(t, name+": is where it was", e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			leaves(p, e)

			p, e = mounts(64, float64(e.Body.Size.Width)/2-39)
			equal(t, name+": steps up a block", b.ride(p, 0, 1, -0.05), true)
			leaves(p, e)
			p, e = mounts(64, 40-float64(e.Body.Size.Width)/2)
			equal(t, name+": steps up two blocks", b.ride(p, 0, 2, 0.05), false)
			leaves(p, e)

			for what, sinks := range map[string]func(n int) float64{
				"stays up":           func(int) float64 { return 0 },
				"sinks now and then": func(n int) float64 { return float64(n%30/29) * -1e-9 },
				"glides":             func(int) float64 { return -0.002 },
			} {
				p, e = mounts(100, 0.5)
				for n := 0; n < 200 && e.Body.Pos.Y > 70; n++ {
					b.pass(1)
					b.ride(p, 0.05, sinks(n), 0)
				}
				if y := e.Body.Pos.Y; y > 70 {
					t.Errorf("%s: %s at a height of %.2f", name, what, y)
				}
				leaves(p, e)
			}

			p, e = mounts(64, 0.5)
			for n := range 1000 {
				if n%30 == 29 {
					b.ride(p, 0, -0.0001, 0)
				} else {
					b.ride(p, 0, 0.09, 0)
				}
			}
			if y := e.Body.Pos.Y; y > 69 {
				t.Errorf("%s: climbs to %.1f in one tick", name, y)
			}
			leaves(p, e)
		}
	})
}

func TestMountsInBlocks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(8, 64, -4, 8, 70, 4, "stone")
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.tamely("horse", 0.5, 0.5)
		b.Mount(p.Entity, e)
		b.pass(2)
		b.blocks.Put(0, 64, 0, "oak_fence_gate")
		for range 20 {
			b.pass(1)
			equal(t, "gets out of a gate", b.ride(p, 0.1, 0, 0), true)
		}
		wall := 8 - float64(e.Body.Size.Width)/2
		for range 60 {
			b.pass(1)
			b.ride(p, min(0.3, max(wall-e.Body.Pos.X, 0)+0.2), 0, 0)
		}
		if x := e.Body.Pos.X; x > wall+driveMargin {
			t.Errorf("%.2f blocks deep in a wall", x-wall)
		}
		equal(t, "goes back", b.ride(p, -0.1, 0, 0), true)

		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 70, Z: 8.5}})
		b.blocks.Fill(-1, 64, 7, 1, 71, 9, "cobweb")
		for range 100 {
			b.pass(1)
			equal(t, "sinks in a cobweb", b.ride(p, 0, -0.0784*webGrip.Y, 0), true)
		}
	})
}

// TestMountsStayOutOfWalls has a client that goes on however often it is refused.
func TestMountsStayOutOfWalls(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(8, 64, -4, 17, 70, 4, "obsidian")
		b.blocks.Fill(8, 64, 16, 8, 70, 24, "obsidian")
		b.blocks.Fill(-30, 60, -30, -20, 60, -20, "stone")
		for _, name := range []string{"horse", "camel"} {
			for _, x := range []struct {
				what  string
				z     float64
				gate  string
				leaps float64 // blocks at once, every now and then
			}{{"a thick wall", 0.5, "air", 0.24}, {"a thick wall with a gate", 0.5, "oak_fence_gate", 0.24}, {"a thin wall", 20.5, "air", 2.4}} {
				p, _ := b.join("Anna", 6.5, 64, x.z)
				e, _ := b.tamely(name, 6.5, x.z)
				b.Mount(p.Entity, e)
				b.pass(2)
				wall := 8 - float64(e.Body.Size.Width)/2
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: wall, Y: 64, Z: x.z}})
				b.blocks.Put(7, 64, int32(x.z), x.gate)
				b.pass(spareTicks)
				b.ride(p, 0.05, 0, 0)
				for range 100 {
					b.pass(1)
					b.ride(p, x.leaps, 0, 0)
				}
				near(t, name+" at "+x.what, e.Body.Pos.X, wall)
				b.blocks.Put(7, 64, int32(x.z), "air")

				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: -24.5, Y: 64, Z: 0.5}})
				b.pass(spareTicks)
				b.ride(p, 0, -0.05, 0)
				b.ride(p, 0, -3, 0)
				equal(t, name+" on the floor", e.Body.Pos.Y, 64)
				b.exit(e, entity.Discarded)
				b.exit(p.Entity, entity.Discarded)
			}
		}
	})
}

func TestRidersHearOfNewSpeeds(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.tamely("horse", 1.5, 0.5)
		b.Mount(p.Entity, e)
		b.pass(3)
		for i, does := range []func(){
			func() { b.afflict(e, "speed", 1, 5) }, // it begins and ends
			func() { m.SetBase(b.known.speed, 0.3) },
		} {
			b.quiet()
			does()
			b.pass(20)
			x, _ := last[*out.Attributes](b.audience.watchers)
			if n := count[*out.Attributes](b.audience.watchers); n != 2-i || x.ID != int32(e.ID) || len(x.Values) != 1 || x.Values[0].ID != b.known.speed || x.Values[0].Base != m.Base(b.known.speed) {
				t.Errorf("%d messages, the last one is %+v", n, x)
			}
		}
	})
}

func TestTwoOnACamel(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"camel", "camel_husk"} {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			q, _ := b.join("Ben", 0.5, 64, 1.5)
			r, _ := b.join("Cleo", 0.5, 64, 2.5)
			e, _ := b.tamely(name, 1.5, 0.5)
			for _, x := range []*Player{p, q, r} {
				b.offers(x, e, "", 0, false)
			}
			equal(t, "riders", len(e.Riders), 2)
			if p.Body.Pos.Z-q.Body.Pos.Z < 0.6 {
				t.Errorf("one sits at %v, the other at %v", p.Body.Pos, q.Body.Pos)
			}
			b.pass(2)
			equal(t, "both steer", [2]bool{b.ride(p, 0.1, 0, 0), b.ride(q, 0.1, 0, 0)}, [2]bool{true, false})
			equal(t, "both leap", [2]bool{b.Leap(q, 100), b.Leap(p, 100)}, [2]bool{false, true})
			b.pass(2)
			health := e.Logic.(*Mob).Health
			b.Attack(q, e)
			equal(t, "the one behind hurts it", e.Logic.(*Mob).Health < health, true)
			b.Dismount(p.Entity)
			equal(t, "the other takes over", b.ride(q, 0.1, 0, 0), true)
			for _, x := range []*entity.Entity{e, p.Entity, q.Entity, r.Entity} {
				b.exit(x, entity.Discarded)
			}
		}
	})
}

func TestMountsLeap(t *testing.T) {
	for strength, want := range map[float64]float64{0.4: 1.153, 0.5: 1.709, 0.6: 2.368, 0.7: 3.124, 1: 5.920} {
		if got := leapHeight(strength, 0.08); math.Abs(got-want) > 1e-3 {
			t.Errorf("a leap of strength %v is %v high", strength, got)
		}
	}
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, name := range []string{"horse", "donkey", "mule", "skeleton_horse", "zombie_horse"} {
			e, m := b.tamely(name, 1.5, 0.5)
			m.Gear[BodyArmor] = b.stack("iron_horse_armor", 1) // or the sun hurts some, which makes them rear
			b.Mount(p.Entity, e)
			equal(t, name+" leaps in the air", b.Leap(p, 100), false)
			b.ride(p, 0, 0, 0)
			b.Leap(p, 10)
			low := steedOf(m).rise
			b.audience.near = nil
			equal(t, name+" leaps", b.Leap(p, 100), true)
			near(t, name+": height", steedOf(m).rise, leapHeight(m.Value(b.known.jumpStrength), 0.08))
			equal(t, name+" leaps lower after a tap", low > 0 && low < steedOf(m).rise/2, true)
			if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None {
				t.Errorf("%s: sound %v", name, x)
			}
			slot := b.Types.Of(e.Type, "AbstractHorse", "DATA_ID_FLAGS")
			b.pass(2)
			equal(t, name+" rears", e.Meta[slot].(int8)&steedRears != 0, true)
			b.pass(steedRearing + 2)
			equal(t, name+" rears for ever", e.Meta[slot].(int8)&steedRears != 0, false)
			b.Dismount(p.Entity)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestCamelsDash(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"camel", "camel_husk"} {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e, m := b.tamely(name, 1.5, 0.5)
			b.Mount(p.Entity, e)
			b.pass(3)
			b.ride(p, 0, 0, 0)
			slot := b.Types.Of(e.Type, "Camel", "DASH")
			usual := m.kind.rides.pace(b.Entities, e, m)
			equal(t, "dashes", b.Leap(p, 100) && e.Meta[slot] == true, true)
			equal(t, "dashes twice", b.Leap(p, 100), false)
			if fast := m.kind.rides.pace(b.Entities, e, m); fast < 1.5 || fast <= usual {
				t.Errorf("%s: %v blocks per tick, usually %v", name, fast, usual)
			}
			equal(t, "goes up", b.Drive(p, plus(e.Body.Pos, geom.Vec3{Y: 1}), geom.Rot{}, false), true)
			b.pass(camelDashLasts)
			equal(t, "looks as if it dashed until it lands", e.Meta[slot], any(true))
			for range 10 {
				b.ride(p, 0, max(-1, 64-e.Body.Pos.Y), 0)
			}
			equal(t, "is down", e.Body.OnGround, true)
			b.pass(1)
			equal(t, "pace after the dash", m.kind.rides.pace(b.Entities, e, m), usual)
			equal(t, "looks as if it still dashed", e.Meta[slot], any(false))
			b.audience.near = nil
			b.pass(camelRest - camelDashLasts - 3)
			equal(t, "is rested too early", b.Leap(p, 100) || b.heard(key.MC("entity."+name+".dash_ready")) > 0, false)
			b.pass(3)
			x, _ := last[*out.Sound](b.audience.near)
			equal(t, "sound of a rested camel", x != nil && x.Name == key.Key("minecraft:entity."+name+".dash_ready") && x.ID != registry.None && x.Volume == 1 && x.Pitch == 1, true)
			equal(t, "dashes again", b.Leap(p, 1), true)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Discarded)
		}
	})
}

func TestRidersFeelTheFall(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, driven := range []bool{true, false} {
			b.blocks.Fill(0, 73, 0, 2, 73, 2, "stone")
			p, _ := b.join("Anna", 1.5, 74, 1.5)
			e, m := b.tamely("horse", 1.5, 1.5)
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 1.5, Y: 74, Z: 1.5}})
			most := m.Health
			b.Mount(p.Entity, e)
			b.pass(2)
			b.blocks.Fill(0, 73, 0, 2, 73, 2, "air")
			if driven {
				for range 10 {
					b.pass(1)
					equal(t, "falls", b.ride(p, 0, -1, 0), true)
				}
			}
			b.until("it is down", 200, func() bool { return e.Body.Pos.Y == 64 && e.Body.OnGround })
			b.pass(2)
			equal(t, "points that the horse and its rider lose", [2]float32{most - m.Health, 20 - p.Health}, [2]float32{2, 7})
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Discarded)
		}
	})
}

// TestWhoMayFlyFeelsNoFall has players fall on the back of a pig. Those who may fly are not hurt, as when they fall by themselves.
func TestWhoMayFlyFeelsNoFall(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, flies := range []bool{false, true} {
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			p.Abilities.MayFly = flies
			e, m := b.put("pig", 0.5, 64, 0.5)
			m.Dull = true
			b.Ride(p.Entity, e)
			m.Fallen = 8
			b.land(b.rooms[0], e, &e.Body, &m.Living, geom.Vec3{Y: -8}, false)
			equal(t, "points that a rider loses", 20-p.Health, map[bool]float32{false: 5}[flies])
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Discarded)
		}
	})
}

// TestWhoeverIsCarriedFeelsTheFall has beings fall with others on top, from 5 and from 13 blocks.
func TestWhoeverIsCarriedFeelsTheFall(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			kinds []string // from the lowest to the highest
			lost  [2][]float32
		}{
			{[]string{"spider", "skeleton"}, [2][]float32{{2, 2}, {10, 10}}},
			{[]string{"ravager", "pillager"}, [2][]float32{{2, 2}, {10, 10}}},
			{[]string{"cow", "pig", "sheep"}, [2][]float32{{2, 2, 2}, {10, 10, 10}}},
			{[]string{"strider", "zombified_piglin"}, [2][]float32{{2, 2}, {10, 10}}},
			{[]string{"zombie", "zombie"}, [2][]float32{{2, 2}, {10, 10}}},
			{[]string{"horse", "skeleton"}, [2][]float32{{0, 0}, {3, 10}}},
			{[]string{"camel_husk", "husk"}, [2][]float32{{0, 0}, {3, 10}}},
			{[]string{"goat", "cow"}, [2][]float32{{0, 2}, {0, 10}}},
			{[]string{"cow", "goat"}, [2][]float32{{2, 0}, {10, 0}}},
			{[]string{"cow", "horse"}, [2][]float32{{2, 0}, {10, 3}}},
			{[]string{"cow", "fox"}, [2][]float32{{2, 0}, {10, 8}}},
			{[]string{"cow", "chicken"}, [2][]float32{{2, 0}, {10, 0}}},
			{[]string{"cow", "armor_stand"}, [2][]float32{{2, 0}, {10, 0}}},
			{[]string{"chicken", "zombie"}, [2][]float32{{0, 0}, {0, 0}}},
			{[]string{"cat", "cow"}, [2][]float32{{0, 0}, {0, 0}}},
			{[]string{"iron_golem", "cow"}, [2][]float32{{0, 0}, {0, 0}}},
		} {
			for i, high := range []float64{5, 13} {
				var pile []*entity.Entity
				for k, kind := range c.kinds {
					var e *entity.Entity
					if kind == "armor_stand" {
						e, _ = b.stand(t, geom.Vec3{X: 0.5, Y: 64 + high, Z: 0.5})
					} else {
						var m *Mob
						e, m = b.put(kind, 0.5, 64+high, 0.5)
						m.Dull, m.Gear[Head] = true, b.stack("iron_helmet", 1) // nobody burns
						m.SetBase(b.known.maxHealth, 200)
						m.Health = 200
					}
					if k > 0 {
						b.Ride(e, pile[k-1])
					}
					pile = append(pile, e)
				}
				before := make([]float32, len(pile))
				for k, e := range pile {
					before[k] = LivingOf(e).Health
				}
				b.pass(70)
				lost := make([]float32, len(pile))
				for k, e := range pile {
					lost[k] = before[k] - LivingOf(e).Health
					b.exit(e, entity.Discarded)
				}
				equal(t, fmt.Sprintf("points that %v lose from %v blocks", c.kinds, high), fmt.Sprint(lost), fmt.Sprint(c.lost[i]))
			}
		}
	})
}

// carrier takes a mount to another level as soon as a player is hurt.
type carrier struct {
	Quiet
	b     *lab
	e, to *entity.Entity
}

func (x *carrier) Hurting(e *entity.Entity, _ *Hit) bool {
	if isPlayer(e) {
		x.to = x.b.Move(x.e, Place{Level: x.b.rooms[1].Level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	}
	return true
}

func TestCamelLeavesInItsFall(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.addLevel("minecraft:the_nether", 1)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.tamely("camel", 1.5, 0.5)
	b.Mount(p.Entity, e)
	camelLiesDown(b.Entities, e, m, nil)
	x := &carrier{b: b, e: e}
	b.env.Listener = x
	m.Fallen = 12
	b.land(b.rooms[0], e, &e.Body, &m.Living, geom.Vec3{Y: -12}, false)
	equal(t, "looks as if it sat, and sits", [2]bool{x.to.Body.Pose == b.Types.Pose("sitting"), m.Nature.(*Camel).Since < 0}, [2]bool{true, true})
}

func TestMountsUnderWater(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-6, 56, -6, 6, 63, 6, "water")
		for name, keeps := range map[string]bool{"horse": false, "donkey": false, "llama": false, "camel": false, "pig": false, "strider": false, "skeleton_horse": true, "camel_husk": true} {
			p, _ := b.join("Anna", 0.5, 57, 0.5)
			e, _ := b.tamely(name, 0.5, 0.5)
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 57, Z: 0.5}})
			b.Mount(p.Entity, e)
			b.pass(3)
			equal(t, name+" keeps its rider under water", p.Vehicle == e.ID, keeps)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Discarded)
		}
	})
}

func TestPigsFollowTheStick(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("pig", 8.5, 64, 0.5)
		b.hold(p, "carrot_on_a_stick", 1)
		b.until("it comes", 300, func() bool { return flat(p.Entity, e) < 3 })
		b.pass(60)
		if far := flat(p.Entity, e); far < 1.8 || far > 3 {
			t.Errorf("it stops %.1f blocks away", far)
		}
		equal(t, "looks for a partner", m.Love, 0)
		b.audience.near = nil
		b.offers(p, e, "carrot", 1, false)
		x, _ := last[*out.Sound](b.audience.near)
		equal(t, "sound of a meal", x != nil && x.Name == "minecraft:entity.pig.eat" && x.ID != registry.None, b.locks[e.Type] != entity.NoSlot)
	})
}

// --- llamas -------------------------------------------------------------------------------------------------------------

func TestLlamasSpit(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("llama", 6.5, 64, 0.5)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		equal(t, "spits right after a hit", b.spits(spitEvery-5), 0)
		equal(t, "answers to a hit", b.spits(300), 1)
		b.blocks.Fill(3, 64, -16, 3, 68, 16, "stone")
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.pass(blameTicks + 20)
		b.blocks.Fill(3, 64, -16, 3, 68, 16, "air")
		if n := b.spits(300); n > 1 {
			t.Errorf("it spits %d times after one more hit", n)
		}
		equal(t, "still hunts", m.mind.target, 0)
		equal(t, "spit in the air", len(b.of("llama_spit")), 0)
		b.exit(e, entity.Discarded)

		health := p.Health
		x, _ := b.put("llama", 3.5, 64, 0.5)
		spit := b.Types.ID("minecraft:llama_spit")
		b.Shoot(b.level, Shot{Kind: spit, By: x, At: geom.Vec3{X: 3, Y: 65, Z: 0.5}, Way: geom.Vec3{X: -1}, Force: 1})
		b.pass(10)
		equal(t, "points that spit takes", health-p.Health, 1)
		b.blocks.Fill(-4, 64, -8, 4, 66, -4, "water")
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0, Y: 64, Z: -5.5}})
		p.pause, health = 0, p.Health
		b.Shoot(b.level, Shot{Kind: spit, By: x, At: geom.Vec3{X: 5, Y: 65.9, Z: -5.5}, Way: geom.Vec3{X: -1}, Force: 1})
		b.pass(12)
		equal(t, "spit hurts through water", p.Health < health, false)
		equal(t, "spit in water", len(b.of("llama_spit")), 0)
	})
}

func TestTraderLlamasHateMonsters(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 12.5)
		for _, name := range []string{"zombie", "husk", "pillager", "wolf"} {
			for llama, hates := range map[string]bool{"trader_llama": true, "llama": name == "wolf"} {
				e, m := b.put(llama, 6.5, 64, 0.5)
				m.SetBase(b.known.speed, 0) // or it may walk away from the wolf
				o, x := b.put(name, map[bool]float64{true: 3, false: 0.5}[name == "wolf"], 64, 0.5)
				x.Still = true
				hunts := false
				for range 100 {
					b.pass(1)
					hunts = hunts || m.mind.target == o.ID
				}
				equal(t, llama+" hunts a "+name, hunts, hates)
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
	})
}

func TestCaravans(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		var all []*entity.Entity
		for i := range 13 {
			e, _ := b.tamely("llama", float64(i%5)*1.5+2, float64(i/5)*1.5)
			all = append(all, e)
		}
		b.pass(100)
		tied := func() (n int) {
			for _, e := range all {
				if b.rooms[0].caravan(e) > 0 {
					n++
				}
			}
			return n
		}
		equal(t, "a caravan without a lead", tied(), 0)
		b.Lead(all[0], p.Entity)
		b.until("ten walk in a row", 600, func() bool { return tied() == 10 })
		b.pass(100)
		equal(t, "llamas in the caravan", tied(), 10)
		for range 60 {
			b.pass(1)
			n := 0
			for _, e := range all {
				if e.Logic.(*Mob).Nature.(*Llama).ahead != 0 {
					n++
				}
			}
			equal(t, "llamas behind the first", n, 9)
		}
		equal(t, "one of them looks for a partner", couple(all[0].Logic.(*Mob), all[0], all[12]), false)
		for range 200 {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: p.Body.Pos.X - 0.12, Y: 64, Z: 0.5}})
			b.pass(1)
		}
		for _, e := range all {
			if far := flat(p.Entity, e); b.rooms[0].caravan(e) > 0 && far > 34 {
				t.Errorf("one of the caravan is %.1f blocks away", far)
			}
		}
		if n := tied(); n < 8 {
			t.Errorf("only %d have followed", n)
		}
		second := b.rooms[0].follower(all[0], all[0].Logic.(*Mob).Nature.(*Llama))
		b.exit(second, entity.Unloaded)
		b.Lead(all[0], nil)
		b.pass(10)
		for _, e := range all {
			equal(t, "walks behind another", e != second && e.Logic.(*Mob).Nature.(*Llama).ahead != 0, false)
		}
		equal(t, "the first may look for a partner", llamaAlone(all[0]), true)
	})
}

type testLeaver struct {
	Villager
	left int32
}

func (x *testLeaver) leavesIn() int32 { return x.left }

func TestTraderLlamasLeave(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		boss := &testLeaver{left: 100}
		b.teach("wandering_trader", &species{nature: func() nature { return boss }})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		trader, _ := b.put("wandering_trader", 4.5, 64, 0.5)
		llama := func(change func(e *entity.Entity, x *TraderLlama)) (*entity.Entity, *TraderLlama) {
			e, m := b.put("trader_llama", 5.5, 64, 0.5)
			x := m.Nature.(*TraderLlama)
			x.belongsTo(trader.UUID)
			x.Leaves = 30
			change(e, x)
			return e, x
		}
		tied, x := llama(func(e *entity.Entity, _ *TraderLlama) { b.Lead(e, trader) })
		b.offers(p, tied, "", 0, false)
		equal(t, "rides the llama of a trader", p.Vehicle, 0)
		alone, _ := llama(func(*entity.Entity, *TraderLlama) {})
		tame, _ := llama(func(_ *entity.Entity, x *TraderLlama) { x.Tamed = true })
		taken, _ := llama(func(e *entity.Entity, _ *TraderLlama) { b.Lead(e, p.Entity) })
		named, _ := llama(func(e *entity.Entity, _ *TraderLlama) { e.Logic.(*Mob).Stays = true })
		b.pass(60)
		equal(t, "alone, tame, taken, made to stay", [4]bool{alive(alone), alive(tame), alive(taken), alive(named)}, [4]bool{false, true, true, b.modernMounts(named)})
		if x.Leaves > 99 || x.Leaves < 30 {
			t.Errorf("it stays for %d ticks", x.Leaves)
		}
		boss.left = 1
		b.pass(30)
		equal(t, "is still there after its trader", alive(tied), false)
		equal(t, "leads left", b.dropped()["minecraft:lead"], 0)
	})
}

func TestBredTraderLlamasStay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		for _, other := range []string{"trader_llama", "llama"} {
			child := b.parents("trader_llama", other)
			m := child.Logic.(*Mob)
			stays := other == "trader_llama" && b.modernMounts(child)
			equal(t, "child with a "+other+" is made to stay", m.Stays, stays)
			if x, ok := m.Nature.(*TraderLlama); ok {
				x.Leaves = 20
				b.pass(40)
				equal(t, "it is still there", alive(child), stays)
			}
			if alive(child) {
				b.exit(child, entity.Discarded)
			}
		}
	})
}

// TestBredTraderLlamasOfOldFilesStay is about those that 0.1.0-alpha.2 has saved. They say that they were bred, but not that they stay.
func TestBredTraderLlamasOfOldFilesStay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.loadIllager("trader_llama", geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, "Bred", int8(1), "DespawnDelay", int32(20))
		b.pass(40)
		equal(t, "it is still there", alive(e), b.modernMounts(e))
	})
}

// spits counts how often llamas spit in some ticks.
func (b *lab) spits(ticks int) int {
	seen := map[entity.ID]bool{}
	for range ticks {
		b.pass(1)
		for _, o := range b.of("llama_spit") {
			seen[o.ID] = true
		}
	}
	return len(seen)
}

// Measured: one that carries a player or an armor stand spits as ever, also at its rider, but not under another mob.
func TestLlamasSpitUnderRiders(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range []string{"player", "armor_stand", "pig"} {
			for _, by := range []string{"rider", "zombie"} {
				e, m := b.put("llama", 4.5, 64, 0.5)
				m.Nature.(*Llama).Tamed = true
				rider, foe := p.Entity, p.Entity
				if kind != "player" {
					rider = b.load(t, kind, geom.Vec3{X: 4.5, Y: 64, Z: 0.5}, "NoAI", int8(1))
				}
				if by == "zombie" {
					foe = b.load(t, "zombie", geom.Vec3{X: 7.5, Y: 64, Z: 0.5}, "NoAI", int8(1))
				} else if foe = rider; kind == "armor_stand" {
					continue
				}
				b.Mount(rider, e)
				b.pass(5)
				b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: foe}, 1)
				equal(t, fmt.Sprintf("under a %s it spits at its %s", kind, by), b.spits(150), map[bool]int{false: 1}[kind == "pig"])
				b.Dismount(rider)
				for _, o := range []*entity.Entity{e, rider, foe} {
					if o != p.Entity && alive(o) {
						b.exit(o, entity.Discarded)
					}
				}
			}
		}
	})
}

func TestLlamasGuardTheirTrader(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.teach("wandering_trader", &species{})
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		trader, x := b.put("wandering_trader", 5.5, 64, 0.5)
		x.Still = true
		e, m := b.put("trader_llama", 6.5, 64, 2.5)
		hit := func() { b.Hurt(trader, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1) }
		hit()
		equal(t, "spits without a lead", b.spits(blameTicks), 0)
		b.Lead(e, trader)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		hit()
		equal(t, "spits at one far from the trader", b.spits(blameTicks+1), 0)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64, Z: 0.5}})
		hit()
		if n := b.spits(210); n != 5 {
			t.Errorf("%d spits in 210 ticks", n)
		}
		b.blocks.Fill(4, 64, -16, 4, 68, 16, "stone")
		b.pass(300)
		b.blocks.Fill(4, 64, -16, 4, 68, 16, "air")
		equal(t, "goes on when it sees its enemy again", b.spits(45) > 0, true)
		b.Lead(e, nil)
		equal(t, "goes on without a lead", b.spits(45) > 0, true)
		b.exit(e, entity.Discarded)

		e, m = b.put("trader_llama", 6.5, 64, 2.5)
		b.Lead(e, trader)
		trader.Logic.(*Mob).pause = 0
		hit()
		b.pass(20)
		equal(t, "hunts", TargetOf(e), p.ID)
		b.Kill(trader)
		equal(t, "spits after the death of its trader", b.spits(100), 0)
		equal(t, "still hunts", m.mind.target, 0)
		b.exit(e, entity.Discarded)

		trader, x = b.put("wandering_trader", 5.5, 64, 0.5)
		x.Still = true
		e, _ = b.put("trader_llama", 6.5, 64, 2.5)
		b.Lead(e, trader)
		b.pass(1)
		hit()
		equal(t, "spits before the death of its trader", b.spits(60) > 0, true)
		b.Kill(trader)
		b.Lead(e, p.Entity)
		equal(t, "goes on although its enemy leads it now", b.spits(60) > 0, true)
	})
}

func TestLlamasOnLeadsStayAngry(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, x := range [...][4]int32{{-3, -4, 9, -4}, {-3, 5, 9, 5}, {-3, -4, -3, 5}, {9, -4, 9, 5}} { // so that nobody runs too far
			b.blocks.Fill(x[0], 64, x[1], x[2], 64, x[3], "oak_fence")
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		pig, x := b.put("pig", 3.5, 64, 0.5)
		x.Still = true
		for _, kind := range []string{"llama", "trader_llama"} {
			for _, held := range []bool{false, true} {
				e, _ := b.put(kind, 4.5, 64, 2.5)
				if held {
					b.Lead(e, pig)
				}
				b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
				n := b.spits(300)
				equal(t, kind+" spits once", n == 1, !held)
				t.Log(kind, held, n)
				equal(t, kind+" goes on", n > 3, held)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestWhatScaresLlamas(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20.5)
		for kind, c := range map[string]struct {
			blows bool
			pace  float64
		}{"llama": {false, 1.2}, "trader_llama": {true, 2}} {
			for cause, want := range map[key.Key]bool{mobAttack: c.blows, "minecraft:cactus": true} {
				e, m := b.put(kind, 0.5, 64, 0.5)
				b.pass(3)
				b.Hurt(e, b.Damage(cause), 1)
				equal(t, kind+" runs from "+string(cause), m.scared > e.Age, want)
				if want {
					b.until("it runs", 40, func() bool { return m.mind.at < len(m.mind.way) })
					equal(t, "pace of a "+kind, m.mind.pace, c.pace)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestOnLeadsNobodyStrikesFarBack hits golems on a lead from different places.
func TestOnLeadsNobodyStrikesFarBack(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 30.5)
		pig, x := b.put("pig", 0.5, 64, 0.5)
		x.Still = true
		for at, strikes := range map[float64]bool{4.9: true, 5.1: false} {
			for _, held := range []bool{true, false} {
				e, _ := b.put("iron_golem", 0.5, 64, 2.5)
				if held {
					b.Lead(e, pig)
				}
				cow, y := b.put("cow", at, 64, 0.5)
				y.Still = true
				b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: cow}, 1)
				b.pass(3)
				equal(t, "strikes back", TargetOf(e) == cow.ID, strikes || !held)
				b.exit(e, entity.Discarded)
				b.exit(cow, entity.Discarded)
			}
		}
	})
}

// --- camels -------------------------------------------------------------------------------------------------------------

func TestCamelsSit(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		clock := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return clock }
		pass := func(n int) {
			for range n {
				clock++
				b.pass(1)
			}
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.tamely("camel", 3.5, 0.5)
		x, full := m.Nature.(*Camel), e.Body.Size.Height
		lies := func() bool { return e.Body.Pose == b.Types.Pose("sitting") }
		sat := false
		for range 6000 {
			if pass(1); lies() {
				sat = true
				break
			}
		}
		equal(t, "sits down at last", sat, true)
		equal(t, "time that others see", e.Meta[b.Types.Of(e.Type, "Camel", "LAST_POSE_CHANGE_TICK")], any(-clock))
		if e.Body.Size.Height > full/2 {
			t.Errorf("it is %v high", e.Body.Size.Height)
		}
		again, err := b.Load(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "sits after loading", again.Body.Pose == e.Body.Pose && again.Body.Size == e.Body.Size, true)
		at := e.Body.Pos
		b.Mount(p.Entity, e)
		b.Steer(p, WantsAhead)
		pass(camelDown - 5)
		equal(t, "gets up before it is down", lies(), true)
		b.Steer(p, 0)
		pass(10)
		equal(t, "sits with a rider", lies() && !b.ride(p, 0.1, 0, 0) && e.Body.Pos == at, true)
		here := blockAt(at)
		b.blocks.Fill(here.X-1, 65, here.Z-1, here.X+1, 65, here.Z+1, "stone")
		equal(t, "dashes while it sits", b.Leap(p, 100) && x.dashes, false)
		b.Steer(p, WantsAhead)
		pass(3)
		equal(t, "sits below a ceiling", lies(), true)
		b.blocks.Fill(here.X-1, 65, here.Z-1, here.X+1, 65, here.Z+1, "air")
		pass(3)
		equal(t, "gets up", !lies() && x.Since > 0 && e.Body.Size.Height == full, true)
		b.Dismount(p.Entity)
		camelLiesDown(b.Entities, e, m, nil)
		equal(t, "sits again", lies(), true)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		equal(t, "gets up at once when it is hurt", lies() || x.busy(clock), false)
		camelLiesDown(b.Entities, e, m, nil)
		pass(camelDown)
		here = blockAt(e.Body.Pos)
		b.blocks.Put(here.X, 64, here.Z, "water")
		pass(3)
		b.blocks.Put(here.X, 64, here.Z, "air")
		equal(t, "sits in water", lies(), false)
		pass(20) // until it has come down again
		camelLiesDown(b.Entities, e, m, nil)
		b.Lead(e, p.Entity)
		b.Move(p.Entity, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{X: leadPulls + 2})})
		pass(camelDown + 2)
		equal(t, "sits although somebody pulls", lies(), false)
		b.Lead(e, nil)
		pass(camelUp)
		m.Gear[Saddle] = item.Stack{}
		b.Mount(p.Entity, e)
		for range 3000 {
			if pass(1); lies() {
				t.Fatal("sits down with a rider")
			}
		}
		b.Dismount(p.Entity)
		camelLiesDown(b.Entities, e, m, nil)
		b.Move(p.Entity, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{X: 6})})
		b.hold(p, "cactus", 1)
		at = e.Body.Pos
		for range 600 {
			if pass(1); x.busy(clock) {
				equal(t, "walks before it stands", e.Body.Pos, at)
			} else if flat(p.Entity, e) < 4 {
				return
			}
		}
		t.Errorf("a cactus leaves it %.1f blocks away, lying %v", flat(p.Entity, e), lies())
	})
}

// TestCamelsFollow compares them with a llama, although their speed is only half of its.
func TestCamelsFollow(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		comes := func(name, food string) int {
			e, _ := b.put(name, 0.5, 64, 0.5)
			defer b.exit(e, entity.Discarded)
			b.hold(p, food, 1)
			return b.until("a "+name+" comes", 400, func() bool { return flat(p.Entity, e) < 3.5 })
		}
		llama := comes("llama", "hay_block")
		for name, food := range map[string]string{"camel": "cactus", "camel_husk": "rabbit_foot"} {
			ticks := math.MaxInt
			for range 8 { // some do something else before they look around
				ticks = min(ticks, comes(name, food))
			}
			if ticks > llama*5/4 {
				t.Errorf("a %s needs %d ticks, a llama %d", name, ticks, llama)
			}
		}
	})
}

// TestCamelsRest has the times of the official servers, where nothing changes in the first 400 ticks and a rest lasts 469 on average.
func TestCamelsRest(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-26, 64, -26, 26, 66, 26, "stone")
	b.blocks.Fill(-25, 64, -25, 25, 66, 25, "air")
	b.join("Anna", 0.5, 64, 0.5)
	var all []*Camel
	for i := range 24 {
		_, m := b.put([]string{"camel", "camel_husk"}[i%2], float64(i%6)*8-20, 64, float64(i/6)*10-15)
		all = append(all, m.Nature.(*Camel))
	}
	lay, since, rests, sum := make([]bool, len(all)), make([]int, len(all)), 0, 0
	for now := range 6000 {
		b.pass(1)
		for i, x := range all {
			lies, lasted := x.Since < 0, now-since[i]
			if lies == lay[i] {
				continue
			}
			if lasted < camelSettles-camelUp {
				t.Fatalf("it changes its mind after %d ticks", lasted)
			}
			if lay[i] {
				rests++
				sum += lasted
			}
			lay[i], since[i] = lies, now
		}
	}
	if mean := sum / max(rests, 1); rests < 60 || mean < 440 || mean > 500 {
		t.Errorf("%d rests of %d ticks on average", rests, mean)
	}
}

// TestCamelsFromLater loads camels that sat down or got up at a time that is still to come.
func TestCamelsFromLater(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 6.5)
		for i, since := range []int64{50000, -50000, math.MinInt64} {
			e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:camel").Put("Pos", doubles(geom.Vec3{X: float64(i) * 5, Y: 64})).Put("LastPoseTick", since))
			if err == nil {
				err = b.Enter(e, b.level)
			}
			if err != nil {
				t.Fatal(err)
			}
			at := e.Body.Pos
			b.until(fmt.Sprint("one that has rested since ", since, " walks"), 4000, func() bool { return between(e.Body.Pos, at) > 1 })
		}
	})
}

// --- striders -----------------------------------------------------------------------------------------------------------

func TestStridersFreeze(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(8, 60, -20, 30, 63, 20, "lava")
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("strider", 2.5, 64, 0.5)
		x, slot := m.Nature.(*Strider), b.Types.Of(e.Type, "Strider", "DATA_SUFFOCATING")
		usual := m.Value(b.known.speed)
		b.pass(2)
		equal(t, "cold on land", x.cold && e.Meta[slot] == true, true)
		near(t, "speed in the cold", m.Value(b.known.speed), usual*(1+striderShivers))
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 18.5, Y: 63.9, Z: 0.5}})
		b.pass(3)
		equal(t, "cold on lava", x.cold || e.Meta[slot] != false, false)
		near(t, "speed on lava", m.Value(b.known.speed), usual)
		equal(t, "burns", m.Fire > 0 || m.Health < 20, false)
		o, y := b.put("strider", 18.5, 66, 0.5)
		b.Mount(o, e)
		b.pass(3)
		equal(t, "cold on a warm one", y.Nature.(*Strider).cold, b.locks[e.Type] == entity.NoSlot)
		b.exit(o, entity.Discarded)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 18.5, Y: 61, Z: 0.5}})
		b.until("it comes up", 200, func() bool { return e.Body.Pos.Y >= 63.5 })
		b.pass(20)
		near(t, "height at which lava carries it", e.Body.Pos.Y, 63.5)

		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64, Z: 0.5}})
		b.blocks.Fill(1, 64, -1, 4, 64, 2, "water")
		m.kind.goals = nil
		b.pass(100)
		if lost := 20 - m.Health; lost < 9 || lost > 11 {
			t.Errorf("%v points in 5 seconds in water", lost)
		}
		b.exit(p.Entity, entity.Discarded)
	})
}

func TestStridersFreezeOnOtherMounts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(8, 64, -4, 16, 64, 4, "lava")
		for _, name := range []string{"oak_boat", "minecart", "armor_stand", "pig", "horse"} {
			for _, lava := range []bool{false, true} {
				if lava && (name == "oak_boat" || name == "minecart") { // they burn
					continue
				}
				v := b.load(t, name, geom.Vec3{X: map[bool]float64{false: 2.5, true: 12.5}[lava], Y: 64, Z: 0.5}, "NoAI", int8(1), "NoGravity", int8(1), "Invulnerable", int8(1))
				e, m := b.put("strider", v.Body.Pos.X, 64, 0.5)
				b.Mount(e, v)
				b.pass(4)
				equal(t, fmt.Sprintf("cold on a %s, in lava %v", name, lava), m.Nature.(*Strider).cold, !lava || name != "pig")
				b.exit(e, entity.Discarded)
				b.exit(v, entity.Discarded)
			}
		}
	})
}

func TestStridersSeekLava(t *testing.T) {
	for _, v := range versions {
		b := newPlains(t, v, &testSky{})
		b.place(7, 60, -20, 30, 63, 20, "lava")
		b.join("Anna", 0.5, 64, 20.5)
		e, m := b.put("strider", 2.5, 64, 0.5)
		m.kind.goals = slices.DeleteFunc(m.kind.goals, func(g goal) bool { return g.rank > 4 })
		b.until("it is on lava", 2000, func() bool { return e.Body.Pos.X > 7 })
	}
}

func TestStridersWalkOnLava(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-20, 60, -20, 30, 63, 20, "lava")
		b.join("Anna", 0.5, 70, 0.5)
		e, m := b.put("strider", 0.5, 63.5, 0.5)
		m.kind.goals = []goal{{uses: walks, begin: func(t *thought) bool { return t.leave(geom.Vec3{X: 16.5, Y: 63, Z: 0.5}, 1) }, stay: walking}}
		fastest := 0.0
		for range 80 {
			at := e.Body.Pos
			b.pass(1)
			fastest = max(fastest, e.Body.Pos.X-at.X)
			near(t, "height", e.Body.Pos.Y, 63.5)
		}
		if math.Abs(fastest-0.0675) > 0.001 {
			t.Errorf("%v blocks per tick on lava, want .0675", fastest)
		}

		b.blocks.Fill(-20, 63, -20, 30, 63, 20, "lava[level=2]")
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 63, Z: 0.5}})
		m.kind.goals = nil
		low, high := 64.0, 0.0
		b.pass(40)
		for range 40 {
			b.pass(1)
			low, high = min(low, e.Body.Pos.Y), max(high, e.Body.Pos.Y)
		}
		if low < 63.4 || high > 63.55 || high-low < 0.05 {
			t.Errorf("it bobs from %v to %v on lava that flows", low, high)
		}
	})
}

// TestStridersBobInLava lets striders fall into lava that flows, which slows and lifts them after each step.
func TestStridersBobInLava(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 70, 20.5)
		for block, want := range map[string][2]float64{"lava[level=4]": {0.467, 0.203}, "lava[level=6]": {0.255, 0}} {
			b.place(0, 64, 0, 0, 64, 0, block)
			e, m := b.put("strider", 0.5, 66, 0.5)
			m.kind.goals = nil
			b.pass(9)
			top := 0.0
			for range 24 {
				b.pass(1)
				top = max(top, e.Body.Pos.Y-64)
			}
			low := top
			for range 6 {
				b.pass(1)
				low = min(low, e.Body.Pos.Y-64)
			}
			if math.Abs(top-want[0]) > 0.002 || math.Abs(low-want[1]) > 0.002 && block == "lava[level=4]" {
				t.Errorf("in %s it gets up to %v and then sinks to %v, want %v", block, top, low, want)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestStridersLeaveCoveredLava(t *testing.T) {
	for _, v := range versions {
		b := newPlains(t, v, &testSky{})
		b.place(-3, 63, -3, 3, 63, 3, "lava")
		b.place(-3, 64, -3, 3, 64, 3, "stone")
		b.join("Anna", 0.5, 64, 20.5)
		e, m := b.put("strider", 0.5, 65, 0.5)
		m.kind.goals = slices.DeleteFunc(m.kind.goals, func(g goal) bool { return g.name != "strider_go_to_lava" })
		for range 100 {
			b.pass(1)
			equal(t, "it seeks lava below stone", m.mind.goals, 0)
		}
		b.place(3, 64, -3, 3, 64, 3, "air")
		b.until("it is on lava", 400, func() bool { return e.Body.Pos.X > 3 })
	}
}

func TestStridersHateRain(t *testing.T) {
	for _, v := range versions {
		b := newPlains(t, v, &testSky{raining: true})
		b.place(8, 66, -4, 16, 66, 4, "stone")
		b.join("Anna", 0.5, 64, 20.5)
		_, m := b.put("strider", 0.5, 64, 0.5)
		_, dry := b.put("strider", 12.5, 64, 0.5)
		m.kind.goals = nil
		b.pass(100)
		if lost := 20 - m.Health; lost < 9 || lost > 11 {
			t.Errorf("%v points in 5 seconds in the rain", lost)
		}
		equal(t, "health below a roof", dry.Health, 20)

		b.place(-2, 63, -2, 2, 63, 2, "lava")
		b.pass(20)
		m.Health = 20
		if b.pass(100); m.Health > 11 {
			t.Errorf("%v points in 5 seconds in lava in the rain", 20-m.Health)
		}
	}
}

func TestStridersSpeak(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("strider", 6.5, 64, 0.5)
		says := func() key.Key {
			b.audience.near = nil
			b.call(e, "ambient")
			x, _ := last[*out.Sound](b.audience.near)
			if x == nil || x.ID == registry.None {
				return ""
			}
			return x.Name
		}
		b.pass(4)
		equal(t, "usually", says(), "minecraft:entity.strider.ambient")
		b.hold(p, "warped_fungus_on_a_stick", 1)
		b.pass(4)
		calls := func(name string, every float64, scared int32) {
			t.Helper()
			equal(t, "what it says now and then instead of "+name, says(), "")
			n, ticks := 0, 0
			for ; ticks < 20000; ticks++ {
				b.audience.near = nil
				m.scared = e.Age + scared
				b.pass(1)
				n += b.netherHeard("entity.strider." + name)
				equal(t, "other calls", b.netherHeard("entity.strider.ambient"), 0)
			}
			if got := float64(ticks) / float64(max(n, 1)); got < every*0.7 || got > every*1.4 {
				t.Errorf("%s once in %.0f ticks, want %.0f", name, got, every)
			}
		}
		calls("happy", striderHums, 0)
		b.hold(p, "stone", 1)
		b.pass(4)
		m.scared = e.Age + 40
		b.pass(4)
		calls("retreat", striderCries, 40)
		m.scared = 0
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64, Z: 0.5}})
		equal(t, "sticks eaten", b.offers(p, e, "warped_fungus_on_a_stick", 1, false) == 1 && m.Love == 0, true)
		equal(t, "fungi left", b.offers(p, e, "warped_fungus", 1, false) == 0 && m.Love > 0, true)
	})
}

// TestStridersBringRiders has the shares of the official servers. Since 26.3 only those that appear by themselves bring zombified piglins.
func TestStridersBringRiders(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40.5)
		const births = 1500
		for _, why := range []Reason{Naturally, Hatched, Summoned} {
			with := striderPiglins
			if why != Naturally && b.data.Version.Data >= striderAlone {
				with = 0
			}
			babies, piglins := b.ridersOfStriders(why, births)
			farmShare(t, "with a zombified piglin: "+string(why), piglins, births, with)
			farmShare(t, "with a baby: "+string(why), babies, births, striderBabies*(1-with))
		}
		child := b.Spawn(b.level, b.Types.ID("minecraft:strider"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Hatched)
		child.Logic.(*Mob).Nature.(*Strider).brings = striderBringsPiglin
		b.SetGrowth(child, -childhood)
		b.pass(2)
		equal(t, "riders of a baby", len(child.Riders), 0)
	})
}

// TestStridersKeepWhatTheyGetFirst saddles and mounts a new strider before its own rider comes, as plugins do when they make one.
func TestStridersKeepWhatTheyGetFirst(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		saddle := b.env.Items.With(b.stack("saddle", 1), b.data.ID(components, "minecraft:custom_name"), "Alice's")
		for _, brings := range []func(*Entities, *entity.Entity, *Mob, *deed){striderBringsPiglin, striderBringsBaby} {
			for _, rides := range []bool{false, true} {
				e, m := b.put("strider", 1.5, 64, 0.5)
				m.Nature.(*Strider).brings = brings
				b.Harness(e, Saddle, saddle)
				if rides {
					equal(t, "gets on", b.Seat(p.Entity, e), true)
				}
				was := b.level.Ents.(*entity.Index).Len()
				b.pass(3)
				equal(t, "its saddle is the same", item.Equal(m.Gear[Saddle], saddle), true)
				equal(t, "riders", len(e.Riders), 1)
				if rides {
					equal(t, "somebody else comes", b.level.Ents.(*entity.Index).Len()-was, 0)
					b.Dismount(p.Entity)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func (b *lab) ridersOfStriders(why Reason, births int) (babies, piglins int) {
	for range births {
		e := b.Spawn(b.level, b.Types.ID("minecraft:strider"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, why)
		b.pass(1)
		saddled := e.Logic.(*Mob).Gear[Saddle].Count > 0
		if len(e.Riders) == 0 {
			equal(b.t, "a saddle without a rider", saddled, false)
			b.exit(e, entity.Discarded)
			continue
		}
		rider := b.level.Ents.ByID(e.Riders[0])
		m := rider.Logic.(*Mob)
		if rider.Type == e.Type {
			equal(b.t, "a baby, no saddle", [2]bool{m.Baby(), saddled}, [2]bool{true, false})
			babies++
		} else {
			equal(b.t, "in the hand of the rider", m.Gear[MainHand].Item, b.data.ID(itemTypes, "minecraft:warped_fungus_on_a_stick"))
			equal(b.t, "saddle", saddled, true)
			piglins++
		}
		b.exit(rider, entity.Discarded)
		b.exit(e, entity.Discarded)
	}
	return babies, piglins
}

// --- the undead ---------------------------------------------------------------------------------------------------------

// TestTrapsHaveTameHorses lets lightning bring horses that riders can steer.
func TestTrapsHaveTameHorses(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.SetFeeling(&struckGround{})
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		for name, bring := range map[string]func(){
			"thunder": func() {
				for len(b.of("skeleton_horse")) == 0 {
					b.Thunder(b.level, geom.BlockPos{Y: 64}, false)
				}
			},
			"a file": func() { b.loadIllager("skeleton_horse", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, savedTrap, int8(1)) },
		} {
			bring()
			first := b.of("skeleton_horse")[0]
			b.goes(p, 8.5, 64, 0.5)
			b.pass(2)
			horses, leaps := b.of("skeleton_horse"), map[float64]bool{}
			equal(t, name+": horses", len(horses), 1+trapOthers)
			for _, e := range horses {
				m := e.Logic.(*Mob)
				equal(t, name+": tame", steedOf(m).tame(), true)
				again, err := b.Load(b.Save(e))
				equal(t, name+": tame in the file", err == nil && steedOf(again.Logic.(*Mob)).tame(), true)
				if leaps[m.Value(b.known.jumpStrength)] = true; e == first {
					near(t, name+": how the first one jumps", m.Value(b.known.jumpStrength), 0.7)
				}
			}
			equal(t, name+": ways to jump", len(leaps), 1+trapOthers)
			for _, e := range append(horses, b.of("skeleton")...) {
				b.exit(e, entity.Discarded)
			}
			b.goes(p, 40.5, 64, 0.5)
		}
	})
}

func TestLightningKeepsRiders(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.SetFeeling(&struckGround{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		pig, _ := b.put("pig", 0.5, 64, 0.5)
		b.Seat(p.Entity, pig)
		b.Flash(b.level, pig.Body.Pos, ByWeather, false, nil)
		b.pass(5)
		all := b.of("zombified_piglin")
		equal(t, "piglins", len(all), 1)
		equal(t, "rides the piglin", p.Vehicle, all[0].ID)
	})
}

func TestLightningKeepsTheAgeOfPigs(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i := range 200 {
			pig, _ := b.put("pig", 0.5, 64, 0.5)
			young := i%2 == 1
			b.SetGrowth(pig, -childhood*int32(switched(young)))
			b.turnsInto(b.level, pig, pig, "minecraft:zombified_piglin")
			e := b.of("zombified_piglin")[0]
			equal(t, "a baby", e.Logic.(*Mob).Baby(), young)
			on, _ := b.Save(e).Bool("IsBaby")
			equal(t, "a baby in the file", on, young)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestZombieHorses(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, name := range []string{"zombie_horse", "camel_husk"} {
			e, m := b.put(name, 1.5, 64, 0.5)
			equal(t, name+" stays", m.remains(e), false)
			b.offers(p, e, "", 0, true)
			equal(t, name+" stays after a click", m.remains(e), true)
			b.exit(e, entity.Discarded)
		}
		bare, m := b.put("zombie_horse", 1.5, 64, 0.5)
		_, x := b.put("zombie_horse", 4.5, 64, 0.5)
		x.Gear[BodyArmor] = b.stack("iron_horse_armor", 1)
		b.until("it burns", 600, func() bool { return m.Fire > 0 })
		b.pass(200)
		equal(t, "one with armor burns", x.Fire > 0 || x.Gear[BodyArmor].Count != 1, false)
		equal(t, "appears in peaceful worlds", b.kinds[bare.Type].gentle, false)
	})
}

func TestHerdsOfHorses(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, most := range map[string]int{"horse": 6, "donkey": 6, "llama": 4, "camel": 4} {
			equal(t, "most in a group of type "+name, b.flock(b.Types.ID(key.MC(name))), most)
		}
	})
}

func TestWhereMountsAppear(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(16, 63, 0, 31, 63, 15, "sand")
		b.blocks.Fill(32, 60, 0, 47, 63, 15, "lava")
		r := b.rooms[0]
		w := &b.workers[0]
		w.enter(b.Entities, r)
		fits := func(name string, x, y int32) bool {
			d := dice(7)
			return w.suits(&d, b.Types.ID(key.MC(name)), geom.BlockPos{X: x, Y: y, Z: 8}, 30*30)
		}
		for _, name := range []string{"horse", "donkey", "llama"} {
			equal(t, name+" on grass and on sand", [2]bool{fits(name, 8, 64), fits(name, 24, 64)}, [2]bool{true, false})
		}
		equal(t, "camels on grass and on sand", [2]bool{fits("camel", 8, 64), fits("camel", 24, 64)}, [2]bool{false, true})
		equal(t, "striders in lava, below and on land", [3]bool{fits("strider", 40, 63), fits("strider", 40, 61), fits("strider", 8, 64)}, [3]bool{true, true, false})
		b.blocks.Fill(38, 65, 6, 42, 65, 10, "stone")
		equal(t, "striders in lava with one block of air below a roof", fits("strider", 40, 61), true)
		b.blocks.Fill(38, 64, 6, 42, 64, 10, "stone")
		equal(t, "striders in lava below stone", [2]bool{fits("strider", 40, 63), fits("strider", 40, 61)}, [2]bool{false, false})
		b.blocks.Fill(38, 64, 6, 42, 65, 10, "air")
		b.blocks.Fill(38, 62, 6, 42, 62, 10, "glass_pane")
		equal(t, "striders in lava above and below panes", [2]bool{fits("strider", 40, 63), fits("strider", 40, 60)}, [2]bool{true, false})
		equal(t, "zombie horses by day", fits("zombie_horse", 8, 64), false)
		for name, k := range map[string]bool{"mule": true, "skeleton_horse": true, "trader_llama": true, "camel_husk": true, "horse": false, "zombie_horse": false, "strider": false} {
			equal(t, name+" lurks", b.kinds[b.Types.ID(key.MC(name))].lurks, k)
		}
	})
}

func TestStridersStayInDeepLava(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 14.5)
		for _, x := range []struct {
			rider        string
			deep         int32
			walks, comes bool // about, and out of the lava
		}{{"", 1, true, false}, {"", 2, true, false}, {"cow", 1, true, true}, {"cow", 2, true, false}, {"strider", 2, false, false}} {
			b.blocks.Fill(-3, 60, -3, 3, 63, 3, "stone")
			b.blocks.Fill(-3, 64-x.deep, -3, 3, 63, 3, "lava")
			e, _ := b.put("strider", 0.5, 63.5, 0.5)
			if x.rider != "" {
				o, m := b.put(x.rider, 0.5, 65, 0.5)
				if x.rider == "strider" {
					b.SetGrowth(o, -childhood)
				}
				m.Invulnerable = true
				equal(t, x.rider+" rides", b.Seat(o, e), true)
			}
			walks, comes := false, false
			for n := 0; n < 4000 && (walks != x.walks || comes != x.comes) || n < 1200 && !x.comes; n++ {
				b.pass(1)
				at := e.Body.Pos
				walks = walks || n > 5 && math.Hypot(at.X-0.5, at.Z-0.5) > 0.4
				comes = comes || max(math.Abs(at.X-0.5), math.Abs(at.Z-0.5)) > 4
			}
			what := fmt.Sprintf("strider with %q in lava %d blocks deep", x.rider, x.deep)
			equal(t, what+" walks about", walks, x.walks)
			equal(t, what+" comes out", comes, x.comes)
			b.clearNether()
		}
	})
}

func TestStridersCarryAcrossLakes(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 15.5)
		b.blocks.Fill(-14, 62, -14, 14, 63, 14, "lava")
		e, _ := b.put("strider", 0.5, 63.5, 0.5)
		o, m := b.put("cow", 0.5, 65, 0.5)
		m.Invulnerable = true
		equal(t, "a cow rides", b.Seat(o, e), true)
		b.until("they set out where no land is near", 4000, func() bool {
			return math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5) > 3
		})
	})
}
