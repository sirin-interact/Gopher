package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// inTheNether runs a test in every version on a meadow where nobody becomes undead.
func inTheNether(t *testing.T, test func(t *testing.T, b *lab)) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			b.level = b.addLevel("minecraft:the_nether", 0)
			b.rules.off["minecraft:universal_anger"] = true
			test(t, b)
		})
	}
}

// netherModern reports whether the version is 26.1 or later.
func (b *lab) netherModern() bool { return b.data.Version.Data > 4671 }

// netherLoot counts how often each table is rolled.
type netherLoot struct {
	Loot
	rolls map[key.Key]int
}

func (l netherLoot) Roll(dst []item.Stack, table key.Key, x *loot.Context) ([]item.Stack, error) {
	l.rolls[table]++
	return l.Loot.Roll(dst, table, x)
}

func (b *lab) netherRolls() map[key.Key]int {
	rolls := map[key.Key]int{}
	b.env.Loot = netherLoot{b.env.Loot, rolls}
	return rolls
}

func (b *lab) netherGild(p *Player, name string) {
	st := item.Stack{}
	if name != "" {
		st = b.stack(name, 1)
	}
	p.Inventory.Set(inventorySlots[Head], st)
	p.wear(b.Entities)
}

func (b *lab) netherPiglin(x, z float64) (*entity.Entity, *Mob, *Piglin) {
	b.t.Helper()
	e, m := b.put("piglin", x, 64, z)
	e.Extra.PutBool("CanPickUpLoot", true)
	return e, m, m.Nature.(*Piglin)
}

// netherPen keeps all beings close together.
func (b *lab) netherPen() {
	b.blocks.Fill(-2, 64, -2, 11, 66, 11, "stone")
	b.blocks.Fill(-1, 64, -1, 10, 66, 10, "air")
}

func (b *lab) netherBaby(name string, x, z float64) (*entity.Entity, *Mob) {
	e, m := b.put(name, x, 64, z)
	b.SetGrowth(e, forever)
	return e, m
}

func (b *lab) netherHits(by, victim *entity.Entity, points float32) bool {
	b.t.Helper()
	LivingOf(victim).pause = 0
	kind := mobAttack
	if isPlayer(by) {
		kind = playerAttack
	}
	return b.Hurt(victim, Source{Type: b.Damage(kind).Type, By: by}, points)
}

func (b *lab) netherHeard(name string) (n int) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == key.MC(name) {
			n++
		}
	}
	return n
}

// --- barter -------------------------------------------------------------------------------------------------------------

func TestPiglinBarter(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		rolls := b.netherRolls()
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.netherGild(p, "golden_helmet")
		e, m, x := b.netherPiglin(0.5, 0.5)
		b.hold(p, "gold_ingot", 3)

		equal(t, "takes it", b.Interact(p, e, Touch{}), true)
		equal(t, "ingots left", p.Inventory.Get(p.Held).Count, 2)
		equal(t, "holds it", b.isItem(m.Gear[OffHand], piglinIngot), true)
		equal(t, "admires it", b.netherHeard("entity.piglin.admiring_item"), 1)
		equal(t, "takes a second one", b.Interact(p, e, Touch{}), false)
		equal(t, "ingots then", p.Inventory.Get(p.Held).Count, 2)
		b.pass(barterLooks - 1)
		equal(t, "rolls too early", rolls[barterTable], 0)
		equal(t, "is where it was", flat(e, p.Entity) > 1.5, true)
		b.audience.watchers = nil
		b.pass(2)
		equal(t, "rolls", rolls[barterTable], 1)
		if x, ok := last[*out.Animation](b.audience.watchers); !ok || x.Code != out.SwingOff {
			t.Error("nobody sees it throw")
		}
		equal(t, "hand is empty", m.Gear[OffHand].Count, 0)
		items := b.dropped()
		if len(items) != 1 || items["minecraft:gold_ingot"] != 0 {
			t.Errorf("it gave %v", items)
		}
		equal(t, "stays for ever", m.Stays, false)

		equal(t, "takes another one", b.Interact(p, e, Touch{}), true)
		b.pass(20)
		equal(t, "is hit", b.netherHits(p.Entity, e, 1), true)
		equal(t, "ingot is lost", m.Gear[OffHand].Count, 0)
		x.ticks = 0
		b.pass(barterLooks)
		equal(t, "rolls after a hit", rolls[barterTable], 1)
		b.SetTarget(e, nil, Forgotten)
		e.Body.Pos = plus(p.Body.Pos, geom.Vec3{X: 2}) // it may have walked away
		equal(t, "refuses", b.Interact(p, e, Touch{}), false)
		x.refuses, x.ticks = 0, 0
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{}) // it may have walked off
		equal(t, "takes them again", b.Interact(p, e, Touch{}), true)
		b.netherHits(p.Entity, e, 1000)
		b.pass(1)
		equal(t, "a dead one drops the ingot", b.dropped()["minecraft:gold_ingot"], 1)
		equal(t, "rolls at the end", rolls[barterTable], 1)
	})
}

func TestPiglinBarterFromTheGround(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		rolls := b.netherRolls()
		_, m, _ := b.netherPiglin(0.5, 0.5)
		m.SetBase(b.known.speed, 0)
		b.rules.off["minecraft:mob_griefing"] = true
		b.drop("gold_ingot", 3, 0.5, 64, 0.5)
		b.pass(3 * lookForItems)
		equal(t, "takes it against the rule", m.Gear[OffHand].Count, 0)
		p, _ := b.join("Anna", 0.5, 64, 32.5)
		b.netherGild(p, "golden_helmet")
		b.hold(p, "gold_ingot", 1)
		other, _, _ := b.netherPiglin(0.5, 30.5)
		equal(t, "takes it from a hand", b.Interact(p, other, Touch{}), true)
		b.exit(other, entity.Discarded)
		b.rules.off["minecraft:mob_griefing"] = false
		b.until("it takes one", 3*lookForItems, func() bool { return m.Gear[OffHand].Count == 1 })
		equal(t, "ingots on the ground", b.dropped()["minecraft:gold_ingot"], 2)
		first := b.until("it pays", barterLooks+1, func() bool { return rolls[barterTable] == 1 })
		equal(t, "it looks for", first, barterLooks)
		equal(t, "it takes the next one after", b.until("it takes one more", 3, func() bool { return m.Gear[OffHand].Count == 1 }), 0)
		equal(t, "from ingot to ingot", b.until("it pays again", barterLooks+1, func() bool { return rolls[barterTable] == 2 }), barterLooks)

		b.clearNether()
		young, m := b.netherBaby("piglin", 0.5, 0.5)
		young.Extra.PutBool("CanPickUpLoot", true)
		b.drop("gold_ingot", 2, 0.5, 64, 0.5)
		x := m.Nature.(*Piglin)
		b.until("the baby looks at one", 3, func() bool { return m.Gear[OffHand].Count == 1 && x.admires > 0 })
		b.pass(barterLooks)
		equal(t, "ingots in its hands", [2]int32{m.Gear[MainHand].Count, m.Gear[OffHand].Count}, [2]int32{1, 1})
		b.pass(barterLooks)
		equal(t, "stacks in its bag", len(b.bagged(young)), 1)
		equal(t, "rolls for the baby", rolls[barterTable], 2)
	})
}

func TestPiglinBarterInPeace(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.rules.difficulty = peaceful
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.hold(p, "gold_ingot", 3)
		e, _, x := b.netherPiglin(0.5, 0.5)
		x.away = 5
		equal(t, "barters while it shakes", b.Interact(p, e, Touch{}), false)
		x.away = 0
		equal(t, "barters", b.Interact(p, e, Touch{}), true)
	})
}

// TestBarterTable compares what comes out with the weights that the data files have.
func TestBarterTable(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		text, ok := b.data.Files("data/minecraft/loot_table/gameplay/piglin_bartering.json")
		if !ok {
			t.Fatal("no table")
		}
		var table struct {
			Pools []struct {
				Entries []struct {
					Name   string
					Weight int
				}
			}
		}
		if err := json.Unmarshal(text, &table); err != nil {
			t.Fatal(err)
		}
		want, sum := map[string]int{}, 0
		for _, x := range table.Pools[0].Entries {
			want[x.Name] += max(x.Weight, 1)
			sum += max(x.Weight, 1)
		}
		e, _, _ := b.netherPiglin(0.5, 0.5)
		const rolls = 50000
		got := map[string]int{}
		for range rolls {
			list := b.roll(e, barterTable, Occasion{})
			if len(list) != 1 || list[0].Count < 1 {
				t.Fatalf("one roll gives %v", list)
			}
			name := string(b.data.Items[list[0].Item].Key)
			if name == "minecraft:enchanted_book" {
				name = "minecraft:book"
			}
			got[name]++
		}
		for name, weight := range want {
			share := float64(weight) / float64(sum)
			if spread := 5 * math.Sqrt(share*(1-share)/rolls); math.Abs(float64(got[name])/rolls-share) > spread {
				t.Errorf("%s: %d of %d, want a share of %.4f", name, got[name], rolls, share)
			}
		}
		equal(t, "kinds of things", len(got), len(want))
	})
}

// netherKills is a listener that kills everybody who changes gear.
type netherKills struct {
	Quiet
	b *lab
}

func (netherKills) Dresses() bool { return true }

func (x netherKills) Dressed(e *entity.Entity, _ []uint8, _, _ []item.Stack) { x.b.Kill(e) }

func TestPiglinRefusesIngots(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.hold(p, "gold_ingot", 64)
		for _, c := range []struct {
			what string
			is   func(e *entity.Entity, m *Mob, x *Piglin)
		}{
			{"a baby", func(e *entity.Entity, _ *Mob, _ *Piglin) { b.SetGrowth(e, forever) }},
			{"on the run", func(_ *entity.Entity, _ *Mob, x *Piglin) { x.runsFrom(p.Entity, 9, 12) }},
			{"admiring something", func(_ *entity.Entity, m *Mob, x *Piglin) { m.Gear[OffHand], x.admires = b.stack("gold_ingot", 1), 9 }},
			{"hit a while ago", func(_ *entity.Entity, _ *Mob, x *Piglin) { x.refuses = 9 }},
		} {
			e, m, x := b.netherPiglin(0.5, 0.5)
			c.is(e, m, x)
			had := p.Inventory.Get(p.Held).Count
			equal(t, "one that is "+c.what+" barters", b.Interact(p, e, Touch{}), false)
			equal(t, "ingots after one that is "+c.what, p.Inventory.Get(p.Held).Count, had)
			b.clearNether()
		}
		e, m, _ := b.netherPiglin(0.5, 0.5)
		m.Still = true
		had := p.Inventory.Get(p.Held).Count
		equal(t, "one without a will takes the ingot", b.Interact(p, e, Touch{}), true)
		b.pass(2 * barterLooks)
		equal(t, "ingots after it", p.Inventory.Get(p.Held).Count, had-1)
		equal(t, "it keeps the ingot", m.Gear[OffHand].Count, 1)
	})
}

// TestPiglinIsCalmedByIngots has a player without gold, whom piglins attack.
func TestPiglinIsCalmedByIngots(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.hold(p, "gold_ingot", 2)
		e, m, x := b.netherPiglin(0.5, 0.5)
		b.until("it attacks", 200, func() bool { return p.Health < 20 })
		equal(t, "barters", b.Interact(p, e, Touch{}), true)
		equal(t, "ingots", p.Inventory.Get(p.Held).Count, 1)
		b.pass(2)
		b.SetHealth(p.Entity, 20)
		b.until("it has looked at the ingot", barterLooks+5, func() bool { return x.admires == 0 })
		equal(t, "health of the player", p.Health, float32(20))
		b.until("it attacks again", 100, func() bool { return m.mind.target == p.ID })
	})
}

func TestPiglinAdmires(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		_, z := b.put("zombified_piglin", 4.5, 64, 0.5)
		z.Still = true
		e, m, x := b.netherPiglin(0.5, 0.5)
		piglinAdmiring(b.Entities, e, m, x, b.stack("clock", 1))
		e.Body.Vel.X = 0.1
		for range barterLooks - 1 {
			if b.pass(1); m.mind.target != 0 || x.runs > 0 || math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5) > 0.5 {
				t.Fatalf("at %v it hunts %d and runs for %d ticks", e.Body.Pos, m.mind.target, x.runs)
			}
		}
		if e.Body.Rot.Pitch < 10 {
			t.Errorf("it looks at %v, not at what it holds", e.Body.Rot)
		}
		b.netherHits(p.Entity, e, 1)
		equal(t, "clocks in its hands", [2]int32{m.Gear[MainHand].Count, m.Gear[OffHand].Count}, [2]int32{1, 0})
	})
}

func TestPiglinBarterEndsWithIt(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		rolls := b.netherRolls()
		e, m, x := b.netherPiglin(0.5, 0.5)
		piglinAdmiring(b.Entities, e, m, x, b.stack("gold_ingot", 1))
		b.env.Listener = netherKills{b: b}
		b.pass(barterLooks + 1)
		equal(t, "dead", m.Dead(), true)
		equal(t, "rolls for a dead one", rolls[barterTable], 0)

		b.env.Listener = Quiet{}
		e, m, x = b.netherPiglin(4.5, 0.5)
		piglinAdmiring(b.Entities, e, m, x, b.stack("clock", 1))
		b.env.Listener = netherKills{b: b}
		b.pass(barterLooks + 1)
		equal(t, "clocks that a dead one leaves", b.dropped()["minecraft:clock"], 1)
	})
}

// TestPiglinThrows looks where the pay for an ingot flies.
func TestPiglinThrows(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			what       string
			mode       Mode
			wall, seen bool
		}{{what: "one that it sees", seen: true}, {what: "a spectator", mode: Spectator}, {what: "one behind a wall", wall: true}} {
			wall := "air"
			if c.wall {
				wall = "stone"
			}
			b.blocks.Fill(-8, 64, 4, 8, 68, 4, wall)
			p, _ := b.join("Anna", 0.5, 64, 8.5)
			p.Mode = c.mode
			b.netherGild(p, "golden_helmet")
			to := 0
			for range 30 {
				e, m, x := b.netherPiglin(0.5, 0.5)
				piglinAdmiring(b.Entities, e, m, x, b.stack("gold_ingot", 1))
				x.admires = 1
				b.pass(1)
				equal(t, "things that it throws", len(b.dropped()), 1)
				for o := range b.level.Ents.(*entity.Index).All() {
					if _, ok := o.Logic.(*Item); ok {
						near(t, "speed", math.Sqrt(o.Body.Vel.Squared()), barterThrows)
						to += int(switched(math.Abs(o.Body.Vel.X) < 1e-9 && math.Abs(o.Body.Vel.Z-8*o.Body.Vel.Y) < 1e-9))
					}
				}
				b.clearNether()
			}
			if (to == 30) != c.seen {
				t.Errorf("%d of 30 fly to %s", to, c.what)
			}
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

// --- what piglins take --------------------------------------------------------------------------------------------------

func TestPiglinPicksUp(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name, holds, wears string
			baby               bool
			slot               uint8 // where it ends, 255 for the bag, 254 for eaten, 253 for not at all
		}{
			{name: "gold_nugget", slot: MainHand}, {name: "gold_nugget", holds: "iron_sword", slot: 255}, {name: "gold_block", slot: MainHand}, {name: "gold_block", holds: "iron_sword", slot: MainHand},
			{name: "gold_block", holds: "golden_sword", slot: 255}, {name: "porkchop", slot: 254}, {name: "dirt", slot: MainHand}, {name: "dirt", holds: "iron_sword", slot: 253},
			{name: "leather", slot: MainHand}, {name: "shield", holds: "iron_sword", slot: OffHand},
			{name: "golden_helmet", slot: Head}, {name: "golden_boots", wears: "iron_boots", slot: Feet}, {name: "iron_boots", slot: Feet}, {name: "iron_boots", wears: "golden_boots", slot: 253},
			{name: "golden_sword", slot: MainHand}, {name: "golden_sword", holds: "iron_sword", slot: MainHand}, {name: "iron_sword", holds: "golden_sword", slot: 253},
			{name: "iron_sword", holds: "stone_sword", slot: MainHand}, {name: "crossbow", holds: "golden_sword", slot: MainHand}, {name: "golden_sword", holds: "crossbow", slot: 255},
			{name: "golden_axe", holds: "golden_sword", slot: MainHand}, {name: "golden_spear", holds: "golden_sword", slot: MainHand}, {name: "golden_spear", holds: "crossbow", slot: 255},
			{name: "dirt", baby: true, slot: MainHand}, {name: "dirt", holds: "golden_sword", baby: true, slot: 253}, {name: "leather", baby: true, slot: 253}, {name: "golden_helmet", baby: true, slot: Head},
			{name: "crossbow", holds: "golden_sword", baby: true, slot: 253}, {name: "gold_ingot", holds: "golden_sword", baby: true, slot: MainHand}, {name: "golden_spear", holds: "golden_sword", baby: true, slot: MainHand},
		} {
			e, m, x := b.netherPiglin(0.5, 0.5)
			if c.baby {
				b.SetGrowth(e, forever)
			}
			if c.holds != "" {
				b.rearm(e, m, MainHand, b.stack(c.holds, 1))
			}
			if c.wears != "" {
				b.rearm(e, m, Feet, b.stack(c.wears, 1))
			}
			b.drop(c.name, 1, 0.5, 64, 0.5)
			b.pass(barterLooks + 3*lookForItems)
			got, want := uint8(253), b.stack(c.name, 1).Item
			switch {
			case b.dropped()["minecraft:"+c.name] > 0:
			case len(b.bagged(e)) == 1 && b.bagged(e)[0].Item == want:
				got = 255
			case x.sated > 0:
				got = 254
			default:
				for slot, st := range m.Gear {
					if st.Count > 0 && st.Item == want {
						got = uint8(slot)
					}
				}
			}
			if got != c.slot || m.Stays != (c.slot != 253 && c.slot != 254) {
				t.Errorf("%+v: it ends in %d, stays %v", c, got, m.Stays)
			}
			bag := b.bagged(e)
			if put := len(bag) == 1 && b.data.Items[bag[0].Item].Key == "minecraft:golden_sword"; put != (c.baby && c.slot == MainHand && c.holds != "") && c.name != "golden_sword" {
				t.Errorf("%+v: it has put its sword away: %v", c, put)
			}
			b.clearNether()
		}
	})
}

// clearNether takes away everybody but players.
func (b *lab) clearNether() {
	var list []*entity.Entity
	for e := range b.level.Ents.(*entity.Index).All() {
		if !isPlayer(e) {
			list = append(list, e)
		}
	}
	for _, e := range list {
		b.exit(e, entity.Discarded)
	}
}

func TestPiglinIsSated(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.netherPiglin(0.5, 0.5)
		eats := func(ticks int) int32 {
			for range ticks {
				b.netherMoves(b.of("piglin")[0], geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				b.pass(1)
			}
			return 5 - b.dropped()["minecraft:porkchop"]
		}
		b.drop("porkchop", 5, 0.5, 64, 0.5)
		equal(t, "porkchops at first", eats(piglinHungry-10), 1)
		equal(t, "porkchops later", eats(piglinHungry), 2)
	})
}

func TestPiglinSeesGold(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name  string
			at    float64
			wall  string
			calls int // in 30 ticks
		}{{"near", 8.9, "air", 0}, {"far", 9.4, "air", 15}, {"behind glass", 5.5, "glass", 0}} {
			b.clearNether()
			b.blocks.Fill(3, 64, -3, 3, 66, 3, "air")
			b.blocks.Fill(3, 64, -3, 3, 66, 3, c.wall)
			_, m, x := b.netherPiglin(0.5, 0.5)
			m.kind.goals = nil
			b.drop("gold_ingot", 1, 0.5+c.at, 64, 0.5)
			b.pass(brainLooks)
			b.audience.near = nil
			moody := 0
			for range 30 {
				if b.pass(1); x.admires > 0 {
					moody++
				}
			}
			equal(t, "calls for gold that is "+c.name, b.netherHeard("entity.piglin.admiring_item"), c.calls)
			equal(t, "in the mood for gold that is "+c.name, moody, map[string]int{"near": 30, "far": 15}[c.name])
		}
	})
}

func TestPiglinGivesUpOnGold(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(3, 58, -48, 6, 63, 48, "air")
		e, m, x := b.netherPiglin(0.5, 0.5)
		b.drop("gold_block", 1, 7.4, 64, 0.5)
		b.until("it goes there", 100, func() bool { return x.admires > 0 })
		equal(t, "ticks until it gives up", b.until("it gives up", 400, func() bool { return x.admires == 0 }), 203)
		b.pass(4)
		equal(t, "still goes", m.mind.goals&(1<<6), 0)
		equal(t, "ticks until it tries again", 4+b.until("it tries again", 400, func() bool { return x.admires > 0 }), 201)
		equal(t, "gold that it has", len(b.bagged(e)), 0)
	})
}

func TestPiglinBag(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 9.5)
		b.netherGild(p, "golden_helmet")
		e, m, x := b.netherPiglin(0.5, 0.5)
		b.rearm(e, m, MainHand, b.stack("golden_sword", 1))
		for _, name := range []string{"clock", "bell", "gold_block", "raw_gold", "golden_apple", "golden_carrot", "gold_ore"} {
			x.stows(b.Entities, e, m, b.stack(name, 1), 0)
		}
		x.stows(b.Entities, e, m, b.stack("golden_boots", 1), 0) // which it puts on
		x.stows(b.Entities, e, m, b.stack("golden_horse_armor", 1), 0)
		equal(t, "takes more kinds", x.takes(b.Entities, e, m, b.stack("gilded_blackstone", 1), normal), false)
		equal(t, "takes more of the same", x.takes(b.Entities, e, m, b.stack("clock", 1), normal), true)
		equal(t, "takes ingots", x.takes(b.Entities, e, m, b.stack("gold_ingot", 1), normal), true)
		saved := b.again(e)
		list, _ := saved.List("Inventory")
		equal(t, "stacks in the file", list.Len(), bags["Piglin"])

		x.stows(b.Entities, e, m, b.stack("clock", 3), 0)
		equal(t, "clocks", b.bagged(e)[0].Count, 4)
		x.stows(b.Entities, e, m, b.stack("light_weighted_pressure_plate", 2), 0)
		equal(t, "what finds no room", b.dropped()["minecraft:light_weighted_pressure_plate"], 2)
		b.netherHits(p.Entity, e, 1000)
		b.pass(1)
		equal(t, "stacks that a dead one has", len(b.bagged(e)), 0)
		items := b.dropped()
		if items["minecraft:clock"] != 4 || items["minecraft:gold_ore"] != 1 {
			t.Errorf("the dead one left %v", items)
		}
	})
}

func TestPiglinSaved(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, saved := range []*nbt.Compound{
			nbt.NewCompound().Put("id", "minecraft:piglin").PutBool("IsBaby", true).PutBool("CannotHunt", true).PutBool("IsImmuneToZombification", true).Put("TimeInOverworld", int32(7)).
				Put("Inventory", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:clock").Put("count", int32(2)), nbt.NewCompound().Put("id", "other:thing").Put("count", int32(1)))),
			nbt.NewCompound().Put("id", "minecraft:piglin_brute").Put("TimeInOverworld", int32(9)).Put("Brain", nbt.NewCompound().Put("memories", nbt.NewCompound().
				Put("minecraft:home", nbt.NewCompound().Put("value", nbt.NewCompound().Put("dimension", "minecraft:the_nether").Put("pos", []int32{1, 64, 2}))))),
			nbt.NewCompound().Put("id", "minecraft:hoglin").Put("Age", int32(-100)).PutBool("CannotBeHunted", true).PutBool("IsImmuneToZombification", true).Put("TimeInOverworld", int32(7)),
			nbt.NewCompound().Put("id", "minecraft:zoglin").PutBool("IsBaby", true),
			nbt.NewCompound().Put("id", "minecraft:zombified_piglin").PutBool("IsBaby", true).PutBool("CanPickUpLoot", true),
		} {
			saved.Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 64, Z: 2.5})).Put("UUID", []int32{1, 2, 3, 4})
			e, err := b.Load(saved.Clone())
			if err != nil {
				t.Fatal(err)
			}
			again := b.again(e)
			for name, v := range saved.All() {
				if got, _ := again.Get(name); !nbt.Equal(got, v) {
					t.Errorf("%s: %s is %v, want %v", b.data.Entities[e.Type].Key, name, got, v)
				}
			}
			more := map[key.Key]float64{"minecraft:piglin": piglinBabySpeed, "minecraft:zombified_piglin": babySpeed}[b.data.Entities[e.Type].Key]
			m := e.Logic.(*Mob)
			near(t, "speed", m.Value(b.known.speed), m.Base(b.known.speed)*(1+more))
		}
	})
}

func TestPiglinHoldsWhatItAdmiredBefore(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		rolls := b.netherRolls()
		e, m, x := b.netherPiglin(0.5, 0.5)
		piglinAdmiring(b.Entities, e, m, x, b.stack("gold_ingot", 1))
		b.pass(5)
		saved := b.Save(e)
		b.exit(e, entity.Unloaded)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(again, b.level); err != nil {
			t.Fatal(err)
		}
		b.pass(barterLooks + 1)
		equal(t, "rolls after it was loaded", rolls[barterTable], 1)
		equal(t, "hand", again.Logic.(*Mob).Gear[OffHand].Count, 0)
	})
}

// TestPiglinOffHand has piglins that come with something in the other hand and look at nothing.
func TestPiglinOffHand(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		rolls := b.netherRolls()
		for _, c := range []struct {
			name, holds string
			baby        bool
			slot        uint8 // 255 for the bag, 253 for nowhere
			rolls       int
		}{
			{name: "gold_ingot", holds: "iron_sword", slot: 253, rolls: 1}, {name: "gold_ingot", baby: true, slot: MainHand}, {name: "clock", holds: "iron_sword", slot: MainHand},
			{name: "clock", holds: "golden_sword", slot: 255}, {name: "dirt", holds: "iron_sword", slot: 255}, {name: "totem_of_undying", holds: "crossbow", slot: 255}, {name: "dirt", slot: MainHand},
			{name: "golden_helmet", holds: "iron_sword", slot: Head}, {name: "crossbow", holds: "golden_sword", slot: MainHand}, {name: "shield", holds: "iron_sword", slot: OffHand},
		} {
			clear(rolls)
			gear := nbt.NewCompound().Put("offhand", nbt.NewCompound().Put("id", "minecraft:"+c.name).Put("count", int32(1)))
			if c.holds != "" {
				gear.Put("mainhand", nbt.NewCompound().Put("id", "minecraft:"+c.holds).Put("count", int32(1)))
			}
			e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:piglin").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).PutBool("IsBaby", c.baby).Put("equipment", gear))
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Enter(e, b.level); err != nil {
				t.Fatal(err)
			}
			b.pass(2)
			got, want, m := uint8(253), b.stack(c.name, 1).Item, e.Logic.(*Mob)
			for slot, st := range m.Gear {
				if st.Count > 0 && st.Item == want {
					got = uint8(slot)
				}
			}
			if bag := b.bagged(e); len(bag) == 1 && bag[0].Item == want {
				got = 255
			}
			if got != c.slot || rolls[barterTable] != c.rolls {
				t.Errorf("%+v: it ends in %d after %d rolls", c, got, rolls[barterTable])
			}
			b.clearNether()
		}
	})
}

func TestPiglinBirth(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		const n = 3000
		got := map[string]float64{}
		for range n {
			e := b.Spawn(b.level, b.Types.ID("minecraft:piglin"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
			m := e.Logic.(*Mob)
			if m.Baby() {
				got["babies"]++
				if m.Gear != [gearSlots]item.Stack{} {
					t.Fatal("a baby with gear")
				}
			} else {
				got[string(b.data.Items[m.Gear[MainHand].Item].Key)]++
				for slot := Feet; slot <= Head; slot++ {
					if m.Gear[slot].Count > 0 {
						got["armor"]++
					}
				}
			}
			b.exit(e, entity.Discarded)
		}
		grown := n - got["babies"]
		for name, want := range map[string]float64{"babies": n * babyPiglins, "minecraft:crossbow": grown * 0.5, "minecraft:golden_sword": grown * 0.45,
			"minecraft:golden_spear": grown * 0.05, "armor": 4 * grown * piglinArmor} {
			if math.Abs(got[name]-want) > 5*math.Sqrt(want) {
				t.Errorf("%s: %v of %d, want about %.0f", name, got[name], n, want)
			}
		}
	})
}

// --- anger --------------------------------------------------------------------------------------------------------------

func TestPiglinTempers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-4, 64, 6, 4, 67, 6, "stone")
		for _, c := range []struct {
			what                    string
			gilded, head, invisible bool
			does                    func(p *Player, e *entity.Entity)
			open, hidden, young     bool // who is angry: one that sees the player, one that does not, a baby
		}{
			{what: "nothing", open: true},
			{what: "wears gold", gilded: true},
			{what: "opens a chest", gilded: true, does: func(p *Player, _ *entity.Entity) { b.AngerPiglins(p, geom.BlockPos{}, true) }, open: true, hidden: true},
			{what: "breaks gold", gilded: true, does: func(p *Player, _ *entity.Entity) { b.AngerPiglins(p, geom.BlockPos{}, false) }, open: true, hidden: true},
			{what: "breaks gold unseen", gilded: true, invisible: true, does: func(p *Player, _ *entity.Entity) { b.AngerPiglins(p, geom.BlockPos{}, false) }},
			{what: "destroys a minecart with a chest", gilded: true, does: func(p *Player, _ *entity.Entity) { b.netherWrecks(p, "chest_minecart") }, open: true, hidden: true},
			{what: "destroys a boat with a chest", gilded: true, does: func(p *Player, _ *entity.Entity) { b.netherWrecks(p, "oak_chest_boat") }, open: true, hidden: true},
			{what: "destroys a minecart with a hopper", gilded: true, does: func(p *Player, _ *entity.Entity) { b.netherWrecks(p, "hopper_minecart") }},
			{what: "destroys a boat", gilded: true, does: func(p *Player, _ *entity.Entity) { b.netherWrecks(p, "oak_boat") }},
			{what: "hits one", gilded: true, does: func(p *Player, e *entity.Entity) { b.netherHits(p.Entity, e, 1) }, open: true, hidden: true},
			{what: "hits a baby", gilded: true, does: func(p *Player, _ *entity.Entity) {
				for _, e := range b.of("piglin") {
					if e.Logic.(*Mob).Baby() {
						b.netherHits(p.Entity, e, 1)
					}
				}
			}, open: true, hidden: true},
			{what: "kills one", gilded: true, does: func(p *Player, _ *entity.Entity) {
				victim, _, _ := b.netherPiglin(3.5, 2.5)
				b.pass(2 * brainLooks)
				b.netherHits(p.Entity, victim, 1000)
			}, open: true, hidden: true},
		} {
			p, _ := b.join("Anna", 0.5, 64, 2.5)
			if c.gilded {
				b.netherGild(p, "golden_helmet")
			}
			p.SetFlag(b.known.flags, flagInvisible, c.invisible)
			open, om, _ := b.netherPiglin(0.5, -4.5)
			hidden, hm, _ := b.netherPiglin(0.5, 9.5)
			young, ym := b.netherBaby("piglin", 6.5, -4.5)
			seen := map[*Mob]bool{}
			for i := range 100 {
				if i == 2*brainLooks && c.does != nil { // before their first look they call nobody
					c.does(p, open)
				}
				b.pass(1)
				for _, m := range []*Mob{om, hm, ym} {
					seen[m] = seen[m] || m.mind.target == p.ID
				}
				b.netherMoves(hidden, geom.Vec3{X: 0.5, Y: 64, Z: 9.5})
				b.netherMoves(open, geom.Vec3{X: 0.5, Y: 64, Z: -4.5})
				b.netherMoves(young, geom.Vec3{X: 6.5, Y: 64, Z: -4.5})
				p.Health = 20
			}
			if seen[om] != c.open || seen[hm] != c.hidden || seen[ym] != c.young {
				t.Errorf("%s: open %v, hidden %v, young %v", c.what, seen[om], seen[hm], seen[ym])
			}
			b.clearNether()
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

// netherWrecks lets a player destroy a new vehicle.
func (b *lab) netherWrecks(p *Player, name string) {
	e := b.Launch(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 2.5, Y: 64, Z: 2.5}, 0)
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 1000)
	equal(b.t, name+" is left", alive(e), false)
}

// netherMoves puts somebody back to a place.
func (b *lab) netherMoves(e *entity.Entity, at geom.Vec3) {
	if alive(e) {
		edit(e, func(x *entity.Body) { x.Pos, x.Vel = at, geom.Vec3{} })
		b.level.Ents.(*entity.Index).Moved(e)
	}
}

func TestPiglinAngerEnds(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		b.netherGild(p, "golden_helmet")
		p.Invulnerable = true
		e, m, x := b.netherPiglin(0.5, 0.5)
		b.AngerPiglins(p, geom.BlockPos{}, true)
		b.until("it is angry", 10, func() bool { return m.mind.target == p.ID })
		b.drop("gold_ingot", 1, e.Body.Pos.X, 64, e.Body.Pos.Z)
		b.until("gold distracts it", 60, func() bool { return x.admires > 0 })
		b.until("it goes on afterwards", barterLooks+60, func() bool { return m.mind.target == p.ID })
		b.until("the anger is over", piglinAngry, func() bool { return m.mind.target == 0 && x.ticks == 0 })
		b.pass(20)
		equal(t, "target", m.mind.target, entity.ID(0))

		b.netherHits(p.Entity, e, 1)
		b.pass(4)
		equal(t, "hits back", m.mind.target, p.ID)
		b.drop("gold_block", 1, e.Body.Pos.X, 64, e.Body.Pos.Z)
		b.pass(60)
		equal(t, "gold does not distract one that was hurt", m.mind.target, p.ID)

		b.clearNether()
		foe, f := b.put("cow", 0.5, 64, 4.5)
		f.Still = true
		e, m, _ = b.netherPiglin(0.5, 0.5)
		b.netherHits(foe, e, 1)
		b.pass(4)
		b.rules.off["minecraft:mob_griefing"] = true
		b.drop("gold_block", 1, 0.5, 64, -4.5)
		for range 60 {
			f.Health = 10
			if b.pass(1); m.mind.target != foe.ID {
				t.Fatal("gold distracts one that a cow has hurt")
			}
		}
		b.rules.off["minecraft:mob_griefing"] = false

		b.clearNether()
		_, m, _ = b.netherPiglin(0.5, 0.5)
		b.netherGild(p, "")
		b.until("it hates those without gold", 200, func() bool { return m.mind.target == p.ID })
		b.netherGild(p, "golden_helmet")
		b.pass(brainLooks)
		equal(t, "it lets go of one that puts gold on", m.mind.target, entity.ID(0))

		b.netherGild(p, "")
		b.until("it hates those without gold again", 200, func() bool { return m.mind.target == p.ID })
		b.AngerPiglins(p, geom.BlockPos{}, false)
		b.netherGild(p, "golden_helmet")
		b.pass(2 * brainLooks)
		equal(t, "it minds more than the gold", m.mind.target, p.ID)
	})
}

func TestPiglinGrudges(t *testing.T) {
	a, b := &entity.Entity{ID: 1}, &entity.Entity{ID: 2}
	type hit struct {
		by  *entity.Entity
		why Aim
	}
	for _, c := range []struct {
		hits []hit
		want piglinGrudge
	}{
		{[]hit{{a, ForOthers}}, piglinGrudge{at: 1, why: ForOthers}},
		{[]hit{{a, ForOthers}, {b, AtPrey}}, piglinGrudge{at: 2, why: AtPrey}},
		{[]hit{{a, ForOthers}, {b, AtAttacker}}, piglinGrudge{at: 2, why: AtAttacker}},
		{[]hit{{a, AtAttacker}, {b, ForOthers}}, piglinGrudge{at: 1, why: AtAttacker}},
		{[]hit{{a, AtAttacker}, {b, AtAttacker}}, piglinGrudge{at: 2, why: AtAttacker}},
	} {
		var x piglinGrudge
		for _, h := range c.hits {
			x.bears(h.by, h.why)
		}
		c.want.ticks = piglinAngry
		equal(t, fmt.Sprint("grudge after ", c.hits), x, c.want)
		x.ticks = 0
		x.bears(b, ForOthers)
		equal(t, "grudge after an old one", x, piglinGrudge{at: 2, why: ForOthers, ticks: piglinAngry})
	}
}

func TestPiglinHeadHides(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for name, reach := range map[string]float64{"piglin": 16, "piglin_brute": 12} {
			for _, c := range []struct {
				head string
				far  float64
				want bool
			}{{"", reach - 2, true}, {"piglin_head", reach - 2, false}, {"piglin_head", reach/2 - 1, true}} {
				p, _ := b.join("Anna", 0.5, 64, c.far+0.5)
				b.netherGild(p, c.head)
				e, m := b.put(name, 0.5, 64, 0.5)
				seen := false
				for range 150 {
					b.pass(1)
					seen = seen || m.mind.target == p.ID
					b.netherMoves(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
					p.Health = 20
				}
				if seen != c.want {
					t.Errorf("%s notices one with %q at %v: %v", name, c.head, c.far, seen)
				}
				b.clearNether()
				b.exit(p.Entity, entity.Unloaded)
			}
		}
	})
}

func TestPiglinAttacksWithers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, f := b.put("wither_skeleton", 6.5, 64, 0.5)
		f.Still = true
		_, m, _ := b.netherPiglin(0.5, 0.5)
		_, brute := b.put("piglin_brute", 0.5, 64, 4.5)
		young, ym := b.netherBaby("piglin", 4.5, 0.5)
		b.until("both hunt it", 300, func() bool { return m.mind.target == foe.ID && brute.mind.target == foe.ID })
		b.until("the baby runs", 100, func() bool { return flat(young, foe) > 8 })
		equal(t, "target of the baby", ym.mind.target, entity.ID(0))
	})
}

func TestBruteSeesWithersApart(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, f := b.put("wither_skeleton", 6.5, 64, 0.5)
		f.Still = true
		_, m := b.put("piglin_brute", 0.5, 64, 0.5)
		x := m.Nature.(*Brute)
		x.awake, x.looks = true, [2]int32{1, 10}
		b.pass(9)
		equal(t, "target after its first look", m.mind.target, entity.ID(0))
		b.pass(1)
		equal(t, "target after its second look", m.mind.target, foe.ID)
	})
}

func TestNetherWithRiders(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		cow, c := b.put("cow", 4.5, 64, 0.5)
		c.Still = true
		e, m := b.put("zoglin", 0.5, 64, 0.5)
		o, r := b.put("chicken", 0.5, 66, 0.5)
		r.Invulnerable = true
		equal(t, "the chicken rides", b.Seat(o, e), true)
		b.until("it hunts others than a chicken that nobody may hunt", 60, func() bool { return m.mind.target == cow.ID })
		r.Invulnerable = false
		b.until("it hunts the chicken that it carries", 60, func() bool { return m.mind.target == o.ID })
		b.pass(60)
		equal(t, "health of the chicken", r.Health, float32(4))
		b.clearNether()

		calf, _ := b.netherBaby("hoglin", 0.5, 0.5)
		e, m = b.netherBaby("piglin", 0.5, 0.5)
		equal(t, "the piglin rides", b.Seat(e, calf), true)
		m.Nature.(*Piglin).rides = 1000
		walks := false
		for range 400 {
			b.pass(1)
			walks = walks || math.Hypot(calf.Body.Pos.X-0.5, calf.Body.Pos.Z-0.5) > 0.5
			equal(t, "ways that a small piglin chooses on a calf", len(m.mind.way), 0)
		}
		equal(t, "the calf walks", walks, true)
	})
}

// TestNetherLooksAtOthers puts somebody beside those of the Nether, or farther away. After the first look the body has followed, and the
// head stays where it is.
func TestNetherLooksAtOthers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"piglin", "piglin_brute", "hoglin", "zoglin"} {
			for _, near := range []bool{true, false} {
				mate := "cow"
				if name == "zoglin" {
					mate = "zoglin"
				}
				o, x := b.put(mate, 5.5, 64, 0.5)
				if x.Still = true; !near {
					b.netherMoves(o, geom.Vec3{X: 9.5, Y: 64, Z: 0.5})
				}
				e, m := b.put(name, 0.5, 64, 0.5)
				m.SetBase(b.known.speed, 0)
				looks := 0
				for range 4000 {
					if b.pass(1); math.Abs(float64(between180(e.Body.HeadYaw+90))) < 5 {
						looks++
					}
				}
				if near && looks < 3800 || !near && (looks > 0 || e.Body.HeadYaw != 0) {
					t.Errorf("a %s looks at a %s for %d of 4000 ticks, near: %v", name, mate, looks, near)
				}
				b.clearNether()
			}
		}
	})
}

// TestNetherVisitsOthers counts how often the first walk leads to somebody who stands around.
func TestNetherVisitsOthers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name, mate  string
			reach       int32
			least, most int
		}{{"piglin", "piglin", netherJoins, 6, 40}, {"piglin_brute", "piglin_brute", netherJoins, 6, 40}, {"hoglin", "cow", netherVisits, 6, 40}, {"piglin", "cow", netherVisits, 6, 40}, {"piglin_brute", "cow", netherVisits, 0, 3}} {
			visits := 0
			for range 60 {
				o, x := b.put(c.mate, 6.5, 64, 0.5)
				x.Still = true
				_, m := b.put(c.name, 0.5, 64, 0.5)
				mind := m.Nature.(netherMinded).mind()
				b.pass(1)
				mind.pauses, mind.blinks = netherPauses, 1
				b.until("it walks", 400, func() bool { return m.mind.at < len(m.mind.way) })
				if to := m.mind.goal; to == o.Body.Pos {
					visits++
				}
				b.clearNether()
			}
			if visits < c.least || visits > c.most {
				t.Errorf("a %s goes to a %s in %d of 60 walks", c.name, c.mate, visits)
			}
		}
	})
}

// TestNetherStrollsToTheEnd checks that a stroll leads to the block that it is for, and not to the one before.
func TestNetherStrollsToTheEnd(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"piglin", "piglin_brute", "hoglin", "zoglin"} {
			for range 10 {
				_, m := b.put(name, 0.5, 64, 0.5)
				b.until("it strolls", 400, func() bool { return m.mind.at < len(m.mind.way) })
				if end := m.mind.way[len(m.mind.way)-1]; end != blockAt(m.mind.goal) {
					t.Errorf("the stroll of a %s to %v ends at %v", name, m.mind.goal, end)
				}
				b.clearNether()
			}
		}
	})
}

// TestHoglinKeepsAwayFromPiglins lets hoglins stroll beside somebody who does not move. A grown one that stands close to a grown piglin
// leaves at once, and never comes closer.
func TestHoglinKeepsAwayFromPiglins(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			mate               string
			calf, young, shies bool
		}{{mate: "piglin", shies: true}, {mate: "piglin", calf: true}, {mate: "piglin", young: true}, {mate: "piglin_brute"}} {
			rests, closer := 0, 0
			for range 12 {
				o, x := b.put(c.mate, 5.5, 64, 0.5)
				if x.Still = true; c.young {
					b.SetGrowth(o, forever)
				}
				e, m := b.put("hoglin", 0.5, 64, 0.5)
				if c.calf {
					b.SetGrowth(e, forever)
				}
				b.pass(brainLooks + 2)
				rest := 0
				for range 600 {
					near, stood := between(o.Body.Pos, e.Body.Pos), m.mind.at >= len(m.mind.way)
					b.pass(1)
					if near >= 7.5*7.5 || !stood {
						rest = 0
						continue
					}
					if rest++; rest == 9 {
						rests++
					}
					if m.mind.at < len(m.mind.way) && between(m.mind.goal, o.Body.Pos) < near {
						closer++
					}
				}
				b.clearNether()
			}
			if c.shies != (rests+closer == 0) {
				t.Errorf("a hoglin beside a %s, calf: %v, young: %v: %d rests, %d walks towards it", c.mate, c.calf, c.young, rests, closer)
			}
		}
	})
}

// TestNetherYoung lets two in love come together, and counts the ticks until their young is born.
func TestNetherYoung(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		born := func(name string, apart float64) (after int, near float64) {
			defer b.clearNether()
			e, m := b.put(name, 0.5, 64, 0.5)
			o, x := b.put(name, 0.5+apart, 64, 0.5)
			m.Love, x.Love = inLove, inLove
			for after < 400 && len(b.of(name)) == 2 {
				near = math.Sqrt(between(e.Body.Pos, o.Body.Pos))
				b.pass(1)
				after++
			}
			return after, near
		}
		if after, _ := born("strider", 2); after < 58 || after > 64 {
			t.Errorf("striders side by side have a young after %d ticks", after)
		}
		if after, near := born("strider", 7.5); after < 80 || after > 105 || near < 2.9 {
			t.Errorf("striders who have to walk have a young after %d ticks, %v blocks from each other", after, near)
		}
		least, most := 400, 0
		for range 24 {
			after, near := born("hoglin", 5)
			if least, most = min(least, after), max(most, after); near < 1.9 || near > 3 {
				t.Errorf("the hoglins are %v blocks from each other", near)
			}
		}
		if least < hoglinCourting-2 || least > hoglinCourting+25 || most < hoglinCourting+30 || most > hoglinCourting+hoglinCourtingMore+30 {
			t.Errorf("hoglins have a young after %d to %d ticks", least, most)
		}
	})
}

// TestPiglinFearLasts lets a piglin that has fled stop once it is 12 blocks away, and not before. It sets out four ticks after it has taken
// fright.
func TestPiglinFearLasts(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for range 12 {
			foe, f := b.put("zombified_piglin", 3.5, 64, 0.5)
			f.Still = true
			e, _, x := b.netherPiglin(0.5, 0.5)
			b.until("it takes fright", 2*brainLooks, func() bool { return x.runs > 0 })
			if x.runs < piglinShyFor || x.runs >= piglinShyFor+piglinShyMore {
				t.Errorf("it is afraid for %d ticks", x.runs)
			}
			from := e.Body.Pos
			if b.pass(2); math.Hypot(e.Body.Pos.X-from.X, e.Body.Pos.Z-from.Z) > 2*0.11 {
				t.Errorf("it runs at once, from %v to %v", from, e.Body.Pos)
			}
			b.pass(2)
			if math.Hypot(e.Body.Vel.X, e.Body.Vel.Z) < 0.01 {
				t.Error("it stands")
			}
			b.until("it has got away", int(x.runs), func() bool { return flat(e, foe) >= piglinFears-0.5 })
			b.clearNether()
		}
	})
}

// TestFrightenedPiglinWantsGold lets a piglin turn back to gold that it sees while it runs.
func TestFrightenedPiglinWantsGold(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, f := b.put("zombified_piglin", 3.5, 64, 0.5)
		f.Still = true
		_, m, x := b.netherPiglin(0.5, 0.5)
		b.until("it takes fright", 2*brainLooks, func() bool { return x.runs > 0 })
		x.runs = 400
		b.pass(10)
		b.drop("gold_ingot", 1, 0.5, 64, 0.5)
		b.until("it takes the gold", 200, func() bool { return m.Gear[OffHand].Count > 0 })
		b.netherMoves(foe, geom.Vec3{X: 24.5, Y: 64, Z: 0.5})
		for i := 0; i < 2*barterLooks && m.Gear[OffHand].Count > 0; i++ {
			b.audience.near = nil
			b.pass(1)
		}
		equal(t, "has paid", m.Gear[OffHand].Count, 0)
		b.pass(1)
		equal(t, "calls when whom it fears is far away", b.netherHeard("entity.piglin.ambient"), 1)
		equal(t, "calls of fear", b.netherHeard("entity.piglin.retreat"), 0)
	})
}

func TestPiglinFlees(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"zombified_piglin", "zoglin"} {
			for _, young := range []bool{false, true} {
				foe, f := b.put(name, 3.5, 64, 0.5)
				f.Still = true
				if young {
					b.SetGrowth(foe, forever)
				}
				_, _, x := b.netherPiglin(0.5, 0.5)
				ran := false
				for range 100 {
					b.pass(1)
					ran = ran || x.runs > 0
				}
				if !ran {
					t.Errorf("does not run from a %s, young %v", name, young)
				}
				b.clearNether()
			}
		}
		_, f := b.put("zombified_piglin", 3.5, 64, 0.5)
		f.Still = true
		foe, c := b.put("cow", 0.5, 64, 3.5)
		c.Still = true
		fighter, _, x := b.netherPiglin(0.5, 0.5)
		b.SetTarget(fighter, foe, AimByPlugin)
		for range 60 {
			c.Health = 10
			if b.pass(1); x.runs > 0 {
				t.Fatal("it runs in the middle of a fight")
			}
		}
		b.clearNether()

		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, m := b.netherBaby("piglin", 0.5, 0.5)
		b.netherHits(p.Entity, e, 1)
		b.until("the baby gets away", 300, func() bool { return flat(e, p.Entity) > 8 })
		equal(t, "target of the baby", m.mind.target, entity.ID(0))
		if b.netherHeard("entity.piglin.retreat") == 0 {
			t.Error("nobody hears it")
		}
		b.audience.near = nil
		b.netherHits(p.Entity, e, 1000)
		equal(t, "a dead one cries", b.netherHeard("entity.piglin.death"), 1)
		equal(t, "a dead one retreats", b.netherHeard("entity.piglin.retreat"), 0)
	})
}

// netherRefuser is a listener that objects to all targets, or to everything that is picked up.
type netherRefuser struct {
	Quiet
	targets bool
	asked   int
}

func (x *netherRefuser) Targeting(_ *entity.Entity, _ **entity.Entity, why Aim) bool {
	if why == Forgotten || !x.targets {
		return true
	}
	x.asked++
	return false
}

func (x *netherRefuser) Picking(*entity.Entity, *entity.Entity, int32) bool { return x.targets }

func TestPiglinLeavesForbiddenGold(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 9.5)
		p.Invulnerable = true
		for _, by := range []string{"a rule", "a plugin"} {
			b.rules.off["minecraft:mob_griefing"] = by == "a rule"
			b.env.Listener = &netherRefuser{}
			b.drop("gold_block", 1, 0.5, 64, 0.5)
			_, m, _ := b.netherPiglin(0.5, 0.5)
			tempted, hunts := 0, 0
			for range 600 {
				if b.pass(1); m.mind.goals&(1<<5) != 0 {
					tempted++
				}
				if m.mind.target == p.ID {
					hunts++
				}
			}
			if tempted > 200 || hunts < 300 {
				t.Errorf("with %s it goes after gold for %d ticks, and after a player for %d", by, tempted, hunts)
			}
			b.clearNether()
		}
	})
}

// TestNetherAsksRarely keeps those that may hunt nobody from asking in every tick.
func TestNetherAsksRarely(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.env.Clock = func(*tick.Level) int64 { return 1000 }
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		for _, name := range []string{"piglin", "piglin_brute", "zombified_piglin", "hoglin", "zoglin"} {
			listener := &netherRefuser{targets: true}
			b.env.Listener = listener
			e, m := b.put(name, 0.5, 64, 0.5)
			b.netherHits(p.Entity, e, 1)
			if x, ok := m.Nature.(*DeadPiglin); ok {
				x.rages(1000, 1000, p.Entity)
			}
			for range 400 {
				b.pass(1)
				b.netherMoves(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			}
			if listener.asked < 10 || listener.asked > 80 {
				t.Errorf("a %s asks %d times in 400 ticks", name, listener.asked)
			}
			b.clearNether()
		}
	})
}

// --- hunts --------------------------------------------------------------------------------------------------------------

func TestPiglinHunts(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.netherPen()
		var pack []*Mob
		for i := range 4 {
			_, m, _ := b.netherPiglin(float64(i)*2+0.5, 0.5)
			pack = append(pack, m)
		}
		prey, h := b.put("hoglin", 3.5, 64, 8.5)
		h.Still = true
		_, lazy, idle := b.netherPiglin(8.5, 0.5)
		idle.CannotHunt = true
		hunting := func() (n int) {
			for _, m := range pack {
				if m.mind.target == prey.ID {
					n++
				}
			}
			return n
		}
		h.Nature.(*Hoglin).CannotBeHunted = true
		b.pass(200)
		equal(t, "hunters of one that may not be hunted", hunting(), 0)
		h.Nature.(*Hoglin).CannotBeHunted = false
		if b.netherModern() {
			b.until("a hunt begins", 2*brainLooks, func() bool { return hunting() > 0 })
		} else {
			b.pass(200)
			equal(t, "hunters in a group", hunting(), 0)
			e := b.of("piglin")[0]
			x := e.Logic.(*Mob).Nature.(*Piglin)
			x.bears(prey, AtPrey)
			x.weary = piglinLeastRest
			piglinsJoin(b.Entities, e, e.Logic.(*Mob), &deed{other: prey.ID})
		}
		b.pass(2)
		equal(t, "hunters", hunting(), 4)
		equal(t, "target of one that cannot hunt", lazy.mind.target, entity.ID(0))
		h.Invulnerable = false
		b.netherHits(b.of("piglin")[0], prey, 1000)
		b.pass(4)
		equal(t, "hunters of a dead one", hunting(), 0)
		for _, m := range pack {
			x := m.Nature.(*Piglin)
			if x.feasts == 0 || x.weary == 0 {
				t.Errorf("one feasts for %d ticks and rests for %d", x.feasts, x.weary)
			}
		}
		if b.netherHeard("entity.piglin.celebrate") != 4 {
			t.Errorf("%d celebrate", b.netherHeard("entity.piglin.celebrate"))
		}
		b.until("they gather", piglinFeastFor-20, func() bool {
			n := 0
			for _, e := range b.of("piglin") {
				if x := e.Logic.(*Mob).Nature.(*Piglin); x.feasts > 0 && between(e.Body.Pos, x.party) <= piglinGathering*piglinGathering {
					n++
				}
			}
			return n == len(pack)
		})
		walks, guest := 0, b.of("piglin")[0]
		pack[0].Nature.(*Piglin).feasts = 160
		for range 150 {
			at := guest.Body.Pos
			if b.pass(1); guest.Body.Pos != at {
				walks++
			}
			if far := between(guest.Body.Pos, pack[0].Nature.(*Piglin).party); far > 3*3 {
				t.Errorf("it walks %v blocks away from the feast", math.Sqrt(far))
			}
		}
		if walks < 20 {
			t.Errorf("walks about for %d of 150 ticks", walks)
		}
		b.pass(piglinFeastFor)
		equal(t, "feasts for ever", pack[0].Nature.(*Piglin).feasts, 0)

		b.clearNether()
		_, one, x := b.netherPiglin(0.5, 0.5)
		x.CannotHunt = true
		_, h = b.put("hoglin", 3.5, 64, 6.5)
		h.Still = true
		hunts := func() (seen bool) {
			for range 200 {
				x.weary = 0
				b.pass(1)
				seen = seen || one.mind.target != 0
			}
			return seen
		}
		equal(t, "one that cannot hunt begins", hunts(), false)
		x.CannotHunt = false
		x.weary = 0
		b.until("one alone begins", 2*brainLooks, func() bool { return one.mind.target != 0 })
		if x.weary < piglinLeastRest-30 || x.weary > piglinLeastRest+piglinRestMore {
			t.Errorf("it rests for %d ticks", x.weary)
		}
		b.clearNether()
		_, one, x = b.netherPiglin(0.5, 0.5)
		for i := range 2 {
			_, h = b.put("hoglin", float64(i)*4+0.5, 64, 6.5)
			h.Still = true
		}
		equal(t, "one begins against two", hunts(), true)
	})
}

func TestPiglinDances(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		slot, now := b.Types.Of(b.Types.ID("minecraft:piglin"), "Piglin", "DATA_IS_DANCING"), int64(0)
		b.env.Clock = func(*tick.Level) int64 { return now }
		danced, nights := map[string]int{}, 0
		for i := range 400 {
			name := []string{"hoglin", "cow"}[i%2]
			if now = int64(i/2) * 24000 * 1000; name == "hoglin" && festive(now) {
				nights++
			}
			e, m, x := b.netherPiglin(0.5, 0.5)
			o, l := b.put(name, 3.5, 64, 0.5)
			b.SetTarget(e, o, AimByPlugin)
			b.pass(1)
			l.Health = 0
			b.pass(4)
			if on, _ := e.Meta[slot].(bool); on {
				danced[name]++
				if x.feasts == 0 || m.mind.target != 0 {
					t.Error("it dances without a reason")
				}
				o, l = b.put("cow", -5.5, 64, 0.5)
				l.Still = true
				b.SetTarget(e, o, AimByPlugin)
				b.pass(4)
				if on, _ := e.Meta[slot].(bool); on {
					t.Error("it dances in a fight")
				}
			}
			b.clearNether()
		}
		if danced["cow"] != 0 || danced["hoglin"] != nights || nights < 5 || nights > 45 {
			t.Errorf("of 200 each %v dance, want %d", danced, nights)
		}
	})
}

func TestNetherTurnsToOthers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"hoglin", "zoglin", "piglin", "piglin_brute"} {
			for _, c := range []struct {
				near, far, mate float64
				turns, joins    bool
			}{{2.6, 4.6, 0.2, true, false}, {2.6, 4.9, 0.2, false, false}, {6, 7.1, -0.7, true, true}, {6, 7.4, -0.7, false, false}} {
				at := func(name string, x, z float64) (*entity.Entity, *Mob) {
					e, m := b.put(name, x, 64, z)
					m.Still = true
					m.SetBase(b.known.speed, 0)
					m.SetBase(b.known.steadiness, 1)
					return e, m
				}
				near, _ := at("cow", c.near, 0)
				far, _ := at("cow", -c.far, 0)
				e, m := at(name, 0, 0)
				o, om := at(name, c.mate, 1.6)
				m.Still, om.Still = false, false
				b.pass(2*brainLooks + 2)
				b.netherHits(near, e, 1)
				b.pass(25)
				equal(t, name+" strikes back", m.mind.target, near.ID)
				b.netherHits(far, e, 1)
				b.pass(3)
				want := map[bool]entity.ID{true: far.ID, false: near.ID}
				equal(t, fmt.Sprintf("target of a %s between %v and %v", name, c.near, c.far), m.mind.target, want[c.turns])
				if name != "zoglin" {
					equal(t, fmt.Sprintf("target of another %s between %v and %v", name, c.near, c.far), om.mind.target, want[c.joins])
				}
				b.exit(o, entity.Discarded)
				b.clearNether()
			}
		}
	})
}

func TestPiglinRetreats(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for i := range 3 {
			_, h := b.put("hoglin", float64(i)*2-1.5, 64, 6.5)
			h.Still = true
		}
		prey := b.of("hoglin")[0]
		e, m, x := b.netherPiglin(0.5, 0.5)
		other, om, ox := b.netherPiglin(3.5, 0.5)
		b.pass(brainLooks)
		b.SetTarget(e, prey, AimByPlugin)
		b.SetTarget(other, prey, AimByPlugin)
		b.pass(brainLooks)
		equal(t, "runs before it is hurt", x.runs, 0)
		x.bears(prey, AtPrey)
		ox.bears(prey, ForOthers)
		b.netherHits(prey, e, 1)
		b.pass(4)
		equal(t, "target", m.mind.target, entity.ID(0))
		equal(t, "target of the other", om.mind.target, entity.ID(0))
		if x.runs < netherLeastRun-10 || ox.runs < netherLeastRun-10 || b.netherHeard("entity.piglin.retreat") == 0 {
			t.Errorf("they run for %d and %d ticks", x.runs, ox.runs)
		}
		if x.ticks != 0 || ox.ticks != 0 {
			t.Errorf("they come back to it within %d and %d ticks", x.ticks, ox.ticks)
		}
	})
}

func TestPiglinRunsAwayAfterThrow(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for range 10 {
			foe, f := b.put("hoglin", 0.5, 64, 2.5)
			_, o := b.put("hoglin", 3.5, 64, 3.5)
			f.Still, o.Still = true, true
			e, _, x := b.netherPiglin(0.5, 0.5)
			b.pass(2 * brainLooks)
			b.netherHits(foe, e, 1)
			equal(t, "outnumbered", x.runs > 0, true)
			b.SetVelocity(e, geom.Vec3{Y: 0.5, Z: 0.9}) // over the hoglin
			b.until("it is in the air", 5, func() bool { return !e.Body.OnGround })
			b.until("it lands", 60, func() bool { return e.Body.OnGround })
			if e.Body.Pos.Z < 4 {
				t.Fatalf("it lands at %v", e.Body.Pos)
			}
			from := between(e.Body.Pos, foe.Body.Pos)
			b.pass(3)
			if to := e.Logic.(*Mob).mind.goal; between(to, foe.Body.Pos) < from {
				t.Errorf("it lands %v blocks from the hoglin and runs to a place %v blocks from it", math.Sqrt(from), math.Sqrt(between(to, foe.Body.Pos)))
			}
			b.clearNether()
		}
	})
}

func TestOutnumberedPiglinsLeaveADeadOne(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct{ hoglins int }{{1}, {3}} {
			var foe *entity.Entity
			for i := range c.hoglins {
				h, m := b.put("hoglin", float64(i)*3, 64, 6.5)
				m.Still = true
				foe = h
			}
			e, _, _ := b.netherPiglin(0.5, 0.5)
			_, om, ox := b.netherPiglin(3.5, 0.5)
			om.Still = false
			b.pass(2 * brainLooks)
			ox.ticks = 0
			b.netherHits(foe, e, 100)
			b.pass(3)
			equal(t, fmt.Sprintf("angry at the murderer beside %d hoglins", c.hoglins), ox.ticks > 0, c.hoglins == 1)
			b.clearNether()
		}
	})
}

func TestBabyPiglinRunsToCalves(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		calf, c := b.netherBaby("hoglin", 0.5, 14.5)
		c.Still = true
		e, m := b.netherBaby("piglin", 0.5, 0.5)
		x := m.Nature.(*Piglin)
		b.pass(1)
		x.rests = 200
		for range 199 {
			if b.pass(1); math.Hypot(e.Body.Vel.X, e.Body.Vel.Z) > 0.18 {
				t.Fatal("it runs after a calf that it does not want to ride")
			}
		}
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.until("it rides the calf", 200, func() bool { return e.Vehicle == calf.ID })
	})
}

func TestPiglinRemembersWhoStruckIt(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, looks := range []bool{false, true} { // at gold when it is struck
			b.audience.near = nil
			p, _ := b.join("Anna", 0.5, 64, 6.5)
			p.Invulnerable = true
			e, m, x := b.netherPiglin(0.5, 0.5)
			e.Extra.PutBool(mayGather, true)
			m.SetBase(b.known.speed, 0)
			angry := func(when string, sounds int, target entity.ID) {
				t.Helper()
				equal(t, when+", angry sounds", b.netherHeard("entity.piglin.angry"), sounds)
				equal(t, when+", target", m.mind.target, target)
			}
			if looks {
				b.drop("gold_ingot", 8, 0.5, 64, 0.5)
				b.until("it looks at gold", 60, func() bool { return x.admires > 0 && x.holds(b.Entities, m) })
			}
			b.netherHits(p.Entity, e, 1)
			b.pass(1)
			if looks {
				angry("struck", 0, 0)
				b.pass(1)
				angry("one tick later", 0, p.ID)
				x.refuses = 0
			} else {
				angry("struck", 1, p.ID)
				b.pass(20) // the blow has thrown it back
				b.drop("gold_ingot", 8, e.Body.Pos.X, 64, e.Body.Pos.Z)
				x.refuses = 0
				b.until("it takes gold", 60, func() bool { return x.holds(b.Entities, m) })
				angry("it takes gold", 1, 0)
				b.until("it pays", 130, func() bool { return x.paid })
				b.pass(1)
				angry("it has paid", 1, p.ID)
			}
			equal(t, "holds the next ingot", x.holds(b.Entities, m), true)
			was := b.netherHeard("entity.piglin.angry")
			b.pass(1)
			b.until("it pays again", 130, func() bool { return x.paid })
			equal(t, "angry sounds when it pays", b.netherHeard("entity.piglin.angry")-was, 1)
			equal(t, "target when it takes one more", m.mind.target, 0)
			b.clearNether()
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

func TestPiglinStepsBackFromEdges(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			block       string
			speed, edge float64
		}{{"stone", 0.35, 0}, {"stone", 0.1, 0}, {"air", 0.35, 41}, {"lava", 0.35, 40}} { // blocks from here on are gone
			b.blocks.Fill(-5, 62, 41, 5, 63, 47, c.block)
			foe, f := b.put("hoglin", 0.5, 64, 36.5)
			f.Still = true
			e, m, _ := b.netherPiglin(0.5, 38.5)
			m.SetBase(b.known.speed, c.speed)
			b.rearm(e, m, MainHand, b.stack("crossbow", 1))
			b.SetTarget(e, foe, AimByPlugin)
			fastest, last := 0.0, e.Body.Pos
			for range 60 {
				b.SetTarget(e, foe, AimByPlugin)
				b.pass(1)
				fastest, last = max(fastest, math.Hypot(e.Body.Pos.X-last.X, e.Body.Pos.Z-last.Z)), e.Body.Pos
				if c.edge != 0 && (last.Z > c.edge+0.2 || e.Body.Pos.Y < 64) {
					t.Fatalf("it steps to %v beside %s", e.Body.Pos, c.block)
				}
			}
			near(t, "blocks per tick backwards at a speed of "+fmt.Sprint(c.speed), fastest, c.speed*0.413)
			if c.edge != 0 && last.Z < c.edge-0.4 {
				t.Errorf("it stops at %v beside %s", e.Body.Pos, c.block)
			}
			b.blocks.Fill(-5, 62, 41, 5, 63, 47, "stone")
			b.clearNether()
		}
	})
}

func TestPiglinOpensDoors(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(4, 64, -30, 4, 68, 30, "stone")
		for _, name := range []string{"piglin", "piglin_brute"} {
			foe, f := b.put("cow", 0.5, 64, 0.5)
			f.Still = true
			b.blocks.Put(4, 64, 0, "oak_door[facing=west,half=lower]")
			b.blocks.Put(4, 65, 0, "oak_door[facing=west,half=upper]")
			e, _ := b.put(name, 8.5, 64, 0.5)
			b.SetTarget(e, foe, AimByPlugin)
			b.until("a "+name+" goes through a door", 300, func() bool { return e.Body.Pos.X < 3.2 })
			hen, h := b.put("chicken", 4.5, 64, 0.5)
			h.Still = true
			b.pass(3 * doorOpen)
			equal(t, "open while somebody stands there", strings.Contains(b.blockIn(4, 64, 0), "open=true"), true)
			b.exit(hen, entity.Discarded)
			b.until("the "+name+" closes the door", 2*doorOpen, func() bool { return strings.Contains(b.blockIn(4, 64, 0), "open=false") })
			b.exit(e, entity.Discarded)
			b.exit(foe, entity.Discarded)
		}
	})
}

func TestDoorSounds(t *testing.T) {
	for door, want := range map[key.Key]key.Key{
		"oak_door": "wooden_door", "waxed_copper_door": "copper_door", "cherry_door": "cherry_wood_door", "bamboo_door": "bamboo_wood_door",
		"crimson_door": "nether_wood_door", "warped_door": "nether_wood_door",
	} {
		equal(t, "sound of the "+string(door), doorSound("minecraft:"+door, "open"), "minecraft:block."+want+".open")
	}
}

func TestPiglinCrossbow(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, f := b.put("cow", 0.5, 64, 4)
		f.Still, f.Health = true, 10
		f.Invulnerable = false
		e, m, _ := b.netherPiglin(0.5, 0.5)
		b.rearm(e, m, MainHand, b.stack("crossbow", 1))
		b.SetTarget(e, foe, AimByPlugin)
		b.until("it steps back", 60, func() bool { return e.Body.Pos.Z < -0.7 })
		b.until("it shoots", 200, func() bool { return b.netherHeard("item.crossbow.shoot") > 0 })
		b.clearNether()

		b.blocks.Fill(-48, 58, -48, 48, 63, 48, "air")
		b.blocks.Fill(-1, 63, -1, 1, 63, 4, "stone")
		foe, f = b.put("cow", 0.5, 64, 3.5)
		f.Still, f.Health = true, 10
		e, m, _ = b.netherPiglin(0.5, 0.5)
		b.rearm(e, m, MainHand, b.stack("crossbow", 1))
		b.SetTarget(e, foe, AimByPlugin)
		for range 60 {
			if b.pass(1); e.Body.Pos.Y < 63.9 {
				t.Fatalf("it does not stop at the edge, but goes to %v", e.Body.Pos)
			}
		}
	})
}

// --- away from home -----------------------------------------------------------------------------------------------------

func netherExileOf(m *Mob) *netherExile {
	switch x := m.Nature.(type) {
	case *Piglin:
		return &x.netherExile
	case *Brute:
		return &x.netherExile
	case *Hoglin:
		return &x.netherExile
	}
	return nil
}

func TestZombifies(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			for _, c := range []struct {
				name, to, voice string
			}{{"piglin", "zombified_piglin", "piglin"}, {"piglin_brute", "zombified_piglin", "piglin_brute"}, {"hoglin", "zoglin", "hoglin"}} {
				b := newPackLab(t, version, &testSky{darkness: night})
				e, m := b.put(c.name, 0.5, 64, 0.5)
				m.Health = 5
				e.Replace(b.known.customName, &text.Text{Value: "Bob"})
				e.Tags = []string{"mine"}
				if c.name != "hoglin" {
					b.rearm(e, m, MainHand, b.stack("golden_axe", 1))
				}
				b.pass(zombifiesAfter)
				if len(b.of(c.name)) != 1 || len(b.of(c.to)) != 0 {
					t.Fatalf("%s turns too early", c.name)
				}
				b.pass(1)
				list := b.of(c.to)
				if len(list) != 1 || len(b.of(c.name)) != 0 {
					t.Fatalf("%s does not turn", c.name)
				}
				now := list[0].Logic.(*Mob)
				equal(t, "health", float64(now.Health), now.Value(b.known.maxHealth))
				equal(t, "tag", list[0].Tags[0], "mine")
				if name, _ := list[0].Meta[b.known.customName].(*text.Text); name == nil || name.Value != "Bob" {
					t.Errorf("it is called %v", name)
				}
				equal(t, "axe", b.isItem(now.Gear[MainHand], bruteAxe), c.name != "hoglin")
				if x, ok := now.effect(b.effect("nausea")); !ok || x.Ticks < zombifiedSick-2 || x.Ticks > zombifiedSick {
					t.Errorf("nausea %+v", x)
				}
				equal(t, "sound", b.netherHeard("entity."+c.voice+".converted_to_zombified"), 1)

				for what, change := range map[string]func(e *entity.Entity, m *Mob){
					"immune": func(e *entity.Entity, m *Mob) { netherExileOf(m).Immune = true },
					"still":  func(_ *entity.Entity, m *Mob) { m.Still = true },
				} {
					b.clearNether()
					e, m := b.put(c.name, 0.5, 64, 0.5)
					change(e, m)
					b.pass(zombifiesAfter + 5)
					equal(t, c.name+" that is "+what+" turns", len(b.of(c.to)), 0)
				}
				b.clearNether()
				b.level = b.addLevel("minecraft:the_nether", 0)
				b.put(c.name, 0.5, 64, 0.5)
				b.pass(zombifiesAfter + 5)
				equal(t, c.name+" turns at home", len(b.of(c.to)), 0)
			}
		})
	}
}

func TestZombifiedDropsAtItsFeet(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			for i := range 8 {
				e, m := b.put("piglin", float64(6*i)+0.5, 64, 0.5)
				x := m.Nature.(*Piglin)
				x.away = zombifiesAfter
				b.Bag(e).Set(0, b.stack("clock", 1))
				m.Gear[OffHand], x.admires = b.stack("gold_ingot", 1), 100
				e.Body.OnGround = true
			}
			b.pass(1)
			seen := map[string]int{}
			for e := range b.rooms[0].ents.All() {
				it, ok := e.Logic.(*Item)
				if !ok {
					continue
				}
				seen[string(b.data.Items[it.Stack.Item].Key)]++
				if v := e.Body.Vel; e.Body.Pos.Y > 64.25 || math.Abs(v.X) > 0.1 || math.Abs(v.Z) > 0.1 {
					t.Errorf("%s flies from %v with %v", b.data.Items[it.Stack.Item].Key, e.Body.Pos, v)
				}
			}
			equal(t, "clocks", seen["minecraft:clock"], 8)
			equal(t, "ingots", seen["minecraft:gold_ingot"], 8)
		})
	}
}

func TestZombifiesBabies(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			young, _ := b.put("hoglin", 0.5, 64, 0.5)
			b.SetGrowth(young, -zombifiesAfter-30)
			b.netherBaby("piglin", 20.5, 0.5)
			b.pass(zombifiesAfter + 100)
			for _, name := range []string{"zoglin", "zombified_piglin"} {
				if list := b.of(name); len(list) != 1 || !list[0].Logic.(*Mob).Baby() {
					t.Errorf("a baby became %d %s", len(list), name)
				}
			}
			for _, x := range b.audience.near {
				if x, ok := x.(*out.Sound); ok && strings.HasSuffix(string(x.Name), "converted_to_zombified") && x.Pitch < 1.3 {
					t.Errorf("a baby sounds as low as %v", x.Pitch)
				}
			}
		})
	}
}

func TestZombifiesWhileItAdmires(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			e, m, x := b.netherPiglin(0.5, 0.5)
			x.away = zombifiesAfter - 20
			b.Bag(e).Set(0, b.stack("clock", 1))
			piglinAdmiring(b.Entities, e, m, x, b.stack("gold_ingot", 1))
			b.pass(22)
			now := b.of("zombified_piglin")[0].Logic.(*Mob)
			items := b.dropped()
			if items["minecraft:gold_ingot"] != 1 || items["minecraft:clock"] != 1 || now.Gear[OffHand].Count != 0 {
				t.Errorf("dropped %v, holds %v", items, now.Gear[OffHand])
			}
		})
	}
}

func TestZombifiesNotAgainAtOnce(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
	listener := &netherKeeps{}
	b.env.Listener = listener
	b.put("piglin", 0.5, 64, 0.5)
	b.pass(zombifiesAfter + 5*zombifiesAgain)
	equal(t, "piglins", len(b.of("piglin")), 1)
	equal(t, "tries", listener.asked, 5)
}

// netherKeeps is a listener that lets nobody turn into others.
type netherKeeps struct {
	Quiet
	asked int
}

func (x *netherKeeps) Transforming(*entity.Entity, []*entity.Entity, string) bool {
	x.asked++
	return false
}

func TestZombifiesInPeace(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			b.rules.difficulty = peaceful
			_, _, x := b.netherPiglin(0.5, 0.5)
			b.pass(zombifiesAfter + 60)
			if b.has("minecraft:sulfur_cube") {
				equal(t, "piglins", len(b.of("piglin")), 1)
				equal(t, "it still shakes", x.away, zombifiesAfter)
				b.rules.difficulty = easy
				b.pass(2)
			}
			equal(t, "piglins at the end", len(b.of("piglin")), 0)
		})
	}
}

// --- brutes -------------------------------------------------------------------------------------------------------------

func TestBrute(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		b.netherGild(p, "golden_helmet")
		e := b.Spawn(b.level, b.Types.ID("minecraft:piglin_brute"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
		m := e.Logic.(*Mob)
		equal(t, "axe", b.isItem(m.Gear[MainHand], bruteAxe), true)
		equal(t, "remains", m.remains(e), true)
		b.until("gold does not help", 200, func() bool { return m.mind.target == p.ID })
		b.netherHits(p.Entity, e, 1000)
		_, points := b.things()
		if points < bruteWorth || points > bruteWorth+gearPoints {
			t.Errorf("it is worth %d", points)
		}

		b.clearNether()
		b.exit(p.Entity, entity.Unloaded)
		e, m = b.put("piglin_brute", 0.5, 64, 0.5)
		e.Extra.PutBool("CanPickUpLoot", true)
		for _, name := range []string{"gold_ingot", "golden_sword", "golden_helmet", "golden_axe"} {
			b.drop(name, 1, 0.5, 64, 0.5)
		}
		b.until("it takes the axe", 60, func() bool { return b.isItem(m.Gear[MainHand], bruteAxe) })
		second := b.drop("golden_axe", 1, e.Body.Pos.X, 64, e.Body.Pos.Z)
		b.pass(60)
		equal(t, "kinds that it leaves", len(b.dropped()), 4)
		equal(t, "leaves a second axe", alive(second), true)
	})
}

func TestBruteGoesHome(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 74, 0.5)
		p.Abilities.Invulnerable = true
		_, m := b.put("piglin_brute", 0.5, 64, 0.5)
		b.pass(2)
		equal(t, "home of one with data", m.Nature.(*Brute).Home, Spot{})
		e := b.Spawn(b.level, b.Types.ID("minecraft:piglin_brute"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
		m = e.Logic.(*Mob)
		equal(t, "home", m.Nature.(*Brute).Home, Spot{"minecraft:the_nether", geom.BlockPos{Y: 64}})
		b.netherMoves(e, geom.Vec3{X: 25.5, Y: 64, Z: 0.5})
		b.until("it comes home", 3000, func() bool {
			p.Body.Pos = geom.Vec3{X: 12, Y: 74, Z: 0.5}
			return math.Hypot(e.Body.Pos.X, e.Body.Pos.Z) < 3
		})
		saved := b.again(e)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "home in the file", again.Logic.(*Mob).Nature.(*Brute).Home, m.Nature.(*Brute).Home)
	})
}

func TestBruteCallsOthers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, f := b.put("cow", 0.5, 64, 4.5)
		f.Still = true
		e, m := b.put("piglin_brute", 0.5, 64, 0.5)
		_, other := b.put("piglin_brute", 4.5, 64, 0.5)
		_, kin, _ := b.netherPiglin(-4.5, 0.5)
		b.pass(brainLooks)
		b.netherHits(foe, e, 1)
		b.pass(4)
		for _, x := range []*Mob{m, other, kin} {
			equal(t, "target", x.mind.target, foe.ID)
		}
		b.clearNether()
		a, am := b.put("piglin_brute", 0.5, 64, 0.5)
		o, _, _ := b.netherPiglin(3.5, 0.5)
		b.netherHits(o, a, 1)
		b.pass(4)
		equal(t, "is angry at a piglin", am.mind.target, entity.ID(0))
	})
}

// --- zombified piglins --------------------------------------------------------------------------------------------------

func TestDeadPiglinAnger(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		pass := func(n int) {
			for range n {
				now++
				b.pass(1)
			}
		}
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		p.Invulnerable = true
		e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
		_, near := b.put("zombified_piglin", 20.5, 64, 0.5)
		far, fm := b.put("zombified_piglin", 0.5, 64, -44.5)
		pass(40)
		equal(t, "target of a calm one", m.mind.target, entity.ID(0))
		b.netherHits(p.Entity, e, 1000)
		pass(4)
		equal(t, "one that died at once calls nobody", near.mind.target, entity.ID(0))

		e, m = b.put("zombified_piglin", 0.5, 64, 0.5)
		b.netherHits(p.Entity, e, 1)
		pass(4)
		equal(t, "target", m.mind.target, p.ID)
		equal(t, "target of another", near.mind.target, p.ID)
		equal(t, "target of one too far away", fm.mind.target, entity.ID(0))
		x := near.Nature.(*DeadPiglin)
		if left := x.Until - now; left < deadPiglinRage-20 || left > deadPiglinRage+deadPiglinRageMore {
			t.Errorf("it is angry for %d ticks", left)
		}
		near2 := near.Value(b.known.speed) - near.Base(b.known.speed)
		if math.Abs(near2-deadPiglinHurry.Amount) > 1e-6 {
			t.Errorf("its speed grows by %v", near2)
		}
		b.audience.near = nil
		pass(deadPiglinGrowls + 2)
		if b.netherHeard("entity.zombified_piglin.angry") != 2 {
			t.Errorf("%d are heard", b.netherHeard("entity.zombified_piglin.angry"))
		}
		saved := b.Save(e)
		if v, _ := saved.Int64("anger_end_time"); v != m.Nature.(*DeadPiglin).Until {
			t.Errorf("saved %s", nbt.Format(saved))
		}

		b.netherMoves(far, geom.Vec3{X: 0.5, Y: 64, Z: -12.5})
		pass(deadPiglinCalls + deadPiglinCallsMore + 10)
		equal(t, "it is called later", fm.mind.target, p.ID)

		b.rules.off["minecraft:forgive_dead_players"] = true
		p.Health = 0
		pass(5)
		equal(t, "still angry", m.Nature.(*DeadPiglin).raging(now), true)
		b.rules.off["minecraft:forgive_dead_players"] = false
		pass(5)
		equal(t, "forgives", m.Nature.(*DeadPiglin).raging(now), false)
		pass(4)
		near2 = m.Value(b.known.speed) - m.Base(b.known.speed)
		equal(t, "speed of a calm one", near2, 0)
	})
}

func TestDeadPiglinForgets(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
		b.netherHits(p.Entity, e, 1)
		x := m.Nature.(*DeadPiglin)
		for range deadPiglinRage + deadPiglinRageMore + 50 {
			p.Health = 20
			now++
			b.pass(1)
		}
		equal(t, "rages as long as it sees somebody", x.raging(now), true)
		b.exit(p.Entity, entity.Unloaded)
		n := 0
		for ; x.raging(now); n++ {
			now++
			b.pass(1)
		}
		equal(t, "end of its anger", x.Until, calm)
		if until, _ := b.Save(e).Int64("anger_end_time"); until != calm {
			t.Errorf("a calm one is saved with anger until %d", until)
		}
		if n < deadPiglinRage-20 || n > deadPiglinRage+deadPiglinRageMore {
			t.Errorf("it forgets after %d ticks", n)
		}
	})
}

func TestDeadPiglinForgetsDeadMobs(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.env.Clock = func(*tick.Level) int64 { return 1000 }
		foe, f := b.put("cow", 0.5, 64, 4.5)
		f.Still = true
		e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
		b.netherHits(foe, e, 1)
		b.pass(4)
		equal(t, "rages", m.Nature.(*DeadPiglin).raging(1000), true)
		f.Health = 0
		b.pass(6)
		equal(t, "rages at a dead one", m.Nature.(*DeadPiglin).raging(1000), false)
	})
}

func TestDeadPiglinOfOlderFiles(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 0.5, 64, 4.5)
		saved := nbt.NewCompound().Put("id", "minecraft:zombified_piglin").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("UUID", []int32{1, 2, 3, 4}).
			Put("AngerTime", int32(100)).Put("AngryAt", uuidInts(p.UUID))
		e, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		if v, _ := b.Save(e).Int32("AngerTime"); v != 100 {
			t.Error("the anger is lost before it thinks")
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		b.until("it hunts her again", 200, func() bool { return e.Logic.(*Mob).mind.target == p.ID })
		again := b.Save(e)
		if _, old := again.Get("AngerTime"); old {
			t.Errorf("saved %s", nbt.Format(again))
		}
	})
}

func TestDeadPiglinRagesBehindWalls(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		p.Invulnerable = true
		e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
		m.SetBase(b.known.speed, 0)
		b.netherHits(p.Entity, e, 1)
		b.pass(4)
		b.blocks.Fill(4, 64, -9, 4, 70, 9, "stone")
		b.pass(200)
		equal(t, "target behind a wall", m.mind.target, p.ID)
		if left := m.Nature.(*DeadPiglin).Until - b.now(b.level, e); left < deadPiglinRage-1 {
			t.Errorf("it is angry for %d ticks more, want at least %d", left, deadPiglinRage-1)
		}
		again, until := 0, int64(0)
		for range 40 {
			b.pass(1)
			if x := m.Nature.(*DeadPiglin); x.Until != until {
				again, until = again+1, x.Until
			}
		}
		if again < 30 {
			t.Errorf("its anger begins anew in %d of 40 ticks", again)
		}
	})
}

func TestDeadPiglinAndCreativePlayers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
		m.SetBase(b.known.speed, 0)
		b.netherHits(p.Entity, e, 1)
		b.pass(4)
		x := m.Nature.(*DeadPiglin)
		equal(t, "rages", x.raging(b.now(b.level, e)), true)
		p.Mode, p.Abilities.Invulnerable = Creative, true
		b.pass(40)
		equal(t, "hunts a creative player", m.mind.target, 0)
		equal(t, "rages at a creative player", x.raging(b.now(b.level, e)), b.data.Version.Data <= deadPiglinSulks)
	})
}

func TestDeadPiglinHatesEverybody(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, all := range []bool{false, true} {
			b.rules.off["minecraft:universal_anger"] = !all
			anna, _ := b.join("Anna", 0.5, 64, 8.5)
			bob, _ := b.join("Bob", 12.5, 64, 0.5)
			anna.Invulnerable, bob.Invulnerable = true, true
			e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
			b.netherHits(anna.Entity, e, 1)
			b.until("it hunts who has struck it", 90, func() bool { return m.mind.target == anna.ID })
			b.exit(anna.Entity, entity.Unloaded)
			seen := false
			for range 200 {
				b.pass(1)
				seen = seen || m.mind.target == bob.ID
			}
			equal(t, "turns on others", seen, all)
			b.clearNether()
			b.exit(bob.Entity, entity.Unloaded)
		}
	})
}

func TestDeadPiglinBirth(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		const n = 4000
		babies, riders, spears := 0, 0, 0
		for range n {
			e := b.Spawn(b.level, b.Types.ID("minecraft:zombified_piglin"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
			m := e.Logic.(*Mob)
			if b.isItem(m.Gear[MainHand], "minecraft:golden_spear") {
				spears++
			} else if !b.isItem(m.Gear[MainHand], "minecraft:golden_sword") {
				t.Fatal("one without a weapon")
			}
			if m.Baby() {
				babies++
				if v := b.level.Ents.ByID(e.Vehicle); v != nil {
					riders++
					equal(t, "its chicken belongs to it", v.Logic.(*Mob).Nature.(*Chicken).Ridden, true)
				}
			}
			b.clearNether()
		}
		if babies < 130 || babies > 270 || spears < 130 || spears > 270 || riders > babies/4 {
			t.Errorf("of %d: %d babies, %d riders, %d spears", n, babies, riders, spears)
		}
		met := 0
		for range 400 {
			b.put("chicken", 2.5, 64, 0.5)
			e, m := b.netherBaby("zombified_piglin", 0.5, 0.5)
			m.mind.mounts = true
			zombieRides(b.Entities, e, m)
			if e.Vehicle != 0 {
				met++
			}
			b.clearNether()
		}
		if met < 15 || met > 70 {
			t.Errorf("%d of 400 babies near a chicken ride", met)
		}
	})
}

func TestDeadPiglinPicksUp(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, may := range []bool{false, true} {
			e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
			e.Extra.PutBool("CanPickUpLoot", may)
			b.rearm(e, m, MainHand, b.stack("golden_sword", 1))
			b.drop("iron_sword", 1, 0.5, 64, 0.5)
			b.drop("dirt", 1, 0.5, 64, 0.5)
			b.pass(40)
			equal(t, "takes the better sword", b.isItem(m.Gear[MainHand], "minecraft:iron_sword"), may)
			equal(t, "leaves dirt", b.dropped()["minecraft:dirt"], 1)
			b.clearNether()
		}
	})
}

// --- hoglins ------------------------------------------------------------------------------------------------------------

func TestHoglinBlow(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		_, m := b.put("hoglin", 0.5, 64, 0.5)
		all := map[float32]int{}
		for range 2000 {
			all[hoglinBlow(b.Entities, nil, m, nil)]++
		}
		equal(t, "kinds of blows", len(all), 6)
		for n := float32(3); n <= 8; n++ {
			if all[n] < 200 {
				t.Errorf("%v points only %d times", n, all[n])
			}
		}
		for _, name := range []string{"hoglin", "zoglin"} {
			for _, young := range []bool{false, true} {
				b.clearNether()
				p, client := b.join("Anna", 0.5, 64, 1.7)
				e, _ := b.put(name, 0.5, 64, 0.5)
				if young {
					b.SetGrowth(e, -childhood)
				}
				pause := map[bool]int32{false: hoglinPause, true: hoglinBabyPause}[young]
				b.SetTarget(e, p.Entity, AimByPlugin)
				var struck []int
				highest := 0.0
				b.audience.near, b.audience.watchers = nil, nil
				for n := range 200 {
					was := p.Health
					client.got = nil
					b.netherMoves(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
					b.pass(1)
					if p.Health < was {
						struck = append(struck, n)
						if v, ok := last[*out.EntityVelocity](client.got); ok {
							highest = max(highest, v.Vel.Y)
						}
						if young {
							near(t, "damage of a baby", float64(was-p.Health), hoglinBabyBlow)
						}
					}
					b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 1.7})
					p.Health, p.pause = 20, 0
				}
				if len(struck) < 4 || int32(struck[2]-struck[1]) != pause {
					t.Errorf("%s, young %v: it hits at %v, want a pause of %d", name, young, struck, pause)
				}
				equal(t, "sounds", b.netherHeard("entity."+name+".attack"), len(struck))
				events := 0
				for _, x := range b.audience.watchers {
					if s, ok := x.(*out.EntityStatus); ok && s.Code == b.data.EntityEvents["START_ATTACKING"] {
						events++
					}
				}
				equal(t, "events", events, len(struck))
				if highest > 0.401 == young {
					t.Errorf("%s, young %v: somebody flies up at %v", name, young, highest)
				}
				b.exit(p.Entity, entity.Unloaded)
			}
		}
	})
}

func TestHoglinFlingsThroughShields(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"hoglin", "zoglin"} {
			p, client := b.join("Anna", 0.5, 64, 0.5)
			p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
			b.Look(p.Entity, geom.Rot{})
			e, _ := b.put(name, 0.5, 64, 30.5)
			equal(t, "raises its shield", b.UseItem(p, true), true)
			b.pass(6)
			b.SetTarget(e, p.Entity, AimByPlugin)
			highest := 0.0
			for range 100 {
				client.got = nil
				b.netherMoves(e, geom.Vec3{X: 0.5, Y: 64, Z: 2})
				b.pass(1)
				if v, ok := last[*out.EntityVelocity](client.got); ok {
					highest = max(highest, v.Vel.Y)
				}
				b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			}
			equal(t, "health behind a shield", p.Health, 20)
			if highest <= 0 || b.netherHeard("entity."+name+".attack") < 2 {
				t.Errorf("a %s throws somebody up at %v", name, highest)
			}
			b.clearNether()
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

func TestHoglinHerd(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 3.5)
		p.Invulnerable = true
		e, m := b.put("hoglin", 0.5, 64, 0.5)
		_, other := b.put("hoglin", 6.5, 64, 0.5)
		b.until("they hunt players", 400, func() bool { return m.mind.target == p.ID && other.mind.target == p.ID })
		b.SetTarget(e, nil, Forgotten)
		b.clearNether()

		foe, f := b.put("cow", 0.5, 64, 4.5)
		f.Still = true
		b.exit(p.Entity, entity.Unloaded)
		e, m = b.put("hoglin", 0.5, 64, 0.5)
		_, other = b.put("hoglin", 6.5, 64, 0.5)
		young, ym := b.put("hoglin", -5.5, 64, 0.5)
		b.SetGrowth(young, -childhood)
		b.netherHits(foe, young, 1)
		b.pass(4)
		equal(t, "nobody helps a baby", m.mind.target|other.mind.target|ym.mind.target, entity.ID(0))
		equal(t, "it runs", ym.Nature.(*Hoglin).runs > 0, true)
		b.netherHits(foe, e, 1)
		b.pass(4)
		equal(t, "strikes back", m.mind.target, foe.ID)
		equal(t, "others help", other.mind.target, foe.ID)
		equal(t, "babies do not", ym.mind.target, entity.ID(0))

		b.clearNether()
		e, m = b.put("hoglin", 0.5, 64, 0.5)
		for i := range 3 {
			b.netherPiglin(float64(i)*3-2.5, 5.5)
		}
		h := m.Nature.(*Hoglin)
		_, other = b.put("hoglin", -3.5, 64, -1.5)
		dull, will := b.put("hoglin", -3.5, 64, -4.5)
		will.Dull = true
		b.audience.near = nil
		b.netherHits(b.of("piglin")[0], e, 1)
		equal(t, "hoglins that call at once", b.netherHeard("entity.hoglin.angry"), 2)
		will.mind.target = b.of("piglin")[0].ID
		call, _, _ := will.kind.sound(will, "ambient")
		equal(t, "what one without a will calls now and then", call, key.MC("entity.hoglin.ambient"))
		b.exit(dull, entity.Discarded)
		equal(t, "one against many strikes back first", h.runs == 0 && m.mind.target == b.of("piglin")[0].ID, true)
		b.until("it has struck", 100, func() bool { return b.netherHeard("entity.hoglin.attack") > 0 })
		b.pass(2)
		equal(t, "then it runs", h.runs > 0 && m.mind.target == 0, true)
		equal(t, "and the other one", other.Nature.(*Hoglin).runs > 0 && other.mind.target == 0, true)
		b.netherHits(b.of("piglin")[0], e, 1)
		equal(t, "strikes back while it runs", m.mind.target, entity.ID(0))
		if b.netherHeard("entity.hoglin.retreat") == 0 {
			t.Error("nobody hears it")
		}
		h.runs = 2
		b.pass(4)
		equal(t, "runs for ever", h.runs, 0)
		for i := range 3 {
			b.put("hoglin", float64(i)*3-2.5, 64, -5.5)
		}
		b.netherHits(b.of("piglin")[0], e, 1)
		b.pass(4)
		equal(t, "one of many strikes back", m.mind.target != 0 && h.runs == 0, true)
	})
}

func TestHoglinOnALead(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"hoglin", "zoglin"} {
			p, _ := b.join("Anna", 0.5, 64, 5.5)
			e, m := b.put(name, 0.5, 64, 0.5)
			b.Lead(e, p.Entity)
			hunts := func(who *Player) (n int) {
				for range 200 {
					b.netherMoves(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
					if b.pass(1); m.mind.target == who.ID {
						n++
					}
				}
				return n
			}
			equal(t, name+" goes after its holder", hunts(p), 0)
			b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 1.8})
			b.until("a "+name+" hits a holder that is too close", 200, func() bool { return p.Health < 20 })
			b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 5.5})
			other, _ := b.join("Bob", 5.5, 64, 0.5)
			if n := hunts(other); n < 100 {
				t.Errorf("a %s goes after others for %d ticks", name, n)
			}
			b.clearNether()
			b.exit(p.Entity, entity.Unloaded)
			b.exit(other.Entity, entity.Unloaded)
		}
	})
}

func TestHoglinBirth(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		const n = 1000
		for _, c := range []struct {
			name  key.Key
			share float64
			age   int32
		}{{"minecraft:hoglin", hoglinBabies, -childhood}, {"minecraft:zoglin", zoglinBabies, forever}} {
			babies := 0
			for range n {
				e := b.Spawn(b.level, b.Types.ID(c.name), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Hatched)
				if e.Logic.(*Mob).Growth == c.age {
					babies++
				}
				b.exit(e, entity.Discarded)
			}
			if want := n * c.share; math.Abs(float64(babies)-want) > 5*math.Sqrt(want) {
				t.Errorf("%d babies of %d of %s, want about %.0f", babies, n, c.name, want)
			}
		}
	})
}

func TestHoglinThrowsAsFar(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"hoglin", "zoglin"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			most := 0.0
			for range 200 {
				o, _ := b.put("pig", 0.5, 64, 2.5)
				strikes(b.Entities, e, m, &deed{other: o.ID})
				most = max(most, math.Hypot(o.Body.Vel.X, o.Body.Vel.Z))
				b.exit(o, entity.Discarded)
			}
			if most < 1 || most > 1.1 {
				t.Errorf("a %s throws pigs with up to %v blocks per tick, want 1.1", name, most)
			}
		}
	})
}

func TestPiglinComesBackAtOnce(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, f := b.put("cow", 0.5, 64, 12.5)
		f.Still = true
		e, _, x := b.netherPiglin(0.5, 0.5)
		b.pass(2 * brainLooks)
		b.SetTarget(e, foe, AimByPlugin)
		b.pass(20)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}})
		b.SetVelocity(e, geom.Vec3{})
		b.until("it lands", 60, func() bool { return e.Body.OnGround && e.Body.Pos.Y < 65 })
		if n := b.until("it runs again", 40, func() bool { return e.Body.Vel.Z > 0.05 }); n > 5 {
			t.Errorf("it stands for %d ticks after a fall", n)
		}
		equal(t, "gives up in the air", x.stuck, int32(0))
	})
}

func TestNetherRestsOrStrolls(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"piglin", "hoglin", "zoglin"} {
			atOnce := 0
			for range 10 {
				var list []*entity.Entity
				for i := range 9 {
					e, _ := b.put(name, float64(i%3)*20-20.5, 64, float64(i/3)*20-20.5)
					list = append(list, e)
				}
				b.pass(10)
				walking := func(e *entity.Entity) bool {
					return e.Logic.(*Mob).mind.pace > 0 && math.Hypot(e.Body.Vel.X, e.Body.Vel.Z) > 0.001
				}
				early := map[entity.ID]bool{}
				for _, e := range list {
					if early[e.ID] = walking(e); early[e.ID] {
						atOnce++
					}
				}
				for range netherPauses - 10 {
					b.pass(1)
					for _, e := range list {
						if !early[e.ID] && walking(e) {
							t.Fatalf("a %s sets out %d ticks after its birth", name, e.Age)
						}
					}
				}
				b.clearNether()
			}
			if atOnce < 20 || atOnce > 60 {
				t.Errorf("%d of 90 %ss set out at once", atOnce, name)
			}
		}
	})
}

func TestPiglinStrollsAfterPaying(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		const all = 60
		strolls := 0
		for range all {
			e, m, x := b.netherPiglin(0.5, 0.5)
			m.Gear[OffHand], x.admires = b.stack("gold_ingot", 1), 2*brainLooks
			b.drop("gold_ingot", 9, 0.5, 64, 0.5)
			b.pass(2*brainLooks - 2)
			equal(t, "stands with its first ingot", e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.pass(8)
			equal(t, "looks at the next one", x.admires > 0, true)
			if math.Hypot(e.Body.Vel.X, e.Body.Vel.Z) > 0.01 {
				strolls++
			}
			b.clearNether()
		}
		if strolls < all/2 || strolls > all-6 {
			t.Errorf("%d of %d stroll with the next ingot in their hand, want two of three", strolls, all)
		}
	})
}

// TestPiglinGoesToWhomItPaid counts how often a piglin walks up to the player to whom it has just thrown its goods.
func TestPiglinGoesToWhomItPaid(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		b.netherGild(p, "golden_helmet")
		for _, far := range []bool{false, true} {
			if far {
				p.Body.Pos.X = 10.5
			}
			visits := 0
			for range 60 {
				_, m, x := b.netherPiglin(0.5, 0.5)
				m.Gear[OffHand], x.admires = b.stack("gold_ingot", 1), 10
				b.pass(16)
				if m.mind.at < len(m.mind.way) && m.mind.goal == p.Body.Pos {
					visits++
				}
				b.clearNether()
			}
			if !far && (visits < 12 || visits > 40) || far && visits > 0 {
				t.Errorf("%d of 60 go to the player, far away: %v", visits, far)
			}
		}
	})
}

func TestHoglinFlingsNoRocks(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		e, m := b.put("hoglin", 0.5, 64, 0.5)
		for name, want := range map[string]bool{"cow": true, "iron_golem": false} {
			o, _ := b.put(name, 2.5, 64, 0.5)
			hoglinFlings(b.Entities, e, m, o)
			equal(t, name+" flies", o.Body.Vel != geom.Vec3{}, want)
		}
	})
}

func TestHoglinPays(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 30.5)
		for _, c := range []struct {
			name  string
			baby  bool
			worth int32
		}{{"hoglin", true, 3}, {"piglin", true, 5}, {"zoglin", true, 5}, {"hoglin", false, 5}, {"piglin", false, 5}} {
			_, before := b.things()
			e, m := b.put(c.name, 0.5, 64, 0.5)
			if c.baby {
				b.SetGrowth(e, -childhood)
			} else {
				b.rearm(e, m, Feet, b.stack("golden_boots", 1))
			}
			b.netherHits(p.Entity, e, 1000)
			_, after := b.things()
			equal(t, fmt.Sprintf("points for a %s, baby %v", c.name, c.baby), after-before, c.worth)
			if n := b.dropped()["minecraft:porkchop"]; c.baby && n != 0 {
				t.Errorf("a baby hoglin left %d porkchops", n)
			}
		}
	})
}

func TestHoglinFeeding(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		a, m := b.put("hoglin", 0.5, 64, 0.5)
		o, _ := b.put("hoglin", 2.5, 64, 0.5)
		b.hold(p, "crimson_fungus", 3)
		equal(t, "eats", b.Interact(p, a, Touch{}), true)
		equal(t, "stays", m.Stays, true)
		equal(t, "eats twice", b.Interact(p, a, Touch{}), false)
		b.Interact(p, o, Touch{})
		equal(t, "fungi left", p.Inventory.Get(p.Held).Count, 1)
		b.until("a baby", 400, func() bool { p.Health = 20; return len(b.of("hoglin")) == 3 })
	})
}

// TestHoglinsNearAFungusDoNotEat feeds a grown one and a baby beside what hoglins cannot stand, and when it is gone.
func TestHoglinsNearAFungusDoNotEat(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.hold(p, "crimson_fungus", 9)
		e, m := b.put("hoglin", 0.5, 64, 0.5)
		baby, x := b.put("hoglin", 2.5, 64, 0.5)
		m.Still, x.Still, x.Growth = true, true, -20000
		m.Nature.(*Hoglin).calm, x.Nature.(*Hoglin).calm = 1, hoglinCalm
		equal(t, "a grown one eats", b.Interact(p, e, Touch{}), false)
		equal(t, "a baby eats", b.Interact(p, baby, Touch{}), true)
		m.Nature.(*Hoglin).calm = 0
		equal(t, "a grown one eats later", b.Interact(p, e, Touch{}), true)
		equal(t, "fungi left", p.Inventory.Get(p.Held).Count, 7)
	})
}

// --- zoglins ------------------------------------------------------------------------------------------------------------

func TestZoglinTargets(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"cow", "villager", "piglin", "hoglin", "zombie", "happy_ghast", "zoglin", "creeper", "ghast"} {
			o, x := b.put(name, 4.5, 64, 0.5)
			x.Still = true
			e, m := b.put("zoglin", 0.5, 64, 0.5)
			seen := false
			for range 150 {
				b.pass(1)
				seen = seen || m.mind.target == o.ID
				b.netherMoves(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			}
			if want := name != "zoglin" && name != "creeper" && name != "ghast"; seen != want {
				t.Errorf("attacks a %s: %v", name, seen)
			}
			b.clearNether()
		}
		b.stand(t, geom.Vec3{X: 4.5, Y: 64, Z: 0.5})
		b.put("zoglin", 0.5, 64, 0.5)
		b.until("it attacks an armor stand", 300, func() bool { return b.netherHeard("entity.zoglin.attack") > 1 })
	})
}

// TestZoglinGivesUp has somebody on the other side of a trench.
func TestZoglinGivesUp(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(3, 58, -48, 7, 63, 48, "air")
		for _, name := range []string{"cow", "armor_stand"} {
			o, _ := b.stand(t, geom.Vec3{X: 9.5, Y: 64, Z: 0.5})
			if name == "cow" {
				b.exit(o, entity.Discarded)
				var x *Mob
				o, x = b.put(name, 9.5, 64, 0.5)
				x.Still = true
			}
			_, m := b.put("zoglin", 0.5, 64, 0.5)
			b.until("it goes after a "+name, brainLooks+1, func() bool { return m.mind.target == o.ID })
			n := b.until("it gives up on a "+name, netherPatience+20, func() bool { return m.mind.target == 0 })
			if n < netherPatience {
				t.Errorf("it gives up on a %s after %d ticks", name, n)
			}
			b.until("it tries again", brainLooks+1, func() bool { return m.mind.target == o.ID })
			b.exit(o, entity.Discarded)
			b.pass(2)
			equal(t, "target after it is gone", m.mind.target, entity.ID(0))
			b.clearNether()
		}
	})
}

// TestZoglinHitsWithoutAWay has somebody on the other side of a trench, close enough to be hit.
func TestZoglinHitsWithoutAWay(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(3, 58, -48, 3, 63, 48, "air")
		o, x := b.put("cow", 4.5, 64, 0.5)
		x.Still = true
		e, m := b.put("zoglin", 2.6, 64, 0.5)
		b.SetTarget(e, o, AimByPlugin)
		for range 3 * netherPatience {
			x.Health = 10
			b.netherMoves(o, geom.Vec3{X: 4.5, Y: 64, Z: 0.5})
			b.netherMoves(e, geom.Vec3{X: 2.6, Y: 64, Z: 0.5})
			if b.pass(1); m.mind.target != o.ID {
				t.Fatal("it gives up on somebody whom it hits")
			}
		}
		if b.netherHeard("entity.zoglin.attack") < 10 {
			t.Error("it does not hit")
		}
	})
}

func TestNetherUnderWater(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-3, 64, -3, 30, 68, 3, "water")
		for i, name := range []string{"piglin", "hoglin", "zombified_piglin", "zoglin"} {
			_, m := b.put(name, float64(i)*8+0.5, 64, 0.5)
			was := m.Health
			for range 400 {
				b.pass(1)
				b.netherMoves(b.of(name)[0], geom.Vec3{X: float64(i)*8 + 0.5, Y: 64, Z: 0.5})
			}
			equal(t, "a "+name+" drowns", m.Health < was, i < 2)
			b.clearNether()
		}
	})
}

func TestZoglinFrightensVillagers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		foe, z := b.put("zoglin", 0.5, 64, 0.5)
		z.Still = true
		for i := range 8 {
			e, _ := b.put("villager", 0.5+4*math.Cos(float64(i)), 64, 0.5+4*math.Sin(float64(i)))
			b.until(fmt.Sprintf("villager %d has run away", i), 1200, func() bool { return flat(e, foe) > 10 })
			b.exit(e, entity.Discarded)
		}
	})
}

// TestNetherVoices asks for all sounds, of which every version has to know the names.
func TestNetherVoices(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		known := b.data.Reg["minecraft:sound_event"]
		if known == nil {
			t.Fatal("no sounds")
		}
		for name, least := range map[string]int{"piglin": 9, "piglin_brute": 5, "zombified_piglin": 4, "hoglin": 7, "zoglin": 5} {
			_, m := b.put(name, 0.5, 64, 0.5)
			n := 0
			for _, sound := range []string{"ambient", "angry", "retreat", "attack", "hurt", "death", "celebrate", "jealous", "admiring_item", "converted_to_zombified"} {
				if k, volume, _ := m.kind.sound(m, sound); k != "" {
					if n++; b.data.ID("minecraft:sound_event", k) < 0 || volume != 1 && k != "minecraft:entity.zombified_piglin.angry" {
						t.Errorf("%s with %v", k, volume)
					}
				}
			}
			equal(t, "sounds of a "+name, n, least)
		}
		b.clearNether()
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		b.netherGild(p, "golden_helmet")
		b.hold(p, "gold_ingot", 1)
		e, m, x := b.netherPiglin(0.5, 0.5)
		b.pass(2 * brainLooks)
		for _, c := range []struct {
			is   func()
			want key.Key
		}{
			{func() { x.feasts = 9 }, "celebrate"}, {func() { x.runs = 9 }, "retreat"}, {func() { m.mind.target = p.ID }, "angry"}, {func() { x.admires = 9 }, "admiring_item"},
		} {
			name, _, _ := m.kind.sound(m, "ambient")
			equal(t, "mood of one that is idle", x.does(m) != "" || name == key.MC("entity.piglin.jealous"), true)
			c.is()
			name, _, _ = m.kind.sound(m, "ambient")
			equal(t, "calls while it is busy", name, "")
			equal(t, "is busy with", x.does(m), c.want)
		}
		x.feasts, x.runs, x.admires, m.mind.target, x.view.dreads = 0, 0, 0, 0, true
		name, _, _ := m.kind.sound(m, "ambient")
		equal(t, "mood near soul fire", name, key.MC("entity.piglin.retreat"))
		b.exit(e, entity.Discarded)

		_, m = b.put("zombified_piglin", 0.5, 64, 0.5)
		m.Nature.(*DeadPiglin).fast = true
		growl, volume, _ := m.kind.sound(m, "ambient")
		equal(t, "sound of an angry one", growl, "minecraft:entity.zombified_piglin.angry")
		equal(t, "volume while it goes on", volume, 1)
		_, volume, _ = m.kind.sound(m, "angry")
		equal(t, "volume when it begins", volume, 2)
	})
}

// --- places -------------------------------------------------------------------------------------------------------------

func TestNetherGrown(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		e, _ := b.put("piglin", 0.5, 64, 0.5)
		grown, _ := b.put("piglin", 5.5, 64, 0.5)
		b.netherBaby("piglin", 5.5, 1.5)
		_, still := b.put("piglin", 5.5, 64, 2.5)
		_, dead := b.put("piglin", 5.5, 64, 3.5)
		still.Still, dead.Health = true, 0
		b.put("piglin", netherSight+2.5, 64, 0.5)
		anybody := func(*entity.Entity, *Mob, string) bool { return true }
		list := b.netherGrown(e, anybody)
		if len(list) != 1 || list[0] != grown {
			t.Errorf("%d of them help", len(list))
		}
		for range 40 {
			b.put("piglin", 5.5, 64, 0.5)
		}
		equal(t, "helpers of a crowd", len(b.netherGrown(e, anybody)), 41)
	})
}

// netherLit makes it as bright as next to a lamp everywhere, or dark.
func (b *lab) netherLit(on bool) {
	c := b.blocks.Column(geom.ChunkPos{})
	for i := range c.Sec {
		if err := c.SetLevels(world.Glow, i, world.Uniform(on)); err != nil {
			b.t.Fatal(err)
		}
	}
}

func TestNetherSpawns(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		at := geom.BlockPos{X: 0, Y: 64, Z: 0}
		for name, bright := range map[string]bool{"piglin": false, "zombified_piglin": false, "hoglin": true} {
			k := b.kinds[b.Types.ID(key.MC(name))]
			equal(t, name+" lurks", k.lurks, false)
			for _, c := range []struct {
				below string
				lamp  bool
				want  bool
			}{{"netherrack", false, true}, {"nether_wart_block", false, false}, {"crimson_nylium", true, bright}, {"nether_wart_block", true, false}} {
				b.blocks.Put(0, 63, 0, c.below)
				b.netherLit(c.lamp)
				if got := k.spawns(w, 1, at); got != c.want {
					t.Errorf("%s on %s, lamp %v: %v", name, c.below, c.lamp, got)
				}
			}
		}
		for _, name := range []string{"piglin_brute", "zoglin"} {
			equal(t, name+" lurks", b.kinds[b.Types.ID(key.MC(name))].lurks, true)
		}
		equal(t, "piglins in peace", b.kinds[b.Types.ID("minecraft:piglin")].gentle, b.has("minecraft:sulfur_cube"))
		equal(t, "others in peace", b.kinds[b.Types.ID("minecraft:zombified_piglin")].gentle || b.kinds[b.Types.ID("minecraft:hoglin")].gentle, false)
		equal(t, "a group", b.Entities.flock(b.Types.ID("minecraft:zombified_piglin")), deadPiglinGroup)
	})
}

// TestNetherShuns uses real chunks, because only those can be searched.
func TestNetherShuns(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newNether(t, version, 3)
			for _, c := range []struct {
				name, block string
				want        bool
			}{
				{"piglin", "soul_lantern", true}, {"piglin", "soul_campfire[lit=true]", true}, {"piglin", "soul_campfire[lit=false]", false}, {"piglin", "warped_fungus", false},
				{"hoglin", "warped_fungus", true}, {"hoglin", "potted_warped_fungus", true}, {"hoglin", "respawn_anchor", true}, {"hoglin", "soul_lantern", false},
			} {
				b.place(0, 64, 0, 0, 64, 0, c.block)
				gone := 0
				for range 5 { // some go for a walk
					for i := range 8 {
						b.put(c.name, 0.5+3*math.Cos(float64(i)), 64, 0.5+3*math.Sin(float64(i)))
					}
					b.pass(4 * brainLooks)
					for _, e := range b.of(c.name) {
						if math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5) > 5 {
							gone++
						}
						b.exit(e, entity.Discarded)
					}
				}
				if gone > 25 != c.want {
					t.Errorf("%s and %s: %d of 40 went away", c.name, c.block, gone)
				}
				b.clearNether()
			}

			b.place(0, 64, 0, 0, 64, 0, "warped_fungus")
			foe, f := b.put("cow", 0.5, 64, 2.5)
			f.Still = true
			fighter, _ := b.put("hoglin", 2.5, 64, 0.5)
			b.SetTarget(fighter, foe, AimByPlugin)
			for range 100 {
				f.Health = 10
				b.netherMoves(foe, geom.Vec3{X: 0.5, Y: 64, Z: 2.5})
				if b.pass(1); flat(fighter, foe) > 4 {
					t.Fatal("a fungus drives one out of a fight")
				}
			}
			b.clearNether()

			e, m := b.put("hoglin", 2.5, 64, 0.5)
			b.pass(brainLooks + 2)
			p, _ := b.join("Anna", 0.5, 64, 4.5)
			for range 100 {
				b.netherMoves(e, geom.Vec3{X: 2.5, Y: 64, Z: 0.5})
				if b.pass(1); m.mind.target == p.ID {
					t.Fatal("it hunts next to what repels it")
				}
			}
			b.place(0, 64, 0, 0, 64, 0, "air")
			rest := m.Nature.(*Hoglin).calm
			equal(t, "ticks until it hunts", b.until("it hunts", 300, func() bool {
				b.netherMoves(e, geom.Vec3{X: 2.5, Y: 64, Z: 0.5})
				return m.mind.target == p.ID
			}), int(rest))
		})
	}
}

// netherTraces sums up everybody with all that is saved.
func (b *lab) netherTraces() string {
	h := fnv.New64a()
	n := 0
	for e := range b.level.Ents.(*entity.Index).All() {
		if n++; isPlayer(e) {
			continue
		}
		fmt.Fprint(h, e.ID, e.Body, nbt.Format(b.Save(e)))
		if m, ok := e.Logic.(*Mob); ok {
			fmt.Fprintf(h, "%v %+v", m.mind, m.Nature)
		}
	}
	return fmt.Sprintf("%d entities, %x", n, h.Sum64())
}

// newNether is a lab with everything of a real version whose blocks are in the world model.
func newNether(t *testing.T, version string, radius int32) (*lab, world.Slots) {
	b := newPackLab(t, version, &testSky{darkness: night})
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:the_nether", Type: b.data.ID("minecraft:dimension_type", "minecraft:the_nether"), MinY: -64, Sections: 24}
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
	b.place(-16*radius, 62, -16*radius, 16*radius-1, 63, 16*radius-1, "netherrack")
	return b, arena
}

// netherWhim is a whim that also meddles with gear, pushes and those that turn into others.
type netherWhim struct{ whim }

func (w *netherWhim) Dresses() bool                                               { return true }
func (w *netherWhim) Dressed(*entity.Entity, []uint8, []item.Stack, []item.Stack) { w.answer() }
func (w *netherWhim) Transforming(*entity.Entity, []*entity.Entity, string) bool  { return w.answer() }
func (w *netherWhim) Hurling(_ *Player, v geom.Vec3) (geom.Vec3, bool)            { return v, w.answer() }
func (w *netherWhim) Shoving(_, _ *entity.Entity, _ Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	return push, w.answer()
}

// TestNetherWithPlugins changes the world in the middle of everything that these mobs do.
func TestNetherWithPlugins(t *testing.T) {
	for i, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			r := rand.New(rand.NewPCG(uint64(i), 6))
			b.env.Listener = &netherWhim{whim{b: b, r: r}}
			b.addLevel("minecraft:the_nether", 1)
			for i := range 3 {
				b.join(fmt.Sprint(i), float64(i*4), 66, float64(i))
			}
			kinds := []key.Key{"minecraft:piglin", "minecraft:piglin", "minecraft:hoglin", "minecraft:piglin_brute", "minecraft:zombified_piglin", "minecraft:zoglin"}
			for step := range 120 {
				b.mischief(r)
				room := b.rooms[r.IntN(2)]
				at := geom.Vec3{X: r.Float64()*30 - 15, Y: 64, Z: r.Float64()*30 - 15}
				if room.ents.Len() < 120 {
					b.Spawn(room.Level, b.Types.ID(kinds[r.IntN(len(kinds))]), at, Summoned)
				}
				b.DropItem(room.Level, at, geom.Vec3{}, b.stack([]string{"gold_ingot", "golden_axe", "porkchop", "gold_block"}[r.IntN(4)], 1+r.Int32N(3)), 0)
				var near []*entity.Entity
				for e := range room.ents.All() {
					if m, ok := e.Logic.(*Mob); ok && !m.Dead() {
						near = append(near, e)
					}
				}
				p := b.players[r.IntN(len(b.players))]
				if len(near) > 0 && alive(p.Entity) {
					e := near[r.IntN(len(near))]
					b.hold(p, []string{"gold_ingot", "crimson_fungus"}[r.IntN(2)], 3)
					b.Interact(p, e, Touch{})
					if exile := netherExileOf(e.Logic.(*Mob)); exile != nil && r.IntN(4) == 0 {
						exile.away = zombifiesAfter
					}
					b.AngerPiglins(p, geom.BlockPos{}, r.IntN(2) == 0)
				}
				b.pass(3)
				b.check(step)
			}
		})
	}
}

func TestNetherDoesNotAllocate(t *testing.T) {
	b, _ := newNether(t, versions[len(versions)-1], 4)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.netherGild(p, "golden_helmet")
	names := []string{"piglin", "hoglin", "zombified_piglin", "piglin_brute", "zoglin"}
	for i := range 200 {
		at := geom.Vec3{X: float64(i*13%60) - 30, Z: float64(i*29%60) - 30}
		e, _ := b.put(names[i%len(names)], at.X, 64, at.Z)
		e.Extra.PutBool("CanPickUpLoot", true)
		b.drop([]string{"gold_ingot", "dirt"}[i%2], 1, at.Z, 64, at.X)
	}
	var chunks []geom.ChunkPos
	for i := range int32(64) {
		chunks = append(chunks, geom.ChunkPos{X: i&7 - 4, Z: i>>3 - 4})
	}
	m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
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
	for range 400 {
		round()
	}
	equal(t, "allocations", testing.AllocsPerRun(300, round), 0.0)
}

// netherLog hears nothing of ticks that are late, because the clock of the test runs too fast.
type netherLog struct{ testLog }

func (netherLog) Warnf(string, ...any) {}

func TestNetherOnAnyNumberOfWorkers(t *testing.T) {
	version, want := versions[len(versions)-1], ""
	for _, workers := range []int{1, 3, 8} {
		b, slots := newNether(t, version, 4)
		pool, done := work.NewPool(workers), 0
		e := tick.New(tick.Options{
			Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
			Online: func() int { return 0 }, Log: netherLog{testLog{t}},
		})
		e.AddLevel(b.level)
		b.Install(e, workers)
		for i, head := range []string{"golden_helmet", "", "piglin_head"} {
			p, _ := b.join(fmt.Sprint("Player", i), float64(i*20-20), 64, float64(i*7-12))
			b.netherGild(p, head)
		}
		for i := range 200 {
			name := []string{"piglin", "piglin", "hoglin", "zombified_piglin", "piglin_brute", "piglin", "zoglin"}[i%7]
			at := geom.Vec3{X: float64(i*13%100) - 50, Y: 64, Z: float64(i*29%100) - 50}
			x := b.Spawn(b.level, b.Types.ID(key.MC(name)), at, Summoned)
			if i%9 == 0 {
				b.drop([]string{"gold_ingot", "golden_sword", "porkchop"}[i%3], 3, at.X, 64, at.Z)
			}
			if i%10 == 0 {
				b.netherHits(b.Players()[i%3].Entity, x, 1)
			}
		}
		hash := ""
		e.AddEnd(system{"count", func(*tick.Tick) {
			if done++; done == 200 {
				hash = b.netherTraces()
				e.Stop("done")
			}
		}})
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		pool.Close()
		if want == "" {
			want = hash
		}
		equal(t, fmt.Sprintf("with %d workers", workers), hash, want)
	}
}
