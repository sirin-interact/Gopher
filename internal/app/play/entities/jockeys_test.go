package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// plain reports whether a being holds an item of a type without magic.
func (b *lab) plain(m *Mob, name string) bool {
	_, usual := b.component(m.Gear[MainHand], "minecraft:enchantments")
	return b.isItem(m.Gear[MainHand], key.MC(name)) && usual
}

func TestZombieHorsesBringZombies(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20.5)
		kind := b.Types.ID("minecraft:zombie_horse")
		for _, why := range []Reason{Hatched, Summoned, FromCage, Dispensed, ByPlugin} {
			b.Spawn(b.level, kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, why)
		}
		b.pass(3)
		equal(t, "zombies on those that did not come by themselves", len(b.of("zombie")), 0)
		for _, e := range b.of("zombie_horse") {
			b.exit(e, entity.Discarded)
		}
		horse := b.Spawn(b.level, kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		b.pass(3)
		zombies := b.of("zombie")
		equal(t, "zombies", len(zombies), 1)
		m := zombies[0].Logic.(*Mob)
		equal(t, "it rides with a plain spear", zombies[0].Vehicle == horse.ID && b.plain(m, "iron_spear"), true)
		equal(t, "one of them stays", m.Stays || horse.Logic.(*Mob).Stays, false)
		equal(t, "the horse is tame", steedOf(horse.Logic.(*Mob)).tame(), false)

		b.exit(horse, entity.Discarded)
		b.exit(zombies[0], entity.Discarded)
		b.rules.difficulty = peaceful
		judge := &jockeyJudge{}
		b.env.Listener = judge
		b.Spawn(b.level, kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		b.pass(3)
		equal(t, "only the horse appears in a peaceful world", len(judge.kinds) == 1 && judge.kinds[0] == kind, true)
	})
}

// jockeyJudge notes who appears, and may change what they hold.
type jockeyJudge struct {
	Quiet
	kinds []registry.ID
	meets func(e *entity.Entity)
}

func (j *jockeyJudge) Spawning(e *entity.Entity, _ *tick.Level, _ Reason) bool {
	j.kinds = append(j.kinds, e.Type)
	if j.meets != nil {
		j.meets(e)
	}
	return true
}

// huskWithCamel lets husks appear until one of them brings a camel, and returns that. Nil means that none of 1000 does.
func (b *lab) huskWithCamel() *entity.Entity {
	for range 1000 {
		e := b.Spawn(b.level, b.Types.ID("minecraft:husk"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		if e.Logic.(*Mob).Nature.(*Husk).brings {
			return e
		}
		b.exit(e, entity.Discarded)
	}
	return nil
}

func TestHusksBringCamels(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20.5)
		for _, young := range []bool{false, true} {
			e := b.huskWithCamel()
			m := e.Logic.(*Mob)
			b.SetGrowth(e, map[bool]int32{true: forever}[young])
			b.pass(3)
			camels, parched := b.of("camel_husk"), b.of("parched")
			equal(t, "camels and parched", [2]int{len(camels), len(parched)}, [2]int{1, 1})
			equal(t, "the husk rides in front", len(camels[0].Riders) == 2 && camels[0].Riders[0] == e.ID && camels[0].Riders[1] == parched[0].ID, true)
			x := parched[0].Logic.(*Mob)
			equal(t, "spear and bow", b.plain(m, "iron_spear") && b.isItem(x.Gear[MainHand], "minecraft:bow"), true)
			equal(t, "one of them stays", m.Stays || x.Stays || camels[0].Logic.(*Mob).Stays, false)
			for _, o := range []*entity.Entity{e, parched[0], camels[0]} {
				b.exit(o, entity.Discarded)
			}
		}

		sword, speared := b.enchanted("iron_sword"), false
		b.env.Listener = &jockeyJudge{meets: func(e *entity.Entity) {
			m := e.Logic.(*Mob)
			if x, ok := m.Nature.(*Husk); ok && x.brings {
				speared = b.plain(m, "iron_spear")
				b.rearm(e, m, MainHand, sword)
			}
		}}
		e := b.huskWithCamel()
		b.pass(3)
		equal(t, "who is asked sees the spear", speared, true)
		equal(t, "it rides with what it got from them", e.Vehicle != 0 && e.Logic.(*Mob).Gear[MainHand] == sword, true)

		b.blocks.Fill(-3, 66, -3, 3, 66, 3, "stone")
		equal(t, "brings a camel below a low roof", b.huskWithCamel() != nil, false)
	})
}

func TestShareOfHusksWithCamels(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for why, want := range map[Reason]float64{Naturally: 0.1, Hatched: 0, FromCage: 0, Summoned: 0} {
		const many = 10000
		n := 0.0
		for range many {
			e := b.newMob(b.Types.ID("minecraft:husk"), geom.Vec3{Y: 64})
			if b.finish(e, b.level, why); e.Logic.(*Mob).Nature.(*Husk).brings {
				n++
			}
		}
		if got := n / many; math.Abs(got-want) > want/5 {
			t.Errorf("%.3f of all husks by %s bring a camel, want %.3f", got, why, want)
		}
	}
}
