package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	blueSkullKey = "dangerous"

	skullForce     = 0.1 // blocks per tick
	skullPush      = 0.1 // that it gets faster in every tick
	blueSkullForce = 0.1 * 0.73 / (1 - 0.73)
	skullDrag      = 0.95 // of all skulls
	blueSkullPush  = blueSkullForce * (1 - skullDrag) / skullDrag
	blueSkullOdds  = 1000 // for the head in the middle
	blueSkullFirm  = 0.8  // the most that a block resists

	skullLasts = 1200 // ticks
	skullLimit = 64   // blocks above the world

	middleHeadRests = 40 // ticks between the shots of the head in the middle
	sideHeadReach   = 30 // blocks
	sideHeadSeeks   = 20 // blocks in which a side head looks for somebody
	sideHeadSeeksUp = 8
	sideHeadWaits   = 15 // turns until it shoots without a target
)

// witherShoots gives each head its turn.
func (s *Service) witherShoots(l *land, e *entity.Entity, m *witherMind) {
	h := &m.heads[0]
	if o := l.ents.ByID(h.target); o != nil && s.now >= h.next {
		if h.next = s.now + middleHeadRests; s.witherSees(l, e, o) {
			s.shootSkull(l, e, 0, s.skullGoal(o), s.rand.IntN(blueSkullOdds) == 0)
		}
	}
	for head := 1; head < len(m.heads) && s.lives(l, e); head++ {
		if s.now >= m.heads[head].next {
			s.sideHeadShoots(l, e, m, head)
		}
	}
}

func (s *Service) witherSees(l *land, e, o *entity.Entity) bool {
	return l.space.Clear(s.eyes(e), s.eyes(o))
}

// skullGoal returns the place that a wither aims at.
func (s *Service) skullGoal(o *entity.Entity) geom.Vec3 {
	return times(plus(o.Body.Pos, s.eyes(o)), 0.5)
}

// sideHeadShoots is the turn of a side head. It finds a target in one turn and shoots in the next.
func (s *Service) sideHeadShoots(l *land, e *entity.Entity, m *witherMind, head int) {
	h := &m.heads[head]
	h.next = s.now + 10 + s.rand.Uint64N(10)
	if h.idle++; h.idle > sideHeadWaits && s.difficulty(l) >= normal {
		h.idle = 0
		around := func(reach float64) float64 { return (s.rand.Float64()*2 - 1) * reach }
		s.shootSkull(l, e, head, plus(e.Body.Pos, geom.Vec3{X: around(10), Y: around(5), Z: around(10)}), true)
		if !s.lives(l, e) {
			return
		}
	}
	if o := l.ents.ByID(h.target); h.target != 0 {
		if s.isWitherPrey(l, o) && apart(o.Body.Pos, e.Body.Pos) <= sideHeadReach && s.witherSees(l, e, o) {
			h.next, h.idle = s.now+40+s.rand.Uint64N(20), 0
			s.shootSkull(l, e, head, s.skullGoal(o), false)
			return
		}
		h.target = 0
		return
	}
	var list []*entity.Entity
	l.ents.InBox(entity.Grow(e.Body.Box(), sideHeadSeeks, sideHeadSeeksUp, sideHeadSeeks), func(o *entity.Entity) bool {
		if s.isWitherPrey(l, o) {
			list = append(list, o)
		}
		return true
	})
	s.rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	if i := slices.IndexFunc(list, func(o *entity.Entity) bool { return s.witherSees(l, e, o) }); i >= 0 {
		s.aimWither(l, e, m, head, list[i], witherAimAt(list[i]))
	}
}

// skullStart returns where the skulls of a head start.
func skullStart(e *entity.Entity, head int) geom.Vec3 {
	at := e.Body.Pos
	if head == 0 {
		at.Y += 3
		return at
	}
	sin, cos := math.Sincos(float64(e.Body.Rot.Yaw) * math.Pi / 180)
	side := 1.3
	if head == 2 {
		side = -side
	}
	return plus(at, geom.Vec3{X: cos * side, Y: 2.2, Z: sin * side})
}

func (s *Service) shootSkull(l *land, e *entity.Entity, head int, to geom.Vec3, blue bool) {
	from := skullStart(e, head)
	x := entities.Shot{Kind: s.known.skull, By: e, At: from, Way: minus(to, from), Force: skullForce}
	if blue {
		x.Force, x.Dress = blueSkullForce, func(skull *entity.Entity) {
			extra(skull).PutBool(blueSkullKey, true)
			s.paintBlueSkull(skull)
		}
	}
	if s.env.Entities().Shoot(l.Level, x) != nil && !s.silent(e) {
		s.happen(l, e.Body.Pos, s.known.witherShoots, 0)
	}
}

// paintBlueSkull makes a blue skull look and fly like one, which nothing but its saved form does by itself.
func (s *Service) paintBlueSkull(e *entity.Entity) {
	e.Set(s.known.dangerous, true)
	if x, ok := e.Logic.(*entities.Projectile); ok {
		x.Push = blueSkullPush
	}
}

func isBlueSkull(e *entity.Entity) bool {
	blue, _ := e.Extra.Bool(blueSkullKey)
	return blue
}

// runSkulls takes care of what the flight of the entities does not do for skulls.
func (s *Service) runSkulls(l *land) {
	top := float64(l.Dim.MinY) + float64(l.Dim.Height()) + skullLimit
	for _, e := range l.skulls.list {
		if !s.here(l, e) {
			continue
		}
		if x, ok := e.Logic.(*entities.Projectile); ok && isBlueSkull(e) && x.Push == skullPush { // so others save it, and plugins make it
			s.paintBlueSkull(e)
		}
		f := l.skulls.mind(e)
		if f.age++; f.age > skullLasts || e.Body.Pos.Y > top {
			s.env.Entities().Erase(e, entities.Despawned)
		}
	}
}

// skullOwner returns who has shot something, or nil when nobody knows.
func skullOwner(l *land, e *entity.Entity) *entity.Entity {
	if x, ok := e.Logic.(*entities.Projectile); ok {
		return l.ents.ByUUID(x.Owner)
	}
	return nil
}

// blueBlast lets a blue skull explode, after nobody objected. It returns false for others, which explode as usual.
func (s *Service) blueBlast(l *land, e *entity.Entity, power float32, fire bool) bool {
	if !isBlueSkull(e) {
		return false
	}
	s.env.Blocks().Explode(l.Level, blocks.Explosion{
		At: e.Body.Pos, Power: power, Fire: fire, Source: e, By: skullOwner(l, e),
		Spares: !s.rule(l, "minecraft:mob_griefing"), Decay: s.rule(l, "minecraft:mob_explosion_drop_decay"),
		Resists: func(st registry.State, usual float32) float32 {
			if s.known.witherProof.has(s.table.Block(st)) {
				return usual
			}
			return min(usual, blueSkullFirm)
		},
	})
	return true
}
