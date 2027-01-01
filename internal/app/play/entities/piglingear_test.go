package entities

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// geared returns something in a state: its name, then "worn", "named" or enchantments. "" is nothing.
func (b *lab) geared(what string) item.Stack {
	b.t.Helper()
	words := strings.Fields(what)
	if len(words) == 0 {
		return item.Stack{}
	}
	st, spells := b.stack(words[0], 1), nbt.NewCompound()
	for _, w := range words[1:] {
		switch w {
		case "worn":
			st = b.env.Items.WithDamage(st, 20)
		case "named":
			st = b.with(st, "minecraft:custom_name", "X")
		default:
			spells.Put("minecraft:"+w, int32(1))
		}
	}
	if spells.Len() > 0 {
		st = b.with(st, "minecraft:enchantments", spells)
	}
	return st
}

func TestPiglinsWeighGear(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.env.Spells = undeadBinds{}
		for _, c := range []struct {
			baby              bool
			hand, head, finds string
			holds, wears, bag string
			falls             string
		}{
			{hand: "golden_sword", finds: "golden_sword unbreaking", holds: "golden_sword unbreaking"},
			{hand: "golden_sword unbreaking", finds: "golden_sword", holds: "golden_sword unbreaking", bag: "golden_sword"},
			{hand: "golden_sword worn", finds: "golden_sword", holds: "golden_sword"},
			{hand: "golden_sword", finds: "golden_sword worn", holds: "golden_sword", bag: "golden_sword worn"},
			{hand: "golden_sword", finds: "golden_sword named", holds: "golden_sword named"},
			{hand: "golden_sword worn named", finds: "golden_sword", holds: "golden_sword"},
			{hand: "golden_sword worn unbreaking", finds: "golden_sword", holds: "golden_sword worn unbreaking", bag: "golden_sword"},
			{hand: "iron_sword", finds: "golden_sword", holds: "golden_sword"},
			{hand: "iron_sword binding_curse", finds: "golden_sword", holds: "iron_sword binding_curse", bag: "golden_sword"},
			{hand: "crossbow", finds: "crossbow quick_charge", holds: "crossbow quick_charge"},
			{hand: "crossbow binding_curse", finds: "crossbow unbreaking quick_charge", holds: "crossbow binding_curse"},
			{head: "leather_helmet", finds: "iron_helmet", wears: "iron_helmet"},
			{head: "leather_helmet binding_curse", finds: "iron_helmet", wears: "leather_helmet binding_curse"},
			{head: "golden_helmet", finds: "golden_helmet", holds: "golden_helmet", wears: "golden_helmet"},
			{head: "iron_helmet binding_curse", finds: "golden_helmet", holds: "golden_helmet", wears: "iron_helmet binding_curse"},
			{hand: "stick", head: "golden_helmet", finds: "golden_helmet", holds: "stick", wears: "golden_helmet", bag: "golden_helmet"},
			{head: "golden_helmet", finds: "golden_horse_armor", wears: "golden_helmet", bag: "golden_horse_armor"},
			{baby: true, hand: "golden_sword", head: "golden_helmet", finds: "golden_helmet", holds: "golden_helmet", wears: "golden_helmet", bag: "golden_sword"},
			{baby: true, hand: "iron_sword", head: "golden_helmet", finds: "golden_helmet", holds: "golden_helmet", wears: "golden_helmet", falls: "iron_sword"},
			{baby: true, hand: "iron_sword binding_curse", finds: "golden_sword", holds: "golden_sword", falls: "iron_sword binding_curse"},
			{baby: true, hand: "golden_sword unbreaking", finds: "golden_sword", holds: "golden_sword", bag: "golden_sword unbreaking"},
		} {
			e, m, x := b.netherPiglin(0.5, 0.5)
			if c.baby {
				b.SetGrowth(e, forever)
			}
			for slot, what := range map[uint8]string{MainHand: c.hand, Head: c.head} {
				b.rearm(e, m, slot, b.geared(what))
				SetDropChance(e, slot, 0)
			}
			b.Bag(e)
			if st := b.geared(c.finds); x.picks(b.Entities, e, m, st, normal) {
				x.stows(b.Entities, e, m, st, 0)
			}
			for place, v := range map[string][2]item.Stack{"holds": {m.Gear[MainHand], b.geared(c.holds)}, "wears": {m.Gear[Head], b.geared(c.wears)}} {
				if !item.Same(v[0], v[1]) {
					t.Errorf("%+v: %s %s", c, place, b.nameOf(v[0]))
				}
			}
			for place, v := range map[string]struct {
				got  []item.Stack
				want string
			}{"has in its bag": {b.bagged(e), c.bag}, "drops": {b.lying(), c.falls}} {
				want := b.geared(v.want)
				if len(v.got) != int(want.Count) || len(v.got) > 0 && !item.Same(v.got[0], want) {
					t.Errorf("%+v: %s %v", c, place, v.got)
				}
			}
			b.clearNether()
		}
	})
}

// lying returns everything that lies around.
func (b *lab) lying() (list []item.Stack) {
	for _, e := range b.of("item") {
		list = append(list, e.Logic.(*Item).Stack)
	}
	return list
}

// TestOldGearFalls: at the feet of whoever takes something better. The young throw it to a player when they only hold what they love.
func TestOldGearFalls(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 6.5, 72, 6.5)
		for _, kind := range []string{"zombie", "skeleton", "piglin"} {
			e, m := b.put(kind, 0.5, 64, 0.5)
			b.rearm(e, m, Head, b.stack("leather_helmet", 1))
			SetDropChance(e, Head, alwaysDropped)
			b.equip(e, m, Head, b.stack("iron_helmet", 1))
			o := b.of("item")[0]
			if v := o.Body.Vel; o.Body.Pos != e.Body.Pos || math.Abs(v.X) > 0.1 || math.Abs(v.Z) > 0.1 || v.Y != 0.2 {
				t.Errorf("the helmet of a %s falls from %v with %v", kind, o.Body.Pos, v)
			}
			b.clearNether()
		}
		e, m, x := b.netherPiglin(0.5, 0.5)
		b.SetGrowth(e, forever)
		b.rearm(e, m, MainHand, b.stack("iron_sword", 1))
		b.rearm(e, m, OffHand, b.stack("golden_horse_armor", 1))
		x.admires = 0
		piglinPutsAway(b.Entities, e, m, &deed{other: p.ID})
		o := b.of("item")[0]
		equal(t, "ticks until it can be taken", o.Logic.(*Item).Delay, pickedAfter)
		if v, want := o.Body.Vel, (geom.Vec3{X: 6, Y: 9, Z: 6}); math.Abs(v.Squared()-0.09) > 1e-6 || math.Abs(v.X*want.Y-v.Y*want.X) > 1e-6 || v.X != v.Z {
			t.Errorf("thrown with %v, not to the player", v)
		}
	})
}

func TestBrutesWeighAxes(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.env.Spells = undeadBinds{}
		for _, c := range []struct{ holds, finds, then string }{
			{"golden_axe", "golden_axe unbreaking", "golden_axe unbreaking"}, {"golden_axe unbreaking", "golden_axe", "golden_axe unbreaking"},
			{"golden_axe worn", "golden_axe", "golden_axe"}, {"golden_axe", "golden_axe named", "golden_axe named"},
			{"golden_axe binding_curse", "golden_axe unbreaking looting", "golden_axe unbreaking looting"},
			{"golden_sword binding_curse", "golden_axe", "golden_axe"}, {"crossbow", "golden_axe", "golden_axe"}, {"netherite_axe", "golden_axe", "netherite_axe"},
			{"iron_sword", "golden_sword", "iron_sword"}, {"golden_axe", "netherite_axe", "golden_axe"},
		} {
			e, m := b.put("piglin_brute", 0.5, 64, 0.5)
			e.Extra.PutBool(mayGather, true)
			b.rearm(e, m, MainHand, b.geared(c.holds))
			b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.geared(c.finds), 0)
			b.pass(10)
			if got := m.Gear[MainHand]; !item.Same(got, b.geared(c.then)) {
				t.Errorf("%+v: holds %s", c, b.nameOf(got))
			}
			for _, o := range slices.Concat(b.of("item"), []*entity.Entity{e}) {
				b.exit(o, entity.Discarded)
			}
		}
	})
}
