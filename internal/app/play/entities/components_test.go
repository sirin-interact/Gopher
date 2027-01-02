package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// made returns an item with a component.
func (b *lab) made(name string, part key.Key, data any) item.Stack {
	return b.env.Items.With(b.stack(name, 1), b.data.ID(components, part), data)
}

func compoundOf(pairs ...any) *nbt.Compound {
	c := nbt.NewCompound()
	for i := 0; i < len(pairs); i += 2 {
		c.Put(pairs[i].(string), pairs[i+1])
	}
	return c
}

func (b *lab) wield(p *Player, st item.Stack) {
	p.Inventory.Set(p.Held, st)
	p.wear(b.Entities)
	p.swung = 100
}

// harmed returns the kinds of damage that watchers saw since the last call.
func (b *lab) harmed() (list []key.Key) {
	for _, m := range b.audience.watchers {
		if h, ok := m.(*out.Hurt); ok {
			list = append(list, b.data.Reg["minecraft:damage_type"].Key(h.Type))
		}
	}
	b.audience.watchers = nil
	return list
}

func TestWeaponsHaveTheirKindOfDamage(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			cactus := "minecraft:cactus"
			for _, c := range []struct {
				name   string
				weapon item.Stack
				falls  bool
				want   []key.Key
			}{
				{"a stick", b.stack("stick", 1), false, []key.Key{playerAttack}},
				{"a stick that burns", b.made("stick", "minecraft:damage_type", "minecraft:campfire"), false, []key.Key{"minecraft:campfire"}},
				{"a stick with a kind that nobody knows", b.made("stick", "minecraft:damage_type", "a:b"), false, []key.Key{playerAttack}},
				{"a sword that stings", b.made("iron_sword", "minecraft:damage_type", cactus), false, []key.Key{"minecraft:cactus", "minecraft:cactus"}},
				{"a mace from above", b.stack("mace", 1), true, []key.Key{maceSmash}},
				{"a mace that stings from above", b.made("mace", "minecraft:damage_type", cactus), true, []key.Key{"minecraft:cactus"}},
				{"a spear", b.stack("iron_spear", 1), false, []key.Key{"minecraft:spear"}},
			} {
				cow, m := b.put("cow", 0.5, 64, 2.5)
				near, n := b.put("cow", 1.6, 64, 2.5)
				m.Still, n.Still = true, true
				b.wield(p, c.weapon)
				p.Fallen, p.Body.OnGround = 0, true
				if c.falls {
					p.Fallen, p.Body.OnGround = 3, false
				}
				b.harmed()
				if equal(t, c.name+" hits", b.Attack(p, cow), true); !slices.Equal(b.harmed(), c.want) {
					t.Errorf("%s does another kind of damage than %v", c.name, c.want)
				}
				b.exit(cow, entity.Discarded)
				b.exit(near, entity.Discarded)
			}

			p.Fallen, p.Body.OnGround = 0, true
			cow, m := b.put("cow", 0.5, 64, 3.7)
			m.Still = true
			b.Look(p.Entity, geom.Rot{Pitch: 8})
			for _, c := range []struct {
				weapon item.Stack
				want   key.Key
			}{{b.stack("iron_spear", 1), "minecraft:spear"}, {b.made("iron_spear", "minecraft:damage_type", cactus), "minecraft:cactus"}} {
				b.wield(p, c.weapon)
				m.pause = 0
				b.harmed()
				if b.Stab(p); !slices.Equal(b.harmed(), []key.Key{c.want}) {
					t.Errorf("a stab does another kind of damage than %s", c.want)
				}
			}
			b.exit(cow, entity.Discarded)

			z, zm := b.put("zombie", 0.5, 64, 1.3)
			for _, c := range []struct {
				weapon item.Stack
				want   key.Key
			}{{b.stack("iron_sword", 1), mobAttack}, {b.made("iron_sword", "minecraft:damage_type", cactus), "minecraft:cactus"}} {
				zm.Gear[MainHand] = c.weapon
				p.pause, p.Health = 0, 20
				b.harmed()
				strikes(b.Entities, z, zm, &deed{other: p.ID})
				if got := b.harmed(); !slices.Equal(got, []key.Key{c.want}) {
					t.Errorf("a zombie does %v, want %s", got, c.want)
				}
			}
		})
	}
}

// The distances are those at which the official server takes a hit.
func TestWeaponsHaveTheirRange(t *testing.T) {
	long := compoundOf("max_reach", float32(6), "max_creative_reach", float32(7), "hitbox_margin", float32(0))
	wide := compoundOf("max_reach", float32(6), "max_creative_reach", float32(7), "hitbox_margin", float32(1))
	far := compoundOf("min_reach", float32(3), "max_reach", float32(6), "min_creative_reach", float32(8), "max_creative_reach", float32(9), "hitbox_margin", float32(0))
	both := compoundOf("min_reach", float32(3), "max_reach", float32(6), "min_creative_reach", float32(8), "max_creative_reach", float32(9), "hitbox_margin", float32(1))
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			cow, m := b.put("cow", 0.5, 64, 5)
			m.Still = true
			for _, c := range []struct {
				name     string
				own      float64
				about    *nbt.Compound
				creative bool
				hits     []float64
				misses   []float64
			}{
				{"nothing", 3, nil, false, []float64{1, 5.98}, []float64{6.02}},
				{"nothing", 3, nil, true, []float64{1, 7.9}, []float64{8.1}},
				{"the usual range", 3, compoundOf(), false, []float64{1, 6.28}, []float64{6.32}},
				{"the usual range", 3, compoundOf(), true, []float64{1, 8.28}, []float64{8.32}},
				{"the usual range and long arms", 5, compoundOf("hitbox_margin", float32(0)), false, []float64{5.9}, []float64{6.1}},
				{"a short range", 3, compoundOf("max_reach", float32(1), "hitbox_margin", float32(0)), false, []float64{0.5, 3.9}, []float64{4.1}},
				{"a long range", 3, long, false, []float64{1, 8.9}, []float64{9.1}},
				{"a long range", 3, long, true, []float64{1, 9.9}, []float64{10.1}},
				{"a long and wide range", 3, wide, false, []float64{1, 9.9}, []float64{10.1}},
				{"a long and wide range", 3, wide, true, []float64{1, 10.9}, []float64{11.1}},
				{"a range that begins far away", 3, far, false, []float64{0.05, 5.5}, nil},
				{"a range that begins far away", 3, far, true, []float64{5.5}, []float64{0.05, 4.1}},
				{"a wide range that begins far away", 3, both, true, []float64{4.1, 5.5}, []float64{0.05, 3.9}},
			} {
				b.SetMode(p, map[bool]Mode{false: Survival, true: Creative}[c.creative])
				p.SetBase(b.known.entityReach, c.own)
				st := b.stack("stick", 1)
				if c.about != nil {
					st = b.made("stick", "minecraft:attack_range", c.about)
				}
				b.wield(p, st)
				reach := func(gap float64) bool {
					at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5 + gap + float64(cow.Body.Size.Width)/2}
					cow.Body.Pos, cow.Next.Pos = at, at
					b.level.Ents.(*entity.Index).Moved(cow)
					m.pause, m.Health, p.swung = 0, 10, 100
					return b.Attack(p, cow)
				}
				for _, gap := range c.hits {
					equal(t, fmt.Sprintf("%s (creative %v) hits at %v", c.name, c.creative, gap), reach(gap), true)
				}
				for _, gap := range c.misses {
					equal(t, fmt.Sprintf("%s (creative %v) hits at %v", c.name, c.creative, gap), reach(gap), false)
				}
			}
			b.SetMode(p, Survival)
			p.SetBase(b.known.entityReach, 3)
			b.wield(p, b.made("stick", "minecraft:attack_range", long))
			at := geom.Vec3{X: 0.5, Y: 64, Z: 8}
			cow.Body.Pos, cow.Next.Pos = at, at
			equal(t, "touches what only its weapon reaches", b.Reaches(p, cow), false)
		})
	}
}

func TestMobsHaveTheRangeOfTheirWeapon(t *testing.T) {
	long := compoundOf("max_reach", float32(4), "hitbox_margin", float32(0))
	half := compoundOf("max_reach", float32(4), "mob_factor", float32(0.5), "hitbox_margin", float32(0))
	wide := compoundOf("max_reach", float32(2), "hitbox_margin", float32(1))
	far := compoundOf("min_reach", float32(2), "max_reach", float32(4), "hitbox_margin", float32(0))
	near := compoundOf("min_reach", float32(2), "max_reach", float32(4), "mob_factor", float32(0.5), "hitbox_margin", float32(0))
	short := compoundOf("max_reach", float32(0.3), "hitbox_margin", float32(0))
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			z, m := b.put("zombie", 0.5, 64, 0.5)
			cow, _ := b.put("cow", 0.5, 64, 5)
			x := thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: z, m: m, b: &z.Body}
			for _, c := range []struct {
				name, weapon string
				about        *nbt.Compound
				hits, misses []float64
			}{
				{"nothing", "iron_sword", nil, []float64{0, 0.81}, []float64{0.84}},
				{"a spear", "iron_spear", nil, []float64{0, 0.81}, []float64{0.84}},
				{"a long range", "iron_sword", long, []float64{0, 2, 3.95}, []float64{4.05}},
				{"half a long range", "iron_sword", half, []float64{1.95}, []float64{2.05}},
				{"a wide range", "iron_sword", wide, []float64{1.95}, []float64{2.05, 2.95}},
				{"a range that begins far away", "iron_sword", far, []float64{2.05}, []float64{0.5, 1.95}},
				{"half a range that begins far away", "iron_sword", near, []float64{1.05}, []float64{0.95}},
				{"a short range", "iron_sword", short, []float64{0.25}, []float64{0.35}},
			} {
				m.Gear[MainHand] = b.stack(c.weapon, 1)
				if c.about != nil {
					m.Gear[MainHand] = b.made("iron_sword", "minecraft:attack_range", c.about)
				}
				at := func(gap float64) bool {
					cow.Body.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 0.5 + gap + float64(z.Body.Size.Width+cow.Body.Size.Width)/2}
					return x.reaches(cow)
				}
				for _, gap := range c.hits {
					equal(t, fmt.Sprintf("%s hits at %v", c.name, gap), at(gap), true)
				}
				for _, gap := range c.misses {
					equal(t, fmt.Sprintf("%s hits at %v", c.name, gap), at(gap), false)
				}
			}
		})
	}
}

// Who moves faster than it walks does not sweep. That counts for a hit in the same tick and in the next one.
func TestNoSweepOnTheRun(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.Look(p.Entity, geom.Rot{Yaw: 180})
	e, m := b.put("cow", 0.5, 64, 0.5)
	_, n := b.put("cow", 1.6, 64, 0.5)
	m.Still, n.Still = true, true
	b.hold(p, "iron_sword", 1)
	for _, c := range []struct {
		name  string
		speed float64
		moves []geom.Vec3
		ticks int
		want  bool
	}{
		{"stands", 0.1, nil, 0, true},
		{"walks", 0.1, []geom.Vec3{{X: 0.2495}}, 0, true},
		{"runs", 0.1, []geom.Vec3{{X: 0.2505}}, 0, false},
		{"runs, one tick later", 0.1, []geom.Vec3{{X: 0.4}}, 1, false},
		{"runs, two ticks later", 0.1, []geom.Vec3{{X: 0.4}}, 2, true},
		{"runs with two messages", 0.1, []geom.Vec3{{X: 0.2}, {X: 0.2}}, 0, true},
		{"runs and turns", 0.1, []geom.Vec3{{X: 0.4}, {}}, 0, true},
		{"climbs a slab", 0.1, []geom.Vec3{{X: 0.24, Y: 0.5}}, 0, true},
		{"walks fast", 0.2, []geom.Vec3{{X: 0.499}}, 0, true},
		{"runs fast", 0.2, []geom.Vec3{{X: 0.501}}, 0, false},
	} {
		at := geom.Vec3{X: 0.5, Y: 64, Z: 2.5}
		edit(p.Entity, func(b *entity.Body) { b.Pos = at })
		b.pass(3)
		p.SetBase(b.known.speed, c.speed)
		for _, d := range c.moves {
			at = plus(at, d)
			b.Walk(p, at, true)
		}
		b.pass(c.ticks)
		m.pause, n.pause, m.Health, n.Health, p.swung, p.Fallen = 0, 0, 10, 10, 100, 0
		p.Body.OnGround = true
		equal(t, c.name+": hits", b.Attack(p, e), true)
		equal(t, c.name+": sweeps", n.Health < 10, c.want)
	}
}

// Since 26.3 items say who does not notice their wearer. The distances are those of the official server for zombies that see ten blocks far.
func TestDisguises(t *testing.T) {
	zombies := func(share float32) *nbt.Compound {
		return compoundOf("targeting_entity_types", "minecraft:zombie", "visibility", share)
	}
	tagged := compoundOf("targeting_entity_types", "#minecraft:zombies", "visibility", float32(0.5))
	listed := compoundOf("targeting_entity_types", nbt.NewList(nbt.String, "minecraft:cow", "minecraft:zombie"), "visibility", float32(0.5))
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			if b.data.ID(components, "minecraft:mob_visibility") == registry.None {
				t.Skip("the items of the version do not hide anybody")
			}
			hides := func(name string, c *nbt.Compound) item.Stack { return b.made(name, "minecraft:mob_visibility", c) }
			chest := hides("iron_chestplate", zombies(0.5))
			for _, c := range []struct {
				name, kind string
				gear       map[uint8]item.Stack
				want       float64
			}{
				{"nothing", "zombie", nil, 10},
				{"its head", "zombie", map[uint8]item.Stack{Head: b.stack("zombie_head", 1)}, 5},
				{"the head of another", "zombie", map[uint8]item.Stack{Head: b.stack("skeleton_skull", 1)}, 10},
				{"its head", "skeleton", map[uint8]item.Stack{Head: b.stack("skeleton_skull", 1)}, 5},
				{"its head", "creeper", map[uint8]item.Stack{Head: b.stack("creeper_head", 1)}, 5},
				{"its head", "piglin", map[uint8]item.Stack{Head: b.stack("piglin_head", 1)}, 5},
				{"a head", "husk", map[uint8]item.Stack{Head: b.stack("zombie_head", 1)}, 10},
				{"its head in a hand", "zombie", map[uint8]item.Stack{OffHand: b.stack("zombie_head", 1)}, 10},
				{"a chestplate", "zombie", map[uint8]item.Stack{Chest: chest}, 5},
				{"a chestplate on the head", "zombie", map[uint8]item.Stack{Head: chest}, 10},
				{"a chestplate and its head", "zombie", map[uint8]item.Stack{Chest: chest, Head: b.stack("zombie_head", 1)}, 2.5},
				{"nothing to see", "zombie", map[uint8]item.Stack{Head: hides("iron_helmet", zombies(0))}, 2},
				{"what is seen well", "zombie", map[uint8]item.Stack{Head: hides("iron_helmet", zombies(3))}, 30},
				{"a tag", "zombie", map[uint8]item.Stack{Head: hides("iron_helmet", tagged)}, 5},
				{"a tag", "husk", map[uint8]item.Stack{Head: hides("iron_helmet", tagged)}, 5},
				{"a list", "zombie", map[uint8]item.Stack{Head: hides("iron_helmet", listed)}, 5},
			} {
				e, m := b.put(c.kind, 0.5, 64, 8.5)
				p.Gear = [gearSlots]item.Stack{}
				for slot, st := range c.gear {
					p.Gear[slot] = st
				}
				x := thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}
				near(t, fmt.Sprintf("a %s sees one with %s", c.kind, c.name), max(10*x.visible(p), leastSight), c.want)
				b.exit(e, entity.Discarded)
			}
		})
	}
}

// Sculk does not hear the use of a spear, and of no other item that says so.
func TestQuietItems(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			ground := &listeningGround{}
			b.SetFeeling(ground)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.pass(2)
			quiet := compoundOf("interact_vibrations", int8(0))
			for _, c := range []struct {
				name string
				st   item.Stack
				want []noise.Event
			}{
				{"spyglass", b.stack("spyglass", 1), []noise.Event{noise.UseStart, noise.UseFinish}},
				{"quiet spyglass", b.made("spyglass", "minecraft:use_effects", quiet), nil},
				{"spear", b.stack("iron_spear", 1), nil},
				{"spear that is heard", b.made("iron_spear", "minecraft:use_effects", compoundOf()), []noise.Event{noise.UseStart, noise.UseFinish}},
				{"quiet meal", b.made("golden_apple", "minecraft:use_effects", quiet), []noise.Event{noise.Eat}},
			} {
				b.wield(p, c.st)
				ground.heard = nil
				equal(t, c.name+" is used", b.UseItem(p, false), true)
				b.pass(33)
				if c.want == nil || c.want[0] != noise.Eat {
					b.Release(p)
				}
				if !slices.Equal(ground.heard, c.want) {
					t.Errorf("%s makes the noises %v, want %v", c.name, ground.heard, c.want)
				}
			}
		})
	}
}

// An item with a value above 1 makes nobody noticed from beyond the sight of a being, as on the official server.
func TestNobodyIsSeenBeyondSight(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			if b.data.ID(components, "minecraft:mob_visibility") == registry.None {
				t.Skip("the items of the version do not show anybody")
			}
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			about := compoundOf("targeting_entity_types", "minecraft:zombie", "visibility", float32(3))
			p.Inventory.Set(inventorySlots[Head], b.made("iron_helmet", "minecraft:mob_visibility", about))
			b.pass(2)
			z, m := b.put("zombie", 0.5, 64, 30.5)
			m.SetBase(b.known.followRange, 15)
			for far, want := range map[float64]bool{30: false, 16: false, 14: true} {
				seen := false
				m.mind.target = 0
				for range 200 {
					edit(z, func(b *entity.Body) { b.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 0.5 + far} })
					b.pass(1)
					seen = seen || m.mind.target == p.ID
				}
				equal(t, fmt.Sprintf("a zombie notices a striking helmet %v blocks away", far), seen, want)
			}
		})
	}
}

// A weapon that has to be ready does nothing before that, up to five ticks of which the client may be ahead.
func TestSomeWeaponsHaveToBeReady(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			cow, m := b.put("cow", 0.5, 64, 2.5)
			m.Still = true
			for _, c := range []struct {
				speed, least float64
				from         int32
			}{{0.5, 0.5, 15}, {0.5, 1, 35}, {1, 1, 15}, {4, 1, 0}} {
				b.wield(p, b.made("stick", "minecraft:minimum_attack_charge", float32(c.least)))
				p.SetBase(b.known.attackSpeed, c.speed)
				for _, ticks := range []int32{0, c.from - 1, c.from, c.from + 10} {
					if ticks < 0 {
						continue
					}
					m.pause, m.Health, p.swung = 0, 10, ticks
					equal(t, fmt.Sprintf("hits %d ticks after the last hit at %v hits per second", ticks, c.speed), b.Attack(p, cow), ticks >= c.from)
					if ticks < c.from {
						equal(t, "health after a hit that comes too early", m.Health, float32(10))
						equal(t, "ticks since the last hit", p.SinceSwing(), ticks)
					}
				}
			}
		})
	}
}

// Mobs that hide are noticed late, too. The distances are those of the official server for zombies that see 20 blocks far.
func TestHiddenVillagers(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			v, l := b.put("villager", 0.5, 64, 0.5)
			l.Still = true
			z, m := b.put("zombie", 0.5, 64, 8.5)
			m.SetBase(b.known.followRange, 20)
			notices := func(far float64) (seen bool) {
				m.mind.target = 0
				for range 150 {
					at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5 + far}
					edit(z, func(b *entity.Body) { b.Pos = at })
					b.pass(1)
					seen = seen || m.mind.target == v.ID
				}
				return seen
			}
			equal(t, "a villager 19 blocks away", notices(19), true)
			equal(t, "a villager 21 blocks away", notices(21), false)
			if b.data.ID(components, "minecraft:mob_visibility") != registry.None {
				l.Gear[Head] = b.stack("zombie_head", 1)
				equal(t, "a villager with a head 11 blocks away", notices(11), false)
				equal(t, "a villager with a head 9 blocks away", notices(9), true)
				l.Gear[Head] = item.Stack{}
			}
			v.SetFlag(b.known.flags, flagInvisible, true)
			equal(t, "an invisible villager 3 blocks away", notices(3), false)
			equal(t, "an invisible villager next to it", notices(1.5), true)
		})
	}
}

// The same goes for the stab of a spear, of which the official server takes one 35 ticks after the last when 40 are due.
func TestStabsHaveToBeReady(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			_, m := b.put("cow", 0.5, 64, 3.7)
			m.Still = true
			b.wield(p, b.stack("iron_spear", 1))
			p.SetBase(b.known.attackSpeed, p.Base(b.known.attackSpeed)+0.5-p.Value(b.known.attackSpeed))
			near(t, "ticks between two stabs", b.SwingPause(p), 40)
			b.Look(p.Entity, geom.Rot{Pitch: 8})
			for ticks, hits := range map[int32]bool{34: false, 35: true, 40: true} {
				m.pause, m.Health, p.swung = 0, 10, ticks
				equal(t, fmt.Sprintf("stabs after %d ticks", ticks), b.Stab(p), hits)
				equal(t, fmt.Sprintf("hurts after %d ticks", ticks), m.Health < 10, hits)
			}
		})
	}
}

// A spin hurts with the trident, however far the weapon in the main hand reaches and whether or not that one is ready.
func TestSpinsDoNotAskTheMainHand(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			cow, m := b.put("cow", 0.5, 64, 1.1)
			m.Still = true
			for _, c := range []struct {
				name string
				st   item.Stack
			}{
				{"a stick", b.stack("stick", 1)},
				{"an iron spear", b.stack("iron_spear", 1)},
				{"a weapon for far away", b.made("stick", "minecraft:attack_range", compoundOf("min_reach", float32(4), "max_reach", float32(6)))},
				{"a weapon that has to be ready", b.made("iron_sword", "minecraft:minimum_attack_charge", float32(1))},
			} {
				b.wield(p, c.st)
				edit(cow, func(b *entity.Body) { b.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 1.1} })
				m.pause, m.Health, p.swung = 0, 10, 2
				p.spin = twirl{left: spinLasts, with: b.stack("trident", 1), hurts: spinHurts}
				p.SetFlag(b.known.living, spinsFlag, true)
				b.pass(1)
				if m.Health >= 10 {
					t.Errorf("a spin with %s in the main hand does not hurt", c.name)
				}
				equal(t, "ticks left of a spin with "+c.name, p.spin.left, 0)
			}
		})
	}
}

// wearer hears which item wears off.
type wearer struct {
	Quiet
	worn []item.Stack
}

func (x *wearer) Wearing(_ *Player, st item.Stack, _ uint8, _, points int32) int32 {
	x.worn = append(x.worn, st)
	return points
}

// TestSpinsOfPlugins has spins with a time, a strength and an item of their own, which the player need not hold.
func TestSpinsOfPlugins(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	heard := &wearer{}
	b.env.Listener = heard
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, m := b.put("cow", 0.5, 64, 4.5)
	m.Still = true
	sharp := b.spelled("iron_sword", "sharpness", 5)
	b.wield(p, sharp)
	spins := func() bool { return p.Flag(b.known.living, spinsFlag) && p.Body.Pose == b.known.spinning }
	b.Spin(p, 4, 3, item.Stack{})
	b.pass(3)
	equal(t, "spins", spins(), true)
	b.pass(1)
	equal(t, "is over", [2]any{p.Flag(b.known.living, spinsFlag), p.Body.Pose}, [2]any{false, b.known.standing})
	for _, c := range []struct {
		name  string
		held  item.Stack
		with  item.Stack
		alone bool // somebody has taken the sign of the spin away
		want  float32
		worn  []item.Stack
	}{
		{"with nothing", sharp, item.Stack{}, false, 7, nil},
		{"with a stick", sharp, b.stack("stick", 1), false, 7, nil},
		{"with a sword that nobody holds", b.stack("stick", 1), sharp, false, 4, []item.Stack{sharp}},
		{"with the bare hand", item.Stack{}, sharp, true, 9, nil},
	} {
		b.wield(p, c.held)
		b.pass(20)
		edit(cow, func(b *entity.Body) { b.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 1.1} })
		m.pause, m.Health, heard.worn = 0, 10, nil
		b.Spin(p, 4, 3, c.with)
		p.SetFlag(b.known.living, spinsFlag, !c.alone)
		b.pass(1)
		equal(t, c.name, m.Health, c.want)
		if !slices.Equal(heard.worn, c.worn) {
			t.Errorf("%s: %v wear off", c.name, heard.worn)
		}
		edit(cow, func(b *entity.Body) { b.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 9.5} })
		b.pass(5)
	}

	p.SetFlag(b.known.living, spinsFlag, true)
	b.pass(1)
	equal(t, "the sign alone is enough for the pose", p.Body.Pose, b.known.spinning)
	cart, _ := b.put("minecart", 0.5, 64, 0.5)
	b.Ride(p.Entity, cart)
	b.pass(1)
	equal(t, "pose of a rider", p.Body.Pose, b.known.standing)
}
