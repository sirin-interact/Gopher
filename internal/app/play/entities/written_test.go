package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// scribe writes the data of somebody whenever it is asked about anybody.
type scribe struct {
	Quiet
	b     *lab
	about *entity.Entity
}

func (x *scribe) writes() bool {
	if x.about != nil {
		if err := x.b.Rewrite(x.about, x.b.Save(x.about)); err != nil {
			x.b.t.Error(err)
		}
	}
	return true
}

func (x *scribe) Charging(_, _ *entity.Entity) bool                 { return x.writes() }
func (x *scribe) Kindling(*entity.Entity) bool                      { return x.writes() }
func (x *scribe) Hurting(*entity.Entity, *Hit) bool                 { return x.writes() }
func (x *scribe) Spawning(*entity.Entity, *tick.Level, Reason) bool { return x.writes() }
func (x *scribe) Picking(_, _ *entity.Entity, _ int32) bool         { return x.writes() }
func (x *scribe) Striking(*entity.Entity, *Impact) bool             { return x.writes() }
func (x *scribe) Gathering(*Player, *entity.Entity) bool            { return x.writes() }
func (x *scribe) Blasting(*entity.Entity) bool                      { return x.writes() }
func (x *scribe) Unhanging(_, _ *entity.Entity, _ Unhanging) bool   { return x.writes() }

func (x *scribe) Learning(_ *Player, _ *entity.Entity, points int32) int32 {
	x.writes()
	return points
}

func (x *scribe) Clouding(_ *entity.Entity, near []*entity.Entity) []*entity.Entity {
	x.writes()
	return near
}

// TestWritingStopsNothing has a plugin that writes the data of a being while it is asked what may happen to it. That happens all the same.
func TestWritingStopsNothing(t *testing.T) {
	x := &scribe{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	b.data.Reg[entityTypes].ByKey["minecraft:zombie_nautilus"] = b.Types.ID("minecraft:horse")
	x.b = b
	p, _ := b.join("Anna", 0.5, 64, 0.5)

	e, m := b.put("creeper", 2.5, 64, 0.5)
	bolt, _ := b.put("pig", 8.5, 64, 0.5)
	x.about = e
	b.zap(b.level, e, bolt, &Bolt{})
	equal(t, "health after lightning", LivingOf(e).Health, float32(20-boltDamage))
	equal(t, "is charged", e.Logic.(*Mob).Nature.(*Creeper).Charge, true)
	b.hold(p, "flint_and_steel", 1)
	equal(t, "takes the flint", b.Interact(p, e, Touch{}), true)
	equal(t, "is lit", e.Logic.(*Mob).Nature.(*Creeper).Lit, true)
	equal(t, "is the same for whoever holds on to it", e.Logic == m, true)

	e, m = b.put("zombie", 4.5, 64, 4.5)
	x.about = e
	drownedMounts(b.Entities, e, m, nil)
	equal(t, "sits on its mount", e.Vehicle != 0, true)

	e, _ = b.stand(t, geom.Vec3{X: -2.5, Y: 64, Z: 0.5})
	x.about = e
	for _, stands := range []bool{true, false} {
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		equal(t, "a stand after a hit", alive(e), stands)
	}
}

// TestWhoIsWrittenWhileItDies has a plugin that writes the data of a zombie when it hears of its death, heals it and kills it again.
func TestWhoIsWrittenWhileItDies(t *testing.T) {
	x := &undertaker{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	e, _ := b.put("zombie", 0.5, 64, 0.5)
	b.Harness(e, MainHand, b.stack("iron_sword", 1))
	x.dies = func(e *entity.Entity) {
		b.rewrites(e)
		b.SetHealth(e, 5)
		b.Kill(e)
	}
	b.Kill(e)
	equal(t, "swords on the ground", b.dropped()["minecraft:iron_sword"], int32(1))
	equal(t, "is dead", LivingOf(e).Final(), true)
}

// TestWrittenThingsGoOn compares with Paper 1.21.11 and 26.4.1, where a plugin writes the data of things in every event about them and in every tick.
func TestWrittenThingsGoOn(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		x := &scribe{b: b}
		b.env.Listener, b.t = x, t
		lasts := func(e *entity.Entity, ticks int) (n int) {
			for x.about = e; alive(e) && n < ticks; n++ {
				x.writes()
				b.pass(1)
			}
			return n
		}

		p, _ := b.join("Anna", 0.5, 64, 0.5)
		lasts(b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("emerald", 5), 10), 30)
		equal(t, "emeralds on the ground", b.dropped()["minecraft:emerald"], int32(0))
		equal(t, "emeralds of the player", b.countAll([]string{"emerald"}, p), int32(5))

		b.awardWhole(b.level, p.Body.Pos, 7)
		orb := b.of("experience_orb")[0]
		orb.Logic.(*Orb).Count = 3
		lasts(orb, 60)
		equal(t, "experience", p.XP.Total, int32(21))
		equal(t, "orbs", len(b.of("experience_orb")), 0)

		var pigs []*entity.Entity
		for i := range 4 {
			e, m := b.put("pig", 10.5+2*float64(i), 64, 0.5)
			m.Still, pigs = true, append(pigs, e)
		}
		arrow := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), At: geom.Vec3{X: 7.5, Y: 64.5, Z: 0.5}, Way: geom.Vec3{X: 1, Y: 0.05}, Force: 1.5, Damage: 1, Pierce: 1})
		lasts(arrow, 20)
		hit := 0
		for _, e := range pigs {
			if LivingOf(e).Health < 10 {
				hit++
			}
			b.exit(e, entity.Discarded)
		}
		equal(t, "pigs that an arrow hits that goes through one", hit, 2)

		b.blocks.Fill(0, 66, 8, 0, 67, 8, "cobweb")
		e := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 69, Z: 8.5}, geom.Vec3{}, b.stack("emerald", 1), NeverPicked)
		lasts(e, 40)
		if e.Body.Pos.Y < 67 {
			t.Errorf("an item falls through cobwebs to %.3f", e.Body.Pos.Y)
		}
		b.exit(e, entity.Discarded)

		b.blocks.Fill(5, 64, 8, 5, 64, 8, "stone")
		if e := b.lay(t, "item_frame", 4.5, 64.5, 8.5); e != nil {
			b.Rehang(e, geom.West, registry.None, true)
			b.blocks.Fill(5, 64, 8, 5, 64, 8, "air")
			equal(t, "a frame falls without its wall", lasts(e, 120) <= looksEvery, true)
		}
	})
}

// TestCloudsLastByTheirWrittenAge as on Paper 1.21.11 and 26.4.1.
func TestCloudsLastByTheirWrittenAge(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		cloud := b.lay(t, "area_effect_cloud", 0.5, 64, 0.5)
		cloud.Logic.(*Cloud).Lasts, cloud.Logic.(*Cloud).Waits = 100, 0
		b.pass(50)
		if err := b.Rewrite(cloud, b.Save(cloud).Put("Age", int32(20))); err != nil {
			t.Fatal(err)
		}
		b.pass(79)
		equal(t, "is there before its time", alive(cloud), true)
		b.pass(1)
		equal(t, "is there after it", alive(cloud), false)
	})
}
