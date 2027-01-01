package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestPluginsTakeFrictionAway pushes things through the air and over the grass.
func TestPluginsTakeFrictionAway(t *testing.T) {
	const push = 0.3
	for _, c := range []struct {
		name          string
		air, up, lawn float64 // shares of its speed that are left after a tick: forwards and upwards in the air, and on the ground
		weight        float64
		put           func(t *testing.T, b *lab, at geom.Vec3) *entity.Entity
	}{
		{"cow", 0.91, 0.98, 0.546, 0.08, func(_ *testing.T, b *lab, at geom.Vec3) *entity.Entity {
			e, m := b.put("cow", at.X, at.Y, at.Z)
			m.Dull = true
			return e
		}},
		{"item", 0.98, 0.98, 0.588, 0.04, func(_ *testing.T, b *lab, at geom.Vec3) *entity.Entity {
			return b.DropItem(b.level, at, geom.Vec3{}, b.stack("stone", 1), 10)
		}},
		{"minecart", 0.95, 0.95, 0.5, 0.04, func(_ *testing.T, b *lab, at geom.Vec3) *entity.Entity {
			return b.launch("minecart", at.X, at.Y, at.Z)
		}},
		{"armor stand", 0.91, 0.98, 0.546, 0.08, func(t *testing.T, b *lab, at geom.Vec3) *entity.Entity {
			return b.load(t, "armor_stand", at)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for said, keeps := range map[entity.Verdict][3]float64{
				entity.Unsaid: {c.air, c.up, c.lawn}, entity.Never: {1, 1, 1}, entity.Always: {c.air, c.up, c.lawn},
			} {
				b := newMeadow(t, nil)
				e := c.put(t, b, geom.Vec3{X: 0.5, Y: 90, Z: 0.5})
				SetFriction(e, said)
				b.SetVelocity(e, geom.Vec3{X: push})
				b.pass(1)
				near(t, "through the air", e.Body.Vel.X, push*keeps[0])
				near(t, "down", e.Body.Vel.Y, -c.weight*keeps[1])

				again, err := b.revive(b.Save(e))
				if err != nil {
					t.Fatal(err)
				}
				equal(t, "what its file says", again.Friction, said)
				if err := b.Rewrite(e, b.Save(e)); err != nil {
					t.Fatal(err)
				}
				equal(t, "what a new state leaves", e.Friction, said)

				e = c.put(t, b, geom.Vec3{X: 8.5, Y: 64, Z: 8.5})
				SetFriction(e, said)
				b.pass(5)
				b.SetVelocity(e, geom.Vec3{X: push})
				b.pass(1)
				near(t, "over the ground", e.Body.Vel.X, push*keeps[2])
			}
		})
	}
}

// TestFrictionInLeaps has the air slow down a goat in a leap, which it usually does not.
func TestFrictionInLeaps(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for said, keeps := range map[entity.Verdict]float64{entity.Unsaid: 1, entity.Never: 1, entity.Always: 0.91} {
			e, m, x := b.farmGoat(0.5, 90, 0.5, farmNever, farmNever)
			m.Dull, x.phase = true, goatFlies
			SetFriction(e, said)
			b.SetVelocity(e, geom.Vec3{X: 0.3})
			b.pass(1)
			near(t, "in a leap", e.Body.Vel.X, 0.3*keeps)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestPluginsDecideWhoLeavesPeace(t *testing.T) {
	b := newMeadow(t, nil)
	for _, c := range []struct {
		name  string
		said  entity.Verdict
		stays bool
	}{
		{"zombie", entity.Unsaid, false}, {"zombie", entity.Never, true}, {"zombie", entity.Always, false},
		{"cow", entity.Unsaid, true}, {"cow", entity.Never, true}, {"cow", entity.Always, false},
	} {
		b.rules.difficulty = normal
		e, _ := b.put(c.name, 0.5, 64, 0.5)
		equal(t, c.name+" listens", SetInPeace(e, c.said), true)
		again, err := b.revive(b.Save(e))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "what its file says", again.Logic.(*Mob).InPeace, c.said)
		b.pass(1)
		equal(t, c.name+" before", alive(e), true)
		equal(t, c.name+" would go", b.LeavesPeace(e), !c.stays)
		b.rules.difficulty = peaceful
		b.pass(1)
		if alive(e) != c.stays {
			t.Errorf("%s with %d is there in a peaceful world: %v", c.name, c.said, alive(e))
		}
		if alive(e) {
			b.exit(e, entity.Discarded)
		}
	}
	thing := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("stone", 1), 10)
	equal(t, "an item listens", SetInPeace(thing, entity.Never), false)
}
