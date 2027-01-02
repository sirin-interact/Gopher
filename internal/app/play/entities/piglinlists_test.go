package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// likes gives a piglin a list of items in the way plugins do.
func (b *lab) likes(e *entity.Entity, list string, names ...string) {
	b.t.Helper()
	all := nbt.NewList(nbt.String)
	for _, name := range names {
		all.Append("minecraft:" + name)
	}
	if err := b.Rewrite(e, b.Save(e).Put(list, all)); err != nil {
		b.t.Fatal(err)
	}
}

func TestPiglinBartersForMore(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		rolls := b.netherRolls()
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.netherGild(p, "golden_helmet")
		e, m, x := b.netherPiglin(0.5, 0.5)
		for i, name := range []string{"diamond", "shield", "gold_ingot"} {
			b.hold(p, name, 1)
			if name != "gold_ingot" {
				equal(t, "barters for "+name+" unasked", b.Interact(p, e, Touch{}), false)
				b.likes(e, savedGoods, "diamond", "shield", "no_such_thing")
			}
			x.refuses = 0
			equal(t, "barters for "+name, b.Interact(p, e, Touch{}), true)
			equal(t, "holds "+name, b.isItem(m.Gear[OffHand], key.MC(name)), true)
			b.pass(barterLooks + 1)
			equal(t, "pays for "+name, rolls[barterTable], i+1)
			equal(t, "keeps nothing of it", m.Gear[OffHand].Count, 0)
			equal(t, "stays for ever", m.Stays, false)
			b.likes(e, savedGoods)
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{}) // it may have walked off
		}
	})
}

func TestPiglinPicksUpMore(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			list string
			baby bool
			bag  int // what ends there
			pays int
		}{{"", false, 0, 0}, {savedCharms, false, 1, 0}, {savedGoods, false, 0, 1}, {savedGoods, true, 0, 0}} {
			rolls := b.netherRolls()
			e, m, _ := b.netherPiglin(0.5, 0.5)
			if c.baby {
				b.SetGrowth(e, forever)
			}
			b.rearm(e, m, MainHand, b.stack("iron_sword", 1))
			if c.list != "" {
				b.likes(e, c.list, "emerald")
			}
			b.drop("emerald", 1, 0.5, 64, 0.5)
			b.pass(2 * barterLooks)
			equal(t, c.list+": left on the ground", b.dropped()["minecraft:emerald"], int32(switched(c.list == "")))
			equal(t, c.list+": in the bag", len(b.bagged(e)), c.bag)
			equal(t, c.list+": in the hand of a baby", b.isItem(m.Gear[MainHand], "minecraft:emerald"), c.baby)
			equal(t, c.list+": pays", rolls[barterTable], c.pays)
			b.clearNether()
		}
	})
}

func TestPiglinDancesForPlugins(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		e, _, x := b.netherPiglin(0.5, 0.5)
		slot := b.Types.Of(e.Type, "Piglin", "DATA_IS_DANCING")
		equal(t, "may dance", b.LetDance(e, 20), true)
		b.pass(19)
		equal(t, "dances", e.Meta[slot], any(true))
		b.pass(1)
		equal(t, "dances after that", e.Meta[slot], any(false))
		b.LetDance(e, 20)
		b.LetDance(e, 0)
		equal(t, "dances once stopped", e.Meta[slot], any(false))
		x.dances, x.feasts = true, 100
		x.show(b.Entities, e)
		equal(t, "dances at a feast", e.Meta[slot], any(true))
		b.LetDance(e, 0)
		equal(t, "dances on once stopped", e.Meta[slot], any(false))
		cow, _ := b.put("cow", 3.5, 64, 0.5)
		equal(t, "a cow may", b.LetDance(cow, 20), false)
	})
}
