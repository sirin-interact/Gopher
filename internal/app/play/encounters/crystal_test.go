package encounters

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// crystalSlots returns what players see of a crystal.
func crystalSlots(b *lab, e *entity.Entity) (beam *geom.BlockPos, bottom bool) {
	beam, _ = e.Meta[b.s.known.beam].(*geom.BlockPos)
	bottom, set := e.Meta[b.types.Slot("EndCrystal", "DATA_SHOW_BOTTOM")].(bool)
	return beam, bottom || !set
}

func TestCrystalsBreak(t *testing.T) {
	eachVersion(t, func(b *lab) {
		anna := b.join("Anna", at(30.5, 64, 0.5))
		dragon := b.summon("ender_dragon", at(-60, 100, 0), "{NoAI:1b}")
		boom := entities.Source{Type: b.ents.Damage("minecraft:player_explosion").Type, By: anna.Entity}
		for _, c := range []struct {
			by      string
			hit     func(e *entity.Entity)
			refuse  string
			safe    bool
			explode int
			stays   bool
		}{
			{by: "a fist", hit: func(e *entity.Entity) { b.hit(anna, e, 1) }, explode: 1},
			{by: "an arrow", hit: func(e *entity.Entity) { b.shoot(anna.Entity, at(4.5, 65, 0.5), at(-1, 0, 0), 2); b.pass(10) }, explode: 1},
			{by: "an explosion", hit: func(e *entity.Entity) { b.ents.Hurt(e, boom, 5) }},
			{by: "a dragon", hit: func(e *entity.Entity) { b.ents.Hurt(e, entities.Source{Type: boom.Type, By: dragon}, 5) }, stays: true},
			{by: "a fist on a safe one", hit: func(e *entity.Entity) { b.hit(anna, e, 1) }, safe: true, stays: true},
			{by: "a refused fist", hit: func(e *entity.Entity) { b.hit(anna, e, 1) }, refuse: "Hurting end_crystal", stays: true},
			{by: "a fist without an explosion", hit: func(e *entity.Entity) { b.hit(anna, e, 1) }, refuse: "Priming end_crystal", stays: true},
		} {
			e := b.summon("end_crystal", at(0.5, 64, 0.5), "")
			b.pass(1)
			b.land.crystals.mind(e).safe = c.safe
			b.ears.calls = nil
			if c.refuse != "" {
				b.ears.refuse = only(c.refuse)
			}
			c.hit(e)
			b.ears.refuse = nil
			if n := b.ears.count("Exploding end_crystal"); n != c.explode || b.s.here(b.land, e) != c.stays {
				b.t.Errorf("%s: %d explosions, still there: %t, %v", c.by, n, b.s.here(b.land, e), b.ears.calls)
			}
			if c.stays {
				b.land.crystals.mind(e).safe = false
				if b.hit(anna, e, 1); b.s.here(b.land, e) {
					b.t.Errorf("after %s nothing breaks it", c.by)
				}
			}
			b.fill(-8, 56, -8, 8, 63, 8, "stone")
			b.pass(1)
		}
	})
}

func TestWhatCrystalsMeet(t *testing.T) {
	eachVersion(t, func(b *lab) {
		anna := b.join("Anna", at(30.5, 64, 0.5))
		for name, stays := range map[string]bool{
			"wind_charge": true, "breeze_wind_charge": true, "small_fireball": true, "fireball": true, "splash_potion": true,
			"arrow": false, "spectral_arrow": false, "trident": false, "snowball": false,
			"llama_spit": false, "shulker_bullet": false, "wither_skull": false,
		} {
			e := b.summon("end_crystal", at(0.5, 80, 0.5), "")
			b.pass(1)
			shot := b.ents.Shoot(b.land.Level, entities.Shot{Kind: b.types.ID("minecraft:" + key.Key(name)), By: anna.Entity, At: at(5.5, 81, 0.5), Way: at(-1, 0, 0), Force: 1.5})
			b.until(name, 40, func() bool { return !b.s.here(b.land, shot) || shot.Body.Pos.X < -2 || !b.s.here(b.land, e) })
			if b.s.here(b.land, e) != stays {
				b.t.Errorf("%s: the crystal is there: %t", name, !stays)
			}
			for _, o := range []*entity.Entity{e, shot} {
				if b.s.here(b.land, o) {
					b.ents.Erase(o, entities.Erased)
				}
			}
		}
	})
}

// TestCrystalsBreakOnce hits a crystal again while others hear of its end, and takes it away in the middle.
func TestCrystalsBreakOnce(t *testing.T) {
	eachVersion(t, func(b *lab) {
		anna := b.join("Anna", at(30.5, 64, 0.5))
		row := func() (list []*entity.Entity) {
			for x := range 4 {
				list = append(list, b.summon("end_crystal", at(float64(x)*2+.5, 64, .5), ""))
			}
			b.pass(1)
			b.ears.calls = nil
			return list
		}
		list := row()
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Exploding end_crystal" {
				b.hit(anna, e, 1)
			}
		}
		b.hit(anna, list[0], 1)
		if n := b.ears.count("Exploding"); n != 1 || len(b.all("end_crystal")) != 0 {
			b.t.Errorf("%d explosions in a row, %d crystals are left", n, len(b.all("end_crystal")))
		}
		for call, explosions := range map[string]int{"Hurting end_crystal": 0, "Priming end_crystal": 0, "Exploding end_crystal": 1} {
			e := row()[0]
			b.ears.meddle = func(now string, x *entity.Entity, _ any) {
				if now == call && x == e && b.s.here(b.land, e) {
					b.ents.Erase(e, entities.Erased)
				}
			}
			b.hit(anna, e, 1)
			if n := b.ears.count("Exploding"); n != explosions || b.s.here(b.land, e) {
				b.t.Errorf("removed during %s: %d explosions", call, n)
			}
			b.ears.meddle = nil
			for _, e := range b.all("end_crystal") {
				b.ents.Erase(e, entities.Erased)
			}
			b.pass(1)
		}
	})
}

func TestCrystalsKeepTheirLooks(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.summon("end_crystal", at(0.5, 64, 0.5), "{ShowBottom:0b,beam_target:[I;1,2,3]}")
		b.summon("end_crystal", at(5.5, 64, 0.5), "{}")
		for range 3 {
			b.pass(1)
			list := b.all("end_crystal")
			list[0].MetaDirt = 0
			if b.pass(1); list[0].MetaDirt != 0 {
				b.t.Error("players are told again what they know")
			}
			if beam, bottom := crystalSlots(b, list[0]); beam == nil || *beam != pos(1, 2, 3) || bottom {
				b.t.Errorf("the first one has the beam %v and a bottom: %t", beam, bottom)
			}
			if beam, bottom := crystalSlots(b, list[1]); beam != nil || !bottom {
				b.t.Errorf("the second one has the beam %v and a bottom: %t", beam, bottom)
			}
			b.restart()
		}
		e := b.all("end_crystal")[1]
		to := pos(7, 8, 9)
		for _, aim := range []*geom.BlockPos{&to, nil} {
			b.pass(1)
			b.s.aimCrystal(e, aim)
			if beam, _ := crystalSlots(b, e); (beam == nil) != (aim == nil) || (b.s.crystalBeam(e) == nil) != (aim == nil) {
				b.t.Errorf("a beam to %v instead of %v", beam, aim)
			}
		}
		if err := b.ents.Rewrite(e, b.ents.Save(e).Put("beam_target", []int32{4, 5, 6})); err != nil {
			b.t.Fatal(err)
		}
		b.pass(1)
		if beam, _ := crystalSlots(b, e); beam == nil || *beam != pos(4, 5, 6) {
			b.t.Errorf("after a command the beam ends at %v", beam)
		}
	})
}
