package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// anchor lets nobody be pushed.
type anchor struct {
	Quiet
	asked []*entity.Entity // who pushes
	does  func(e *entity.Entity)
}

func (x *anchor) Shoving(e, by *entity.Entity, _ Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	x.asked = append(x.asked, by)
	if x.does != nil {
		x.does(e)
	}
	return push, x.does != nil
}

func TestIronGolemsAskBeforeTheyThrow(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		x := &anchor{}
		b.env.Listener = x
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 2.5, 64, 0.5)
		m.kind.hit(b.Entities, e, m, cow)
		equal(t, "asked for the golem", len(x.asked) == 1 && x.asked[0] == e, true)
		equal(t, "speed of one that stays", cow.Body.Vel, geom.Vec3{})
	})
}

func TestNobodyIsFlungInAnotherLevel(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	nether := b.addLevel("minecraft:the_nether", 1)
	p, _ := b.join("Anna", 2.5, 64, 0.5)
	b.env.Listener = &anchor{does: func(e *entity.Entity) { b.Move(e, Place{Level: nether, Pos: geom.Vec3{Y: 64}}) }}
	e, m := b.put("iron_golem", 0.5, 64, 0.5)
	m.kind.hit(b.Entities, e, m, p.Entity)
	equal(t, "speed", p.Body.Vel, geom.Vec3{})
}
