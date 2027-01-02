package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The test data have none of these animals, so that others take over their kind.

// TestPluginsLeadLlamas has one follow another without a lead, which none does by itself.
func TestPluginsLeadLlamas(t *testing.T) {
	b := newMeadow(t, nil)
	b.teach("horse", llamaKind(llamaPanics(1, 1.2), &[]registry.ID{}))
	b.join("Anna", 8.5, 64, 8.5)
	first, m := b.put("horse", 0.5, 64, 0.5)
	m.Still = true
	second, _ := b.put("horse", 12.5, 64, 0.5)
	cow, _ := b.put("cow", 0.5, 64, 12.5)
	links := func(what string, e *entity.Entity, ahead, behind entity.ID) {
		t.Helper()
		a, z := CaravanOf(e)
		equal(t, what, [2]entity.ID{a, z}, [2]entity.ID{ahead, behind})
	}
	equal(t, "follows itself", b.JoinCaravan(first, first), false)
	equal(t, "follows a cow", b.JoinCaravan(first, cow), false)
	equal(t, "a cow follows", b.JoinCaravan(cow, first), false)
	equal(t, "follows", b.JoinCaravan(second, first), true)
	links("the second one", second, first.ID, 0)
	links("the first one", first, 0, second.ID)
	b.until("it is there", 400, func() bool { return flat(first, second) < 5 })
	b.pass(40)
	links("the second one after a while", second, first.ID, 0)
	if err := b.Rewrite(second, b.Save(second)); err != nil {
		t.Fatal(err)
	}
	links("the second one with something else changed", second, first.ID, 0)

	equal(t, "turns round", b.JoinCaravan(first, second), true)
	links("the first one behind", first, second.ID, 0)
	links("the second one ahead", second, 0, first.ID)
	equal(t, "leaves", b.JoinCaravan(first, nil), true)
	links("the first one alone", first, 0, 0)
	links("the second one alone", second, 0, 0)

	b.JoinCaravan(second, first)
	b.exit(first, entity.Discarded)
	b.until("it follows nobody", 20, func() bool { ahead, _ := CaravanOf(second); return ahead == 0 })
}

func TestPluginsRollArmadillos(t *testing.T) {
	b := newMeadow(t, nil)
	b.teach("cow", armadilloKind(&farmFinds{}))
	b.join("Anna", 12.5, 64, 0.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	pig, _ := b.put("pig", 0.5, 64, 12.5)
	x := m.Nature.(*Armadillo)
	b.pass(2)
	equal(t, "a pig", b.Roll(pig, true), false)
	equal(t, "opens while it is", b.Roll(e, false), false)
	equal(t, "rolls up", b.Roll(e, true), true)
	equal(t, "state", x.State, armadilloRolling)
	equal(t, "others see it", x.Shut, true)
	b.until("it is rolled up", armadilloRolls+5, func() bool { return x.State == armadilloScared })
	equal(t, "rolls up twice", b.Roll(e, true), false)
	equal(t, "opens", b.Roll(e, false), true)
	equal(t, "state then", x.State, armadilloUnrolling)
	b.until("it is open", armadilloUnrolls+5, func() bool { return x.State == armadilloIdle })
	m.fluids.Water = 1
	equal(t, "rolls up in water", b.Roll(e, true), false)
	m.fluids.Water, m.Still = 0, true
	equal(t, "rolls up without a will", b.Roll(e, true), false)
	x.State, x.Shut = armadilloScared, true
	equal(t, "opens without a will", b.Roll(e, false), true)
	equal(t, "state without a will", x.State, armadilloIdle)
	equal(t, "shut without a will", x.Shut, false)
}

func TestPluginsHurryPigs(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("pig", 0.5, 64, 0.5)
	cow, _ := b.put("cow", 5.5, 64, 0.5)
	is := func(what string, lasts, over int32) {
		t.Helper()
		if l, o, ok := b.Dash(e); !ok || l != lasts || o != over {
			t.Errorf("%s: %d of %d, %v, want %d of %d", what, o, l, ok, over, lasts)
		}
	}
	is("at first", 0, 0)
	equal(t, "hurries", b.SetDash(e, 200), true)
	is("from now on", 200, 0)
	m.dash.over += 50
	is("after a while", 200, 50)
	equal(t, "jumps ahead", b.SetDashed(e, 120), true)
	equal(t, "ticks that are over", m.dash.over, 120)
	equal(t, "too far", b.SetDashed(e, 201) || b.SetDashed(e, -1), false)
	if err := b.Rewrite(e, b.Save(e)); err != nil {
		t.Fatal(err)
	}
	is("with something else changed", 200, 120)
	b.SetDashed(e, 200)
	is("in the end", 0, 0)
	b.SetDashed(e, 0)
	equal(t, "ticks that are over after the end", e.Logic.(*Mob).dash.over, 200)
	equal(t, "a cow", b.SetDash(cow, 200), false)
}

func TestPluginsLeadFish(t *testing.T) {
	b := newMeadow(t, nil)
	b.teach("cow", cods())
	var all [3]*entity.Entity
	for i := range all {
		all[i], _ = b.put("cow", float64(i), 64, 0.5)
	}
	pig, _ := b.put("pig", 0.5, 64, 5.5)
	is := func(what string, e *entity.Entity, leader entity.ID, mates int32) {
		t.Helper()
		if l, n, most, ok := SchoolOf(e); !ok || l != leader || n != mates || most != codSchool-1 {
			t.Errorf("%s: follows %d, %d of %d follow it, want %d and %d", what, l, n, most, leader, mates)
		}
	}
	equal(t, "follows itself or a pig", b.JoinSchool(all[0], all[0]) || b.JoinSchool(all[0], pig) || b.JoinSchool(pig, all[0]), false)
	equal(t, "two follow", b.JoinSchool(all[0], all[2]) && b.JoinSchool(all[1], all[2]), true)
	is("the last one leads", all[2], 0, 2)
	b.JoinSchool(all[0], all[1])
	is("the first follows the second", all[0], all[1].ID, 0)
	is("the last one has one left", all[2], 0, 1)
	b.JoinSchool(all[2], all[1])
	is("the second leads", all[1], 0, 2)
	is("the last one follows", all[2], all[1].ID, 0)
	for _, e := range all[1:] {
		if err := b.Rewrite(e, b.Save(e)); err != nil {
			t.Fatal(err)
		}
	}
	is("the second with something else changed", all[1], 0, 2)
	is("the last one with something else changed", all[2], all[1].ID, 0)
	b.JoinSchool(all[0], nil)
	is("the first swims alone", all[0], 0, 0)
	schoolCounts(b.Entities, all[1], all[1].Logic.(*Mob), nil)
	is("the second has counted", all[1], 0, 1)
}

func TestPluginsSendBats(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("cow", 0.5, 64, 0.5)
	to := geom.BlockPos{X: 3, Y: 70, Z: 4}
	equal(t, "a cow", SetFlight(e, &to), false)
	m.Nature = &Bat{}
	for _, want := range []*geom.BlockPos{nil, &to, nil} {
		equal(t, "takes it", SetFlight(e, want), true)
		if got, ok := FlightOf(e); !ok || (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("flies to %v, %v, want %v", got, ok, want)
		}
	}
	b.teach("cow", batKind())
	bat, _ := b.put("cow", 4.5, 64, 0.5)
	SetFlight(bat, &to)
	if err := b.Rewrite(bat, b.Save(bat)); err != nil {
		t.Fatal(err)
	}
	if got, _ := FlightOf(bat); got == nil || *got != to {
		t.Errorf("flies to %v with something else changed, want %v", got, to)
	}
}

func TestPluginsSendTraders(t *testing.T) {
	b := newMeadow(t, nil)
	b.teach("cow", wanderingTrader(&traderEnemies{}))
	b.join("Anna", 8.5, 64, 8.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	m.SetBase(b.known.speed, 0.7)
	pig, _ := b.put("pig", 0.5, 64, 20.5)
	equal(t, "a pig", b.SendTrader(pig, nil), false)
	x := TraderIn(e)
	equal(t, "goes", b.SendTrader(e, &geom.BlockPos{X: 12, Y: 64}), true)
	b.until("it is there", 600, func() bool { return x.Goal == nil })
	if at := e.Body.Pos; at.X < 10 || at.X > 14.5 {
		t.Errorf("it got to %v", at)
	}
	b.SendTrader(e, &geom.BlockPos{X: -12, Y: 64})
	b.SendTrader(e, nil)
	equal(t, "goes nowhere", x.Goal == nil, true)

	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	thirst := func(what string, potion, milk bool) {
		t.Helper()
		a, z := traderThirst(&thought{w: w, e: e, m: m})
		equal(t, what, [2]bool{a, z}, [2]bool{potion, milk})
	}
	b.rooms[0].darkness = sunset
	thirst("at night", true, false)
	x.NoPotion = true
	thirst("at night without potions", false, false)
	b.AddEffect(e, Effect{ID: b.effect("invisibility"), Ticks: 1000}, ByOrder, nil)
	b.rooms[0].darkness = 0
	thirst("by day", false, true)
	x.NoMilk = true
	thirst("by day without milk", false, false)
	again, err := b.revive(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	if y := TraderIn(again); !y.NoPotion || !y.NoMilk {
		t.Errorf("out of its file it drinks a potion: %v, milk: %v", !y.NoPotion, !y.NoMilk)
	}
	x.NoPotion, x.NoMilk = false, false
	saved := b.Save(e)
	equal(t, "its file names what is usual", saved.Has(savedNoPotion) || saved.Has(savedNoMilk), false)
}
