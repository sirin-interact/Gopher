package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

func TestPausesEndWithALife(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "ender_pearl", 5)
	p.Age = 1_000_000
	b.SetCooldown(p, "minecraft:ender_pearl", 20)
	b.Kill(p.Entity)
	b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	b.hold(p, "ender_pearl", 5)
	equal(t, "throws in the next life", b.UseItem(p, false), true)
}

func TestClientsHearThatPausesAreOver(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	told := func() (list []out.Cooldown) {
		for _, m := range c.got {
			if x, ok := m.(*out.Cooldown); ok {
				list = append(list, *x)
			}
		}
		c.got = nil
		return list
	}
	same := func(about string, want ...out.Cooldown) {
		t.Helper()
		if got := told(); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", about, got, want)
		}
	}
	b.SetCooldown(p, "minecraft:ender_pearl", 20)
	b.SetCooldown(p, "minecraft:wind_charge", 10)
	same("at first", out.Cooldown{Group: "minecraft:ender_pearl", Ticks: 20}, out.Cooldown{Group: "minecraft:wind_charge", Ticks: 10})
	b.pass(9)
	same("after 9 ticks")
	b.pass(1)
	same("after 10 ticks", out.Cooldown{Group: "minecraft:wind_charge"})
	b.pass(10)
	same("after 20 ticks", out.Cooldown{Group: "minecraft:ender_pearl"})
	b.pass(20)
	same("later")
}

func TestEndlessPauses(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "snowball", 5)
	p.Age = 100
	b.SetCooldown(p, "minecraft:snowball", math.MaxInt32)
	equal(t, "throws during a pause", b.UseItem(p, false), false)
}

// TestPausesBetweenClicks feeds and rides with what cools down. Since 26.4 the hand that holds it does nothing.
func TestPausesBetweenClicks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		works := !b.has("minecraft:frostbite")
		cow, m := b.put("cow", 1.5, 64, 0.5)
		pig, _ := b.tamely("pig", 0.5, 1.5)
		b.hold(p, "ender_pearl", 5)
		p.Inventory.Set(inventorySlots[OffHand], b.stack("wheat", 5))
		b.SetCooldown(p, "minecraft:ender_pearl", 20)
		b.Interact(p, cow, Touch{Off: true})
		equal(t, "eats out of the other hand", m.Love > 0, true)
		b.Interact(p, pig, Touch{})
		equal(t, "rides with a pearl in the hand", p.Vehicle == pig.ID, works)
		b.Dismount(p.Entity)
		m.Love = 0
		b.SetCooldown(p, "minecraft:wheat", 20)
		b.Interact(p, cow, Touch{Off: true})
		equal(t, "eats what cools down", m.Love > 0, works)
		b.pass(20)
		b.Interact(p, pig, Touch{})
		equal(t, "rides later", p.Vehicle == pig.ID, true)
	})
}

func TestTheDeadLetGoOfTheirItem(t *testing.T) {
	b := newMeadow(t, nil)
	b.rules.off["keep"] = true
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	b.UseItem(p, true)
	b.pass(10)
	b.Kill(p.Entity) // keeps the inventory
	b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	equal(t, "blocks in the next life", p.Blocking(), false)
	b.pass(1)
	equal(t, "shown with a shield up", p.Flag(b.known.living, usesItem), false)
}

func TestKeptLevelsOutlastAVisit(t *testing.T) {
	b := newMeadow(t, nil)
	b.rules.off["keep"] = true
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.SetExperience(p, 30, 5)
	b.Kill(p.Entity)
	b.pass(deathLasts + 1)
	saved := b.SavePlayer(p)
	b.Leave(p)
	q := b.NewPlayer(p.UUID, p.Name, &testInventory{s: b.Entities}, Survival)
	b.Join(q, b.LoadPlayer(q, saved))
	b.pass(deathLasts + 1)
	equal(t, "the body lies around", alive(q.Entity), false)
	b.Respawn(q, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	equal(t, "level", q.XP.Level, 30)
	if again := b.SavePlayer(q); again.Len() == 0 {
		t.Error("nothing is saved")
	} else if _, ok := again.Get(savedKeepsLevels); ok {
		t.Error("the living are saved as dead")
	}
}

// frugal keeps arrows from being used up.
type frugal struct{ Quiet }

func (frugal) Bending(_, _ *entity.Entity, x *BowShot) bool { x.Uses = false; return true }

func TestArrowsThatAreNotUsedUp(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Listener = frugal{} })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "bow", 1)
	p.Inventory.Set(12, b.stack("arrow", 1))
	b.Look(p.Entity, geom.Rot{Pitch: 30})
	equal(t, "shoots", b.ShootBow(p, false, 30), true)
	b.until("the arrow is stuck", 100, func() bool { return b.of("arrow")[0].Logic.(*Projectile).stuck })
	b.pass(10)
	b.Move(p.Entity, Place{Level: b.level, Pos: b.of("arrow")[0].Body.Pos})
	b.pass(3)
	n := int32(0)
	for i := range allSlots {
		if st := p.Inventory.Get(i); b.isItem(st, "minecraft:arrow") {
			n += st.Count
		}
	}
	equal(t, "arrows", n, 1)
}

func TestRefusedShots(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Listener = grounding{} })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(12, b.stack("arrow", 1))
	for _, name := range []string{"bow", "trident"} {
		b.hold(p, name, 1)
		b.UseItem(p, false)
		equal(t, name+" that was barely used", b.Release(p), name == "trident")
		b.UseItem(p, false)
		b.pass(25)
		equal(t, name, b.Release(p), false)
	}
	equal(t, "arrows", p.Inventory.Get(12).Count, 1)
}

// grounding lets nothing fly.
type grounding struct{ Quiet }

func (grounding) Launching(_, _ *entity.Entity) bool { return false }

func TestMendedBowsStillShoot(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "bow", 1)
	p.Inventory.Set(12, b.stack("arrow", 1))
	b.UseItem(p, false)
	b.pass(25)
	p.Inventory.Set(p.Held, b.env.Items.WithDamage(p.Inventory.Get(p.Held), 3))
	b.Release(p)
	equal(t, "arrows in the air", len(b.of("arrow")), 1)
	equal(t, "wear of the bow", b.env.Items.Damage(p.Inventory.Get(p.Held)), 4)
}

func TestHandsAreAsFastAsTheirPlayer(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 0.5, 64, 2.5)
	q.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	b.Look(q.Entity, geom.Rot{Yaw: 180})
	b.UseItem(q, true)
	p.Inventory.Set(0, b.stack("iron_sword", 1))
	p.Inventory.Set(1, b.stack("iron_axe", 1))
	b.pass(10)
	b.Select(p, 1)
	b.Attack(p, q.Entity)
	equal(t, "the shield is up after an axe", q.Blocking(), false)

	b.pass(30)
	q.Inventory.Set(inventorySlots[OffHand], b.stack("totem_of_undying", 1))
	b.Hurt(q.Entity, b.Damage("minecraft:magic"), 100)
	equal(t, "died with a totem in the hand", q.Dead(), false)
	equal(t, "the totem afterwards", q.Inventory.Get(inventorySlots[OffHand]), item.Stack{})
}

// The strength of one item must not go with the enchantments of another that takes its place in the same tick.
func TestGearCountsBeforeAHit(t *testing.T) {
	for lazy, armor := range map[bool]float64{false: 0, true: 6} {
		b := newLab(t, decided(func(set *Settings) { set.LazyGear = lazy }))
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 1.5, 64, 0.5)
		p.Inventory.Set(0, b.stack("iron_sword", 1))
		p.Inventory.Set(inventorySlots[Chest], b.stack("iron_chestplate", 1))
		b.pass(5)
		p.Inventory.Set(inventorySlots[Chest], item.Stack{})
		b.Select(p, 1)
		b.Attack(p, q.Entity)
		near(t, "armor", p.Value(b.known.armor), armor)
		b.pass(1)
		equal(t, "ticks since another item came into the hand", p.swung, 1)
	}
}

func TestShieldsWithoutPause(t *testing.T) {
	for _, quick := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.QuickShields = quick }))
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 0.5, 64, 2.5)
		q.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		b.Look(q.Entity, geom.Rot{Yaw: 180})
		b.UseItem(q, true)
		b.pass(10)
		equal(t, "the shield is up", q.Blocking(), true)
		b.Hurt(q.Entity, Source{Type: b.Damage("minecraft:mob_attack").Type, By: p.Entity}, 1)
		equal(t, "pause", q.pause > 0, !quick)
	}
}

type cursed struct{ noSpells }

func (cursed) Vanishes(st item.Stack) bool { return st.Patch != nil }

func TestCursedItemsVanish(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Spells = cursed{} })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(3, b.enchanted("iron_sword"))
	p.Inventory.Set(4, b.stack("stone", 1))
	b.Kill(p.Entity)
	items, _ := b.things()
	if len(items) != 1 || items["minecraft:stone"] != 1 {
		t.Errorf("left behind: %v", items)
	}
}

func TestArrowsFallOffAgain(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.SetInt(b.known.arrows, 29)
	b.pass(25)
	equal(t, "arrows", p.Meta[b.known.arrows], any(int32(28)))
	b.Kill(p.Entity)
	b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	equal(t, "arrows in the next life", p.Meta[b.known.arrows], any(int32(0)))
}

func TestEndlessTridentHits(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0.5, 64, 2.5)
	e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:trident"), At: geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, Way: geom.Vec3{Z: 1}, Force: 1, Damage: 1e300, Crit: true})
	b.strikesAt(e, e.Logic.(*Projectile), impact{other: cow.ID, speed: geom.Vec3{Z: 1}})
	equal(t, "dead", LivingOf(cow).Dead(), true)
}

// TestRewrittenEffects is about plugins that write the data of a being: its effects go on, each once in a tick.
func TestRewrittenEffects(t *testing.T) {
	b := newMeadow(t, nil)
	speed := b.effect("speed")
	rewrite := func(e *entity.Entity, from *entity.Entity) *Mob {
		saved := b.Save(from).Put("UUID", uuidInts(e.UUID))
		if err := b.Rewrite(e, saved); err != nil {
			t.Fatal(err)
		}
		return e.Logic.(*Mob)
	}
	left := func(m *Mob) int32 { return m.ailment(speed).Ticks }

	sick, _ := b.put("cow", 0.5, 64, 0.5)
	b.afflict(sick, "speed", 0, 100)
	m := rewrite(sick, sick)
	b.afflict(sick, "regeneration", 0, 100)
	b.pass(10)
	equal(t, "ticks left after a rewrite", left(m), 90)

	well, _ := b.put("cow", 5.5, 64, 0.5)
	m = rewrite(well, sick)
	b.pass(10)
	equal(t, "ticks left of written effects", left(m), 80)
}

type mending struct{ noSpells }

func (mending) Change(q loot.Quantity, _ string, st item.Stack, v float32, _ *loot.Context) float32 {
	if q == loot.RepairByXP && st.Patch != nil {
		return 2 * v
	}
	return v
}

func TestMending(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Spells = mending{} })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	worn := func(slot int) int32 { return b.env.Items.Damage(p.Inventory.Get(slot)) }
	p.Inventory.Set(0, b.env.Items.WithDamage(b.enchanted("iron_sword"), 10))
	p.Inventory.Set(inventorySlots[Feet], b.env.Items.WithDamage(b.enchanted("iron_boots"), 4))
	p.Inventory.Set(1, b.env.Items.WithDamage(b.enchanted("iron_axe"), 10)) // not in a hand
	orb := b.load(t, "experience_orb", geom.Vec3{X: -40, Y: 64, Z: 0.5}, "Value", int32(5))
	equal(t, "points left of a few", b.mend(p, orb, 3), 0)
	equal(t, "wear after a few points", worn(0)+worn(inventorySlots[Feet]), 8)
	equal(t, "points left of many", b.mend(p, orb, 10), 6)
	equal(t, "wear after many points", worn(0)+worn(inventorySlots[Feet]), 0)
	equal(t, "wear of what lies in the bag", worn(1), 10)
	b.Award(b.level, p.Body.Pos, 7)
	b.until("the experience", 100, func() bool { return p.XP.Total == 7 })
}

// TestPluginsGiveExperience has the numbers of Paper, where 10 points repair 20: what they cost does not follow what a listener makes of it.
func TestPluginsGiveExperience(t *testing.T) {
	x := &jeweller{}
	b := newMeadow(t, func(e *Env) { e.Spells, e.Listener = mending{}, x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, c := range []struct {
		name                     string
		says                     func(*int32) bool
		few, wear, many, wornOff int32 // left of 10 points, the wear then, left of 50 more points, the wear then
	}{
		{"as it is", func(*int32) bool { return true }, 0, 10, 45, 0},
		{"refused", func(*int32) bool { return false }, 10, 30, 50, 30},
		{"more", func(n *int32) bool { *n = 25; return true }, 0, 5, 48, 0},
		{"less", func(n *int32) bool { *n = 3; return true }, 0, 27, 37, 24},
	} {
		x.says, x.asked = c.says, 0
		p.Inventory.Set(0, b.env.Items.WithDamage(b.enchanted("iron_sword"), 30))
		wear := func() int32 { return b.env.Items.Damage(p.Inventory.Get(0)) }
		equal(t, c.name+": left of a few points", b.Mend(p, 10), c.few)
		equal(t, c.name+": wear then", wear(), c.wear)
		equal(t, c.name+": left of many points", b.Mend(p, 50), c.many)
		equal(t, c.name+": wear in the end", wear(), c.wornOff)
		equal(t, c.name+": questions", x.asked, 2)
	}
	p.Inventory.Set(0, b.env.Items.WithDamage(b.enchanted("iron_sword"), 4))
	p.Inventory.Set(inventorySlots[Feet], b.env.Items.WithDamage(b.enchanted("iron_boots"), 4))
	x.says = nil
	equal(t, "left with two worn things", b.Mend(p, 100), 98)
}

// TestPluginsChangeWhatMends has the numbers of Paper, where a listener changes the thing that 10 points are about to repair by 20.
func TestPluginsChangeWhatMends(t *testing.T) {
	x := &jeweller{}
	b := newMeadow(t, func(e *Env) { e.Spells, e.Listener = mending{}, x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	sword := func(wear int32) item.Stack { return b.env.Items.WithDamage(b.enchanted("iron_sword"), wear) }
	for _, c := range []struct {
		name string
		to   item.Stack
		wear int32
	}{
		{"written on", sword(30), 10},
		{"worn less", sword(25), 5},
		{"almost whole", sword(4), 0},
		{"taken away", item.Stack{}, 0},
		{"something else", b.env.Items.WithDamage(b.enchanted("iron_axe"), 20), 20},
	} {
		p.Inventory.Set(0, sword(30))
		x.says = func(*int32) bool { p.Inventory.Set(0, c.to); return true }
		equal(t, c.name+": points left", b.Mend(p, 10), 0)
		now := p.Inventory.Get(0)
		equal(t, c.name+": what it is", now.Item, c.to.Item)
		equal(t, c.name+": wear", b.env.Items.Damage(now), c.wear)
	}

	orb := b.load(t, "experience_orb", geom.Vec3{X: -40, Y: 64, Z: 0.5}, "Value", int32(5))
	x.says = func(points *int32) bool { p.Inventory.Set(0, sword(30)); *points = 1; return x.asked < 9 }
	x.asked, x.hears = 0, true
	p.Inventory.Set(0, sword(30))
	equal(t, "points left when it never gets whole", b.mend(p, orb, 10), 10)
	equal(t, "questions then", x.asked, 1)
}

// jeweller looks at the orbs that players learn from.
type jeweller struct {
	Quiet
	looks []bool
	says  func(points *int32) bool
	asked int  // without an orb
	hears bool // also with one
}

func (x *jeweller) Mending(_ *Player, orb *entity.Entity, _ item.Stack, _ uint8, _ int32, points *int32) bool {
	if orb == nil || x.hears {
		x.asked++
		return x.says == nil || x.says(points)
	}
	x.looks = append(x.looks, alive(orb))
	return true
}

func (x *jeweller) Learning(_ *Player, orb *entity.Entity, points int32) int32 {
	x.looks = append(x.looks, alive(orb))
	return points
}

func TestOrbsStayUntilTheyAreUsed(t *testing.T) {
	x := &jeweller{}
	b := newMeadow(t, func(e *Env) { e.Spells, e.Listener = mending{}, x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(0, b.env.Items.WithDamage(b.enchanted("iron_sword"), 10))
	b.Award(b.level, p.Body.Pos, 7)
	b.until("the experience", 100, func() bool { return len(x.looks) > 1 })
	equal(t, "the orb is there for the one who mends", x.looks[0], true)
	equal(t, "the orb is there for the one who learns", x.looks[1], true)
	_, points := b.things()
	equal(t, "points that are left", points, 0)
}

// heir decides what is left of a player.
type heir struct {
	Quiet
	will func(*Death) bool
}

func (h heir) Dying(_ *entity.Entity, d *Death) bool { return h.will(d) }

func TestSomeItemsStay(t *testing.T) {
	var kept []item.Stack
	b := newMeadow(t, func(e *Env) { e.Listener = heir{will: func(d *Death) bool { d.Kept = kept; return true }} })
	p, client := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(3, b.stack("iron_sword", 1))
	p.Inventory.Set(4, b.stack("stone", 7))
	kept = []item.Stack{b.stack("iron_sword", 1), b.stack("bread", 2)}
	b.Kill(p.Entity)
	equal(t, "in its old place", p.Inventory.Get(3), kept[0])
	bread, stones := int32(0), int32(0)
	for i := range allSlots {
		switch st := p.Inventory.Get(i); {
		case b.isItem(st, "minecraft:bread"):
			bread += st.Count
		case b.isItem(st, "minecraft:stone"):
			stones += st.Count
		}
	}
	equal(t, "bread", bread, 2)
	equal(t, "stones", stones, 0)
	if m, ok := last[*out.Dying](client.got); !ok || m.Message.Value == nil {
		t.Errorf("the client hears %+v", m)
	}
}

func TestWhatADeathLeaves(t *testing.T) {
	b := newMeadow(t, func(e *Env) {
		e.Listener = heir{will: func(d *Death) bool {
			d.Next, d.Shown = Legacy{Level: 7, Total: 100, Points: 3}, false
			d.Cry.Name = "minecraft:entity.parrot.ambient"
			return true
		}}
	})
	p, client := b.join("Anna", 0.5, 64, 0.5)
	b.SetExperience(p, 30, 5)
	b.Kill(p.Entity)
	if m, _ := last[*out.Dying](client.got); m.Message.Value != nil {
		t.Errorf("the client hears %+v", m)
	}
	equal(t, "messages for all", len(b.audience.everyone), 0)
	if m, ok := last[*out.Sound](b.audience.near); !ok || m.Name != "minecraft:entity.parrot.ambient" {
		t.Errorf("the last sound is %+v", m)
	}
	saved := b.SavePlayer(p)
	b.Leave(p)
	q := b.NewPlayer(p.UUID, p.Name, &testInventory{s: b.Entities}, Survival)
	b.Join(q, b.LoadPlayer(q, saved))
	b.Respawn(q, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	equal(t, "level", q.XP.Level, 7)
	equal(t, "points", q.XP.Points(), 3)
	equal(t, "points in all", q.XP.Total, 103)
}

func TestSomeHealthAfterADeath(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Listener = heir{will: func(d *Death) bool { d.Health = 4; return false }} })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Kill(p.Entity)
	equal(t, "health", p.Health, 4)
}
