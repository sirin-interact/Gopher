package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// inShops has a fletcher that does not walk about, and a player who stands three blocks away from it.
func inShops(t *testing.T, test func(t *testing.T, b *lab, e *entity.Entity, x *Villager, p *Player)) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, m, x := b.villager(2.5, 2.5)
		b.still(m)
		b.SetJob(e, b.data.ID(professions, "minecraft:fletcher"), 3)
		one := func(name string) item.Stack { return b.stack(name, 1) }
		b.SetOffers(e, []item.Offer{
			{First: one("stick"), Result: one("stone"), MaxUses: 1}, {First: b.stack("emerald", 5), Result: one("bread"), MaxUses: 1},
			{First: one("emerald"), Result: b.stack("arrow", 16), MaxUses: 1}, {First: one("emerald"), Result: one("cookie"), Uses: 1, MaxUses: 1},
			{First: one("dirt"), Second: one("emerald"), Result: one("cake"), MaxUses: 1},
		})
		p, _ := b.join("Anna", 5.5, 64, 2.5)
		b.pass(2 * showLooks)
		test(t, b, e, x, p)
	})
}

func (b *lab) heldUp(e *entity.Entity) string {
	st := LivingOf(e).Gear[MainHand]
	if st.Count <= 0 {
		return ""
	}
	return fmt.Sprint(st.Count, " ", b.data.Reg[itemTypes].Key(st.Item))
}

func (b *lab) takesUp(p *Player, name string) {
	p.Gear[MainHand] = item.Stack{}
	if name != "" {
		p.Gear[MainHand] = b.stack(name, 1)
	}
}

// TestVillagersShowTheirGoods has a player who takes up one thing after the other.
func TestVillagersShowTheirGoods(t *testing.T) {
	const bread, arrows, cake, stone = "1 minecraft:bread", "16 minecraft:arrow", "1 minecraft:cake", "1 minecraft:stone"
	type step struct {
		holds string
		ticks int
		shows map[int]string // what changes, by the ticks since the player has that
	}
	for _, c := range []struct {
		name  string
		steps []step
	}{
		{"one after the other", []step{{"emerald", 170, map[int]string{0: bread, 39: arrows, 79: cake, 119: bread, 159: arrows}}}},
		{"only one good", []step{{"stick", 100, map[int]string{0: stone}}}},
		{"nothing for that", []step{{"dirt", 30, map[int]string{0: cake}}, {"bread", 100, map[int]string{0: ""}}}},
		{"something else in between", []step{
			{"emerald", 60, map[int]string{0: bread, 39: arrows}}, {"stick", 60, map[int]string{0: stone}}, {"emerald", 30, map[int]string{0: bread, 19: cake}},
			{"", 5, map[int]string{0: ""}}, {"emerald", 40, map[int]string{0: bread, 29: bread}},
		}},
		{"a short break", []step{{"emerald", 60, map[int]string{0: bread, 39: arrows}}, {"", 39, map[int]string{0: ""}}, {"emerald", 30, map[int]string{0: bread, 19: cake}}}},
		{"a long break", []step{{"emerald", 60, map[int]string{0: bread, 39: arrows}}, {"", 42, map[int]string{0: ""}}, {"emerald", 50, map[int]string{0: bread, 39: arrows}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			inShops(t, func(t *testing.T, b *lab, e *entity.Entity, _ *Villager, p *Player) {
				want := ""
				for i, step := range c.steps {
					b.takesUp(p, step.holds)
					for tick := range step.ticks {
						b.pass(1)
						if now, ok := step.shows[tick]; ok {
							want = now
						}
						if got := b.heldUp(e); got != want {
							t.Fatalf("step %d, tick %d: %q, want %q", i, tick, got, want)
						}
					}
				}
			})
		})
	}
}

func TestWhomVillagersShowGoods(t *testing.T) {
	for _, c := range []struct {
		name  string
		does  func(b *lab, e *entity.Entity, p *Player)
		shows bool
	}{
		{"a player", func(*lab, *entity.Entity, *Player) {}, true},
		{"one 4 blocks away", func(b *lab, _ *entity.Entity, p *Player) { p.Body.Pos = geom.Vec3{X: 6.5, Y: 64, Z: 2.5} }, true},
		{"one further away", func(b *lab, _ *entity.Entity, p *Player) { p.Body.Pos = geom.Vec3{X: 6.6, Y: 64, Z: 2.5} }, false},
		{"one behind glass", func(b *lab, _ *entity.Entity, _ *Player) { b.place(4, 64, 1, 4, 67, 4, "glass") }, false},
		{"a child", func(b *lab, e *entity.Entity, _ *Player) { b.SetGrowth(e, -childhood) }, false},
		{"without work", func(b *lab, e *entity.Entity, _ *Player) { b.SetJob(e, b.data.ID(professions, key.Key(noJob)), 1) }, false},
		{"sold out", func(b *lab, _ *entity.Entity, _ *Player) {
			for i := range villagerOf(b.of("villager")[0]).Trader.Offers {
				villagerOf(b.of("villager")[0]).Trader.Offers[i].Uses = 1
			}
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			inShops(t, func(t *testing.T, b *lab, e *entity.Entity, _ *Villager, p *Player) {
				c.does(b, e, p)
				b.pass(showLooks)
				b.takesUp(p, "emerald")
				b.pass(5)
				equal(t, "shows something", b.heldUp(e) != "", c.shows)
			})
		})
	}
}

// TestFirstOffersForWhoHoldsSomething has a fletcher whose offers were not made yet.
func TestFirstOffersForWhoHoldsSomething(t *testing.T) {
	inShops(t, func(t *testing.T, b *lab, e *entity.Entity, x *Villager, p *Player) {
		b.SetJob(e, x.Job, 3)
		b.pass(3 * showLooks)
		equal(t, "offers for an empty hand", x.stocked, false)
		b.takesUp(p, "cake")
		b.pass(2)
		equal(t, "offers for a cake", x.stocked, true)
		equal(t, "shown for a cake", b.heldUp(e), "")
	})
}

// TestShownGoodsAreOnlyForShow has one that had a tool in its hand.
func TestShownGoodsAreOnlyForShow(t *testing.T) {
	inShops(t, func(t *testing.T, b *lab, e *entity.Entity, x *Villager, p *Player) {
		p.Body.Pos.X = 12.5
		b.pass(2)
		b.Wear(e, MainHand, b.stack("iron_hoe", 1))
		b.pass(showLooks)
		equal(t, "nobody is close", b.heldUp(e), "1 minecraft:iron_hoe")
		p.Body.Pos.X = 5.5
		b.pass(2)
		equal(t, "somebody comes", b.heldUp(e), "")
		b.takesUp(p, "emerald")
		b.pass(2)
		equal(t, "shown", b.heldUp(e), "1 minecraft:bread")
		p.Body.Pos.X = 7.5
		b.pass(2)
		equal(t, "after the player has left", b.heldUp(e), "")
		p.Body.Pos.X = 5.5
		b.pass(2)
		equal(t, "shown again", b.heldUp(e), "1 minecraft:bread")
		equal(t, "the chance that it falls", DropChance(e, MainHand), 0)
		b.takesUp(p, "")
		b.pass(2)
		equal(t, "the chance with an empty hand", DropChance(e, MainHand), usualDrop)
	})
}
