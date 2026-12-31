package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Mobs with a spear hold it out while they run at somebody, and walk away again for the next run.

const (
	lanceFrom  = 10.0 // blocks to the target at which they hold it out
	lanceTurns = 1.5  // blocks at which they walk away
	lanceSide  = 7    // blocks that they do, about
	lanceAway  = 7.0  // least blocks from the target to where they want to be then. They stop one before that
	lanceEase  = 0.2  // of the speed that players need
)

// lance is what those know who may charge with a spear. Natures embed it.
type lance struct {
	held    int32 // ticks that the spear is held out, 0 for not at all
	leaves  bool  // to begin another run
	spent   bool  // it stays down until then
	was     geom.Vec3
	pace    geom.Vec3 // blocks in the last tick
	touched touched
}

func (x *lance) spear() *lance { return x }

// spares reports whether the spear has touched somebody a moment ago.
func (x *lance) spares(id entity.ID) bool { return x.touched[id] > x.held }

func (t *thought) hasLance() bool {
	return t.w.s.compoundPart(t.m.Gear[MainHand], kineticPart) != nil
}

// lanceTimes returns the ticks until a spear can hurt, and until it no longer does.
func lanceTimes(about *nbt.Compound) (from, to int32) {
	from = number(about, "delay_ticks", 0)
	hurts, _ := about.Compound("damage_conditions")
	return from, from + number(hurts, longestKey, 0)
}

// charges makes a being fight with a spear. When its time is over, one that tires has to walk away before it holds it out again.
func charges(rank int8, tires bool) goal {
	may := func(t *thought) bool { return t.prey() != nil && t.hasLance() }
	of := func(t *thought) *lance { return t.m.Nature.(interface{ spear() *lance }).spear() }
	return goal{name: "spear_use", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !may(t) {
			return false
		}
		x := of(t)
		x.held, x.leaves, x.spent, x.was = 0, false, false, t.b.Pos
		clear(x.touched)
		t.m.mind.retry = 0
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: may, run: func(t *thought) {
		x, o := of(t), t.prey()
		if o == nil {
			return
		}
		x.pace, x.was = geom.Vec3{X: t.b.Pos.X - x.was.X, Y: t.b.Pos.Y - x.was.Y, Z: t.b.Pos.Z - x.was.Z}, t.b.Pos
		far := math.Hypot(o.Body.Pos.X-t.b.Pos.X, o.Body.Pos.Z-t.b.Pos.Z)
		if x.leaves && !t.walking() { // however far it got
			x.leaves, x.spent = false, false
		}
		if x.held > 0 {
			from, to := lanceTimes(t.w.s.compoundPart(t.m.Gear[MainHand], kineticPart))
			if x.held++; x.held > to {
				x.held, x.spent = 0, tires
				clear(x.touched)
				t.plan(deed{do: draws})
				if x.leaves {
					x.leaves = false
					t.halt()
				}
			} else if x.held > from {
				t.plan(deed{do: lanceHits, n: float32(x.held)})
			}
		} else if !x.leaves && !x.spent && far <= lanceFrom && t.sees(o) {
			x.held = 1
			t.plan(deed{do: draws, n: 1})
		}
		if x.leaves {
			return
		}
		t.lookAtEntity(o, 30)
		if t.odd() {
			return
		}
		if x.leaves = far < lanceTurns && t.lanceLeaves(o); !x.leaves {
			t.chase(o, 1, 0)
		}
	}, end: func(t *thought) {
		of(t).held = 0
		t.plan(deed{do: draws})
		standsDown(t)
	}}
}

// lanceLeaves starts to walk away from somebody, as far as there is a way. Where it wants to be may lie behind a wall.
func (t *thought) lanceLeaves(o *entity.Entity) bool {
	if !t.mayLook() {
		return false
	}
	here := blockAt(t.b.Pos)
	for range placeTries {
		x, z := t.m.mind.dice.spread(lanceSide), t.m.mind.dice.spread(lanceSide)
		if float64(x)*(t.b.Pos.X-o.Body.Pos.X)+float64(z)*(t.b.Pos.Z-o.Body.Pos.Z) < 0 {
			x, z = -x, -z
		}
		if to := middle(geom.BlockPos{X: here.X + x, Y: here.Y, Z: here.Z + z}); between(to, o.Body.Pos) >= lanceAway*lanceAway {
			return t.leave(to, 1)
		}
	}
	return false
}

// lanceHits hurts everybody whom a spear touches that is held out.
func lanceHits(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	holder, ok := m.Nature.(interface{ spear() *lance })
	st, r := m.Gear[MainHand], s.roomOf(e)
	about, reach := s.compoundPart(st, kineticPart), s.compoundPart(st, rangePart)
	if !ok || about == nil {
		return
	}
	x, part, margin := holder.spear(), decimal(reach, "mob_factor", 1), decimal(reach, "hitbox_margin", 0.3)
	eyes, way := e.Body.Pos, direction(geom.Rot{Yaw: e.Body.HeadYaw, Pitch: e.Body.Rot.Pitch})
	eyes.Y += float64(s.eye(e))
	least, most := part*decimal(reach, "min_reach", 0), part*decimal(reach, "max_reach", 3)
	from, to := plus(eyes, overlay(way, least, least, least)), plus(eyes, overlay(way, most, most, most))
	if hit, blocked := r.space.Trace(eyes, to); blocked {
		if to = hit.At; between(eyes, to) < least*least {
			return
		}
	}
	var victims []*entity.Entity
	r.ents.InBox(entity.Grow(geom.AABB{Min: eyes, Max: eyes}, most+margin, most+margin, most+margin), func(o *entity.Entity) bool {
		if o != e && hittable(o) && o.ID != e.Vehicle && o.Vehicle != e.ID && (o.Vehicle == 0 || o.Vehicle != e.Vehicle) && !x.spares(o.ID) {
			if _, _, ok := entity.Clip(entity.Grow(o.Body.Box(), margin, margin, margin), from, to); ok {
				victims = append(victims, o)
			}
		}
		return true
	})
	along := func(v geom.Vec3) float64 { return (v.X*way.X + v.Y*way.Y + v.Z*way.Z) * perSecond }
	held, own, hit := int32(d.n)-number(about, "delay_ticks", 0), along(x.pace), false
	for _, o := range victims {
		if !s.still(r, e, m) || !s.in(r, o) {
			continue
		}
		pace := o.Body.Vel
		if p, ok := o.Logic.(*Player); ok {
			pace = p.pace
		}
		gap := max(own-along(pace), 0)
		meets := func(name string) bool {
			c, ok := about.Compound(name)
			return ok && held <= number(c, longestKey, math.MaxInt32) && own >= lanceEase*decimal(c, leastSpeedKey, 0) && gap >= lanceEase*decimal(c, leastGapKey, 0)
		}
		hurts, pushes, unseats := meets("damage_conditions"), meets("knockback_conditions"), meets("dismount_conditions")
		if !hurts && !pushes && !unseats {
			continue
		}
		if x.touched == nil {
			x.touched = touched{}
		}
		x.touched[o.ID] = x.held + number(about, "contact_cooldown_ticks", 10)
		damage := float32(0)
		if hurts { // what the spear adds to a thrust does not count
			damage = float32(m.Value(s.known.attackDamage) - s.netherGearWorth(st, MainHand) + math.Floor(gap*decimal(about, "damage_multiplier", 1)))
		}
		hit = s.lances(e, m, o, damage, pushes, unseats) || hit
	}
	if hit && s.in(r, e) {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.speared}) // clients play the sound
	}
}

// lances is one victim of the spear of a mob.
func (s *Entities) lances(e *entity.Entity, m *Mob, o *entity.Entity, damage float32, pushes, unseats bool) bool {
	r, st := s.roomOf(e), m.Gear[MainHand]
	src := Source{Type: s.Damage("minecraft:spear").Type, By: e, Direct: e}
	if src.Type < 0 {
		src.Type = s.Damage("minecraft:mob_attack").Type
	}
	if damage = s.sharpened(st, o, src, damage); !(damage > 0) || !s.Hurt(o, src, damage) {
		return false
	}
	if s.in(r, o) && s.in(r, e) && pushes { // the harm of spears itself pushes nobody
		s.shove(o, e, float32(hitPush/pushShare)+s.punch(st, o, src, float32(m.Value(s.known.attackPush))))
	}
	if s.in(r, o) && unseats && o.Vehicle != 0 {
		s.Dismount(o)
	}
	if s.in(r, o) {
		s.aftermath(o, src, st)
	}
	return true
}
