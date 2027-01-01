package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestTraderMovesArms has whom a click makes the player swing an arm for.
func TestTraderMovesArms(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		b.env.Shops = &testShop{}
		p, c := b.join("Anna", 0.5, 64, 2.5)
		for name, want := range map[string]int{"wandering_trader": map[string]int{"26.3": 1, "26.4.1": 1}[v], "villager": 0} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
			c.got = nil
			equal(t, name+" trades", b.Interact(p, e, Touch{}), true)
			equal(t, name+" swings", count[*out.Animation](c.got), want)
			b.exit(e, entity.Discarded)
			b.pass(10)
		}
	})
}

// TestTraderIsNeverYoung has an age that others are children with. It trades and speaks like any other.
func TestTraderIsNeverYoung(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	e, m := b.put("wandering_trader", 0.5, 64, 0.5)
	b.SetGrowth(e, -childhood)
	equal(t, "young", m.Baby(), false)
	equal(t, "trades", b.Trade(p, e), true)
	age, _ := b.Save(e).Get("Age")
	equal(t, "age in the file", nbt.Format(age), "-24000")
}

// TestEggsInTheHand clicks with them. Up to 26.3 the egg of a villager keeps a player from trading with a wandering trader.
func TestEggsInTheHand(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		shop := &testShop{}
		b.env.Shops = shop
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		old := b.data.Version.Protocol < protocol26_4
		for _, c := range []struct {
			name, egg string
			growth    int32
			opens     bool
			children  int
			refuses   int
		}{
			{"wandering_trader", "villager_spawn_egg", 0, !old, 0, 0}, {"wandering_trader", "wandering_trader_spawn_egg", 0, true, 0, 0},
			{"wandering_trader", "cow_spawn_egg", 0, true, 0, 0}, {"villager", "villager_spawn_egg", 0, false, 1, 0},
			{"villager", "wandering_trader_spawn_egg", 0, true, 0, 0}, {"villager", "villager_spawn_egg", -childhood, false, 1, 0},
			{"villager", "cow_spawn_egg", -childhood, false, 0, 1}, {"villager", "stick", -childhood, false, 0, 1},
		} {
			what := c.egg + " for a " + c.name
			e, m := b.put(c.name, 0.5, 64, 0.5)
			if b.SetGrowth(e, c.growth); c.name == "villager" {
				b.SetJob(e, b.data.ID(professions, farmer), 1)
			}
			b.hold(p, c.egg, 2)
			shop.player = nil
			b.quiet()
			b.Interact(p, e, Touch{})
			equal(t, what+" opens the window", shop.player == p, c.opens)
			equal(t, what+" makes children", len(b.of("villager")), c.children+map[string]int{"villager": 1}[c.name])
			equal(t, what+" says no", b.heard("minecraft:entity.villager.no"), c.refuses)
			equal(t, what+" shakes its head", m.mind.pout > 0, c.refuses > 0)
			for _, kind := range []string{c.name, "villager"} {
				for _, o := range b.of(kind) {
					b.exit(o, entity.Discarded)
				}
			}
			b.pass(1)
		}
	})
}

// TestChildrenHaveNoWindow opens one for a plugin.
func TestChildrenHaveNoWindow(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	shop := &testShop{}
	b.env.Shops = shop
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	e, _ := b.put("villager", 0.5, 64, 0.5)
	b.SetOffers(e, []item.Offer{{First: b.stack("stick", 1), Result: b.stack("stone", 1), MaxUses: 1}})
	b.SetGrowth(e, -childhood)
	equal(t, "a child trades", b.Trade(p, e) || shop.player != nil, false)
	b.SetGrowth(e, 0)
	equal(t, "a grown one trades", b.Trade(p, e) && shop.player == p, true)
}
