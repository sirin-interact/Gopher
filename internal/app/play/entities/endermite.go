package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Endermite is what only endermites have.
type Endermite struct {
	Life int32 // ticks since it appeared
}

const (
	endermiteLife = 2400
	endermiteOdds = 0.05 // chance that a pearl leaves one behind

	FromPearl Reason = "ENDER_PEARL"
)

func (x *Endermite) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Life = number(c, "Lifetime", 0)
}
func (x *Endermite) save(_ *Entities, c *nbt.Compound) { c.Put("Lifetime", x.Life) }
func (*Endermite) show(*Entities, *entity.Entity)      {}
func (x *Endermite) rereads(_ *Entities, fresh nature) { *x = *fresh.(*Endermite) }

func newEndermite() *species {
	k := monster("endermite", []goal{strikesBack(1, true), huntsPlayers(2, nil)}, []goal{staysAfloat(1), fights(2, 1, nil), stroll(3, 1)})
	k.worth, k.light, k.act, k.firm = 3, true, endermiteAges, 180
	k.nature = func() nature { return &Endermite{} }
	return k
}

func endermiteAges(t *thought) {
	if t.m.Stays {
		return
	}
	if x := t.m.Nature.(*Endermite); x.Life < endermiteLife {
		x.Life++
	} else {
		t.dst = append(t.dst, removeLater(t.e.ID, Despawned))
	}
}

// endermitePearl is the flight of a pearl that may leave an endermite where its thrower was.
func endermitePearl() *flight {
	f := *newFlights()["ThrownEnderpearl"]
	f.lands = endermiteFollows
	return &f
}

func endermiteFollows(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	l, at := s.Level(e), geom.Vec3{}
	p, thrown := s.playerOf(s.shooterOf(e, x))
	if thrown {
		s.Dismount(p.Entity) // else its way out of a vehicle looks like a jump
		at = p.Body.Pos
	}
	carries(s, e, x, victim)
	if thrown && p.Body.Pos != at && s.rand.Float64() < endermiteOdds && s.rule(l, "minecraft:spawn_mobs") && s.rule(l, "minecraft:spawn_monsters") {
		s.Spawn(l, s.Types.ID("minecraft:endermite"), at, FromPearl)
	}
}
