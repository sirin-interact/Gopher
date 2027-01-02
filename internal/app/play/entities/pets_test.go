package entities

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// petLabs runs a test on a meadow of every version.
func petLabs(t *testing.T, sky testSky, run func(t *testing.T, b *lab)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			own := sky
			b := newPackLab(t, v, &own)
			b.rules.off["minecraft:universal_anger"] = true
			run(t, b)
		})
	}
}

// own puts a tame pet onto the meadow. It does not sit.
func (b *lab) own(p *Player, name string, x, z float64) (*entity.Entity, *Mob, *Pet) {
	b.t.Helper()
	e, m := b.put(name, x, 64, z)
	pet := petOf(m)
	pet.Owner, m.Stays = p.UUID, true
	if name == "wolf" {
		b.wolfThrives(e, m)
	}
	m.Nature.show(b.Entities, e)
	return e, m, pet
}

func (b *lab) metaOf(e *entity.Entity, class, field string) any {
	b.t.Helper()
	slot := b.Types.Of(e.Type, class, field)
	if slot == entity.NoSlot {
		b.t.Fatalf("no field %s.%s", class, field)
	}
	return e.Meta[slot]
}

func (b *lab) sits(e *entity.Entity) bool {
	return b.metaOf(e, "TamableAnimal", "DATA_FLAGS_ID").(int8)&sitting != 0
}

func (b *lab) goes(p *Player, x, y, z float64) {
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: x, Y: y, Z: z}})
	p.Body.OnGround, p.Next.OnGround = true, true
}

func (b *lab) hurts(e, by *entity.Entity, damage float32) {
	b.t.Helper()
	LivingOf(e).pause = 0
	name := playerAttack
	if !isPlayer(by) {
		name = mobAttack
	}
	b.Hurt(e, Source{Type: b.Damage(name).Type, By: by, Direct: by}, damage)
}

// petPicky refuses what a being hunts of its own accord.
type petPicky struct{ Quiet }

func (petPicky) Targeting(_ *entity.Entity, to **entity.Entity, why Aim) bool {
	return *to == nil || why != AtPrey
}

// petMeddler does something in the middle of what happens.
type petMeddler struct {
	Quiet
	does func(e *entity.Entity)
}

func (x *petMeddler) Teleporting(e *entity.Entity, _ *Place, _ string) bool {
	x.does(e)
	return true
}

func (x *petMeddler) Dying(e *entity.Entity, _ *Death) bool {
	x.does(e)
	return true
}

// binding makes everything stick to its wearer.
type binding struct{ noSpells }

func (binding) Binds(item.Stack) bool { return true }

// --- all pets -----------------------------------------------------------------------------------------------------------

func TestPetsAreTamed(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			kind, item string
			odds       int32
		}{{"wolf", "bone", wolfOdds}, {"cat", "cod", catOdds}, {"cat", "salmon", catOdds}} {
			e, m := b.put(x.kind, 1.5, 64, 0.5)
			pet, tries, won := petOf(m), 3000, 0
			b.quiet()
			for range tries {
				b.hold(p, x.item, 5)
				equal(t, "the arm moves", b.Interact(p, e, Touch{}), true)
				equal(t, "items left", p.Inventory.Get(p.Held).Count, int32(4))
				if pet.owned() {
					won++
					if pet.Owner != p.UUID || !pet.Sits || !m.Stays || pet.Collar != petRed {
						t.Fatalf("a tame %s is %+v", x.kind, pet)
					}
					if x.kind == "wolf" && (m.Health != wolfHealth || m.Value(b.known.maxHealth) != wolfHealth) {
						t.Fatalf("a tame wolf has %v of %v", m.Health, m.Value(b.known.maxHealth))
					}
					pet.Owner, pet.Sits = entity.UUID{}, false
				}
			}
			share := 1 / float64(x.odds)
			if off := math.Abs(float64(won) - share*float64(tries)); off > 4*math.Sqrt(float64(tries)*share*(1-share)) {
				t.Errorf("%d of %d %s have tamed a %s", won, tries, x.item, x.kind)
			}
			equal(t, "hearts", b.shown("TAMING_SUCCEEDED"), won)
			equal(t, "smoke", b.shown("TAMING_FAILED"), tries-won)
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("wolf", 1.5, 64, 0.5)
		m.Nature.(*Wolf).Until = math.MaxInt64
		b.hold(p, "bone", 5)
		equal(t, "a bone for an angry wolf", b.Interact(p, e, Touch{}), false)
		equal(t, "bones left", p.Inventory.Get(p.Held).Count, int32(5))
	})
}

func TestPetsDoAsTheyAreTold(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 1.5, 64, -0.5)
		for i, kind := range []string{"wolf", "cat"} {
			e, _, pet := b.own(p, kind, 1.5, 0.5+float64(i))
			b.pass(5)
			equal(t, "it sits before", b.sits(e), false)
			equal(t, "another player", b.Interact(other, e, Touch{}), false)
			equal(t, "the off hand", b.Interact(p, e, Touch{Off: true}), false)
			equal(t, "told by those", pet.Sits, false)
			equal(t, "the owner", b.Interact(p, e, Touch{}), true)
			equal(t, "told", pet.Sits, true)
			b.pass(3)
			equal(t, "it sits", b.sits(e), true)
			b.goes(p, 30, 64, 0.5)
			at := e.Body.Pos
			b.pass(100)
			near(t, "way of one that sits", math.Sqrt(between(at, e.Body.Pos)), 0)
			b.goes(p, 0.5, 64, 0.5)

			b.Interact(p, e, Touch{})
			equal(t, "told the second time", pet.Sits, false)
			b.pass(2)
			equal(t, "it sits after the second time", b.sits(e), false)
			b.Interact(p, e, Touch{})
			b.pass(3)
			at = e.Body.Pos
			b.Hurt(e, b.Damage("minecraft:cactus"), 1)
			equal(t, kind+": the order after a hit", pet.Sits, kind == "cat")
			b.until(kind+" runs", 20, func() bool { return between(at, e.Body.Pos) > 1 && !b.sits(e) })
			b.goes(p, 0.5, 64, 30)
			if b.pass(200); kind == "cat" {
				equal(t, "a cat sits again", b.sits(e), true)
				equal(t, "it is far from its owner", flat(e, p.Entity) > teleportsFrom, true)
			}
			b.goes(p, 0.5, 64, 0.5)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestPetsWaitForTheirOwner(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		nether := b.addLevel("minecraft:the_nether", 1)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.mindless("skeleton")
		for _, kind := range []string{"wolf", "cat", "parrot"} {
			e, m := b.put(kind, 1.5, 64, 0.5)
			pet := m.Nature.(pet).pet()
			pet.Owner, m.Stays = p.UUID, true
			m.Nature.show(b.Entities, e)
			b.pass(5)
			equal(t, kind+" sits beside its owner", b.sits(e), false)
			b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			foe, _ := b.put("skeleton", 4.5, 64, 0.5)
			b.until(kind+" sits alone", 20, func() bool { return b.sits(e) })
			b.pass(20) // a parrot comes to rest
			at := e.Body.Pos
			b.pass(100)
			near(t, "way of "+kind, math.Sqrt(between(at, e.Body.Pos)), 0)
			c := nbt.NewCompound()
			m.Nature.save(b.Entities, c)
			told, _ := c.Bool("Sitting")
			equal(t, kind+" was told to", pet.Sits || told, false)
			b.exit(foe, entity.Discarded)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			b.pass(4)
			equal(t, kind+" sits when its owner is back", b.sits(e), false)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestPluginsDoNotTellWaitingPetsToSit(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		nether := b.addLevel("minecraft:the_nether", 1)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range []string{"wolf", "cat", "parrot"} {
			e, m := b.put(kind, 1.5, 64, 0.5)
			pet := m.Nature.(pet).pet()
			pet.Owner, m.Stays = p.UUID, true
			m.Nature.show(b.Entities, e)
			b.pass(5)
			b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			b.until(kind+" sits alone", 20, func() bool { return b.sits(e) })
			e.SetFlag(b.petFlags(e), belonging, true)
			b.Heed(e)
			b.pass(5)
			equal(t, kind+" was told to", pet.Sits, false)
			equal(t, kind+" still waits", b.sits(e), true)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			b.pass(4)
			equal(t, kind+" sits when its owner is back", b.sits(e), false)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestPetsArriveOnGoodGround holds what the official servers of 1.21.11 and 26.4.1 do.
func TestPetsArriveOnGoodGround(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 80, 0.5)
		b.place(-1, 79, -1, 1, 79, 1, "stone")
		ring := func(side, y int32, name string) {
			for i := -side; i <= side; i++ {
				for _, at := range [][2]int32{{i, -side}, {i, side}, {-side, i}, {side, i}} {
					b.place(at[0], y, at[1], at[0], y, at[1], name)
				}
			}
		}
		for _, x := range []struct {
			ground, feet, head, below, beside string
			good                              bool
		}{
			{ground: "stone", good: true}, {ground: "glass", good: true}, {ground: "ice", good: true}, {ground: "stone_slab", good: true}, {ground: "farmland", good: true},
			{ground: "soul_sand", good: true}, {ground: "slime_block", good: true}, {ground: "snow_block", good: true}, {ground: "chest", good: true}, {ground: "composter", good: true},
			{ground: "cauldron", good: true}, {ground: "campfire[lit=false]", good: true}, {ground: "red_bed", good: true}, {ground: "dirt_path", good: true}, {ground: "mud", good: true},
			{ground: "hopper", good: true}, {ground: "lantern", good: true}, {ground: "oak_leaves"}, {ground: "magma_block"}, {ground: "campfire[lit=true]"},
			{ground: "honey_block"}, {ground: "oak_fence"}, {ground: "cobblestone_wall"}, {ground: "oak_trapdoor"}, {ground: "lava_cauldron"}, {ground: "powder_snow"},
			{ground: "cobweb"}, {ground: "scaffolding[distance=0,bottom=false]"}, {ground: "pointed_dripstone[vertical_direction=up]", below: "stone"},
			{ground: "sulfur_spike[vertical_direction=up]", below: "stone"}, {ground: "icicle[vertical_direction=up]", below: "stone"},
			{ground: "stone", feet: "wither_rose"}, {ground: "stone", feet: "sweet_berry_bush"}, {ground: "stone", feet: "white_carpet"}, {ground: "stone", feet: "fire"},
			{ground: "stone", feet: "water"}, {ground: "stone", feet: "lava"}, {ground: "stone", feet: "powder_snow"}, {ground: "stone", feet: "snow[layers=4]"},
			{ground: "stone", feet: "short_grass", good: true}, {ground: "stone", feet: "torch", good: true}, {ground: "stone", feet: "snow[layers=1]", good: true},
			{ground: "stone", feet: "oak_pressure_plate", good: true}, {ground: "stone", feet: "rail", good: true}, {ground: "stone", feet: "cobweb", good: true},
			{ground: "stone", head: "stone", good: true}, {ground: "stone", head: "water"},
			{ground: "stone", beside: "water"}, {ground: "stone", beside: "lava"}, {ground: "stone", beside: "magma_block"},
		} {
			if b.data.ID(blocks, key.MC(strings.Split(x.ground, "[")[0])) == registry.None {
				continue
			}
			for side := int32(2); side <= 3; side++ {
				for y := int32(78); y <= 81; y++ {
					ring(side, y, "air")
				}
			}
			ring(2, 79, x.ground)
			for _, l := range []struct {
				side, y int32
				name    string
			}{{2, 80, x.feet}, {2, 81, x.head}, {2, 78, x.below}, {3, 79, x.beside}} {
				if l.name != "" {
					ring(l.side, l.y, l.name)
				}
			}
			for _, kind := range []string{"wolf", "cat", "parrot"} {
				b.goes(p, 0.5, 80, 0.5)
				e, m := b.put(kind, 0.5, 64, 0.5)
				m.Nature.(pet).pet().Owner, m.Stays = p.UUID, true
				good := x.good || kind == "parrot" && x.ground == "oak_leaves"
				came := false
				for range 60 {
					b.pass(1)
					came = came || e.Body.Pos.Y > 75
				}
				if came != good {
					t.Errorf("a %s arrives beside its owner %v on %+v", kind, came, x)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestFrightenedPetsGoToTheirOwner(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range []string{"wolf", "cat"} {
			for _, x := range []struct {
				far    float64
				change func(e *entity.Entity, pet *Pet)
				jumps  bool
			}{
				{13, func(*entity.Entity, *Pet) {}, true}, {4, func(*entity.Entity, *Pet) {}, false},
				{20, func(e *entity.Entity, _ *Pet) { b.Lead(e, b.company(e)) }, false},
			} {
				e, _, pet := b.own(p, kind, 0.5, 0.5+x.far)
				x.change(e, pet)
				b.Hurt(e, b.Damage("minecraft:cactus"), 1)
				jumped := false
				for range 20 {
					was := e.Body.Pos
					b.pass(1)
					jumped = jumped || between(was, e.Body.Pos) > 4
				}
				equal(t, fmt.Sprintf("%s jumps from %v blocks", kind, x.far), jumped, x.jumps)
				b.exit(e, entity.Discarded)
				for _, o := range b.of("cow") {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

func TestPetsTakeOrdersOfPlugins(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range []string{"wolf", "cat"} {
			e, _, pet := b.own(p, kind, 1.5, 0.5)
			slot := b.Types.Of(e.Type, "TamableAnimal", "DATA_FLAGS_ID")
			for _, on := range []bool{true, false} {
				e.SetFlag(slot, sitting, on)
				b.pass(4)
				equal(t, kind+" sits", pet.Sits, on)
				equal(t, kind+" shows it", b.sits(e), on)
			}
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("fox", 1.5, 64, 0.5)
		foxTrusts(e, p.UUID)
		b.pass(4)
		slot := b.Types.Of(e.Type, "Fox", "DATA_FLAGS_ID")
		e.SetFlag(slot, foxSits, true)
		b.pass(6)
		equal(t, "a fox sits", foxOf(m).bits, uint8(foxSits))
		e.SetFlag(slot, foxSits, false)
		b.pass(6)
		equal(t, "a fox sits no more", foxOf(m).bits, uint8(0))
	})
}

func TestPetsWaitUntilTheirOwnerIsSafe(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.mindless("zombie")
		z, m := b.put("zombie", 8.5, 64, 0.5)
		e, _, _ := b.own(p, "cat", 1.5, 0.5)
		beside := func(blocks float64) { b.goes(p, e.Body.Pos.X, 64, e.Body.Pos.Z+blocks) } // it strolls
		for _, x := range []struct {
			what string
			over func()
		}{
			{"after a while", func() { b.pass(blameTicks) }}, {"far from its owner", func() { beside(14) }}, {"once the zombie is dead", func() { b.SetHealth(z, 0) }},
		} {
			beside(1)
			b.hurts(p.Entity, z, 1)
			b.setPlace(e, geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, geom.Rot{}) // it may have walked away
			b.Interact(p, e, Touch{})
			b.pass(20)
			equal(t, "sits while the zombie is there", b.sits(e), false)
			x.over()
			b.pass(4)
			equal(t, "sits "+x.what, b.sits(e), true)
			beside(1)
			b.Interact(p, e, Touch{})
			b.pass(4)
			equal(t, "sits when it is told to get up", b.sits(e), false)
		}
		equal(t, "the zombie is dead", m.Dead(), true)
	})
}

func TestPetsFollow(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for kind, most := range map[string]float64{"wolf": 2, "cat": 5} {
			b.goes(p, 0.5, 64, 0.5)
			e, _, pet := b.own(p, kind, 0.5, 11.6)
			for range 200 {
				was := e.Body.Pos
				if b.pass(1); between(was, e.Body.Pos) > 1 {
					t.Fatalf("a %s has jumped from %v to %v", kind, was, e.Body.Pos)
				}
			}
			if far := flat(e, p.Entity); far > most+8 {
				t.Errorf("a %s is still %.1f blocks away", kind, far)
			}

			ring := func() bool {
				d := geom.BlockPos{X: blockAt(e.Body.Pos).X - blockAt(p.Body.Pos).X, Z: blockAt(e.Body.Pos).Z - blockAt(p.Body.Pos).Z}
				return max(d.X, -d.X, d.Z, -d.Z) >= clearOfOwner && max(d.X, -d.X, d.Z, -d.Z) <= besideOwner
			}
			far := func(back float64) { b.goes(p, e.Body.Pos.X, 64, e.Body.Pos.Z-back) }
			far(20)
			b.until(kind+" is on the ring around its owner", 20, ring)

			far(20)
			p.Body.OnGround, p.Next.OnGround = false, false // as on a horse or in a boat
			b.until(kind+" jumps to one who does not stand", 20, ring)
			far(20)
			pet.Sits = true
			b.pass(40)
			equal(t, kind+" that sits jumps", ring(), false)
			pet.Sits = false
			equal(t, "on a lead", b.Lead(e, b.company(e)), true)
			far(20)
			b.pass(40)
			equal(t, kind+" on a lead jumps", ring(), false)
			b.exit(e, entity.Discarded)
		}
	})
}

// company puts something beside an entity that never moves.
func (b *lab) company(e *entity.Entity) *entity.Entity {
	b.mindless("cow")
	o, _ := b.put("cow", e.Body.Pos.X+1, 64, e.Body.Pos.Z)
	return o
}

func TestCollars(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 1.5, 64, -0.5)
		late := b.has("minecraft:frostbite")
		for class, kind := range map[string]string{"Wolf": "wolf", "Cat": "cat"} {
			e, _, pet := b.own(p, kind, 1.5, 0.5)
			equal(t, "color at first", b.metaOf(e, class, "DATA_COLLAR_COLOR"), any(int32(petRed)))
			b.hold(other, "blue_dye", 5)
			equal(t, "dyed by another player", b.Interact(other, e, Touch{}), false)
			b.hold(p, "blue_dye", 5)
			b.quiet()
			equal(t, "dyed", b.Interact(p, e, Touch{}), true)
			equal(t, "color", b.metaOf(e, class, "DATA_COLLAR_COLOR"), any(int32(11)))
			equal(t, "sound of the dye", b.heard("minecraft:item.dye.use") == 1, late)
			equal(t, "dye left", p.Inventory.Get(p.Held).Count, int32(4))
			equal(t, "sits", pet.Sits, false)
			equal(t, "the arm moves for the same color", b.Interact(p, e, Touch{}), late)
			equal(t, "dye left after the same color", p.Inventory.Get(p.Held).Count, int32(4))
			equal(t, "sits after the same color", pet.Sits, true)
			equal(t, "saved color", first(b.Save(e).Get("CollarColor")), any(int8(11)))
			b.exit(e, entity.Discarded)
		}
		names := b.data.Enums["DyeColor"]
		for x := range uint8(16) {
			for y := range uint8(16) {
				got := b.petBlends(x, y)
				mixed := slices.ContainsFunc(mixes[:], func(m [3]string) bool {
					return (m[0] == names[x] && m[1] == names[y] || m[0] == names[y] && m[1] == names[x]) && m[2] == names[got]
				})
				if !mixed && got != x && got != y {
					t.Errorf("%s and %s are %s", names[x], names[y], names[got])
				}
			}
		}
	})
}

func TestEverySoundOfPetsExists(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		list := []key.Key{
			"entity.wolf.shake", "entity.cat.hiss", "item.dye.use", "item.armor.equip_wolf", "item.armor.unequip_wolf", "item.wolf_armor.break",
			"item.wolf_armor.crack", "item.wolf_armor.damage", "item.wolf_armor.repair", "block.sweet_berry_bush.pick_berries", "block.cave_vines.pick_berries",
		}
		for _, name := range []key.Key{"aggro", "ambient", "bite", "death", "eat", "hurt", "screech", "sleep", "sniff", "spit", "teleport"} {
			list = append(list, "entity.fox."+name)
		}
		for _, name := range list {
			if b.data.ID(sounds, "minecraft:"+name) == registry.None {
				t.Errorf("no sound %s", name)
			}
		}
		cat, _ := b.put("cat", 0.5, 64, 0.5)
		wolf, _ := b.put("wolf", 0.5, 64, 0.5)
		for _, x := range []struct {
			all   map[key.Key]petVoice
			kinds []string
		}{
			{petOf(wolf.Logic.(*Mob)).finds.wolfVoices, []string{"ambient", "death", "growl", "hurt", "pant", "whine"}},
			{petOf(cat.Logic.(*Mob)).finds.catVoices, []string{"ambient", "stray_ambient", "beg_for_food", "death", "eat", "hiss", "hurt", "purr", "purreow"}},
		} {
			for variant, voice := range x.all {
				for _, kind := range x.kinds {
					if b.data.ID(sounds, voice.grown[kind]) == registry.None || voice.young != nil && b.data.ID(sounds, voice.young[kind]) == registry.None {
						t.Errorf("%s has no %s: %s, %s", variant, kind, voice.grown[kind], voice.young[kind])
					}
				}
			}
		}
		equal(t, "variants of wolves", len(petOf(wolf.Logic.(*Mob)).finds.wolfVoices), 8)
	})
}

// Clients make the sounds of cats, ocelots and foxes softer by themselves.
func TestHowLoudPetsAre(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		for kind, volume := range map[string]float32{"wolf": wolfVolume, "cat": 1, "ocelot": 1, "fox": 1} {
			e, _ := b.put(kind, 1.5, 64, 0.5)
			for _, sound := range []string{"ambient", "hurt", "death"} {
				b.quiet()
				b.call(e, sound)
				x, _ := last[*out.Sound](b.audience.near)
				equal(t, sound+" of a "+kind, x != nil && x.Volume == volume, true)
			}
		}
	})
}

func TestSavedPets(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.env.Clock = func(*tick.Level) int64 { return 100 }
		id := uuidInts(b.newUUID())
		for name, c := range map[string]*nbt.Compound{
			"wolf":   nbt.NewCompound().Put("Owner", id).PutBool("Sitting", true).Put("CollarColor", int8(3)).Put("anger_end_time", int64(700)).Put("angry_at", id),
			"cat":    nbt.NewCompound().Put("Owner", id).PutBool("Sitting", true).Put("CollarColor", int8(5)),
			"ocelot": nbt.NewCompound().PutBool("Trusting", true),
			"fox":    nbt.NewCompound().PutBool("Sleeping", true).PutBool("Sitting", false).PutBool("Crouching", false).Put("Type", "snow").Put("Trusted", nbt.NewList(nbt.IntArray, id, uuidInts(b.newUUID()), uuidInts(b.newUUID()))),
		} {
			c.Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5}))
			e, err := b.Load(c.Clone())
			if err != nil {
				t.Fatal(err)
			}
			first := b.Save(e)
			for k, want := range c.All() {
				if got, _ := first.Get(k); !nbt.Equal(got, want) {
					t.Errorf("%s: %s is %s, want %s", name, k, nbt.Format(got), nbt.Format(want))
				}
			}
			again, err := b.Load(first.Clone())
			if err != nil {
				t.Fatal(err)
			}
			if second := b.Save(again); !nbt.Equal(first, second) {
				t.Errorf("%s: %s has become %s", name, nbt.Format(first), nbt.Format(second))
			}
		}
	})
}

// --- wolves -------------------------------------------------------------------------------------------------------------

func TestWolvesAreFed(t *testing.T) {
	heals := map[string]float32{
		"tropical_fish": 2, "pufferfish": 2, "chicken": 4, "mutton": 4, "cod": 4, "salmon": 4, "beef": 6, "porkchop": 6, "rabbit": 6, "rotten_flesh": 8,
		"cooked_cod": 10, "cooked_rabbit": 10, "cooked_chicken": 12, "cooked_mutton": 12, "cooked_salmon": 12, "cooked_beef": 16, "cooked_porkchop": 16, "rabbit_stew": 20,
	}
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, pet := b.own(p, "wolf", 1.5, 0.5)
		equal(t, "kinds of food", len(b.data.Tags[itemTypes]["minecraft:wolf_food"]), len(heals))
		for name, points := range heals {
			if name != "rabbit_stew" {
				b.SetHealth(e, 5)
				b.hold(p, name, 2)
				b.Interact(p, e, Touch{})
				equal(t, "health after one of two "+name, m.Health, 5+points)
			}
			if b.data.Version.Data <= petLastMeal {
				points = 2
			}
			b.SetHealth(e, 5)
			b.hold(p, name, 1)
			equal(t, name, b.Interact(p, e, Touch{}), true)
			equal(t, "health after "+name, m.Health, 5+points)
			left := item.Stack{}
			if name == "rabbit_stew" {
				left = b.stack("bowl", 1)
			}
			equal(t, "left of "+name, p.Inventory.Get(p.Held), left)
			equal(t, "love after "+name, m.Love, int32(0))
		}
		equal(t, "effects", len(m.Effects()), 0)
		b.SetHealth(e, wolfHealth)
		b.hold(p, "beef", 3)
		b.Interact(p, e, Touch{})
		equal(t, "love", m.Love > 0, true)
		equal(t, "beef left", p.Inventory.Get(p.Held).Count, int32(2))
		b.Interact(p, e, Touch{})
		equal(t, "sits", pet.Sits, true)
	})
}

func TestWolvesHaveChildren(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			what   string
			change func(m *Mob, pet *Pet)
			fits   bool
		}{
			{"two of them", func(*Mob, *Pet) {}, true}, {"one that sits", func(_ *Mob, pet *Pet) { pet.Sits = true }, false},
			{"one that is hurt", func(m *Mob, _ *Pet) { m.Health-- }, true}, {"a wild one", func(_ *Mob, pet *Pet) { pet.Owner = entity.UUID{} }, false},
		} {
			a, m, one := b.own(p, "wolf", 1.5, 0.5)
			o, n, two := b.own(p, "wolf", 2.5, 0.5)
			one.Collar, two.Collar = 0, 15
			x.change(n, two)
			m.Love, n.Love = 600, 600
			b.pass(100)
			var pups []*entity.Entity
			for _, e := range b.of("wolf") {
				if e != a && e != o {
					pups = append(pups, e)
				}
			}
			if equal(t, x.what+" have a pup", len(pups) == 1, x.fits); len(pups) == 1 {
				pup, own := pups[0].Logic.(*Mob), petOf(pups[0].Logic.(*Mob))
				if !pup.Baby() || !pup.Stays || own.Owner != p.UUID || pup.Health != wolfHealth || own.Collar != 7 && own.Collar != 8 {
					t.Errorf("the pup is %+v with %v health", own, pup.Health)
				}
			}
			for _, e := range b.of("wolf") {
				b.exit(e, entity.Discarded)
			}
		}
		e, _, _ := b.own(p, "wolf", 1.5, 0.5)
		b.hold(p, "wolf_spawn_egg", 1)
		equal(t, "an egg", b.Interact(p, e, Touch{}), true)
		voices := map[string]bool{}
		for _, o := range b.of("wolf") {
			if o != e {
				equal(t, "owner of the pup", petOf(o.Logic.(*Mob)).Owner, p.UUID)
			}
		}
		equal(t, "wolves", len(b.of("wolf")), 2)
		for range 60 {
			child := b.child(e, e)
			name, _ := child.Extra.String("sound_variant")
			voices[name] = true
		}
		equal(t, "voices of pups", len(voices) > 3, true)
		cat, _, _ := b.own(p, "cat", 1.5, 3.5)
		for _, voice := range b.breeds[cat.Type].voices {
			cat.Extra.Put("sound_variant", string(voice))
			name, _ := b.child(cat, cat).Extra.String("sound_variant")
			equal(t, "voice of a kitten", name, "minecraft:classic")
		}
	})
}

func TestWhomWolvesHunt(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 40.5)
		for _, x := range []struct {
			victim     string
			change     func(*Mob)
			wild, tame bool
		}{
			{"sheep", nil, true, false}, {"rabbit", nil, true, false}, {"fox", nil, true, false}, {"turtle", nil, false, false}, {"cow", nil, false, false},
			{"turtle", func(m *Mob) { m.Growth = -1000 }, true, false}, {"skeleton", nil, true, true}, {"stray", nil, true, true}, {"wither_skeleton", nil, true, true},
			{"skeleton_horse", nil, false, false}, {"zombie", nil, false, false},
		} {
			for _, tame := range []bool{false, true} {
				b.mindless(x.victim)
				o, victim := b.put(x.victim, 4.5, 64, 34.5)
				if x.change != nil {
					x.change(victim)
				}
				e, m := b.put("wolf", 0.5, 64, 34.5)
				want := x.wild
				if tame {
					petOf(m).Owner, want = p.UUID, x.tame
				}
				hunts := false
				for range 200 {
					if b.pass(1); m.mind.target == o.ID {
						hunts = true
						break
					}
				}
				if hunts != want {
					t.Errorf("tame %v: hunts a %s: %v", tame, x.victim, hunts)
				}
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
		b.blocks.Fill(3, 64, 33, 5, 64, 35, "water")
		o, victim := b.put("turtle", 4.5, 64, 34.5)
		victim.Growth = -1000
		_, m := b.put("wolf", 0.5, 64, 34.5)
		for range 100 {
			b.pass(1)
			equal(t, "hunts a small turtle in the water", m.mind.target == o.ID, false)
		}
	})
}

func TestWolvesHelpTheirOwner(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 1.5, 64, 6.5)
		belongs := func(to *Player) func(*entity.Entity, *Mob) {
			return func(_ *entity.Entity, m *Mob) { m.Nature.(pet).pet().Owner = to.UUID }
		}
		for _, x := range []struct {
			victim string
			change func(e *entity.Entity, m *Mob)
			want   bool
		}{
			{"cow", nil, true}, {"creeper", nil, false}, {"ghast", nil, false}, {"horse", nil, true},
			{"horse", func(e *entity.Entity, _ *Mob) {
				e.SetFlag(b.Types.Of(e.Type, "AbstractHorse", "DATA_ID_FLAGS"), 2, true)
			}, false},
			{"cat", nil, true}, {"cat", belongs(p), false}, {"cat", belongs(other), true}, {"parrot", belongs(other), true},
			{"wolf", belongs(p), false}, {"wolf", belongs(other), true},
		} {
			if slices.Contains([]string{"cow", "creeper", "ghast"}, x.victim) {
				b.mindless(x.victim)
			}
			o, victim := b.put(x.victim, 5.5, 64, 0.5)
			if x.change != nil {
				x.change(o, victim)
			}
			for _, struck := range []bool{true, false} {
				e, m, pet := b.own(p, "wolf", 1.5, 0.5)
				b.pass(1)
				if struck {
					b.hurts(o, p.Entity, 1)
				} else {
					b.hurts(p.Entity, o, 1)
				}
				b.pass(4)
				if got := m.mind.target == o.ID; got != x.want {
					t.Errorf("%s, struck by the owner %v: it is hunted %v", x.victim, struck, got)
				}
				if x.want {
					equal(t, "looks angry", b.metaOf(e, "Wolf", "DATA_ANGER_END_TIME").(int64) > 0, true)
					b.hold(p, "stick", 1)
					b.Interact(p, e, Touch{})
					b.pass(3)
					equal(t, "a wolf is told to sit", pet.Sits, true)
					equal(t, "a wolf that sits hunts", m.mind.target, 0)
				}
				b.exit(e, entity.Discarded)
			}
			b.exit(o, entity.Discarded)
		}
		for _, off := range []bool{true, false} {
			b.rules.off["minecraft:pvp"] = off
			e, m, _ := b.own(p, "wolf", 1.5, 0.5)
			b.pass(1)
			LivingOf(p.Entity).struck, LivingOf(p.Entity).struckAt = other.ID, p.Age
			b.pass(4)
			equal(t, "hunts a player", m.mind.target == other.ID, !off)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWolvesSpareTheirTeam(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		teams := map[entity.ID]string{}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.mindless("husk")
		b.mindless("skeleton")
		foe, _ := b.put("husk", 5.5, 64, 0.5)
		for _, x := range []struct {
			owner, wolf, foe string
			tame, spares     bool
		}{
			{"", "", "", true, false}, {"red", "", "blue", true, false}, {"red", "", "red", true, true}, {"", "red", "red", true, true}, {"red", "", "", true, false},
			{"", "", "red", false, false}, {"", "red", "red", false, true},
		} {
			teams[p.ID], teams[foe.ID] = x.owner, x.foe
			for _, how := range []string{"hurts the owner", "is hurt by the owner", "hurts the wolf", "hurts another wolf"} {
				if !x.tame && strings.HasSuffix(how, "the owner") {
					continue
				}
				e, m, pet := b.own(p, "wolf", 1.5, 0.5)
				o, _, second := b.own(p, "wolf", 2.5, 1.5)
				if !x.tame {
					pet.Owner, second.Owner = entity.UUID{}, entity.UUID{}
				}
				teams[e.ID] = x.wolf
				b.pass(1)
				switch how {
				case "hurts the owner":
					b.hurts(p.Entity, foe, 1)
				case "is hurt by the owner":
					b.hurts(foe, p.Entity, 1)
				case "hurts the wolf":
					b.hurts(e, foe, 1)
				default:
					b.hurts(o, foe, 1)
				}
				b.pass(4)
				equal(t, fmt.Sprintf("%+v: %s, hunted", x, how), m.mind.target == foe.ID, !x.spares)
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}

		// The same goes for its prey.
		bones, _ := b.put("skeleton", 5.5, 64, 0.5)
		e, m, _ := b.own(p, "wolf", 1.5, 0.5)
		teams[p.ID], teams[e.ID], teams[bones.ID] = "red", "red", "red"
		for range 200 {
			b.pass(1)
			equal(t, "it hunts a skeleton of its team", m.mind.target, 0)
		}
		teams[bones.ID] = "blue"
		b.until("it hunts a skeleton", 400, func() bool { return m.mind.target == bones.ID })
	})
}

func TestWolvesFearLlamas(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 40)
		b.mindless("llama")
		for _, x := range []struct {
			strength    int32
			tame, fears bool
		}{{5, false, true}, {4, false, true}, {-1, false, false}, {5, true, false}} {
			o, _ := b.put("llama", 5.5, 64, 0.5)
			o.Set(b.Types.Of(o.Type, "Llama", "DATA_STRENGTH_ID"), x.strength)
			e, m, _ := b.own(p, "wolf", 0.5, 0.5)
			if !x.tame {
				petOf(m).Owner = entity.UUID{}
			}
			k := *m.kind
			k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank > 3 })
			m.kind = &k
			b.pass(100)
			if fled := flat(e, o) > 8; fled != x.fears {
				t.Errorf("a wolf, tame %v, is %.1f blocks away from a llama of strength %d", x.tame, flat(e, o), x.strength)
			}
			b.exit(o, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestStrongLlamasFrightenWolvesMore asks a wolf often what it thinks of a llama: each strength adds a fifth, up to 4.
func TestStrongLlamasFrightenWolvesMore(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		o, _ := b.put("llama", 5.5, 64, 0.5)
		e, m := b.put("wolf", 0.5, 64, 0.5)
		x := thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}
		m.mind.dice = 1
		for strength, share := range []float64{1: 0.4, 2: 0.6, 3: 0.8, 4: 1, 5: 1} {
			if strength == 0 {
				continue
			}
			o.Set(b.Types.Of(o.Type, "Llama", "DATA_STRENGTH_ID"), int32(strength))
			const looks = 5000
			fears := 0
			for range looks {
				if petOf(m).finds.wolfFears(&x, o) {
					fears++
				}
			}
			if got := float64(fears) / looks; math.Abs(got-share) > 0.03 || share == 1 && fears != looks {
				t.Errorf("strength %d frightens it in %.3f of its looks, want %.1f", strength, got, share)
			}
		}
	})
}

func TestWolvesDoNotMindHotCubes(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		if !b.has("minecraft:sulfur_cube") {
			t.Skip("there are none")
		}
		_, spared := b.data.Tags[damageTypes]["minecraft:no_wolf_retaliation"]
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.mindless("sulfur_cube")
		o, _ := b.put("sulfur_cube", 5.5, 64, 0.5)
		_, m, _ := b.own(p, "wolf", 1.5, 0.5)
		b.pass(1)
		b.hurts(p.Entity, o, 1)
		b.pass(4)
		equal(t, "it is hunted", m.mind.target == o.ID, !spared)
		b.hurts(o, p.Entity, 1)
		b.pass(4)
		equal(t, "it is hunted when the owner began", m.mind.target, o.ID)
	})
}

func TestWhereWolvesAndFoxesAppear(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		b.pass(1)
		w := &b.workers[0]
		w.room = b.rooms[0]
		for _, kind := range []string{"wolf", "fox"} {
			for name, want := range map[string]bool{"grass_block": true, "snow_block": true, "podzol": true, "coarse_dirt": true, "stone": false, "sand": false} {
				b.blocks.Put(1, 70, 0, name)
				equal(t, kind+" on "+name, b.kinds[b.Types.ID(key.MC(kind))].spawns(w, 1, geom.BlockPos{X: 1, Y: 71}), want)
			}
		}
		equal(t, "most wolves in a pack", b.flock(b.Types.ID("minecraft:wolf")), 8)
		equal(t, "cats appear", b.kinds[b.Types.ID("minecraft:cat")].spawns != nil, false)
	})
}

func TestWolvesDoNotLeaveTheirOwner(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.mindless("cow")
		cow, c := b.put("cow", 6.5, 64, 0.5)
		c.Invulnerable = false
		e, m, _ := b.own(p, "wolf", 1.5, 0.5)
		b.aimAt(m, cow)
		b.until("it bites", 60, func() bool { return c.Health < 10 })
		equal(t, "hunts", m.mind.target, cow.ID)
		b.goes(p, 0.5, 64, -14)
		b.pass(4)
		equal(t, "hunts 15 blocks away", m.mind.target, cow.ID)
		b.goes(p, 0.5, 64, -40)
		b.until("it is with its owner", 60, func() bool { return flat(e, p.Entity) < 4 })
		equal(t, "hunts", m.mind.target, 0)
	})
}

func TestAngryWolves(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		now := int64(5000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("wolf", 4.5, 64, 0.5)
		pack, _ := b.put("wolf", 12.5, 64, 0.5)
		far, _ := b.put("wolf", 32.5, 64, 0.5)
		tame, _, _ := b.own(p, "wolf", 9.5, 3.5)
		lazy, _, pet := b.own(p, "wolf", 9.5, -3.5)
		pet.Owner, pet.Sits = b.newUUID(), true
		b.hurts(e, p.Entity, 1)
		b.pass(4)
		for _, x := range []struct {
			who  string
			e    *entity.Entity
			want entity.ID
		}{{"another one", pack, p.ID}, {"one far away", far, 0}, {"one of the player", tame, 0}, {"one that sits", lazy, p.ID}} {
			equal(t, x.who+" hunts", TargetOf(x.e), x.want)
		}
		b.exit(tame, entity.Discarded) // it would help the player
		x := m.Nature.(*Wolf)
		if left := x.Until - now; m.mind.target != p.ID || left < wolfCalmest || left >= wolfCalmest+wolfMadder || x.At != p.UUID {
			t.Errorf("the wolf hunts %d for %d ticks", m.mind.target, left)
		}
		equal(t, "end of its anger", b.metaOf(e, "Wolf", "DATA_ANGER_END_TIME"), any(x.Until))
		b.until("it bites", 200, func() bool { return p.Health < 20 })

		// It does not forget while it is angry.
		m.mind.target = 0
		b.until("it hunts again", 100, func() bool { return m.mind.target == p.ID })

		// Nor when it may not hunt what it likes.
		b.env.Listener = petPicky{}
		b.mindless("sheep")
		b.goes(p, 0.5, 64, 45)
		sheep, _ := b.put("sheep", e.Body.Pos.X, 64, e.Body.Pos.Z)
		b.pass(300)
		equal(t, "it hunts what it may not", m.mind.target, 0)
		b.goes(p, e.Body.Pos.X+2, 64, e.Body.Pos.Z)
		b.until("it hunts the player again", 100, func() bool { return m.mind.target == p.ID })
		b.exit(sheep, entity.Discarded)
		b.env.Listener = Quiet{}
		b.SetHealth(p.Entity, 0)
		b.rules.off["minecraft:forgive_dead_players"] = true
		b.pass(4)
		equal(t, "it forgives against the rule", x.Until == calm, false)
		b.rules.off["minecraft:forgive_dead_players"] = false
		b.goes(p, e.Body.Pos.X, 64+wolfGrudgeUp+2, e.Body.Pos.Z)
		b.pass(4)
		equal(t, "it forgives one far above", x.Until == calm, false)
		b.goes(p, e.Body.Pos.X, 64, e.Body.Pos.Z)
		b.until("it forgives the dead", 6, func() bool { return x.Until == calm })
		equal(t, "end of no anger", b.metaOf(e, "Wolf", "DATA_ANGER_END_TIME"), any(calm))

		// Those in creative mode do not count, and neither do wolves that die at once.
		b.exit(pack, entity.Discarded)
		c, _ := b.join("Carl", 4.5, 64, 4.5)
		b.SetMode(c, Creative)
		b.hurts(e, c.Entity, 1)
		b.pass(4)
		equal(t, "hunts one in creative mode", TargetOf(e), 0)
		b.SetMode(c, Survival)
		pack, _ = b.put("wolf", 8.5, 64, 4.5)
		b.hurts(e, c.Entity, 100)
		b.pass(4)
		equal(t, "hunts for one that has died at once", TargetOf(pack), 0)
	})
}

func TestWhomThePackHelps(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow := b.company(p.Entity)
		pack := func() (hunting int) {
			b.pass(4)
			for _, e := range b.of("wolf") {
				if TargetOf(e) == p.ID {
					hunting++
				}
				b.exit(e, entity.Discarded)
			}
			return hunting
		}
		const many = 24
		for i := range many {
			b.put("wolf", 4.5+float64(i%5), 64, 0.5+float64(i/5))
		}
		e, _ := b.put("wolf", 3.5, 64, 0.5)
		b.hurts(e, p.Entity, 1)
		equal(t, "wolves that hunt one that has hurt one of many", pack(), many+1)

		_, busy := b.put("wolf", 4.5, 64, 0.5)
		b.aimAt(busy, cow)
		e, _ = b.put("wolf", 3.5, 64, 0.5)
		b.hurts(e, p.Entity, 1)
		b.pass(4)
		equal(t, "one that hunts already", busy.mind.target, cow.ID)
		pack()

		e, _, _ = b.own(p, "wolf", 3.5, 0.5)
		b.put("wolf", 5.5, 64, 0.5)
		b.hurts(e, p.Entity, 1)
		equal(t, "wolves that help one against its owner", pack(), 0)

		// Those help each other that have the same owner, or none in the level.
		b.mindless("husk")
		for _, by := range []string{"the player", "a husk"} {
			foe := p.Entity
			var victim *entity.Entity
			who := map[string]*Mob{}
			for i, name := range []string{"his", "his, told to sit", "of somebody who is away", "of the same, told to sit", "of a third one", "wild"} {
				e, m, pet := b.own(p, "wolf", 3.5+float64(i), 2.5)
				who[name] = m
				if pet.Sits = strings.HasSuffix(name, "sit"); i >= 2 {
					pet.Owner = entity.UUID{1, byte(i / 4)}
				}
				if name == "wild" {
					pet.Owner = entity.UUID{}
				}
				if by == "a husk" && i == 0 || by != "a husk" && i == 2 {
					victim = e
				}
			}
			if by == "a husk" {
				foe, _ = b.put("husk", 0.5, 64, 6.5)
			}
			b.hurts(victim, foe, 1)
			b.pass(4)
			for name, m := range who {
				his := strings.HasPrefix(name, "his")
				if by != "a husk" && name == "his" {
					continue // it helps him
				}
				equal(t, "a wolf "+name+" hunts "+by, m.mind.target == foe.ID, his == (by == "a husk"))
			}
			pack()
		}
	})
}

func TestAngerPasses(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		now := int64(5000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.mindless("sheep")
		sheep, _ := b.put("sheep", 4.5, 64, 0.5)
		e, m := b.put("wolf", 8.5, 64, 0.5)
		x := m.Nature.(*Wolf)
		b.aimAt(m, sheep)
		b.pass(2)
		equal(t, "angry at its prey", x.Until > now, true)
		now += 801
		b.pass(1)
		equal(t, "still angry at its prey", x.Until > now, true)
		b.exit(sheep, entity.Discarded)
		b.pass(4)
		equal(t, "angry without it", x.Until, calm)

		b.goes(p, 0.5, 64, 40)
		b.hurts(e, p.Entity, 1)
		b.pass(2)
		b.goes(p, 40, 64, 40)
		b.pass(4)
		equal(t, "still angry", x.Until > now, true)
		equal(t, "hunts from afar", m.mind.target, 0)
		now += 801
		b.pass(2)
		equal(t, "angry in the end", x.Until, calm)

		b.rules.off["minecraft:universal_anger"] = false
		b.goes(p, 8.5, 64, 6.5)
		other, _ := b.join("Bert", 10.5, 64, 0.5)
		b.hurts(e, p.Entity, 1)
		b.pass(2)
		b.goes(p, 40, 64, 40)
		b.until("it hunts everybody", 100, func() bool { return m.mind.target == other.ID })
	})
}

func TestWolfArmor(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 1.5, 64, -0.5)
		e, m, _ := b.own(p, "wolf", 1.5, 0.5)
		worn := func() (int32, bool) {
			return b.env.Items.Damage(m.Gear[BodyArmor]), b.isItem(m.Gear[BodyArmor], wolfArmor)
		}
		b.hold(other, "wolf_armor", 1)
		b.Interact(other, e, Touch{})
		equal(t, "armor of another player", m.Gear[BodyArmor].Count, int32(0))
		m.Growth = -100
		b.hold(p, "wolf_armor", 1)
		b.Interact(p, e, Touch{})
		equal(t, "armor of a pup", m.Gear[BodyArmor].Count, int32(0))
		equal(t, "a dispenser may", m.wears(BodyArmor), false)
		m.Growth, petOf(m).Sits = 0, false
		b.quiet()
		equal(t, "put on", b.Interact(p, e, Touch{}), true)
		equal(t, "sound", b.heard("minecraft:item.armor.equip_wolf"), 1)
		equal(t, "in the hand", p.Inventory.Get(p.Held).Count, int32(0))
		if _, on := worn(); !on {
			t.Fatal("it wears nothing")
		}
		equal(t, "a dispenser may", m.wears(BodyArmor), true)

		var pitches []float32
		for i, name := range b.data.Reg[damageTypes].Keys {
			b.SetHealth(e, wolfHealth)
			b.rearm(e, m, BodyArmor, b.stack("wolf_armor", 1))
			LivingOf(e).pause = 0
			b.quiet()
			b.Hurt(e, Source{Type: registry.ID(i)}, 1.5)
			points, _ := worn()
			hurt := m.Health < wolfHealth
			if b.data.Tagged(damageTypes, "minecraft:bypasses_wolf_armor", registry.ID(i)) {
				equal(t, "wear by "+string(name), points, int32(0))
				equal(t, "hurt by "+string(name), hurt, true)
				continue
			}
			equal(t, "wear by "+string(name), points, int32(2))
			equal(t, "hurt by "+string(name), hurt, false)
			equal(t, "sound of "+string(name), b.heard("minecraft:item.wolf_armor.damage"), 1)
			for _, x := range b.audience.near {
				if x, ok := x.(*out.Sound); ok && x.Name == "minecraft:item.wolf_armor.damage" {
					pitches = append(pitches, x.Pitch)
					equal(t, "volume of "+string(name), x.Volume, float32(1))
				}
			}
			equal(t, "cry at "+string(name), b.heard(petOf(m).voice.grown["hurt"]), 0)
		}

		if low, high := slices.Min(pitches), slices.Max(pitches); low < 0.8 || low > 0.95 || high < 1.05 || high > 1.2 {
			t.Errorf("the pitch is between %.2f and %.2f", low, high)
		}

		b.rearm(e, m, BodyArmor, b.stack("wolf_armor", 1))
		var cracks []int32
		for left := int32(63); left > 0; left-- {
			LivingOf(e).pause = 0
			b.quiet()
			b.Hurt(e, b.Damage("minecraft:cactus"), 1)
			if b.heard("minecraft:item.wolf_armor.crack") > 0 {
				cracks = append(cracks, left)
			}
		}
		equal(t, "cracks", slices.Equal(cracks, wolfCracks[:]), true)
		equal(t, "health", m.Health, float32(wolfHealth))
		b.hold(p, "armadillo_scute", 5)
		fresh := m.Gear[BodyArmor]
		b.rearm(e, m, BodyArmor, b.stack("wolf_armor", 1))
		b.Interact(p, e, Touch{})
		equal(t, "scutes for armor without wear", p.Inventory.Get(p.Held).Count, int32(5))
		petOf(m).Sits = false
		b.rearm(e, m, BodyArmor, fresh)
		b.Interact(p, e, Touch{})
		points, _ := worn()
		equal(t, "wear after a scute", points, int32(63-wolfPatch))
		equal(t, "scutes", p.Inventory.Get(p.Held).Count, int32(4))
		LivingOf(e).pause = 0
		b.quiet()
		b.Hurt(e, b.Damage("minecraft:cactus"), 30)
		equal(t, "armor after a hard hit", m.Gear[BodyArmor].Count, int32(0))
		equal(t, "health after it", m.Health, float32(wolfHealth))
		for name, count := range map[key.Key]int{"minecraft:item.wolf_armor.break": 0, "minecraft:item.wolf_armor.damage": 1, "minecraft:item.wolf_armor.crack": 0, petOf(m).voice.grown["hurt"]: 0} {
			equal(t, "at the end: "+string(name), b.heard(name), count)
		}
		equal(t, "seen", b.shown("BODY_BREAK"), 1)
	})
}

// Listeners hear of the damage that the armor of a wolf is about to take, and decide about it.
func TestListenersOfArmoredWolves(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		h := &harms{}
		b.env.Listener = h
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, _ := b.own(p, "wolf", 1.5, 0.5)
		b.rearm(e, m, BodyArmor, b.stack("wolf_armor", 1))
		worn := func() int32 { return b.env.Items.Damage(m.Gear[BodyArmor]) }
		h.refuses = true
		b.Hurt(e, b.Damage(anything), 5)
		equal(t, "asked about", fmt.Sprint(h.asked), "[5]")
		equal(t, "worn by a refused hit", worn(), 0)
		h.refuses = false
		b.Hurt(e, b.Damage(anything), 5)
		equal(t, "worn by a hit", worn(), 5)
		equal(t, "health", m.Health, float32(m.Value(b.known.maxHealth)))
	})
}

func TestWolfArmorComesOff(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 1.5, 64, -0.5)
		heard := 0
		b.env.Feats = func(_ *entity.Entity, f feat.Feat) {
			heard += strings.Count(string(f.Kind), "player_sheared_equipment")
		}
		e, m, pet := b.own(p, "wolf", 1.5, 0.5)
		b.rearm(e, m, BodyArmor, b.stack("wolf_armor", 1))
		b.hold(other, "shears", 1)
		b.Interact(other, e, Touch{})
		equal(t, "shears of another player", m.Gear[BodyArmor].Count, int32(1))
		b.hold(p, "shears", 1)
		b.env.Spells = binding{}
		b.Interact(p, e, Touch{})
		equal(t, "bound armor", m.Gear[BodyArmor].Count, int32(1))
		b.env.Spells = noSpells{}
		pet.Sits = false
		equal(t, "shears", b.Interact(p, e, Touch{}), true)
		equal(t, "armor", m.Gear[BodyArmor].Count, int32(0))
		equal(t, "wear of the shears", b.env.Items.Damage(p.Inventory.Get(p.Held)), int32(1))
		equal(t, "heard of", heard, 1)
		items, _ := b.things()
		equal(t, "on the ground", items["minecraft:wolf_armor"], int32(1))
		equal(t, "sits", pet.Sits, false)
		b.Interact(p, e, Touch{})
		equal(t, "sits after shears without armor", pet.Sits, true)

		// A dispenser says nothing about what falls.
		b.rearm(e, m, BodyArmor, b.stack("wolf_armor", 1))
		b.Hurt(e, b.Damage("minecraft:magic"), 100)
		items, _ = b.things()
		equal(t, "after its death", items["minecraft:wolf_armor"], int32(2))
	})
}

func TestWetWolves(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-2, 63, -2, 2, 63, 2, "water")
		b.blocks.Fill(-2, 62, -2, 2, 62, 2, "stone")
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		e, _, pet := b.own(p, "wolf", 0.5, 0.5)
		pet.Sits = true
		b.quiet()
		b.until("it is in the water", 40, func() bool { return e.Logic.(*Mob).fluids.Water > 0 })
		b.pass(2)
		equal(t, "is seen to sit in the water", b.sits(e), false)
		equal(t, "is told to sit in the water", pet.Sits, true)
		pet.Sits = false
		b.goes(p, 11.8, 64, 0.5)
		b.until("it shakes", 600, func() bool { return b.shown("SHAKE_WETNESS") == 1 })
		m := e.Logic.(*Mob)
		equal(t, "it stands while it shakes", e.Body.OnGround && m.mind.at >= len(m.mind.way), true)
		equal(t, "sound", b.heard("minecraft:entity.wolf.shake"), 1)
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 63.2, Z: 0.5}, e.Body.Rot)
		b.until("it stops", 20, func() bool { return b.shown("CANCEL_SHAKE_WETNESS") == 1 })
	})
}

func TestWolvesBeg(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			item string
			tame bool
			want bool
		}{{"beef", false, true}, {"bone", false, true}, {"bone", true, true}, {"stick", true, false}} {
			e, m, _ := b.own(p, "wolf", 5.5, 0.5)
			if !x.tame {
				petOf(m).Owner = entity.UUID{}
			}
			b.hold(p, x.item, 1)
			begs := 0
			for range 45 {
				if b.pass(1); b.metaOf(e, "Wolf", "DATA_INTERESTED_ID") == true {
					begs++
				}
			}
			if x.want != (begs > 0) {
				t.Errorf("a wolf, tame %v, has begged for a %s in %d ticks", x.tame, x.item, begs)
			}
			b.goes(p, 0.5, 64, 40)
			b.pass(4)
			if !x.tame { // one of hers comes along and begs there
				equal(t, "begs one who is far away", b.metaOf(e, "Wolf", "DATA_INTERESTED_ID"), any(false))
			}
			b.goes(p, 0.5, 64, 0.5)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestVoicesOfWolves(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, pet := b.own(p, "wolf", 5.5, 0.5)
		says := func() map[key.Key]bool {
			all := map[key.Key]bool{}
			for range 200 {
				name, _, _ := wolfSound(m, "ambient")
				all[name] = true
			}
			return all
		}
		v := pet.voice.grown
		if all := says(); len(all) != 2 || !all[v["ambient"]] || !all[v["pant"]] {
			t.Errorf("a wolf that is well says %v", all)
		}
		b.SetHealth(e, wolfWhines-1)
		if all := says(); len(all) != 2 || !all[v["ambient"]] || !all[v["whine"]] {
			t.Errorf("a wolf that is not well says %v", all)
		}
		m.Nature.(*Wolf).Until = 1 << 40
		if all := says(); len(all) != 1 || !all[v["growl"]] {
			t.Errorf("an angry wolf says %v", all)
		}
		m.Growth = -100
		_, newer := b.data.Tags[itemTypes][wolfDyes]
		name, _, _ := wolfSound(m, "hurt")
		equal(t, "a voice of its own for a pup", name != v["hurt"], newer)
	})
}

func TestOwnersHearOfTheDeath(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, c := b.join("Anna", 0.5, 64, 0.5)
		other, d := b.join("Bert", 3.5, 64, 0.5)
		for _, off := range []bool{false, true} {
			b.rules.off["minecraft:show_death_messages"] = off
			for _, kind := range []string{"wolf", "cat"} {
				e, _, _ := b.own(p, kind, 1.5, 0.5)
				c.got, d.got = nil, nil
				b.hurts(e, other.Entity, 100)
				want := 1
				if off {
					want = 0
				}
				equal(t, "messages for the owner of a "+kind, count[*out.SystemChat](c.got), want)
				equal(t, "messages for others", count[*out.SystemChat](d.got), 0)
			}
		}
		b.rules.off["minecraft:show_death_messages"] = false
		b.env.Listener = &petMeddler{does: func(e *entity.Entity) { b.SetHealth(e, 5) }}
		e, _, _ := b.own(p, "cat", 1.5, 0.5)
		c.got = nil
		b.hurts(e, other.Entity, 100)
		equal(t, "messages about one that lives on", count[*out.SystemChat](c.got), 0)
	})
}

// --- cats ---------------------------------------------------------------------------------------------------------------

func TestCatsAreFed(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 1.5, 64, -0.5)
		e, m, pet := b.own(p, "cat", 1.5, 0.5)
		b.SetHealth(e, 5)
		b.hold(other, "cod", 5)
		equal(t, "fish of another player", b.Interact(other, e, Touch{}), true)
		equal(t, "health after that", m.Health, float32(5))
		equal(t, "love after that", m.Love > 0, true)
		equal(t, "fish that the other player has left", other.Inventory.Get(other.Held).Count, int32(4))
		equal(t, "another fish of another player", b.Interact(other, e, Touch{}), false)
		m.Love = 0
		b.hold(p, "cod", 5)
		b.quiet()
		equal(t, "fish of the owner", b.Interact(p, e, Touch{}), true)
		equal(t, "health", m.Health, float32(5+2))
		equal(t, "sound", b.heard(pet.voice.grown["eat"]), 1)
		equal(t, "love of one that is hurt", m.Love, int32(0))
		b.SetHealth(e, 10)
		b.Interact(p, e, Touch{})
		equal(t, "love", m.Love > 0, true)
		equal(t, "fish left", p.Inventory.Get(p.Held).Count, int32(3))
		for mode, points := range map[Mode]float32{Survival: map[bool]float32{true: 1, false: 2}[b.data.Version.Data <= petLastMeal], Creative: 2} {
			b.SetMode(p, mode)
			b.SetHealth(e, 5)
			b.hold(p, "salmon", 1)
			b.Interact(p, e, Touch{})
			equal(t, "health after the last fish", m.Health, 5+points)
		}
		b.SetMode(p, Survival)
		b.SetHealth(e, 10)
		b.hold(p, "cod", 3)
		equal(t, "sits", pet.Sits, false)
		b.Interact(p, e, Touch{})
		equal(t, "sits when it wants no more", pet.Sits, true)
	})
}

func TestCatsHaveKittens(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 1.5, 64, 6.5)
		for _, x := range []struct {
			sits [2]bool
			fits bool
		}{{[2]bool{}, true}, {[2]bool{true, false}, true}, {[2]bool{false, true}, true}, {[2]bool{true, true}, false}} {
			a, m, one := b.own(p, "cat", 1.5, 0.5)
			o, n, two := b.own(other, "cat", 2.5, 0.5)
			one.Sits, two.Sits = x.sits[0], x.sits[1]
			m.Love, n.Love = 600, 600
			b.pass(100)
			equal(t, "kittens", len(b.of("cat"))-2, map[bool]int{true: 1}[x.fits])
			for _, e := range b.of("cat") {
				if pet := petOf(e.Logic.(*Mob)); e != a && e != o && (x.sits[0] && pet.Owner != other.UUID || x.sits[1] && pet.Owner != p.UUID || !pet.owned()) {
					t.Errorf("%v: the kitten belongs to %v", x.sits, pet.Owner)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestLooksOfCats(t *testing.T) {
	for _, x := range []struct {
		day  int64
		want int
	}{{0, 11}, {24000, 10}, {8 * 24000, 11}} {
		petLabs(t, testSky{day: x.day}, func(t *testing.T, b *lab) {
			b.pass(1)
			looks, black := map[string]bool{}, 0
			const tries = 1100
			for range tries {
				e := b.Spawn(b.level, b.Types.ID("minecraft:cat"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
				name, _ := e.Extra.String("variant")
				if looks[name] = true; name == string(catBlack) {
					black++
				}
				b.exit(e, entity.Discarded)
			}
			equal(t, "looks", len(looks), x.want)
			if x.want == 11 && (black < 60 || black > 140) {
				t.Errorf("%d of %d are black", black, tries)
			}
		})
	}
}

func TestLooksByTheMoonInDatapacks(t *testing.T) {
	for _, x := range []struct {
		limit string
		days  []int64 // on which there are black cats
	}{{"1.0", []int64{0}}, {"0.5", []int64{2, 6}}, {`{"min":0.75}`, []int64{0, 1, 7}}, {`{"max":0.25}`, []int64{3, 4, 5}}, {`{"min":0.5,"max":0.5}`, []int64{2, 6}}, {"{}", []int64{0, 1, 2, 3, 4, 5, 6, 7}}, {`"full"`, nil}} {
		petLabs(t, testSky{}, func(t *testing.T, b *lab) {
			files := b.data.Files
			b.data.Files = func(path string) ([]byte, bool) {
				if path == "data/minecraft/cat_variant/all_black.json" {
					return []byte(`{"spawn_conditions":[{"priority":1,"condition":{"type":"minecraft:moon_brightness","range":` + x.limit + `}}]}`), true
				}
				return files(path)
			}
			if err := b.readBreeds(); err != nil {
				t.Fatal(err)
			}
			for day := range int64(8) {
				look := nbt.NewCompound()
				b.rooms[b.level.Index].moon = float64(entity.Moon(day * 24000))
				b.pickBreed(b.Types.ID("minecraft:cat"), 0, b.level, geom.BlockPos{Y: 64}, look)
				name, _ := look.String("variant")
				equal(t, fmt.Sprintf("%s: black on day %d", x.limit, day), name == string(catBlack), slices.Contains(x.days, day))
			}
		})
	}
}

func TestStrays(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("cat", 4.5, 64, 0.5)
		runs := false
		b.until("it is away from the player", 400, func() bool {
			runs = runs || e.Flag(b.known.flags, flagSprinting)
			return flat(e, p.Entity) > 14
		})
		equal(t, "it has run", runs, true)
		b.pass(10)

		// Fish brings it back as long as nobody moves.
		b.exit(e, entity.Discarded)
		e, m = b.put("cat", 9.5, 64, 0.5)
		b.hold(p, "cod", 1)
		crept := false
		b.until("it comes to the fish", 600, func() bool {
			crept = crept || e.Body.Pose == b.known.crouching
			return flat(e, p.Entity) < 3
		})
		equal(t, "it has crept", crept, true)
		equal(t, "lured", m.Nature.(*Cat).lured, true)
		b.quiet()
		b.pass(catBegPause + 1)
		equal(t, "begs", b.heard(petOf(m).voice.grown["beg_for_food"]) > 0, true)
		b.goes(p, 0.5, 64, 1)
		b.pass(4)
		equal(t, "lured by one who moves", m.Nature.(*Cat).lured, false)
	})
}

func TestStraysGoAway(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			what   string
			change func(e *entity.Entity, m *Mob)
			gone   bool
		}{
			{"a stray", func(e *entity.Entity, _ *Mob) { e.Age = petStrayAge }, true}, {"a new one", func(*entity.Entity, *Mob) {}, false},
			{"one that stays", func(e *entity.Entity, m *Mob) { e.Age, m.Stays = petStrayAge, true }, false},
			{"a tame one", func(e *entity.Entity, m *Mob) { e.Age, petOf(m).Owner = petStrayAge, p.UUID; petOf(m).Sits = true }, false},
		} {
			b.goes(p, 0.5, 64, 200)
			e, m := b.put("cat", 0.5, 64, 0.5)
			x.change(e, m)
			b.pass(20)
			equal(t, x.what+" is gone", !alive(e), x.gone)
			if alive(e) {
				b.exit(e, entity.Discarded)
			}
		}

		// Now and then one goes that no player has been close to for long.
		b.goes(p, 0.5, 64, 60)
		for _, idle := range []int32{0, boredAfter + 1} {
			for range 100 {
				e, m := b.put("cat", 0.5, 64, 0.5)
				m.wantsNothing()
				e.Age, m.mind.idle = petStrayAge, idle
			}
			b.pass(20 * watchEvery)
			if n := len(b.of("cat")); n == 0 || (n == 100) != (idle == 0) {
				t.Errorf("%d of 100 cats are left that were alone for %d ticks", n, idle)
			}
			for _, e := range b.of("cat") {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestStraysAndTheLimitsOfTheOwner has a player above a cat and a zombie, which both go away by the same distances.
func TestStraysAndTheLimitsOfTheOwner(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, cylinder := range []bool{false, true} {
			set := Usual()
			own := Group{Limit: -1, Every: -1, Stay: -1, Gone: 110, StayUp: -1, GoneUp: 40}
			set.Cylinder, set.Groups = cylinder, map[string]Group{"creature": own, "monster": own}
			b.rooms[0].settle(b.Entities, set)
			for up, gone := range map[float64]bool{30: false, 60: true} {
				b.goes(p, 0.5, 64+up, 0.5)
				cat, _ := b.put("cat", 0.5, 64, 0.5)
				zombie, _ := b.put("zombie", 4.5, 64, 0.5)
				cat.Age = petStrayAge
				b.pass(2 * watchEvery)
				equal(t, "a stray cat and a zombie are gone", [2]bool{!alive(cat), !alive(zombie)}, [2]bool{gone, gone})
				for _, e := range []*entity.Entity{cat, zombie} {
					if alive(e) {
						b.exit(e, entity.Discarded)
					}
				}
			}
		}
	})
}

func TestStalkers(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		for kind, victim := range map[string]string{"cat": "rabbit", "ocelot": "chicken"} {
			b.mindless(victim)
			o, prey := b.put(victim, 10.5, 64, 0.5)
			e, m := b.put(kind, 0.5, 64, 0.5)
			b.until(kind+" hunts", 400, func() bool { return m.mind.target == o.ID })
			crept, ran := false, false
			b.quiet()
			b.until("the prey is dead", 800, func() bool {
				far := flat(e, o)
				if e.Body.Pose == b.known.crouching {
					if crept = true; far < stalkSpurt-1.5 && far > 1.4 { // it creeps again where it bites
						t.Errorf("a %s still creeps %.1f blocks away", kind, far)
					}
				}
				ran = ran || e.Flag(b.known.flags, flagSprinting) || !e.Body.OnGround && e.Age > 10 // or it leaps
				return prey.Dead()
			})
			equal(t, kind+" has crept and run", crept && ran, true)
			equal(t, "it hisses", b.heard("minecraft:entity.cat.hiss") > 0, false)
			equal(t, "it swings an arm", count[*out.Animation](b.audience.watchers) > 0, false)
			b.pass(4)
			equal(t, "pose of the "+kind+" afterwards", e.Body.Pose, b.known.standing)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// Players and monsters may hit them, but a plugin can still tell them whom to hunt.
func TestCatsAndOcelotsAreHarmless(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.mindless("zombie")
		z, _ := b.put("zombie", 3.5, 64, 0.5)
		for _, kind := range []string{"stray", "cat", "ocelot"} {
			e, m := b.put(map[bool]string{true: "ocelot", false: "cat"}[kind == "ocelot"], 1.5, 64, 0.5)
			if kind == "cat" {
				petOf(m).Owner = p.UUID
			}
			for _, by := range []*entity.Entity{p.Entity, z} {
				b.hurts(e, by, 1)
				for range 10 {
					b.pass(1)
					equal(t, "a "+kind+" hunts", m.mind.target, 0)
				}
			}
			equal(t, "told by a plugin", b.SetTarget(e, z, AimByPlugin), true)
			b.pass(10)
			equal(t, "a "+kind+" that was told hunts", m.mind.target, z.ID)
			if kind == "cat" {
				b.setPlace(e, p.Body.Pos, geom.Rot{})
				equal(t, "told to sit", b.Interact(p, e, Touch{}), true)
				equal(t, "a cat that sits hunts", m.mind.target, 0)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// What was to happen in the tick in which somebody forbids a hunt happens in the next one.
func TestForbiddenHunts(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.env.Listener = petPicky{}
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		b.put("chicken", 3.5, 64, 0.5)
		e, m := b.put("ocelot", 0.5, 64, 0.5)
		m.kind = &species{hunts: m.kind.hunts, act: m.kind.act, nature: m.kind.nature}
		x := m.Nature.(*Ocelot)
		for range 100 {
			stalkShows(b.Entities, e, m, &deed{n: float32(stalkRuns)})
			x.young = 1
			b.pass(3) // an odd number, because it hunts in every second tick only
			equal(t, "it still runs", e.Flag(b.known.flags, flagSprinting), false)
		}
		equal(t, "little ones", len(b.of("ocelot")), 101)
	})
}

// petHomes is petLabs with real chunks, where beings can look for blocks.
func petHomes(t *testing.T, sky testSky, run func(t *testing.T, b *lab)) {
	petLabs(t, sky, func(t *testing.T, b *lab) {
		b.settleOn(t, 2)
		run(t, b)
	})
}

// settleOn gives a lab a world with grass at the height of 63 and returns where its blocks are kept.
func (b *lab) settleOn(t *testing.T, radius int32) world.Slots {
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
	w := world.New(dim)
	for x := -radius; x < radius; x++ {
		for z := -radius; z < radius; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	side := radius * 16
	b.place(-side, 62, -side, side-1, 63, side-1, "grass_block")
	b.light(64)
	return arena
}

func TestCatsSitOnBlocks(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 4.5)
		at := geom.BlockPos{X: 3, Y: 64, Z: 0}
		for _, x := range []struct {
			name, above string
			sits, lies  bool
		}{
			{"chest", "", true, false}, {"furnace[lit=true]", "", true, false}, {"furnace[lit=false]", "", false, false}, {"red_bed[part=foot]", "", true, false},
			{"red_bed[part=head]", "", false, false}, {"chest", "torch", false, false}, {"stone", "", false, false},
		} {
			b.place(3, 64, 0, 3, 64, 0, x.name)
			if x.above != "" {
				b.place(3, 65, 0, 3, 65, 0, x.above)
			}
			e, m, pet := b.own(p, "cat", 0.5, 0.5)
			sits, lies := false, false
			for range 400 {
				b.pass(1)
				sits, lies = b.sits(e), b.metaOf(e, "Cat", "IS_LYING") == true
				if sits || lies {
					break
				}
			}
			if sits != x.sits || lies != x.lies {
				t.Errorf("%s below %q: sits %v, lies %v", x.name, x.above, sits, lies)
			}
			equal(t, "a cat on the "+x.name, b.CatOn(b.level, at), x.sits)
			equal(t, "it was told to", pet.Sits, false)
			if x.sits {
				m.Health = 0
				equal(t, "a dead cat", b.CatOn(b.level, at), false)
				m.Health = 10
				b.until("it is tired of it", 4000, func() bool { return !b.CatOn(b.level, at) })
				b.until("it sits again", 4000, func() bool { return b.CatOn(b.level, at) })
				b.place(3, 64, 0, 3, 64, 0, "air")
				b.pass(3)
				equal(t, "a cat without a block", b.CatOn(b.level, at), false)
			}
			b.exit(e, entity.Discarded)
			b.place(3, 64, 0, 3, 65, 0, "air")
		}
	})
}

func TestCatsSleepWithTheirOwner(t *testing.T) {
	petHomes(t, testSky{darkness: night, day: 18000}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		bed := Bed{Head: geom.BlockPos{X: 1, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 1, Y: 64, Z: 1}, Way: geom.North}
		b.place(1, 64, 0, 1, 64, 0, "red_bed[part=head,facing=north]")
		b.place(1, 64, 1, 1, 64, 1, "red_bed[part=foot,facing=north]")
		sky := b.env.Sky.(*testSky)
		for _, x := range []struct {
			what   string
			ticks  int32
			wakes  int64
			sits   bool
			gives  bool
			visits bool
		}{
			{"a night", 200, 24000, false, true, true}, {"the end of a night", 200, catGiftFrom, false, true, true}, {"some seconds", 60, 24000, false, true, true},
			{"a night in which the cat is taken away", 200, 24000, false, false, true}, {"a thunderstorm", 200, 6000, false, false, true}, {"a night while the cat sits", 200, 24000, true, false, false},
		} {
			gifts, tries := 0, 40
			for range tries {
				e, _, pet := b.own(p, "cat", 3.5, 4.5)
				if pet.Sits = x.sits; b.GoToBed(p, bed, Sleeps) != Sleeps {
					t.Fatal("she cannot sleep")
				}
				if x.ticks > DeeplyAfter {
					nestles := 0
					for range 60 {
						b.pass(1)
						if b.metaOf(e, "Cat", "RELAX_STATE_ONE") == true {
							nestles++
							equal(t, x.what+": it lies at once", b.metaOf(e, "Cat", "IS_LYING"), any(false))
						}
					}
					equal(t, x.what+": it lies", b.metaOf(e, "Cat", "IS_LYING"), any(x.visits))
					equal(t, x.what+": ticks before that", nestles, map[bool]int{true: catSettles}[x.visits])
				} else {
					b.pass(int(x.ticks))
				}
				p.slept = x.ticks
				b.pass(1)
				if strings.HasSuffix(x.what, "taken away") {
					b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 20}})
					b.pass(2)
				}
				sky.day = x.wakes
				b.WakeUp(p)
				b.pass(2)
				if x.visits {
					equal(t, x.what+": it lies afterwards", b.metaOf(e, "Cat", "IS_LYING"), any(false))
				}
				if items, _ := b.things(); len(items) > 0 {
					gifts++
				}
				for _, o := range b.of("item") {
					if flat(o, p.Entity) > 12 {
						t.Errorf("a gift is at %v", o.Body.Pos)
					}
					b.exit(o, entity.Discarded)
				}
				b.exit(e, entity.Discarded)
				b.goes(p, 0.5, 64, 0.5)
			}
			share := 0.0
			if x.gives {
				share = catGiftOdds
			}
			if off := math.Abs(float64(gifts) - share*float64(tries)); off > 4*math.Sqrt(float64(tries)*share*(1-share)) {
				t.Errorf("%s: %d gifts in %d tries", x.what, gifts, tries)
			}
		}
	})
}

func TestOneCatLiesOnTheBed(t *testing.T) {
	petHomes(t, testSky{darkness: night, day: 24000}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		bed := Bed{Head: geom.BlockPos{X: 1, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 1, Y: 64, Z: 1}, Way: geom.North}
		b.place(1, 64, 0, 1, 64, 0, "red_bed[part=head,facing=north]")
		b.place(1, 64, 1, 1, 64, 1, "red_bed[part=foot,facing=north]")
		total := 0
		for range 10 {
			for i := range 4 {
				b.own(p, "cat", -1.5+2*float64(i), 4.5)
			}
			if b.GoToBed(p, bed, Sleeps) != Sleeps {
				t.Fatal("she cannot sleep")
			}
			both := 0 // ticks, two that get there at once notice each other when they think again
			for range 150 {
				b.pass(1)
				lie := 0
				for _, e := range b.of("cat") {
					if b.metaOf(e, "Cat", "IS_LYING") == true || b.metaOf(e, "Cat", "RELAX_STATE_ONE") == true {
						lie++
					}
				}
				if both++; lie <= 1 {
					both = 0
				}
				if both > 2 {
					t.Fatalf("%d cats lie on the bed", lie)
				}
			}
			p.slept = DeeplyAfter
			b.pass(1)
			b.WakeUp(p)
			b.pass(2)
			gifts := len(b.of("item"))
			if total += gifts; gifts > 1 {
				t.Errorf("%d gifts", gifts)
			}
			for _, e := range slices.Concat(b.of("item"), b.of("cat")) {
				b.exit(e, entity.Discarded)
			}
			b.goes(p, 0.5, 64, 0.5)
		}
		equal(t, "there are gifts", total > 2, true)
	})
}

func TestCatsInABoatBringSomething(t *testing.T) {
	petHomes(t, testSky{darkness: night, day: 24000}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		bed := Bed{Head: geom.BlockPos{X: 1, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 1, Y: 64, Z: 1}, Way: geom.North}
		for _, x := range []struct {
			far        float64
			sits, want bool
		}{{6.5, false, true}, {6.5, true, false}, {14.5, false, false}} {
			boat := b.launch("oak_boat", 1.5, 64, x.far)
			e, _, pet := b.own(p, "cat", 1.5, x.far)
			pet.Sits = x.sits
			equal(t, "it sits in the boat", b.Seat(e, boat), true)
			gifts := 0
			for range 30 {
				if b.GoToBed(p, bed, Sleeps) != Sleeps {
					t.Fatal("she cannot sleep")
				}
				b.pass(2)
				p.slept = DeeplyAfter
				b.pass(2)
				b.WakeUp(p)
				b.pass(2)
				gifts += len(b.of("item"))
				for _, o := range b.of("item") {
					b.exit(o, entity.Discarded)
				}
			}
			equal(t, "it is still in there", e.Vehicle, boat.ID)
			equal(t, "it gives something", gifts > 10, x.want)
			b.exit(e, entity.Discarded)
			b.exit(boat, entity.Discarded)
		}
	})
}

func TestCatsDoNotJumpOntoDangerousGround(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		_, named := b.data.TagsOf(blocks)[landable]
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, ground := range []string{"grass_block", "campfire[lit=false]"} {
			b.place(-32, 63, -32, 31, 63, 31, ground)
			moved := false
			for range 20 {
				e, m, _ := b.own(p, "cat", 0.5, 0.5)
				catGives(b.Entities, e, m, nil)
				moved = moved || between(e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}) > 0.1
				b.exit(e, entity.Discarded)
			}
			equal(t, "a cat jumps on "+ground, moved, !named || ground == "grass_block")
		}
		b.place(-32, 63, -32, 31, 63, 31, "grass_block")
		b.place(3, 64, 3, 3, 64, 3, "oak_sign")
		r := b.rooms[0]
		spot, ok := b.landing(r, r.space, entity.Size{Width: 0.6, Height: 0.7}, geom.Vec3{X: 3.5, Y: 66, Z: 3.5})
		equal(t, "there is a place on the sign", ok, true)
		equal(t, "its height", spot.Y, map[bool]float64{true: 64, false: 65}[named])
	})
}

func TestCatsThatVanishBringNothing(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		jumps := 0
		b.env.Listener = &petMeddler{does: func(e *entity.Entity) {
			jumps++
			b.exit(e, entity.Discarded)
		}}
		for range 20 {
			e, m, _ := b.own(p, "cat", 3.5, 0.5)
			catGives(b.Entities, e, m, nil)
		}
		equal(t, "they jump", jumps > 5, true)
		equal(t, "gifts", len(b.of("item")), 0)
	})
}

func TestVoicesOfCats(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, pet := b.own(p, "cat", 5.5, 0.5)
		says := func() map[key.Key]bool {
			all := map[key.Key]bool{}
			for range 200 {
				name, _, _ := catSound(m, "ambient")
				all[name] = true
			}
			return all
		}
		v := pet.voice.grown
		if all := says(); len(all) != 2 || !all[v["ambient"]] || !all[v["purreow"]] {
			t.Errorf("a tame cat says %v", all)
		}
		m.Love = 100
		if all := says(); len(all) != 1 || !all[v["purr"]] {
			t.Errorf("a cat in love says %v", all)
		}
		pet.Owner = entity.UUID{}
		if all := says(); len(all) != 1 || !all[v["stray_ambient"]] {
			t.Errorf("a stray says %v", all)
		}

		// Kittens with voices of their own are still higher than those.
		_, newer := b.data.Tags[itemTypes][catDyes]
		for _, baby := range []bool{false, true} {
			if baby {
				b.SetGrowth(e, -childhood)
			}
			for sound, says := range map[string]func(){"eat": func() { b.munches(e, m) }, "hurt": func() { b.call(e, "hurt") }} {
				name, high := v[sound], float32(1)
				if baby && newer {
					name = pet.voice.young[sound]
				}
				if baby && sound == "hurt" {
					high = 1.5
				}
				b.quiet()
				for range 100 {
					says()
				}
				pitch := float32(0)
				for _, x := range b.audience.near {
					pitch += x.(*out.Sound).Pitch / 100
				}
				equal(t, "the sound of "+sound, b.heard(name), 100)
				if pitch < high-0.05 || pitch > high+0.05 {
					t.Errorf("baby %v: the pitch of %s is %.2f", baby, sound, pitch)
				}
			}
		}
	})
}

// --- ocelots ------------------------------------------------------------------------------------------------------------

func TestOcelotsTrust(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("ocelot", 1.5, 64, 0.5)
		x, tries, won := m.Nature.(*Ocelot), 3000, 0
		b.hold(p, "cod", 5)
		equal(t, "takes fish before it is lured", b.Interact(p, e, Touch{}), true)
		equal(t, "in love before it is lured", m.Love > 0, true)
		m.Love = 0
		x.lured, m.mind.feeder = true, p.ID
		b.quiet()
		for range tries {
			b.hold(p, "cod", 5)
			equal(t, "the arm moves", b.Interact(p, e, Touch{}), true)
			equal(t, "fish left", p.Inventory.Get(p.Held).Count, int32(4))
			equal(t, "love", m.Love, int32(0))
			equal(t, "shown trust", b.metaOf(e, "Ocelot", "DATA_TRUSTING"), any(x.Trusts))
			if x.Trusts {
				won++
				x.Trusts = false
				x.show(b.Entities, e)
			}
		}
		share := 1.0 / ocelotOdds
		if off := math.Abs(float64(won) - share*float64(tries)); off > 4*math.Sqrt(float64(tries)*share*(1-share)) {
			t.Errorf("%d of %d fish have won an ocelot", won, tries)
		}
		equal(t, "hearts", b.shown("TRUSTING_SUCCEEDED"), won)
		equal(t, "smoke", b.shown("TRUSTING_FAILED"), tries-won)

		b.setPlace(e, geom.Vec3{X: 4, Y: 64, Z: 0.5}, e.Body.Rot)
		b.hold(p, "cod", 5)
		equal(t, "from afar", b.Interact(p, e, Touch{}), true)
		equal(t, "in love from afar", m.Love > 0, true)
		m.Love = 0

		b.SetGrowth(e, -childhood)
		equal(t, "a little one from afar", b.Interact(p, e, Touch{}), true)
		equal(t, "it grows", m.Growth > -childhood, true)
		b.SetGrowth(e, 0)
		b.hold(p, "cod", 5)

		equal(t, "stays", m.remains(e), false)
		x.Trusts = true
		equal(t, "stays when it trusts", m.remains(e), true)
		equal(t, "fed when it trusts", b.Interact(p, e, Touch{}), true)
		equal(t, "in love", m.Love > 0, true)
		at := e.Body.Pos
		b.hold(p, "stick", 1)
		b.pass(20)
		if between(at, e.Body.Pos) > 9 {
			t.Error("it runs from those whom it trusts")
		}
		o, n := b.put("ocelot", 2.5, 64, 0.5)
		n.Nature.(*Ocelot).Trusts, n.Love = true, 600
		m.Love = 600
		b.until("they have a kitten", 200, func() bool { return len(b.of("ocelot")) == 3 })
		for _, k := range b.of("ocelot") {
			if k != e && k != o {
				equal(t, "trust of the kitten", k.Logic.(*Mob).Nature.(*Ocelot).Trusts, false)
			}
		}
	})
}

func TestOnlyTheShyMindMoves(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "cod", 1)
		for _, trusts := range []bool{false, true} {
			e, m := b.put("ocelot", 4.5, 64, 0.5)
			x := m.Nature.(*Ocelot)
			x.Trusts = trusts
			b.until("it is lured", 100, func() bool { return x.lured })
			b.goes(p, 0.5, 64, 1)
			b.pass(3)
			equal(t, "lured by one who has moved", x.lured, trusts)
			b.exit(e, entity.Discarded)

			b.goes(p, 0.5, 64, 0.5)
			e, m = b.put("ocelot", 8.5, 64, 0.5)
			m.Nature.(*Ocelot).Trusts = trusts
			x = m.Nature.(*Ocelot)
			b.until("it is lured from afar", 100, func() bool { return x.lured })
			b.goes(p, 0.5, 64, 0.8)
			b.pass(3)
			equal(t, "lured by one who has moved far away", x.lured, true)
			b.until("it is close", 400, func() bool { return flat(e, p.Entity) < stalkWary-1 })
			b.setPlace(p.Entity, p.Body.Pos, geom.Rot{Yaw: p.Body.Rot.Yaw + 20})
			b.pass(3)
			equal(t, "lured by one who has turned", x.lured, trusts)
			b.goes(p, 0.5, 64, 0.5)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestStrangeOwners(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 6.5)
		o := b.drop("stick", 1, 1.5, 64, 0.5)
		for _, kind := range []string{"wolf", "cat"} {
			_, m := b.put(kind, 3.5, 64, 0.5)
			petOf(m).Owner = o.UUID
			petOf(m).Sits = kind == "cat"
		}
		b.pass(10)
		equal(t, "pets of a stick", len(b.of("wolf"))+len(b.of("cat")), 2)
	})
}

func TestWhereOcelotsAppear(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		kind := b.Types.ID("minecraft:ocelot")
		equal(t, "in peaceful worlds", b.kinds[kind].gentle, b.has("minecraft:sulfur_cube"))
		b.blocks.Put(1, 70, 0, "jungle_leaves")
		b.blocks.Put(2, 70, 0, "stone")
		b.blocks.Put(3, 60, 0, "grass_block")
		b.pass(1)
		w := &b.workers[0]
		w.room = b.rooms[0]
		d := dice(1)
		for at, most := range map[geom.BlockPos]int{{Y: 64}: 3000, {X: 1, Y: 71}: 3000, {X: 2, Y: 71}: 0, {X: 3, Y: 61}: 0} {
			n := 0
			for range most + 100 {
				d.next()
				if ocelotSpawns(w, d, at) {
					n++
				}
			}
			if want := float64(most) * 2 / 3; n > 0 != (most > 0) || math.Abs(float64(n)-want) > 200 {
				t.Errorf("%d of %d tries at %v", n, most, at)
			}
		}
		for sea, want := range map[int32]bool{64: true, 65: false} {
			b.env.Sea = func(*tick.Level) int32 { return sea }
			found := false
			for range 100 {
				d.next()
				found = found || ocelotSpawns(w, d, geom.BlockPos{Y: 64})
			}
			equal(t, fmt.Sprintf("at 64 where the sea is at %d", sea), found, want)
		}
		babies, families := 0, 0
		for range 2000 {
			e := b.newMob(kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.finish(e, b.level, Naturally)
			m := e.Logic.(*Mob)
			if m.Baby() {
				babies++
			}
			if m.Nature.(*Ocelot).young > 0 {
				families++
			}
		}
		if babies < 60 || babies > 140 || families < 200 || families > 350 {
			t.Errorf("%d babies and %d families", babies, families)
		}
		e, m := b.put("ocelot", 8.5, 64, 8.5)
		m.Nature.(*Ocelot).young = ocelotFamily
		b.pass(2)
		equal(t, "a family", len(b.of("ocelot")), 1+ocelotFamily)
		for _, o := range b.of("ocelot") {
			equal(t, "small", o.Logic.(*Mob).Baby(), o != e)
		}
	})
}

// --- foxes --------------------------------------------------------------------------------------------------------------

func TestFoxesAreBorn(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		kind := b.Types.ID("minecraft:fox")
		mouths, carry := map[key.Key]int{}, 0
		const tries = 5000
		for range tries {
			e := b.newMob(kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			m := e.Logic.(*Mob)
			b.finish(e, b.level, Naturally)
			if st := m.Gear[MainHand]; st.Count > 0 {
				carry++
				mouths[b.data.Items[st.Item].Key]++
				chances, _ := e.Extra.Compound("drop_chances")
				near(t, "chance to drop it", decimal(chances, "mainhand", 0), float64(alwaysDropped))
			}
			equal(t, "stays", m.Stays, false)
		}
		if carry < 850 || carry > 1150 {
			t.Errorf("%d of %d foxes carry something", carry, tries)
		}
		equal(t, "kinds of things in their mouths", len(mouths), 7)

		cold := b.data.Tags[biomes]["minecraft:spawns_snow_foxes"]
		equal(t, "a biome for snow foxes", len(cold) > 0, true)
		for i := range b.data.Reg[biomes].Keys {
			e, m := b.put("fox", 0.5, 64, 0.5)
			b.vary(e, m, b.level, registry.ID(i), 0)
			b.present(e, m)
			snow := contains(cold, registry.ID(i))
			equal(t, "a snow fox", foxOf(m).Snow, snow)
			look, _ := b.metaOf(e, "Fox", "DATA_TYPE_ID").(int32)
			equal(t, "its type", look, map[bool]int32{true: 1}[snow])
			b.exit(e, entity.Discarded)
		}
	})
}

func TestKitsTrustWhoFedTheirParents(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 4.5, 64, 0.5)
		b.sneaks(p, true)
		b.sneaks(other, true)
		a, m := b.put("fox", 1.5, 64, 0.5)
		o, n := b.put("fox", 3.5, 64, 0.5)
		a.Extra.Put("Type", "snow")
		b.present(a, m)
		b.hold(p, "sweet_berries", 2)
		b.hold(other, "glow_berries", 2)
		equal(t, "fed", b.Interact(p, a, Touch{}) && b.Interact(other, o, Touch{}), true)
		equal(t, "in love", m.Love > 0 && n.Love > 0, true)
		b.until("they have a kit", 200, func() bool { return len(b.of("fox")) == 3 })
		for _, e := range b.of("fox") {
			x := foxOf(e.Logic.(*Mob))
			if e == a || e == o {
				equal(t, "trust of the old ones", x.Trusted, [2]entity.UUID{})
				continue
			}
			equal(t, "trust of the kit", x.trusts(p.UUID) && x.trusts(other.UUID), true)
			for i, field := range []string{"DATA_TRUSTED_ID_0", "DATA_TRUSTED_ID_1"} {
				equal(t, field, *b.metaOf(e, "Fox", field).(*entity.UUID), x.Trusted[i])
			}
			list, _ := b.Save(e).List("Trusted")
			equal(t, "saved", list.Len(), 2)
			third := b.newUUID()
			foxTrusts(e, third)
			list, _ = b.Save(e).List("Trusted")
			equal(t, "saved with a third one", list.Len(), 3)
			equal(t, "the first and the last count", x.Trusted[0] != third && x.Trusted[1] == third, true)
		}
		snow := 0
		for range 400 {
			child := b.child(a, o)
			if name, _ := child.Extra.String("Type"); name == "snow" {
				snow++
			}
			equal(t, "trust of a kit without food", foxOf(b.child(a, a).Logic.(*Mob)).Trusted, [2]entity.UUID{})
		}
		if snow < 160 || snow > 240 {
			t.Errorf("%d of 400 kits are white", snow)
		}
	})
}

func (b *lab) sneaks(p *Player, on bool) { p.Entity.SetFlag(b.known.flags, flagSneaking, on) }

func TestFoxesEat(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		for _, x := range []struct{ food, left string }{{"golden_apple", ""}, {"rabbit_stew", "bowl"}, {"chorus_fruit", ""}, {"iron_sword", "iron_sword"}} {
			e, m := b.put("fox", 0.5, 64, 0.5)
			m.wantsNothing()
			b.foxHolds(e, m, b.stack(x.food, 1))
			b.quiet()
			b.pass(560)
			equal(t, "chews early", b.shown("FOX_EAT"), 0)
			b.pass(40)
			equal(t, "still in its mouth", b.isItem(m.Gear[MainHand], key.MC(x.food)), true)
			at := e.Body.Pos
			b.until(x.food+" is gone", 4, func() bool {
				at = e.Body.Pos
				b.pass(1)
				return !b.isItem(m.Gear[MainHand], key.MC(x.food)) || x.left == x.food
			})
			if x.left != x.food {
				equal(t, "chews", b.shown("FOX_EAT") > 0 && b.heard("minecraft:entity.fox.eat") > 1, true)
			}
			left := item.Stack{}
			if x.left != "" {
				left = b.stack(x.left, 1)
			}
			equal(t, "left of "+x.food, m.Gear[MainHand], left)
			equal(t, "effects of "+x.food, len(m.Effects()) > 0, x.food == "golden_apple")
			equal(t, "it jumps after "+x.food, between(at, e.Body.Pos) > 0.1, x.food == "chorus_fruit")
			equal(t, "sound of the jump", b.heard("minecraft:entity.fox.teleport"), map[bool]int{true: 1}[x.food == "chorus_fruit"])
			equal(t, "sight of the jump", b.shown("TELEPORT"), map[bool]int{true: 1}[x.food == "chorus_fruit"])
			_, trails := b.data.LevelEvents["PARTICLES_CONSUME_EFFECT_TELEPORT"]
			equal(t, "trail of the jump", b.events("PARTICLES_CONSUME_EFFECT_TELEPORT"), map[bool]int{true: 1}[trails && x.food == "chorus_fruit"])
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("fox", 0.5, 64, 0.5)
		m.wantsNothing()
		b.foxHolds(e, m, b.stack("beef", 3))
		x := foxOf(m)
		x.poses(foxSleeps)
		b.pass(foxHungry + 5)
		equal(t, "eaten in its sleep", m.Gear[MainHand].Count, int32(3))
		x.poses(0)
		foxEats(b.Entities, e, m, nil)
		equal(t, "left of three", m.Gear[MainHand], b.stack("beef", 2))
		m.Health = 0
		foxEats(b.Entities, e, m, nil)
		equal(t, "left by a dead one", m.Gear[MainHand], b.stack("beef", 2))
	})
}

// wantsNothing takes the will from a being, but not what it does by itself.
func (m *Mob) wantsNothing() {
	k := *m.kind
	k.goals, k.hunts = nil, nil
	m.kind = &k
}

const foxDozes = 150 // ticks in which a fox that stands falls asleep

func TestFoxesSleep(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		sky, shade := b.env.Sky.(*testSky), b.shade
		p, _ := b.join("Anna", 0.5, 64, 40)
		for _, x := range []struct {
			what   string
			change func(e *entity.Entity, m *Mob)
			want   bool
		}{
			{"by day", func(*entity.Entity, *Mob) {}, true},
			{"at night", func(*entity.Entity, *Mob) { sky.darkness = night }, false},
			{"in the open", func(*entity.Entity, *Mob) { shade(false) }, false},
			{"beside a player", func(*entity.Entity, *Mob) { b.goes(p, 0.5, 64, 9) }, false},
			{"beside a player who sneaks", func(*entity.Entity, *Mob) { b.goes(p, 0.5, 64, 9); b.sneaks(p, true) }, true},
			{"beside a player it trusts", func(e *entity.Entity, _ *Mob) { b.goes(p, 0.5, 64, 9); foxTrusts(e, p.UUID) }, true},
			{"beside an armor stand", func(*entity.Entity, *Mob) { b.stand(t, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}) }, false},
			{"beside a zombie", func(*entity.Entity, *Mob) { b.mindless("zombie"); b.put("zombie", 5.5, 64, 0.5) }, false},
			{"beside a cow", func(*entity.Entity, *Mob) { b.mindless("cow"); b.put("cow", 12.4, 64, 0.5) }, false},
			{"not far from a cow", func(*entity.Entity, *Mob) { b.mindless("cow"); b.put("cow", 9.5, 64, 9.5) }, true},
			{"beside a fox", func(*entity.Entity, *Mob) { _, o := b.put("fox", 5.5, 64, 0.5); o.Still = true }, true},
			{"beside a tame wolf", func(*entity.Entity, *Mob) { o, _, _ := b.own(p, "wolf", 5.5, 0.5); o.Logic.(*Mob).Still = true }, true},
			{"in love", func(_ *entity.Entity, m *Mob) { m.Love = 6000 }, false},
		} {
			sky.darkness = 0
			shade(true)
			b.goes(p, 0.5, 64, 40)
			b.sneaks(p, false)
			e, m := b.put("fox", 0.5, 64, 0.5)
			// It stays where it is.
			k := *m.kind
			k.goals = []goal{foxNaps(6)}
			m.kind = &k
			x.change(e, m)
			sleeps := false
			for range foxDozes {
				b.pass(1)
				sleeps = sleeps || b.metaOf(e, "Fox", "DATA_FLAGS_ID").(int8) == foxSleeps
			}
			equal(t, x.what+": it sleeps", sleeps, x.want)
			equal(t, "its pose", e.Body.Pose, b.known.standing)
			if x.want {
				for _, wake := range []struct {
					by     string
					change func()
				}{
					{"a hit", func() { b.Hurt(e, b.Damage("minecraft:generic"), 0.5) }}, {"the sky", func() { shade(false) }}, {"the night", func() { sky.darkness = night }},
					{"a cow", func() { b.mindless("cow"); b.put("cow", 11.5, 64, 0.5) }},
				} {
					foxOf(m).wary = 0
					shade(true)
					sky.darkness = 0
					b.until("it sleeps again", foxDozes, func() bool { return foxOf(m).bits == foxSleeps })
					wake.change()
					b.pass(4)
					equal(t, x.what+": woken by "+wake.by, foxOf(m).shown, 0)
				}
			}
			for _, o := range b.all() {
				if !isPlayer(o) {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

func TestFoxesTakeThingsInTheirSleep(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.shade(true)
		b.join("Anna", 0.5, 64, 40)
		_, m := b.put("fox", 0.5, 64, 0.5)
		k := *m.kind
		k.goals = []goal{foxNaps(6)}
		m.kind = &k
		b.until("it sleeps", foxDozes, func() bool { return foxOf(m).shown == foxSleeps })
		it := b.drop("beef", 1, 0.9, 64, 0.5).Logic.(*Item)
		it.Delay = 100
		b.pass(2 * lookForItems)
		equal(t, "it has what is too new", m.Gear[MainHand].Count, int32(0))
		it.Delay = 0
		b.pass(2 * lookForItems)
		equal(t, "it has the beef", b.isItem(m.Gear[MainHand], "minecraft:beef"), true)
		equal(t, "it sleeps on", foxOf(m).shown, uint8(foxSleeps))
	})
}

// shade takes the light of the sky from the whole meadow, or gives it back.
func (b *lab) shade(on bool) {
	c := b.level.Blocks.Column(geom.ChunkPos{})
	for i := range c.Sec {
		if err := c.SetLevels(world.Sky, i, world.Uniform(!on)); err != nil {
			b.t.Fatal(err)
		}
	}
}

func TestFoxesSleepOnAfterLoading(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.shade(true)
		b.join("Anna", 0.5, 64, 40)
		for _, awake := range []bool{false, true} {
			if awake {
				b.env.Sky.(*testSky).darkness = night
			}
			e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:fox").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).PutBool("OnGround", true).PutBool("Sleeping", true))
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Enter(e, b.level); err != nil {
				t.Fatal(err)
			}
			equal(t, "it sleeps at first", b.metaOf(e, "Fox", "DATA_FLAGS_ID"), any(int8(foxSleeps)))
			b.pass(5)
			equal(t, "it sleeps on", b.metaOf(e, "Fox", "DATA_FLAGS_ID").(int8) == foxSleeps, !awake)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestFoxesPickBerries(t *testing.T) {
	petHomes(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 28.5)
		for _, x := range []struct {
			plant, after, berry string
			least, most         int32
			mouth               string
			griefing            bool
		}{
			{"sweet_berry_bush[age=3]", "sweet_berry_bush[age=1]", "sweet_berries", 2, 3, "", true}, {"sweet_berry_bush[age=2]", "sweet_berry_bush[age=1]", "sweet_berries", 1, 2, "", true},
			{"sweet_berry_bush[age=2]", "sweet_berry_bush[age=1]", "sweet_berries", 1, 2, "emerald", true}, {"sweet_berry_bush[age=1]", "sweet_berry_bush[age=1]", "sweet_berries", 0, 0, "", true},
			{"cave_vines[berries=true]", "cave_vines[berries=false]", "glow_berries", 1, 1, "", true}, {"sweet_berry_bush[age=3]", "sweet_berry_bush[age=3]", "sweet_berries", 0, 0, "", false},
		} {
			b.rules.off["minecraft:mob_griefing"] = !x.griefing
			b.place(6, 64, 0, 6, 64, 0, x.plant)
			e, m := b.put("fox", 0.5, 64, 0.5)
			if x.mouth != "" {
				b.foxHolds(e, m, b.stack(x.mouth, 1))
			}
			b.quiet()
			after := b.state(x.after)
			now := func() registry.State {
				state, _ := b.level.Blocks.Get(geom.BlockPos{X: 6, Y: 64, Z: 0})
				return state
			}
			for range 500 {
				if b.pass(1); x.most > 0 && now() == after {
					break
				}
			}
			if !x.griefing {
				foxHarvests(b.Entities, e, m, &deed{at: geom.Vec3{X: 6.5, Y: 64, Z: 0.5}})
			}
			equal(t, "the "+x.plant, now(), after)
			items, _ := b.things()
			fallen, held := items["minecraft:"+key.Key(x.berry)], int32(0)
			if b.isItem(m.Gear[MainHand], key.MC(x.berry)) {
				held = 1
			}
			if n := fallen + held; n < x.least || n > x.most || x.mouth == "" && x.most > 0 && held != 1 {
				t.Errorf("%s: %d berries on the ground, %d in the mouth", x.plant, fallen, held)
			}
			equal(t, "it sniffs at "+x.plant, b.heard("minecraft:entity.fox.sniff") > 0, x.most > 0)
			if x.most > 0 {
				equal(t, "health", m.Health, float32(10))
			}
			for _, o := range append(b.of("item"), e) {
				b.exit(o, entity.Discarded)
			}
		}
		e, m := b.put("fox", 6.5, 64, 0.5)
		b.Hurt(e, b.Damage("minecraft:sweet_berry_bush"), 1)
		equal(t, "health in a bush", m.Health, float32(10))
	})
}

func TestFoxesFetchThings(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		for _, x := range []struct {
			mouth, item string
			takes       bool
		}{{"", "stick", true}, {"", "beef", true}, {"stick", "beef", true}, {"stick", "stone", false}, {"beef", "stick", false}, {"beef", "bread", false}} {
			e, m := b.put("fox", 0.5, 64, 0.5)
			if x.mouth != "" {
				b.foxHolds(e, m, b.stack(x.mouth, 1))
			}
			b.drop(x.item, 3, 5.5, 64, 0.5)
			b.quiet()
			took := false
			for range 200 {
				b.pass(1)
				took = took || b.isItem(m.Gear[MainHand], key.MC(x.item))
			}
			if !x.takes {
				foxTakes(b.Entities, e, m, &deed{other: b.of("item")[0].ID})
				took = b.isItem(m.Gear[MainHand], key.MC(x.item))
			}
			equal(t, "it takes "+x.item+" for "+x.mouth, took, x.takes)
			items, _ := b.things()
			left := int32(3)
			if x.takes {
				left = 2
			}
			equal(t, x.item+" left", items[key.Key("minecraft:"+x.item)], left)
			spits := x.takes && x.mouth != ""
			equal(t, "it spits", b.heard("minecraft:entity.fox.spit") > 0, spits)
			equal(t, "spat out", items[key.Key("minecraft:"+x.mouth)] > 0, spits)
			for _, o := range append(b.of("item"), e) {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

func TestFoxesWalkThroughBushes(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.blocks.Fill(-2, 64, -1, 8, 66, 1, "stone")
		b.blocks.Fill(-1, 64, 0, 7, 66, 0, "air")
		b.blocks.Put(3, 64, 0, "sweet_berry_bush[age=1]")
		b.drop("beef", 1, 6.5, 64, 0.5)
		_, m := b.put("fox", 0.5, 64, 0.5)
		b.until("it has the beef", 300, func() bool { return b.isItem(m.Gear[MainHand], "minecraft:beef") })
		equal(t, "health", m.Health, float32(10))
	})
}

func TestFoxesPounce(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		for _, snow := range []bool{false, true} {
			o, prey := b.put("chicken", 10.5, 64, 0.5)
			e, m := b.put("fox", 0.5, 64, 0.5)
			b.foxHolds(e, m, item.Stack{})
			var looks []uint8
			top := 0.0
			b.quiet()
			b.until("the chicken is dead", 1500, func() bool {
				if now := foxOf(m).shown; len(looks) == 0 || looks[len(looks)-1] != now {
					looks = append(looks, now)
				}
				top = max(top, e.Body.Pos.Y-64)
				return prey.Dead()
			})
			if want := []uint8{0, foxSneaks | foxTilts, foxSneaks | foxFlies}; !slices.Equal(looks[:min(len(looks), 3)], want) || top < 4 || top > 4.3 {
				t.Errorf("it has looked like %v and jumped %.1f blocks", looks, top)
			}
			b.exit(o, entity.Discarded)
			if snow {
				// Its prey is gone while it is in the air.
				b.blocks.Fill(-20, 64, -20, 20, 64, 20, "snow[layers=1]")
				b.exit(e, entity.Discarded)
				o, _ = b.put("chicken", 10.5, 64.2, 0.5)
				e, m = b.put("fox", 2.5, 64.2, 0.5)
				b.aimAt(m, o)
				b.until("it jumps", 200, func() bool { return foxOf(m).shown&foxFlies != 0 })
				b.exit(o, entity.Discarded)
				b.until("its head is in the snow", 60, func() bool { return foxOf(m).shown == foxPlants })
				at, n := e.Body.Pos, b.until("it is free", 100, func() bool { return foxOf(m).shown != foxPlants })
				if n < foxStuck-3 || n > foxStuck+3 || math.Hypot(at.X-e.Body.Pos.X, at.Z-e.Body.Pos.Z) > 0.3 {
					t.Errorf("it was stuck for %d ticks", n)
				}
				equal(t, "it digs", count[*out.WorldEvent](b.audience.near) > 0, true)
				b.blocks.Fill(-20, 64, -20, 20, 64, 20, "air")
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWhereFoxesDoNotJump(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		for _, x := range [][3]int32{{66, -20, 20}, {67, -20, 20}, {68, -20, 20}, {65, 5, 5}, {66, 5, 5}, {67, 5, 5}} {
			y := x[0]
			b.blocks.Fill(x[1], y, -20, x[2], y, 20, "stone")
			o, prey := b.put("chicken", 8.5, 64, 0.5)
			e, m := b.put("fox", 0.5, 64, 0.5)
			b.aimAt(m, o)
			aims := false
			b.until("the chicken is dead", 400, func() bool {
				aims = aims || foxOf(m).shown == foxSneaks|foxTilts
				return prey.Dead()
			})
			equal(t, fmt.Sprintf("it takes aim below blocks at %v", x), aims, y == 68)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
			b.blocks.Fill(-20, y, -20, 20, y, 20, "air")
		}

		// One that has caught something does not end up with its head in the snow.
		b.blocks.Fill(-20, 64, -20, 20, 64, 20, "snow[layers=1]")
		o, prey := b.put("chicken", 8.5, 64.2, 0.5)
		b.SetHealth(o, 4)
		_, m := b.put("fox", 0.5, 64.2, 0.5)
		b.aimAt(m, o)
		b.until("it catches it", 400, func() bool { return prey.Health < 4 })
		for range 60 {
			b.pass(1)
			equal(t, "it is stuck", foxOf(m).shown == foxPlants, false)
		}
	})
}

func TestFoxesAppearInBushes(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Put(0, 64, 0, "sweet_berry_bush[age=3]")
		for _, name := range []string{"fox", "wolf", "rabbit", "chicken"} {
			equal(t, name, b.roomy(b.rooms[0], b.Types.ID(key.MC(name)), geom.BlockPos{Y: 64}), name == "fox")
		}
	})
}

func TestFoxesRest(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		_, m := b.put("fox", 0.5, 64, 0.5)
		k := *m.kind
		k.goals = []goal{foxRests(11)}
		m.kind = &k
		x := foxOf(m)
		const ticks = 20000
		sits, turned, last, looks := 0, 0, int32(0), [5]int{}
		for now := range ticks {
			b.pass(1)
			if x.shown == foxSits {
				sits++
			}
			if x.turns > last {
				looks[x.turns+1]++
			} else if x.turns < last && (now-turned < 78 || now-turned > 100) {
				t.Fatalf("it looks at one side for %d ticks", now-turned)
			}
			if x.turns != last {
				last, turned = x.turns, now
			}
		}
		if sits < ticks*65/100 || sits > ticks*80/100 {
			t.Errorf("it sits for %d of %d ticks", sits, ticks)
		}
		for n, count := range looks[2:] {
			equal(t, fmt.Sprintf("it looks at %d sides now and then", n+2), count > 8, true)
		}
	})
}

func TestFoxesLandInBoats(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		o, _ := b.put("chicken", 8.5, 64, 0.5)
		e, m := b.put("fox", 0.5, 64, 0.5)
		b.aimAt(m, o)
		b.until("it jumps", 200, func() bool { return foxOf(m).shown&foxFlies != 0 })
		equal(t, "it is in the boat", b.Seat(e, b.launch("oak_boat", 0.5, 64, 8.5)), true)
		b.pass(4)
		equal(t, "it flies", foxOf(m).shown, uint8(0))
	})
}

func TestFoxesCatchFish(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.shorePond(-6, -6, 6, 6, 2)
		var fish []*entity.Entity
		for i := range 4 {
			o, x := b.put("salmon", float64(2*i)-2.5, 62, 0.5)
			x.Stays = true
			fish = append(fish, o)
		}
		_, m := b.put("fox", 0.5, 64, 7.5)
		k := *m.kind
		k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank > 10 }) // it might stroll away
		m.kind = &k
		b.until("it kills a fish", 3000, func() bool { return slices.ContainsFunc(fish, func(o *entity.Entity) bool { return !alive(o) }) })
		equal(t, "health", m.Health, float32(10))
	})
}

func TestFoxesDiveWithAir(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("cod")
		b.shorePond(-6, -6, 6, 6, 6)
		for air, dives := range map[int32]bool{fullAir: true, fullAir / 3: false} {
			o, x := b.put("cod", 0.5, 58, 0.5)
			x.Stays = true
			e, m := b.put("fox", 0.5, 63.5, 0.5)
			b.aimAt(m, o)
			deepest := e.Body.Pos.Y
			for range 60 {
				b.pin(o, 0.5, 58, 0.5)
				m.Air = air
				b.pass(1)
				deepest = min(deepest, e.Body.Pos.Y)
			}
			equal(t, fmt.Sprintf("dives with %d of air to %.1f", air, deepest), deepest < 63, dives)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

func TestWhatFoxesLike(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		for _, snow := range []bool{false, true} {
			for _, name := range []string{"chicken", "rabbit", "cod", "salmon", "tropical_fish"} {
				b.mindless(name)
			}
			land, _ := b.put("chicken", 6.5, 64, 0.5)
			fish, _ := b.put("cod", 6.5, 64, 2.5)
			first := map[entity.ID]int{}
			for range 40 {
				e, m := b.put("fox", 0.5, 64, 0.5)
				e.Extra.Put("Type", foxLook(snow))
				b.present(e, m)
				k := *m.kind
				m.kind, k.goals = &k, nil // it only looks
				b.until("it hunts", 1000, func() bool { return m.mind.target != 0 })
				b.pass(120)
				first[m.mind.target]++
				b.exit(e, entity.Discarded)
			}
			likes := land.ID
			if snow {
				likes = fish.ID
			}
			if first[likes] < 25 {
				t.Errorf("snow fox %v: %v of 40 hunt what they like", snow, first[likes])
			}
			b.exit(land, entity.Discarded)
			b.exit(fish, entity.Discarded)
		}
	})
}

func TestWhomFoxesFear(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 40)
		for _, x := range []struct {
			who    string
			change func(e, o *entity.Entity)
			fears  bool
		}{
			{"player", nil, true}, {"player", func(e, _ *entity.Entity) { b.sneaks(p, true) }, false}, {"player", func(e, _ *entity.Entity) { foxTrusts(e, p.UUID) }, false},
			{"player", func(*entity.Entity, *entity.Entity) { b.SetMode(p, Creative) }, false},
			{"wolf", nil, true}, {"polar_bear", nil, true}, {"cow", nil, false}, {"wolf", func(_, o *entity.Entity) { petOf(o.Logic.(*Mob)).Owner = p.UUID }, true},
			{"wolf", func(e, o *entity.Entity) { petOf(o.Logic.(*Mob)).Owner = p.UUID; foxTrusts(e, p.UUID) }, false},
			{"wolf", func(e, _ *entity.Entity) { foxOf(e.Logic.(*Mob)).defends = true }, false},
		} {
			b.goes(p, 0.5, 64, 40)
			b.sneaks(p, false)
			b.SetMode(p, Survival)
			e, m := b.put("fox", 0.5, 64, 0.5)
			k := *m.kind
			k.hunts, k.goals = nil, slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank > 3 })
			m.kind = &k
			o := p.Entity
			if x.who == "player" {
				b.goes(p, 5.5, 64, 0.5)
			} else {
				b.mindless(x.who)
				if x.who == "wolf" {
					b.teach("wolf", newWolf(foxOf(m).finds))
					o, _ = b.put("wolf", 5.5, 64, 0.5)
					o.Logic.(*Mob).Still = true
				} else {
					o, _ = b.put(x.who, 5.5, 64, 0.5)
				}
			}
			if x.change != nil {
				x.change(e, o)
			}
			b.pass(100)
			if fled := flat(e, o) > 6; fled != x.fears {
				t.Errorf("%s: %.1f blocks away, fears %v", x.who, flat(e, o), x.fears)
			}
			b.exit(e, entity.Discarded)
			if o != p.Entity {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

func TestFoxesDefendTheirFriends(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		other, _ := b.join("Bert", 8.5, 64, 0.5)
		for _, name := range []string{"zombie", "goat", "iron_golem"} {
			b.mindless(name)
		}
		for _, x := range []struct {
			by       string
			from     float64
			trusts   bool
			defended bool
		}{{"fox", 2.5, true, true}, {"zombie", 2.5, true, true}, {"zombie", 2.5, false, false}, {"zombie", 20.5, true, false}, {"goat", 2.5, true, false}, {"iron_golem", 2.5, true, false}, {"player", 2.5, true, true}} {
			o := other.Entity
			if x.by != "player" {
				o, _ = b.put(x.by, 3.5, 64, 2.5)
				o.Logic.(*Mob).Still = true
			}
			e, m := b.put("fox", 0.5, 64, x.from)
			if x.trusts {
				foxTrusts(e, p.UUID)
			}
			b.pass(1)
			b.quiet()
			b.hurts(p.Entity, o, 1)
			b.pass(3)
			equal(t, x.by+": it is hunted", m.mind.target == o.ID, x.defended)
			equal(t, x.by+": it shows", foxOf(m).shown&foxDefence != 0, x.defended)
			equal(t, x.by+": it snarls", b.heard("minecraft:entity.fox.aggro"), map[bool]int{true: 1}[x.defended])
			if x.defended {
				l := LivingOf(o)
				b.until("it bites", 200, func() bool { return l.Health < l.maxed(b) })
				b.exit(e, entity.Discarded)
				e, m = b.put("fox", 0.5, 64, 2.5)
				b.hurts(e, o, 1)
				b.pass(4)
				equal(t, "it strikes back for itself", m.mind.target, 0)
			}
			b.exit(e, entity.Discarded)
			if o != other.Entity {
				b.exit(o, entity.Discarded)
			}
		}
		e, m := b.put("fox", 0.5, 64, 2.5)
		foxTrusts(e, p.UUID)
		foxTrusts(e, other.UUID)
		b.pass(1)
		b.hurts(p.Entity, other.Entity, 1)
		b.pass(3)
		equal(t, "a friend is hunted", m.mind.target, 0)
	})
}

func (l *Living) maxed(b *lab) float32 { return float32(l.Value(b.known.maxHealth)) }

func TestFoxesScream(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		sky := b.env.Sky.(*testSky)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			what     string
			darkness uint8
			far      float64
			screams  bool
		}{{"at night", night, 24.5, true}, {"by day", 0, 24.5, false}, {"beside a player", night, 10.5, false}} {
			sky.darkness = x.darkness
			e, m := b.put("fox", 0.5, 64, x.far)
			m.wantsNothing()
			b.goes(p, 0.5, 64, 0.5)
			b.pass(2)
			b.quiet()
			const calls = 2000
			for range calls {
				b.call(e, "ambient")
			}
			loud, soft := 0, 0
			for _, sound := range b.audience.near {
				if x := sound.(*out.Sound); x.Name == "minecraft:entity.fox.screech" {
					if loud++; x.Volume == 1 {
						loud, soft = loud-1, soft+1
					}
				}
			}
			if x.screams != (loud > calls*7/100 && soft > calls*6/100) || loud+soft > calls*23/100 || !x.screams && loud+soft > 0 {
				t.Errorf("%s: %d loud and %d soft screams in %d calls", x.what, loud, soft, calls)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// --- all of them at once ------------------------------------------------------------------------------------------------

func TestPetsOnAnyNumberOfWorkers(t *testing.T) {
	var results [2]string
	t.Run("group", func(t *testing.T) {
		for i, n := range [...]int{1, 4} {
			t.Run(fmt.Sprint(n), func(t *testing.T) {
				t.Parallel()
				results[i] = petScene(t, n, 60)
			})
		}
	})
	equal(t, "four workers do the same as one", results[1] == results[0], true)
}

// petScene lets the engine run pets, their owners and their prey for some ticks. It returns all that has become of them.
func petScene(t *testing.T, workers, ticks int) (all string) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
	b.rules.off["minecraft:universal_anger"] = true
	slots := b.settleOn(t, 3)
	pool := work.NewPool(workers)
	defer pool.Close()
	e := tick.New(tick.Options{
		Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
		Online: func() int { return 0 }, Log: testLog{t},
	})
	e.AddLevel(b.level)
	b.Install(e, workers)
	var players []*Player
	for i, food := range [...]string{"cod", "beef", "sweet_berries", "bone"} {
		p, _ := b.join("Player"+string(rune('A'+i)), float64(i*18-27), 64, float64(i*13-20))
		b.hold(p, food, 5)
		players = append(players, p)
	}
	b.place(-20, 64, -20, -20, 64, 20, "sweet_berry_bush[age=3]")
	b.place(10, 64, -20, 10, 64, 20, "chest")
	r, names := rand.New(rand.NewPCG(3, 4)), [...]string{"wolf", "cat", "ocelot", "fox", "rabbit", "chicken", "skeleton"}
	for i := range 300 {
		o, m := b.put(names[i%len(names)], r.Float64()*80-40, 64, r.Float64()*80-40)
		if x, ok := m.Nature.(petOwn); ok && r.IntN(2) == 0 {
			x.own().Owner, x.own().Sits, m.Stays = players[r.IntN(4)].UUID, r.IntN(4) == 0, true
		}
		if _, ok := m.Nature.(*Fox); ok && r.IntN(3) == 0 {
			foxTrusts(o, players[r.IntN(4)].UUID)
		}
		m.Love = int32(r.IntN(2)) * 600
		b.present(o, m)
	}
	done := 0
	e.AddEnd(system{"count", func(*tick.Tick) {
		if done++; done < ticks {
			return
		}
		list := b.all()
		slices.SortFunc(list, func(x, y *entity.Entity) int { return int(x.ID - y.ID) })
		all = b.hash()
		for _, o := range list {
			if _, ok := o.Logic.(*Mob); ok {
				all += nbt.Format(b.Save(o))
			}
		}
		e.Stop("done")
	}})
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(b.all()); n < 200 {
		t.Errorf("%d entities are left, that is no good scene", n)
	}
	return all
}

func TestPetsDoNotAllocate(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a while")
	}
	for _, x := range []struct {
		dark  uint8
		names []string // foxes do not sleep beside the others
	}{{0, []string{"fox"}}, {0, []string{"cat", "ocelot"}}, {night, []string{"cat", "ocelot", "fox", "wolf", "chicken", "rabbit"}}} {
		names, sky := x.names, testSky{darkness: x.dark}
		b := newPackLab(t, versions[len(versions)-1], &sky)
		b.settleOn(t, 2)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "cod", 5)
		for x := int32(-15); x < 15; x += 4 {
			b.place(x, 64, -6, x, 64, -6, "chest")
			b.place(x, 64, -18, x, 64, -18, "sweet_berry_bush[age=3]")
		}
		for i := range 60 {
			_, m := b.put(names[i%len(names)], float64(i%10)*3-15, 64, float64(i/10)*3-17)
			if pet, ok := m.Nature.(petOwn); ok && i%12 < 6 {
				pet.own().Owner = p.UUID
			}
		}
		b.shade(true)
		e, _ := b.put("fox", 14.5, 64, 14.5)
		foxTrusts(e, p.UUID)
		if x.dark != 0 {
			for z := range 4 {
				b.own(p, "cat", 2.5, float64(z)-1.5)
			}
			b.GoToBed(p, Bed{Head: geom.BlockPos{X: 0, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 0, Y: 64, Z: 1}, Way: geom.North}, Sleeps)
		}
		m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
		b.pass(400)
		var chunks []geom.ChunkPos
		for i := range int32(16) {
			chunks = append(chunks, geom.ChunkPos{X: i&3 - 2, Z: i>>2 - 2})
		}
		var intents []tick.Intent
		round := func() {
			intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
			for i := range intents {
				if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
					b.commitMove(tk, b.level, in)
				}
			}
			for e := range b.level.Ents.(*entity.Index).All() {
				if m, ok := e.Logic.(*Mob); ok {
					m.deeds = m.deeds[:0]
				}
			}
		}
		slept := false
		for range 600 {
			round()
			for _, e := range b.of("fox") {
				slept = slept || e.Logic.(*Mob).Nature.(*Fox).bits == foxSleeps
			}
			for _, e := range b.of("cat") {
				slept = slept || e.Logic.(*Mob).Nature.(*Cat).pose == catLies
			}
		}
		for _, e := range b.all() {
			if m, ok := e.Logic.(*Mob); ok {
				if wolf, ok := m.Nature.(*Wolf); ok && wolf.Until != calm {
					b.exit(e, entity.Discarded) // others hear in every tick for how long it stays angry
				}
			}
		}
		if x.dark != 0 || len(names) == 1 { // cats and ocelots do not sleep by day
			equal(t, "one of them sleeps", slept, true)
		}
		equal(t, "allocations", testing.AllocsPerRun(300, round), 0.0)
	}
}

func TestFoxesGoToVillagesByNight(t *testing.T) {
	for _, x := range []struct {
		sky   testSky
		beds  int32
		start float64
		comes bool
	}{{testSky{darkness: night}, 5, 50, true}, {testSky{darkness: night}, 0, 50, false}, {testSky{darkness: night}, 5, 100, false}, {testSky{}, 5, 50, false}} {
		b, _ := newVisitorLab(t, "26.4.1", &x.sky)
		b.catsVillage(x.beds)
		for _, e := range b.of("villager") {
			e.Logic.(*Mob).Still = true
		}
		const foxes, ticks = 12, 6000
		for i := range foxes {
			_, m := b.put("fox", x.start, 64, float64(4*i-24)+0.5)
			k := *m.kind
			k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.name == "fox_seek_shelter" }) // that leads them anywhere
			m.kind, m.Stays = &k, true
		}
		b.pass(ticks)
		far := 0.0
		for _, e := range b.of("fox") {
			far += (x.start - e.Body.Pos.X) / foxes
		}
		if far > 5 != x.comes {
			t.Errorf("%d beds, darkness %d, from %.0f blocks: they come %.1f blocks closer", x.beds, x.sky.darkness, x.start, far)
		}
	}
}
