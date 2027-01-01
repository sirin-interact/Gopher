package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	barterLooks   = 120 // ticks
	barterRefuses = 400 // ticks without a barter after a hit
	barterThrows  = 0.3 // blocks per tick
	barterAside   = 4   // blocks to a place that it throws at when it sees nobody

	barterTable key.Key = "minecraft:gameplay/piglin_bartering"
)

// barters reports whether a piglin would take an ingot now.
func (x *Piglin) barters(s *Entities, m *Mob, difficulty uint8) bool {
	return !m.Baby() && !m.Still && !x.holds(s, m) && (x.refuses == 0 || x.again > 0) &&
		!(difficulty == peaceful && x.away > 0)
}

func piglinUses(s *Entities, c *click) (done, swings bool) {
	x := c.m.Nature.(*Piglin)
	if !s.isItem(c.st, piglinIngot) || x.does(c.m) == busyFleeing || !x.barters(s, c.m, s.env.Rules.Difficulty(s.Level(c.e))) || !s.takeOne(c) {
		return false, false
	}
	piglinAdmiring(s, c.e, c.m, x, c.st.WithCount(1))
	return true, true
}

// piglinAdmiring lets a piglin look at one thing that it has just got. It forgets whom it was after.
func piglinAdmiring(s *Entities, e *entity.Entity, m *Mob, x *Piglin, st item.Stack) {
	x.admires = barterLooks
	stays := m.Stays
	s.equip(e, m, OffHand, st)                    // before anybody hears of anything, who may kill it
	m.Stays = stays || !s.isItem(st, piglinIngot) // or all who barter would stay for ever
	if m.mind.target != 0 && !x.fresh && alive(e) && !m.Dead() {
		x.chosen, m.mind.target = 0, 0
		e.SetFlag(s.known.mobFlags, mobAngry, false)
		forgetsTarget(s, e, m, nil)
	}
	if x.busy != busyAdmiring && alive(e) && !m.Dead() {
		x.busy = busyAdmiring
		s.call(e, string(busyAdmiring))
	}
}

// piglinAdmires keeps a piglin where it is while it looks at something.
func piglinAdmires(rank int8) goal {
	admires := func(t *thought) bool { return t.m.Nature.(*Piglin).holds(t.w.s, t.m) }
	return goal{rank: rank, uses: walks | looks, each: true, begin: admires, stay: admires, run: func(t *thought) {
		sin, cos := math.Sincos(float64(t.b.Rot.Yaw) * math.Pi / 180)
		t.lookAt(geom.Vec3{X: t.b.Pos.X - sin/2, Y: t.b.Pos.Y + float64(t.m.eyes) - 0.5, Z: t.b.Pos.Z + cos/2}, headTurn)
	}}
}

// piglinPutsAway ends the look at something. An ingot is paid for, anything else is kept.
func piglinPutsAway(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, st := m.Nature.(*Piglin), m.Gear[OffHand]
	if x.admires > 0 || !s.piglinKeepsNot(st) {
		return
	}
	r := s.roomOf(e)
	s.rearm(e, m, OffHand, item.Stack{})
	if !s.isItem(st, piglinIngot) || m.Baby() {
		if x.stows(s, e, m, st, d.other) {
			s.swingsOff(e)
		}
		return
	}
	if !s.still(r, e, m) {
		return
	}
	speed := s.barterThrow(e, d.other)
	list := s.roll(e, barterTable, Occasion{})
	if !s.env.Listener.Bartering(e, st, &list) || !s.still(r, e, m) {
		return
	}
	for _, got := range list {
		s.shed(e, r.Level, s.mouth(e), speed, got)
	}
	s.swingsOff(e)
}

// barterThrow returns the speed with which a piglin throws something to somebody, or anywhere.
func (s *Entities) barterThrow(e *entity.Entity, who entity.ID) geom.Vec3 {
	to := blockAt(e.Body.Pos)
	to.X, to.Z = to.X+s.rand.Int32N(2*barterAside+1)-barterAside, to.Z+s.rand.Int32N(2*barterAside+1)-barterAside
	at := middle(to)
	way := geom.Vec3{X: at.X - e.Body.Pos.X, Z: at.Z - e.Body.Pos.Z}
	if o := s.roomOf(e).ents.ByID(who); alive(o) {
		way = geom.Vec3{X: o.Body.Pos.X - e.Body.Pos.X, Y: o.Body.Pos.Y - e.Body.Pos.Y, Z: o.Body.Pos.Z - e.Body.Pos.Z}
	}
	way.Y++
	n := barterThrows / max(math.Sqrt(way.Squared()), boxMargin)
	return overlay(way, n, n, n)
}

func (s *Entities) swingsOff(e *entity.Entity) {
	s.env.Audience.Watchers(e, &out.Animation{ID: int32(e.ID), Code: out.SwingOff})
}

// loses ends what a piglin that is hit was looking at. The ingot is gone, but it takes one more that lies there. Other things it keeps.
func (x *Piglin) loses(s *Entities, e *entity.Entity, m *Mob, byPlayer bool) {
	if byPlayer || x.admires > 0 {
		x.refuses = barterRefuses
	}
	if !x.holds(s, m) {
		x.admires = 0
		return
	}
	x.admires, x.again, x.busy = 0, 2, ""
	s.call(e, string(netherWaiting))
	st := m.Gear[OffHand]
	s.rearm(e, m, OffHand, item.Stack{})
	if st.Count > 0 && !s.isItem(st, piglinIngot) {
		x.stows(s, e, m, st, 0)
	}
}
