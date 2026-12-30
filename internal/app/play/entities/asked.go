package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Spares reports whether some damage does nothing to an entity.
func (s *Entities) Spares(e *entity.Entity, src Source) bool {
	about := s.hurtOf(src.Type)
	if l := LivingOf(e); l != nil {
		return s.spared(e, l, &src, about)
	}
	if x, ok := e.Logic.(thing); ok && (about.fire && s.Types.Info(e.Type).FireImmune || x.survives(s, src.Type)) {
		return true
	}
	by, _ := s.playerOf(src.By)
	lasts, _ := e.Extra.Bool("Invulnerable")
	return lasts && !about.ignoresInvulnerable && (by == nil || by.Mode != Creative)
}

// Finish ends the use of an item as if its time was over.
func (s *Entities) Finish(p *Player) {
	if p.using.what != idle {
		p.using.ticks = max(p.using.ticks, p.using.lasts-1)
	}
}

// Dread is how often shriekers have warned a player, the ticks since then, and those in which nothing warns it again.
type Dread struct{ Level, Since, Pause int32 }

func (p *Player) Dread() Dread { return Dread{p.dread.level, p.dread.since, p.dread.pause} }

func (p *Player) SetDread(d Dread) {
	p.dread = dread{level: min(max(d.Level, 0), mostDread), since: max(d.Since, 0), pause: max(d.Pause, 0)}
}

// OrbPause returns the ticks in which a player takes no experience.
func (p *Player) OrbPause() int32         { return p.orbPause }
func (p *Player) SetOrbPause(ticks int32) { p.orbPause = max(ticks, 0) }

// Restock brings back everything that a villager has sold.
func (s *Entities) Restock(e *entity.Entity) bool {
	x := villagerIn(e)
	if x == nil {
		return false
	}
	for i := range s.Trader(e).Offers {
		o := &x.Trader.Offers[i]
		o.Demand += o.Uses - (o.MaxUses - o.Uses)
		o.Uses = 0
	}
	x.restocks++
	return true
}

// AddTrades gives a villager more of the offers that belong to its level.
func (s *Entities) AddTrades(e *entity.Entity, count int) bool {
	x := villagerIn(e)
	if x == nil || s.jobless(x) {
		return false
	}
	had := len(s.Trader(e).Offers)
	s.stock(e, x, x.Trader.Level)
	if most := had + max(count, 0); len(x.Trader.Offers) > most {
		x.Trader.Offers = x.Trader.Offers[:most]
	}
	return len(x.Trader.Offers) > had
}

// ForgetTrades makes a trader choose its offers anew when somebody asks for them.
func (s *Entities) ForgetTrades(e *entity.Entity) bool {
	x := villagerIn(e)
	if x == nil {
		return false
	}
	x.stocked, x.Trader.Offers, x.unread = false, nil, nil
	return true
}

// Flits lets an enderman jump to somewhere near, or towards somebody. It returns false when there is no room.
func (s *Entities) Flits(e, to *entity.Entity) bool {
	r := s.roomOf(e)
	if r == nil || s.Types.Info(e.Type).Class != "Enderman" {
		return false
	}
	at := plus(e.Body.Pos, geom.Vec3{X: (s.rand.Float64() - 0.5) * 2 * jumpSide, Y: float64(s.rand.Int32N(jumpUp) - jumpUp/2), Z: (s.rand.Float64() - 0.5) * 2 * jumpSide})
	if to != nil {
		way := geom.Vec3{X: to.Body.Pos.X - e.Body.Pos.X, Y: to.Body.Pos.Y - e.Body.Pos.Y, Z: to.Body.Pos.Z - e.Body.Pos.Z}
		if far := math.Sqrt(squared(way)); far > 0 {
			at = plus(e.Body.Pos, overlay(way, jumpAhead/far, jumpAhead/far, jumpAhead/far))
		}
	}
	spot, ok := s.landing(r, r.space, e.Body.Size, at)
	if ok {
		jumpsAway(s, e, nil, &deed{at: spot})
	}
	return ok
}

const jumpAhead = 16.0 // blocks

// Detonate lets the TNT on a minecart explode at once, with its own power when power is 0.
func (s *Entities) Detonate(e *entity.Entity, power float64) bool {
	x, ok := e.Logic.(*Cart)
	if !ok || x.bomb == nil {
		return false
	}
	if power > 0 {
		x.bomb.power, x.bomb.factor = power, 0
	}
	s.burst(e, x, 0)
	return true
}

// noteClick keeps who has clicked an interaction last. Files have it, too.
func (s *Entities) noteClick(p *Player, e *entity.Entity, how string) {
	if s.Types.Info(e.Type).Class != "Interaction" {
		return
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	now := int64(s.clock)
	if w, ok := s.Level(e).Blocks.(*world.World); ok {
		now = w.Time
	}
	e.Extra.Put(how, nbt.NewCompound().Put("player", uuidInts(p.UUID)).Put("timestamp", now))
}

// silent reports whether something is an interaction that only notes who hits it: no sound, and no pause before the next hit.
func (s *Entities) silent(e *entity.Entity) bool {
	slot := s.Types.Of(e.Type, "Interaction", "DATA_RESPONSE_ID")
	if slot == entity.NoSlot {
		return false
	}
	responds, _ := e.Meta[slot].(bool)
	return !responds
}

// StuckIn returns the block that an arrow sticks in.
func StuckIn(e *entity.Entity) (at geom.BlockPos, ok bool) {
	x, ok := e.Logic.(*Projectile)
	if !ok || !x.stuck || x.returning {
		return at, false
	}
	return x.in, true
}

// TakeUp shows how something flies to whoever picks it up.
func (s *Entities) TakeUp(e, by *entity.Entity, count int32) { s.taken(e, by, count) }

// Tilt shows a being that is hurt from a side.
func (s *Entities) Tilt(e *entity.Entity, yaw float32) {
	s.show(e, &out.HurtTilt{ID: int32(e.ID), Yaw: yaw})
}

// LieDown lets a being sleep at a place, with or without a bed. Players have GoToBed.
func (s *Entities) LieDown(e *entity.Entity, at geom.BlockPos) bool {
	if LivingOf(e) == nil || s.known.sleeping == 0 {
		return false
	}
	e.Set(s.known.sleepsAt, &at)
	e.Replace(s.known.pose, s.known.sleeping)
	edit(e, func(b *entity.Body) { b.Pose = s.known.sleeping })
	return true
}

// GetUp ends LieDown.
func (s *Entities) GetUp(e *entity.Entity) bool {
	if e.Body.Pose != s.known.sleeping || s.known.sleeping == 0 {
		return false
	}
	e.Replace(s.known.sleepsAt, nil)
	e.Replace(s.known.pose, s.known.standing)
	edit(e, func(b *entity.Body) { b.Pose = s.known.standing })
	return true
}
