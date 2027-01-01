package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
