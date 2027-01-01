package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// graves notes the deaths that blocks hear of, with what they are worth.
type graves struct {
	struckGround
	worth []int32
}

func (g *graves) Dies(_ *tick.Level, _ geom.Vec3, points int32) bool {
	g.worth = append(g.worth, points)
	return true
}

func TestCatalystsFeelStandsBreak(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &graves{}
		b.SetFeeling(feels)
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		blow := Source{Type: b.Damage("minecraft:player_attack").Type, By: p.Entity, Direct: p.Entity}
		for _, c := range []struct {
			name string
			src  Source
			hits int
		}{
			{"a command", b.Damage("minecraft:generic_kill"), 1}, {"an arrow", b.Damage("minecraft:arrow"), 1}, {"an explosion", b.Damage("minecraft:explosion"), 1},
			{"two blows", blow, 2}, {"a blow of a creator", blow, 1},
		} {
			p.Abilities.Instabuild = c.name == "a blow of a creator"
			e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			feels.worth = nil
			for range c.hits {
				b.Hurt(e, c.src, 1)
			}
			equal(t, c.name+" breaks it", alive(e), false)
			equal(t, "deaths after "+c.name, len(feels.worth), 1)
			for _, worth := range feels.worth {
				equal(t, "experience after "+c.name, worth, 0)
			}
		}
		e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		feels.worth = nil
		b.Erase(e, Erased)
		equal(t, "deaths after one is taken away", len(feels.worth), 0)
	})
}

func TestStandsKeepTheCurseOfVanishing(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.Wear(e, Head, b.spelled("diamond_helmet", "vanishing_curse", 1))
			b.Wear(e, Chest, b.stack("iron_chestplate", 1))
			b.Hurt(e, b.Damage("minecraft:arrow"), 1)
			drops := b.dropped()
			equal(t, "helmets with the curse", drops["minecraft:diamond_helmet"], map[bool]int32{true: 1}[b.data.Version.Protocol == 774])
			equal(t, "chestplates without it", drops["minecraft:iron_chestplate"], 1)
			equal(t, "stands", drops["minecraft:armor_stand"], 1)
		})
	}
}

func TestHandsOfStands(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		gear := func(name string) item.Stack {
			if name == "" {
				return item.Stack{}
			}
			return b.stack(name, 1)
		}
		for _, c := range []struct {
			name            string
			arms            int8
			main, off       string // before the click
			clicks          string // what the player holds
			mainNow, offNow string
		}{
			{"a shield for no arms", 0, "", "", "shield", "", ""}, {"a shield for arms", 1, "", "", "shield", "", "shield"},
			{"a sword for no arms", 0, "", "", "iron_sword", "", ""}, {"a sword for arms", 1, "", "", "iron_sword", "iron_sword", ""},
			{"an empty hand for the shield of no arms", 0, "", "shield", "", "", "shield"}, {"an empty hand for the shield of arms", 1, "", "shield", "", "", ""},
			{"an empty hand for the stick of no arms", 0, "stick", "", "", "", ""},
		} {
			e, x := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "ShowArms", c.arms)
			x.Gear[MainHand], x.Gear[OffHand] = gear(c.main), gear(c.off)
			p.Inventory.Set(p.Held, gear(c.clicks))
			b.Interact(p, e, Touch{At: geom.Vec3{Y: 1.1}})
			equal(t, c.name+", main hand", x.Gear[MainHand], gear(c.mainNow))
			equal(t, c.name+", off hand", x.Gear[OffHand], gear(c.offNow))
			b.Erase(e, Erased)
		}
		for _, arms := range []int8{0, 1} {
			e, x := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "ShowArms", arms)
			_, ok := b.Dispense("equip", Dispenser{Level: b.level, At: geom.BlockPos{Y: 64, Z: -1}, Way: geom.South, Item: b.stack("shield", 1)})
			equal(t, "a dispenser gives it a shield", ok && x.Gear[OffHand].Count == 1, arms == 1)
			b.Erase(e, Erased)
		}
	})
}
