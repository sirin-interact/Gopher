package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	tridentClass = "ThrownTrident"

	restsFor   = 4 // ticks that a loyal trident stays in a block
	returnPull = 0.05
	returnLift = 0.015
	returnRest = 0.95 // of its speed
	catchGap   = 1    // blocks around the width of a being that is no player
	dropHeight = float64(float32(0.1))

	enchantments = key.Key("minecraft:enchantments")
	glint        = key.Key("minecraft:enchantment_glint_override")
)

// loyalty is how strongly the enchantments of a trident pull it back.
func (s *Entities) loyalty(st item.Stack) int32 {
	if st.Patch == nil {
		return 0
	}
	return int32(min(max(s.env.Spells.Change(loot.ReturnSpeed, "", st, 0, &loot.Context{Rand: s.rand, Tool: st}), 0), math.MaxInt8))
}

// waits reports whether a trident does not get older, so that its owner can fetch it at any time.
func (x *Projectile) waits() bool { return x.loyalty > 0 && x.Pickup == Anybody }

// ownerOf finds who threw something, in any level. It is for workers, while nothing in the world changes.
func (w *worker) ownerOf(x *Projectile) *entity.Entity {
	if by := w.room.owner(&x.shooter, x.Owner); by != nil {
		return by
	}
	for _, r := range w.s.rooms {
		if r != nil && r != w.room {
			if by := r.owner(&x.shooter, x.Owner); by != nil {
				return by
			}
		}
	}
	return nil
}

// comeBack pulls a loyal trident to its owner, wherever that one is. It is true when the trident goes away instead.
func (x *Projectile) comeBack(w *worker, e *entity.Entity, dst []tick.Intent) ([]tick.Intent, bool) {
	by := w.ownerOf(x)
	if by == nil {
		return dst, false
	}
	if p, ok := by.Logic.(*Player); ok && p.Mode == Spectator || LivingOf(by) != nil && LivingOf(by).Dead() {
		return w.later(e, dst, (*Entities).letFall), true
	}
	b := &e.Next
	to := by.Body.Pos
	to.Y += float64(w.s.eye(by))
	if reach := float64(by.Body.Size.Width) + catchGap; !isPlayer(by) && between(b.Pos, to) < reach*reach {
		return append(dst, removeLater(e.ID, Dropped)), true
	}
	if !x.returning {
		dst = w.later(e, dst, (*Entities).headsHome)
	}
	x.returning, x.rested = true, 0
	way := geom.Vec3{X: to.X - b.Pos.X, Y: to.Y - b.Pos.Y, Z: to.Z - b.Pos.Z}
	b.Pos.Y += way.Y * returnLift * float64(x.loyalty)
	b.Vel = overlay(b.Vel, returnRest, returnRest, returnRest)
	if n := math.Sqrt(way.Squared()); n > tiny {
		f := returnPull * float64(x.loyalty) / n
		b.Vel = plus(b.Vel, overlay(way, f, f, f))
	}
	return dst, false
}

// later lets the tick goroutine do something with a trident.
func (w *worker) later(e *entity.Entity, dst []tick.Intent, do func(*Entities, *entity.Entity, *Projectile)) []tick.Intent {
	s, l, id := w.s, w.room.Level, e.ID
	return append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) {
		if e := l.Ents.ByID(id); alive(e) {
			if x, ok := e.Logic.(*Projectile); ok {
				do(s, e, x)
			}
		}
	}})
}

// drift moves a trident that nothing stops and that has no weight, its end ahead.
func (x *Projectile) drift(w *worker, e *entity.Entity) {
	b := &e.Next
	to := plus(b.Pos, b.Vel)
	if _, ok := w.room.Blocks.Get(blockAt(to)); !ok {
		e.Next = e.Body
		return // it waits for the chunk
	}
	x.turn(b, geom.Vec3{X: -b.Vel.X, Y: b.Vel.Y, Z: -b.Vel.Z})
	b.Pos = to
	b.Vel = overlay(b.Vel, x.flight.drag, x.flight.drag, x.flight.drag)
	im := w.space.Immerse(b, 0)
	im.Push(&b.Vel, w.room.fastLava, false)
	x.wet = im.Water > 0
}

func (s *Entities) headsHome(e *entity.Entity, _ *Projectile) {
	s.play(e, "minecraft:item.trident.return", 10, 1, true)
}

// letFall ends the way back of a trident whose owner cannot catch it any longer.
func (s *Entities) letFall(e *entity.Entity, x *Projectile) {
	l, at := s.Level(e), e.Body.Pos
	at.Y += dropHeight
	if s.exitAs(e, entity.Discarded, AsItem); !alive(e) && x.Pickup == Anybody && x.Item.Count > 0 {
		s.shed(e, l, at, s.hopping(), x.Item)
	}
}

// glints reports whether a stack shines, because of its enchantments or because a component says so.
func (s *Entities) glints(st item.Stack) bool {
	if st.Patch == nil {
		return false
	}
	shines := false
	for i := range st.Patch.Set {
		switch v := &st.Patch.Set[i]; s.data.Reg[components].Key(v.Type) {
		case glint:
			on := s.saved(v)
			n, _ := nbt.AsInt64(on)
			return n != 0 || on == true
		case enchantments:
			c, _ := s.saved(v).(*nbt.Compound)
			shines = c.Len() > 0
		}
	}
	return shines
}
