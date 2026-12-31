package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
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
