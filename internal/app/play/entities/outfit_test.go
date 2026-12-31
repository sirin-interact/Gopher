package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// placed is an item that is worn in a place of its own.
func (b *lab) placed(name, slot string, n int32) item.Stack {
	return b.with(b.stack(name, n), "minecraft:equippable", nbt.NewCompound().Put("slot", slot))
}

func inSpellLabs(t *testing.T, f func(t *testing.T, b *lab)) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			f(t, b)
		})
	}
}

// roomForAll skips a test of body armor and saddles as long as the inventory of a player has no slots for them.
func roomForAll(t *testing.T) {
	if inventorySlots[BodyArmor] < 0 || inventorySlots[Saddle] < 0 {
		t.Skip("players have no slots for body armor and saddles")
	}
}

// TestExchangesOfArmor has what the official servers did with a click of a player that holds and wears something.
func TestExchangesOfArmor(t *testing.T) {
	inSpellLabs(t, func(t *testing.T, b *lab) {
		none, stick, sticks, boots := item.Stack{}, b.placed("stick", "feet", 1), b.placed("stick", "feet", 3), b.stack("iron_boots", 1)
		bound, dirt := b.spelled("iron_boots", "binding_curse", 1), b.placed("dirt", "feet", 5)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			name                 string
			creative             bool
			worn, held           item.Stack
			after, hand, besides item.Stack
		}{
			{"nothing, one", false, none, stick, stick, none, none},
			{"nothing, three", false, none, sticks, stick, sticks.WithCount(2), none},
			{"boots, one", false, boots, stick, stick, boots, none},
			{"boots, three", false, boots, sticks, stick, sticks.WithCount(2), boots},
			{"the same, one", false, stick, stick, stick, stick, none},
			{"the same, three", false, stick, sticks, stick, sticks, none},
			{"bound, one", false, bound, stick, bound, stick, none},
			{"bound, three", false, bound, sticks, bound, sticks, none},
			{"many, one", false, dirt, stick, stick, dirt, none},
			{"many, three", false, dirt, sticks, stick, sticks.WithCount(2), dirt},
			{"creative, nothing, one", true, none, stick, stick, stick, none},
			{"creative, nothing, three", true, none, sticks, stick, sticks, none},
			{"creative, boots, one", true, boots, stick, stick, boots, none},
			{"creative, boots, three", true, boots, sticks, stick, sticks, boots},
			{"creative, the same, one", true, stick, stick, stick, stick, none},
			{"creative, bound, one", true, bound, stick, stick, bound, none},
			{"creative, bound, three", true, bound, sticks, stick, sticks, bound},
		} {
			for i := range allSlots {
				p.Inventory.Set(i, item.Stack{})
			}
			b.SetMode(p, Survival)
			if c.creative {
				b.SetMode(p, Creative)
			}
			p.Inventory.Set(inventorySlots[Feet], c.worn)
			p.Inventory.Set(p.Held, c.held)
			b.UseItem(p, false)
			for what, x := range map[string][2]item.Stack{"feet": {p.Inventory.Get(inventorySlots[Feet]), c.after}, "hand": {p.Inventory.Get(p.Held), c.hand}, "bag": {p.Inventory.Get(p.Held + 1), c.besides}} {
				if !item.Equal(x[0], x[1]) {
					t.Errorf("%s: %+v in the %s, want %+v", c.name, x[0], what, x[1])
				}
			}
		}
		// What has no room falls down.
		b.SetMode(p, Survival)
		for i := range mainSlots {
			p.Inventory.Set(i, b.stack("stone", 64))
		}
		p.Inventory.Set(inventorySlots[Feet], boots)
		p.Inventory.Set(p.Held, sticks)
		b.UseItem(p, false)
		equal(t, "boots on the ground", b.dropped()["minecraft:iron_boots"], 1)
	})
}

func TestPlayersWearBodyArmorAndSaddles(t *testing.T) {
	roomForAll(t)
	inSpellLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 2.5, 64, 0.5)
		body, saddle := inventorySlots[BodyArmor], inventorySlots[Saddle]
		armor, seat := b.stack("diamond_horse_armor", 1), b.stack("saddle", 1)

		// Those of animals are for animals only.
		b.hold(p, "diamond_horse_armor", 1)
		equal(t, "puts on horse armor", b.UseItem(p, false), false)
		for _, slot := range [...]string{"body", "saddle"} {
			p.Inventory.Set(p.Held, b.placed("stick", slot, 2))
			equal(t, "puts on a stick as "+slot, b.UseItem(p, false), true)
			equal(t, "sticks left", p.Inventory.Get(p.Held).Count, 1)
		}
		equal(t, "sticks worn", p.Inventory.Get(body).Count+p.Inventory.Get(saddle).Count, 2)

		p.Inventory.Set(body, armor)
		p.Inventory.Set(saddle, seat)
		b.pass(1)
		near(t, "armor", p.Value(b.known.armor), 11)
		near(t, "toughness", p.Value(b.known.toughness), 2)
		equal(t, "gear", [2]item.Stack{p.Gear[BodyArmor], p.Gear[Saddle]}, [2]item.Stack{armor, seat})
		b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 10)
		near(t, "health after a hit", float64(p.Health), 12.8)
		equal(t, "wear", p.Inventory.Get(body), armor)

		saved := b.SavePlayer(p)
		worn, _ := saved.Compound("equipment")
		for name, want := range map[string]string{"body": "minecraft:diamond_horse_armor", "saddle": "minecraft:saddle"} {
			c, _ := worn.Compound(name)
			id, _ := c.String("id")
			equal(t, "saved "+name, id, want)
		}
		b.LoadPlayer(q, saved)
		equal(t, "loaded", [2]item.Stack{q.Inventory.Get(body), q.Inventory.Get(saddle)}, [2]item.Stack{armor, seat})

		// Experience mends both.
		for _, slot := range [...]int{body, saddle} {
			for i := range allSlots {
				p.Inventory.Set(i, item.Stack{})
			}
			p.Inventory.Set(slot, b.env.Items.WithDamage(b.spelled("wolf_armor", "mending", 1), 30))
			equal(t, "points left", b.mend(p, nil, 5), 0)
			equal(t, "damage", b.env.Items.Damage(p.Inventory.Get(slot)), 20)
		}

		// Bows find arrows there, too.
		p.Inventory.Set(body, b.placed("arrow", "body", 5))
		p.Inventory.Set(saddle, item.Stack{})
		p.Inventory.Set(p.Held, b.stack("bow", 1))
		equal(t, "shoots", b.ShootBow(p, false, 30), true)
		equal(t, "arrows left", p.Inventory.Get(body).Count, 4)

		p.Inventory.Set(body, b.with(b.placed("stick", "body", 1), gliderComponent, nbt.NewCompound()))
		b.pass(1)
		p.Body.OnGround = false
		equal(t, "glides", b.canGlide(p), true)
		p.Body.OnGround = true

		// Everything falls down after a death, except for what vanishes.
		p.Inventory.Set(body, b.spelled("diamond_horse_armor", "vanishing_curse", 1))
		p.Inventory.Set(saddle, seat)
		b.Kill(p.Entity)
		lying := b.dropped()
		equal(t, "on the ground", [2]int32{lying["minecraft:diamond_horse_armor"], lying["minecraft:saddle"]}, [2]int32{0, 1})
		equal(t, "still worn", [2]item.Stack{p.Inventory.Get(body), p.Inventory.Get(saddle)}, [2]item.Stack{})
	})
}

func TestBodyArmorKeepsPlayersWarm(t *testing.T) {
	roomForAll(t)
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Inventory.Set(inventorySlots[BodyArmor], b.stack("leather_horse_armor", 1))
		b.pass(1)
		equal(t, "freezes with leather", b.freezes(p.Entity, &p.Living), false)
		p.Inventory.Set(inventorySlots[BodyArmor], item.Stack{})
		b.pass(1)
		equal(t, "freezes without", b.freezes(p.Entity, &p.Living), true)
	})
}

func TestDispensersDressPlayersWithBodyArmor(t *testing.T) {
	roomForAll(t)
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 1.5)
		for _, c := range []struct {
			st   item.Stack
			gear uint8
			ok   bool
		}{
			{b.stack("diamond_horse_armor", 1), BodyArmor, false}, {b.stack("saddle", 1), Saddle, false},
			{b.placed("iron_boots", "body", 1), BodyArmor, true}, {b.placed("iron_boots", "saddle", 1), Saddle, true},
			{b.placed("iron_boots", "body", 1), BodyArmor, false}, // it wears something already
		} {
			before := p.Inventory.Get(inventorySlots[c.gear])
			if _, ok := b.dispense("equip", c.st); ok != c.ok || ok == item.Equal(p.Inventory.Get(inventorySlots[c.gear]), before) {
				t.Errorf("%+v for gear %d: %v, it wears %+v", c.st, c.gear, ok, p.Inventory.Get(inventorySlots[c.gear]))
			}
		}
	})
}

// TestCompassesOnTheBody lets one forget a lodestone that is gone.
func TestCompassesOnTheBody(t *testing.T) {
	roomForAll(t)
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		slot := inventorySlots[Saddle]
		target := Spot{b.level.Dim.Key, geom.BlockPos{X: 1, Y: 62, Z: 1}}.save()
		p.Inventory.Set(slot, b.with(b.stack("compass", 1), "minecraft:lodestone_tracker", nbt.NewCompound().Put("target", target).PutBool("tracked", true)))
		b.pass(compassEvery + 1)
		equal(t, "still points", b.compoundPart(p.Inventory.Get(slot), lodestonePart).Has("target"), false)
	})
}

func TestPlayersWithoutGearSaySo(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	worn, ok := b.SavePlayer(p).Compound("equipment")
	equal(t, "there is a list", ok, true)
	equal(t, "gear in it", worn.Len(), 0)
}
