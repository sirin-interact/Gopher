package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// sway is the speed that hits and pushes give a player on the server. Its client moves it, so here its body only leans out of its
// place for a moment of each tick, and that is where it pushes others back.
type sway struct {
	vel   geom.Vec3
	aloft bool // it went up, and its client has not told since that it stands
}

const staggersUntil = 4903 // version of the data of 26.2, the last one with it

// staggers throws a player back whose shield has stopped a hit from a place. Its client never hears of it, so it only leans away for
// a moment, and who has hit it gets closer. The bite of a ravager throws it by itself.
func (s *Entities) staggers(e, by *entity.Entity, from geom.Vec3) {
	if m, ok := entityLogic[*Mob](by); ok {
		if x, ok := m.Nature.(*Ravager); ok && x.Bite > 0 {
			return
		}
	}
	p, ok := e.Logic.(*Player)
	x, z := from.X-e.Body.Pos.X, from.Z-e.Body.Pos.Z
	n := math.Hypot(x, z)
	if !ok || s.data.Version.Data > staggersUntil || n*n < tiny {
		return
	}
	v := &p.sway.vel
	v.X, v.Z = v.X/2-x/n*hitPush, v.Z/2-z/n*hitPush
}

func (s *Entities) sways(r *room, p *Player) {
	x, b := &p.sway, &p.Body
	if p.Vehicle != 0 || p.sleeps {
		*x = sway{}
		return
	}
	s.jostlers(r, p, b, func(o *entity.Entity) { x.vel = plus(x.vel, apart(b.Pos, o.Body.Pos, shove)) })
	next, way, moves := s.leans(r.space, p, *x)
	if *x = next; !moves {
		return
	}
	leans := *b
	leans.Pos = plus(b.Pos, way)
	var met []*entity.Entity
	s.jostlers(r, p, &leans, func(o *entity.Entity) { met = append(met, o) })
	for _, o := range met {
		if !s.in(r, o) {
			continue
		}
		moves := s.clash(p.Entity, o)
		if !s.in(r, p.Entity) || p.Dead() || plus(b.Pos, way) != leans.Pos {
			return // whoever was asked has sent it away
		}
		if !moves || !s.in(r, o) {
			continue
		}
		push := apart(leans.Pos, o.Body.Pos, shove)
		if x.vel = plus(x.vel, push); s.budges(r, o, bodyOf(o), &o.Body) {
			edit(o, func(b *entity.Body) { b.Vel = geom.Vec3{X: b.Vel.X - push.X, Y: b.Vel.Y, Z: b.Vel.Z - push.Z} })
		}
	}
}

// leans returns how a sway goes on after a tick, and how far the body gets out of its place in it. moves is false for one that has ended.
func (s *Entities) leans(sp *entity.Space, p *Player, x sway) (next sway, way geom.Vec3, moves bool) {
	b, v := &p.Body, halted(x.vel)
	if v == (geom.Vec3{}) {
		return sway{}, v, false
	}
	stands := b.OnGround && !x.aloft
	way, _ = sp.Slide(b.Box(), v, 0, stands, s.feet(p.Entity, &p.Living))
	drag := flatDrag
	if stands {
		drag *= s.slipUnder(p.Entity)
	}
	if way.X == v.X {
		next.vel.X = way.X * drag
	}
	if way.Z == v.Z {
		next.vel.Z = way.Z * drag
	}
	if next.aloft = v.Y > 0 || x.aloft && way.Y == v.Y; next.aloft {
		next.vel.Y = (way.Y - fallSpeed) * airDrag
	}
	return next, way, true
}

// swaysAlone is sways for somebody who touches nobody in this tick. It reports false for all others, and changes nothing. Workers ask it.
func (s *Entities) swaysAlone(sp *entity.Space, r *room, p *Player) (next sway, ok bool) {
	if s.frozen { // nothing pushes, and no push goes on
		return p.sway, true
	}
	alone, leans := true, p.Body
	meets := func(*entity.Entity) { alone = false }
	if s.jostlers(r, p, &leans, meets); !alone || p.sway == (sway{}) {
		return sway{}, alone
	}
	next, way, moves := s.leans(sp, p, p.sway)
	if moves {
		leans.Pos = plus(leans.Pos, way)
		s.jostlers(r, p, &leans, meets)
	}
	return next, alone
}

// jostlers finds those who push a player with such a body in a tick.
func (s *Entities) jostlers(r *room, p *Player, b *entity.Body, each func(*entity.Entity)) {
	left := r.set.Pushes
	if left <= 0 {
		return
	}
	r.ents.OthersNear(b.Box(), func(o *entity.Entity) bool {
		if m := bodyOf(o); m != nil && m.kind != nil && !m.kind.ghosts && pushes(o) && o.Vehicle == 0 && s.shoves(p.Entity, o) {
			each(o)
			left--
		}
		return left > 0
	})
}
