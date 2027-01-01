package entities

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (b *lab) potion(name, kind string) item.Stack {
	return b.env.Items.With(b.stack(name, 1), b.data.ID(components, "minecraft:potion_contents"), nbt.NewCompound().Put("potion", "minecraft:"+kind))
}

func TestEating(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "bread", 2)
	equal(t, "eats with a full stomach", b.UseItem(p, false), false)
	p.Food.Level, p.Food.Saturation = 10, 0
	equal(t, "eats", b.UseItem(p, false), true)
	b.pass(1)
	equal(t, "others see it", p.Flag(b.known.living, usesItem), true)
	b.pass(30)
	equal(t, "food before the end", p.Food.Level, 10)
	b.pass(1)
	equal(t, "food", p.Food, Food{Level: 15, Saturation: 6})
	equal(t, "bread", p.Inventory.Get(p.Held).Count, 1)
	equal(t, "bits of its hands afterwards", p.Meta[b.known.living], any(int8(0)))
	if m, _ := last[*out.EntityStatus](c.got); m.Code.Number != 9 {
		t.Errorf("the client hears of %+v", m)
	}
	b.UseItem(p, false)
	b.pass(10)
	b.Release(p)
	b.pass(40)
	equal(t, "food after an interrupted meal", p.Food.Level, 15)
	b.UseItem(p, false)
	b.Select(p, 3)
	b.pass(40)
	equal(t, "food after another item was selected", p.Food.Level, 15)

	b.hold(p, "golden_apple", 1)
	p.Food.Level = 20
	equal(t, "eats a golden apple", b.UseItem(p, false), true)
	b.pass(33)
	equal(t, "regeneration", p.Effect(b.effect("regeneration")), 2)
}

func TestSoundsOfMealsOfPlayers(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		alone := b.data.Version.Data > version263 // only others are told of the end of a meal
		for _, x := range []struct {
			item, sound string
			food, drink bool
		}{{"golden_apple", "entity.generic.eat", true, false}, {"honey_bottle", "item.honey_bottle.drink", true, true}, {"milk_bucket", "entity.generic.drink", false, true}} {
			loud, bites := 0, 0
			for range 10 {
				b.hold(p, x.item, 1)
				b.UseItem(p, false)
				b.quiet()
				for p.using.what == consumes && p.using.ticks < p.using.lasts-1 {
					b.pass(1)
				}
				for _, m := range b.soundsOf(x.sound) {
					if bites++; m.Volume == 1 {
						loud++
					}
					if m.Volume != 1 && m.Volume != 0.5 || m.Source != sourcePlayers || x.drink && (m.Pitch < 0.9 || m.Pitch > 1) {
						t.Errorf("a bite of %s: %+v", x.item, m)
					}
				}
				b.quiet()
				b.pass(1)
				ends, burps := b.soundsOf(x.sound)[1:], b.soundsOf("entity.player.burp") // after the last bite
				if !x.food {
					equal(t, "sounds after "+x.item, len(ends)+len(burps), 0)
					continue
				}
				if len(ends) != 1 || len(burps) != 1 {
					t.Fatalf("%d sounds at the end of %s, and %d burps", len(ends), x.item, len(burps))
				}
				equal(t, "volume at the end", ends[0].Volume, 1)
				equal(t, "source at the end", ends[0].Source, map[bool]uint8{true: sourcePlayers, false: sourceNeutral}[alone])
				equal(t, "who eats hears nothing", b.audience.except == p.Entity, alone)
			}
			equal(t, "loud bites of "+x.item, loud > 0 && loud < bites, !x.drink)
		}
	})
}

func TestDrinking(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(p.Held, b.potion("potion", "swiftness"))
	equal(t, "drinks", b.UseItem(p, false), true)
	b.pass(32)
	equal(t, "effects", p.Effects()[0].ID, b.effect("speed"))
	equal(t, "bottle", p.Inventory.Get(p.Held), b.stack("glass_bottle", 1))
	b.hold(p, "milk_bucket", 1)
	b.UseItem(p, false)
	b.pass(32)
	equal(t, "effects after milk", len(p.Effects()), 0)
	equal(t, "bucket", p.Inventory.Get(p.Held), b.stack("bucket", 1))
	b.SetHealth(p.Entity, 5)
	p.Food.Level = 10
	p.Inventory.Set(p.Held, b.potion("potion", "strong_healing"))
	b.UseItem(p, false)
	b.pass(32)
	equal(t, "health", p.Health, 13)
	b.hold(p, "chorus_fruit", 2)
	from := p.Body.Pos
	b.UseItem(p, false)
	b.pass(32)
	if p.Body.Pos == from {
		t.Error("a chorus fruit does not take anybody away")
	}
	equal(t, "another one at once", b.UseItem(p, false), false)
	b.pass(20)
	equal(t, "another one later", b.UseItem(p, false), true)
}

func TestCrossbows(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "crossbow", 1)
	equal(t, "loads without an arrow", b.UseItem(p, false), false)
	p.Inventory.Set(5, b.stack("arrow", 2))
	equal(t, "loads", b.UseItem(p, false), true)
	b.pass(20)
	b.Release(p)
	equal(t, "loaded too early", b.loaded(p.Inventory.Get(p.Held)), false)
	b.audience.near = nil
	b.UseItem(p, false)
	b.pass(26)
	var heard []string
	for _, m := range b.audience.near {
		if m, ok := m.(*out.Sound); ok {
			heard = append(heard, string(b.data.Reg["minecraft:sound_event"].Key(m.ID)))
		}
	}
	equal(t, "sounds", strings.Join(heard, " "), "minecraft:item.crossbow.loading_start minecraft:item.crossbow.loading_middle minecraft:item.crossbow.loading_end")
	b.Release(p)
	equal(t, "loaded", b.loaded(p.Inventory.Get(p.Held)), true)
	equal(t, "arrows", p.Inventory.Get(5).Count, 1)
	equal(t, "shoots", b.UseItem(p, false), true)
	equal(t, "flying", len(b.of("arrow")), 1)
	equal(t, "loaded after the shot", b.loaded(p.Inventory.Get(p.Held)), false)
	equal(t, "uses", b.used(), 1)
}

func TestOverfullCrossbows(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "crossbow", 1)
	list := nbt.NewList(nbt.CompoundKind)
	for range 1000 {
		list.Append(b.env.Items.Encode(b.stack("arrow", 1)))
	}
	p.Inventory.Set(p.Held, b.withPart(p.Inventory.Get(p.Held), loadedPart, list))
	b.UseItem(p, false)
	equal(t, "arrows", len(b.of("arrow")), mostLoaded)
}

func TestShields(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	b.Look(p.Entity, geom.Rot{}) // to the south
	front, _ := b.put("zombie", 0.5, 64, 2)
	behind, _ := b.put("zombie", 0.5, 64, -1)
	hit := func(by *entity.Entity) float32 {
		p.pause = 0
		was := p.Health
		b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: by}, 4)
		return was - p.Health
	}
	equal(t, "raises its shield", b.UseItem(p, true), true)
	equal(t, "damage before the shield is up", hit(front) > 0, true)
	b.LivingStill(front, behind)
	b.pass(6)
	b.used()
	equal(t, "damage from the front", hit(front), 0)
	equal(t, "wear", b.used(), 5)
	equal(t, "speed of who hits a shield", [2]float64{front.Body.Vel.X, front.Body.Vel.Z}, [2]float64{})
	b.quiet()
	hit(front)
	for range 3 {
		b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: front}, 4)
	}
	equal(t, "wear of four hits in a tick", b.used(), 20)
	equal(t, "sounds of four hits in a tick", count[*out.Sound](b.audience.near), 1)
	equal(t, "damage from behind", hit(behind) > 0, true)
	p.pause = 0
	equal(t, "damage without a place", b.Hurt(p.Entity, b.Damage("minecraft:magic"), 1), true)
	z := front.Logic.(*Mob)
	z.Gear[MainHand] = b.stack("iron_axe", 1)
	hit(front)
	equal(t, "shield after an axe", b.UseItem(p, true), false)
	if m, _ := last[*out.Cooldown](c.got); m == nil || m.Group != "minecraft:shield" || m.Ticks != 100 {
		t.Errorf("the client hears of %+v", m)
	}
	b.pass(101)
	equal(t, "shield after a while", b.UseItem(p, true), true)
	b.StopUsing(p)
	equal(t, "bits of its hands afterwards", p.Meta[b.known.living], any(int8(0)))
}

// Plugins and commands let swords block as they did long ago.
func TestAnythingBlocks(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.Look(p.Entity, geom.Rot{}) // to the south
	front, _ := b.put("zombie", 0.5, 64, 2)
	behind, _ := b.put("zombie", 0.5, 64, -1)
	b.LivingStill(front, behind)
	compound := func(pairs ...any) *nbt.Compound {
		c := nbt.NewCompound()
		for i := 0; i < len(pairs); i += 2 {
			c.Put(pairs[i].(string), pairs[i+1])
		}
		return c
	}
	block := func(about *nbt.Compound) {
		b.StopUsing(p)
		st := b.stack("iron_sword", 1)
		st.Patch = &item.Patch{Set: []item.Value{{Type: b.data.ID(components, "minecraft:blocks_attacks"), Data: about}}}
		p.Inventory.Set(p.slot(false), st)
		equal(t, "raises its sword", b.UseItem(p, false), true)
		b.used()
	}
	hit := func(by *entity.Entity, kind key.Key) float32 {
		p.pause, p.Health = 0, 20
		b.Hurt(p.Entity, Source{Type: b.Damage(kind).Type, By: by}, 4)
		return 20 - p.Health
	}
	block(compound())
	equal(t, "damage of a plain block at once", hit(front, mobAttack), 0)
	equal(t, "wear of a plain block", b.used(), 4)
	equal(t, "damage from behind", hit(behind, mobAttack), 4)

	c.got = nil
	block(compound(
		"damage_reductions", nbt.NewList(nbt.CompoundKind,
			compound("horizontal_blocking_angle", float32(180), "base", float32(1), "factor", float32(0.25)),
			compound("type", "minecraft:magic", "horizontal_blocking_angle", float32(180), "base", float32(0), "factor", float32(1))),
		"item_damage", compound("threshold", float32(4), "base", float32(7), "factor", float32(0)),
		"bypassed_by", "minecraft:in_fire", "block_sound", "minecraft:item.shield.block", "disable_cooldown_scale", float32(0.5)))
	equal(t, "damage of half a block", hit(behind, mobAttack), 2)
	equal(t, "wear of half a block", b.used(), 7)
	equal(t, "damage of magic", hit(nil, "minecraft:magic"), 0)
	equal(t, "damage of fire", hit(nil, "minecraft:in_fire"), 4)
	front.Logic.(*Mob).Gear[MainHand] = b.stack("iron_axe", 1)
	hit(front, mobAttack)
	equal(t, "blocks after an axe", p.Blocking(), false)
	if m, _ := last[*out.Cooldown](c.got); m == nil || m.Ticks != 50 {
		t.Errorf("the client hears of %+v", m)
	}
}

// LivingStill takes the will of mobs away.
func (b *lab) LivingStill(list ...*entity.Entity) {
	for _, e := range list {
		e.Logic.(*Mob).Still = true
	}
}

func TestTotems(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(inventorySlots[OffHand], b.stack("totem_of_undying", 1))
	b.pass(1)
	b.Hurt(p.Entity, b.Damage("minecraft:magic"), 100)
	equal(t, "health", p.Health, 1)
	equal(t, "absorption", p.Absorption, 8)
	equal(t, "totem", p.Inventory.Get(inventorySlots[OffHand]), item.Stack{})
	if m, _ := last[*out.EntityStatus](c.got); m.Code.Number != 35 {
		t.Errorf("shown as %+v", m)
	}
	p.Inventory.Set(inventorySlots[OffHand], b.stack("totem_of_undying", 1))
	b.pass(1)
	b.Kill(p.Entity)
	equal(t, "dies of /kill", p.Dead(), true)
}

// decider lives and dies as a plugin wants.
type decider struct {
	Quiet
	hands []uint8
	lives bool
}

func (d *decider) Reviving(_ *entity.Entity, hand uint8) bool {
	d.hands = append(d.hands, hand)
	return d.lives
}

func TestListenersDecideAboutTotems(t *testing.T) {
	b := newMeadow(t, nil)
	d := &decider{}
	b.env.Listener = d
	totem := b.stack("totem_of_undying", 1)
	kill := func(name string, held item.Stack) *Player {
		p, _ := b.join(name, 0.5, 64, 0.5)
		p.Inventory.Set(inventorySlots[OffHand], held)
		b.pass(1)
		b.Hurt(p.Entity, b.Damage("minecraft:magic"), 100)
		return p
	}
	p := kill("Anna", totem)
	equal(t, "dies in spite of a totem", p.Dead(), true)
	d.lives = true
	p = kill("Bert", totem)
	equal(t, "lives", p.Dead(), false)
	equal(t, "used totem", p.Inventory.Get(inventorySlots[OffHand]), item.Stack{})
	p = kill("Carl", item.Stack{})
	equal(t, "lives without a totem", p.Health, 1)
	equal(t, "absorption without a totem", p.Absorption, 8)
	equal(t, "hands", slices.Equal(d.hands, []uint8{OffHand, OffHand, NoTotem}), true)
}

func TestArmorIsPutOn(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "leather_boots", 1)
	b.pass(1)
	b.audience.near = nil
	equal(t, "puts boots on", b.UseItem(p, false), true)
	b.pass(1)
	if m, ok := last[*out.Sound](b.audience.near); !ok || m.ID != b.data.ID("minecraft:sound_event", "minecraft:item.armor.equip_generic") {
		t.Errorf("boots sound like %+v", m)
	}
	b.audience.near = nil
	p.Inventory.Set(inventorySlots[Chest], b.stack("leather_boots", 1))
	if b.pass(1); count[*out.Sound](b.audience.near) != 0 {
		t.Error("boots on the chest can be heard")
	}
	p.Inventory.Set(inventorySlots[Chest], item.Stack{})
	equal(t, "boots", p.Inventory.Get(inventorySlots[Feet]), b.stack("leather_boots", 1))
	equal(t, "hand", p.Inventory.Get(p.Held), item.Stack{})
	b.hold(p, "iron_boots", 1)
	b.UseItem(p, false)
	equal(t, "changed boots", p.Inventory.Get(p.Held), b.stack("leather_boots", 1))
	b.hold(p, "stone", 1)
	equal(t, "wears a stone", b.UseItem(p, false), false)
}

func TestSplashPotions(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	_, far := b.put("cow", 3.5, 64, 0.5)
	zombie, z := b.put("zombie", 0.5, 64, 2)
	b.LivingStill(zombie)
	z.Health = 10
	b.data.LevelEvents = map[string]registry.LevelEvent{"PARTICLES_INSTANT_POTION_SPLASH": {Number: 2007}, "SOUND_INSTANT_POTION_SPLASH": {Number: 1054}}
	b.data.Tags[entityTypes] = map[key.Key][]registry.ID{"minecraft:inverted_healing_and_harm": {zombie.Type}}
	p.Inventory.Set(p.Held, b.potion("splash_potion", "strong_healing"))
	b.SetHealth(p.Entity, 5)
	far.Health = 1
	b.Look(p.Entity, geom.Rot{Pitch: 90})
	equal(t, "throws", b.UseItem(p, false), true)
	b.until("it breaks", 40, func() bool { return len(b.of("splash_potion")) == 0 })
	if p.Health < 11 || p.Health > 13 || far.Health < 2 || far.Health > 5 {
		t.Errorf("heals to %v and %v", p.Health, far.Health)
	}
	if !z.Dead() && z.Health > 4 {
		t.Errorf("a zombie has %v left", z.Health)
	}
	if m, ok := last[*out.WorldEvent](b.audience.near); !ok || m.Code.Number != 1054 || count[*out.WorldEvent](b.audience.near) != 2 {
		t.Errorf("shown as %+v", m)
	}
	for _, m := range c.got {
		if m, ok := m.(*out.Hurt); ok && m.Type == b.Damage(thrown).Type {
			t.Error("the bottle hurts")
		}
	}
}

func TestCloudsLinger(t *testing.T) {
	b := newMeadow(t, nil)
	anna, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Look(anna.Entity, geom.Rot{Pitch: 90})
	anna.Inventory.Set(anna.Held, b.potion("lingering_potion", "swiftness"))
	equal(t, "throws", b.UseItem(anna, false), true)
	b.until("a cloud", 40, func() bool { return len(b.of("area_effect_cloud")) == 1 })
	b.pass(9)
	equal(t, "effects of a fresh cloud", len(anna.Effects()), 0)
	b.pass(6)
	if list := anna.Effects(); len(list) != 1 || list[0].ID != b.effect("speed") || list[0].Ticks < 890 || list[0].Ticks > 900 {
		t.Errorf("the cloud gives %+v", list)
	}
	e := b.of("area_effect_cloud")[0]
	if c := e.Logic.(*Cloud); c.Radius > 2.5 || c.Radius < 2.45 || e.Body.Size.Width != float32(2*c.Radius) {
		t.Errorf("it shrinks to %v, %v wide", c.Radius, e.Body.Size.Width)
	}

	b.ClearEffects(anna.Entity, ByUnknown)
	saved := b.SaveChunk(b.level, entity.ChunkAt(e.Body.Pos))
	b.UnloadChunk(b.level, entity.ChunkAt(e.Body.Pos))
	equal(t, "clouds in a chunk that is gone", len(b.of("area_effect_cloud")), 0)
	for _, c := range saved {
		if again, err := b.Load(c); err != nil || b.Enter(again, b.level) != nil {
			t.Fatal("the cloud does not come back", err)
		}
	}
	b.pass(6)
	equal(t, "effects of a loaded cloud", anna.Effect(b.effect("speed")), 1)
	b.Teleport(anna.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}}, "PLUGIN")
	b.until("it is gone", 600, func() bool { return len(b.of("area_effect_cloud")) == 0 })
}

func TestDippedArrows(t *testing.T) {
	b := newMeadow(t, nil)
	cow, m := b.put("cow", 4.5, 64, 0.5)
	b.LivingStill(cow)
	b.Shoot(b.level, Shot{Kind: b.known.arrow, Item: b.potion("tipped_arrow", "swiftness"), At: geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
	b.pass(5)
	if list := m.Effects(); len(list) != 1 || list[0].Ticks < 440 || list[0].Ticks > 450 {
		t.Errorf("the arrow gives %+v", list)
	}
}

func TestTridentsFlyAndReturn(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, m := b.put("cow", 0.5, 64, 6.5)
	b.LivingStill(cow)
	b.hold(p, "trident", 1)
	b.Look(p.Entity, geom.Rot{Pitch: 5})
	b.UseItem(p, false)
	b.pass(11)
	b.Release(p)
	equal(t, "hand", p.Inventory.Get(p.Held), item.Stack{})
	b.until("it hits", 40, func() bool { return m.Health < 10 })
	near(t, "damage", float64(10-m.Health), 8)
	x := b.of("trident")[0].Logic.(*Projectile)
	x.loyalty = 3
	b.until("it comes back", 200, func() bool { return p.Inventory.Get(p.Held).Count == 1 })
}

func TestUsingDoesNotAllocate(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	b.UseItem(p, true)
	if n := testing.AllocsPerRun(100, func() { b.tickUsing(p) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// The ticks were counted on the official server: a cloud counts the one in which it appears.
func TestCloudsCountTheirTicks(t *testing.T) {
	b := newMeadow(t, nil)
	anna, _ := b.join("Anna", 0.5, 64, 0.5)
	e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:area_effect_cloud").Put("Pos", nbt.NewList(nbt.Double, 0.5, 64.0, 0.5)).
		Put("potion_contents", nbt.NewCompound().Put("custom_effects", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:speed").Put("duration", int32(100))))).
		Put("Radius", float32(3)).Put("RadiusPerTick", float32(0.01)).Put("WaitTime", int32(20)).Put("Duration", int32(200)).Put("ReapplicationDelay", int32(1000)))
	if err != nil {
		t.Fatal(err)
	}
	waits, wide := b.Types.Of(e.Type, "AreaEffectCloud", "DATA_WAITING"), b.Types.Of(e.Type, "AreaEffectCloud", "DATA_RADIUS")
	b.Enter(e, b.level)
	equal(t, "told at first of the wait", e.Meta[waits], nil)
	equal(t, "told at first of the usual radius", e.Meta[wide], nil)
	first, gone := 0, 0
	for tick := 1; tick < 260 && gone == 0; tick++ {
		b.pass(1)
		if tick == 2 {
			equal(t, "told of the wait", e.Meta[waits], any(true))
		}
		if first == 0 && len(anna.Effects()) > 0 {
			first = tick
		}
		if !alive(e) {
			gone = tick
		}
	}
	equal(t, "first effect", first, 20)
	equal(t, "its end", gone, 220)
}

func TestTheBreathIsHeard(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		dragon := b.Spawn(b.level, b.Types.ID("minecraft:ender_dragon"), geom.Vec3{Y: 90}, Summoned)
		cloud, err := b.Load(nbt.NewCompound().Put("id", "minecraft:area_effect_cloud").Put("Pos", nbt.NewList(nbt.Double, 0.5, 64.0, 0.5)).Put("Owner", uuidInts(dragon.UUID)))
		if err != nil {
			t.Fatal(err)
		}
		b.Enter(cloud, b.level)
		b.hold(p, "glass_bottle", 1)
		b.audience.near = nil
		equal(t, "fills", b.UseItem(p, false), true)
		m, ok := last[*out.Sound](b.audience.near)
		if !ok || m.Name != "minecraft:item.bottle.fill_dragonbreath" || m.Source != sourceNeutral {
			t.Errorf("heard %+v", m)
		}
	})
}

// Who has no will of its own keeps the speed that others gave it.
func TestSpeedWithoutAWill(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0.5, 70, 0.5)
	b.LivingStill(cow)
	v, start := geom.Vec3{X: 1, Y: 0.5}, cow.Body.Pos
	cow.Body.Vel, cow.Next.Vel = v, v
	b.pass(10)
	equal(t, "speed", cow.Body.Vel, v)
	equal(t, "place", cow.Body.Pos, start)
}
