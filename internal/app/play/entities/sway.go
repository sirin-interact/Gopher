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
	if x.vel = halted(x.vel); x.vel == (geom.Vec3{}) {
		x.aloft = false
		return
	}
	stands := b.OnGround && !x.aloft
	way, _ := r.space.Slide(b.Box(), x.vel, 0, stands, s.feet(p.Entity, &p.Living))
	next, drag := geom.Vec3{}, flatDrag
	if stands {
		drag *= s.slipUnder(p.Entity)
	}
	if way.X == x.vel.X {
		next.X = way.X * drag
	}
	if way.Z == x.vel.Z {
		next.Z = way.Z * drag
	}
	if x.aloft = x.vel.Y > 0 || x.aloft && way.Y == x.vel.Y; x.aloft {
		next.Y = (way.Y - fallSpeed) * airDrag
	}
	leans := *b
	leans.Pos = plus(b.Pos, way)
	x.vel = next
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

// jostled reports whether a player touches somebody, or has not come to rest since.
func (s *Entities) jostled(r *room, p *Player) (yes bool) {
	if p.sway != (sway{}) {
		return true
	}
	s.jostlers(r, p, &p.Body, func(*entity.Entity) { yes = true })
	return yes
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
