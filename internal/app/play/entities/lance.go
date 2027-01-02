package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Mobs with a spear hold it out while they run at somebody, and walk away again for the next run.

const (
	lanceFrom   = 10.0  // blocks to the target at which they hold it out
	lanceTurns  = 1.75  // blocks at which they may walk away
	lanceGlides = 0.546 // share of its pace that a mount keeps in the first tick without an order
	lanceNear   = 6.0   // least blocks from the target that they walk then, and at most one more. Those to each side count, so they walk to a corner
	lanceFar    = 9.0   // the same when the spear has been held out for too long, and at most two more
	lanceRides  = 2.0   // blocks more for those who ride
	lanceTries  = 3     // places that they think of in a turn
	lanceRests  = 100   // ticks that a spear stays down then, at most
	lanceEase   = 0.2   // of the speed that players need
)

// lance is what those know who may charge with a spear. Natures embed it.
type lance struct {
	held    int32 // ticks that the spear is held out, 0 for not at all
	leaves  bool  // to begin another run
	rests   int32 // ticks that it stays down, or until then
	was     geom.Vec3
	pace    geom.Vec3 // blocks in the last tick
	touched touched
}

func (x *lance) spear() *lance { return x }

// spares reports whether the spear has touched somebody a moment ago.
func (x *lance) spares(id entity.ID) bool { return x.touched[id].until > x.held }

func (t *thought) hasLance() bool {
	return t.w.s.compoundPart(t.m.Gear[MainHand], kineticPart) != nil
}

func lanceless(t *thought) bool { return !t.hasLance() }

// rushes returns the pace of a run with a spear. What somebody rides on may be faster then.
func (t *thought) rushes() float64 {
	if t.mount != nil {
		if _, x := t.mob(t.e.Vehicle); x != nil && x.kind.rush > 0 {
			return x.kind.rush
		}
	}
	return 1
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
		x.held, x.leaves, x.rests, x.was = 0, false, 0, t.b.Pos
		clear(x.touched)
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: may, run: func(t *thought) {
		x, o := of(t), t.prey()
		if o == nil {
			return
		}
		x.pace, x.was = geom.Vec3{X: t.b.Pos.X - x.was.X, Y: t.b.Pos.Y - x.was.Y, Z: t.b.Pos.Z - x.was.Z}, t.b.Pos
		far := math.Hypot(o.Body.Pos.X-t.b.Pos.X, o.Body.Pos.Z-t.b.Pos.Z)
		back := x.leaves && !t.walking() // however far it got
		if back {
			x.leaves, x.rests = false, 0
		}
		if x.held > 0 {
			from, to := lanceTimes(t.w.s.compoundPart(t.m.Gear[MainHand], kineticPart))
			if x.held++; x.held > to {
				x.held = 0
				clear(x.touched)
				t.plan(deed{do: draws})
				left := x.leaves
				if x.leaves = false; tires {
					x.rests, x.leaves = lanceRests, t.lanceLeaves(o, far, lanceFar, 2)
				}
				if left && !x.leaves {
					t.halt()
				}
			} else if x.held > from && t.usesFor() >= 0 { // a plugin may have let it sink
				t.plan(deed{do: lanceHits, n: float32(x.held)})
			}
		} else if x.rests > 0 {
			x.rests--
		} else if (back || far <= lanceFrom) && t.sees(o) {
			x.held = 1
			t.plan(deed{do: draws, n: 1})
		}
		if x.leaves {
			return
		}
		t.lookAtEntity(o, 30)
		if x.leaves = far < lanceTurns && !t.odd() && t.lanceLeaves(o, far, lanceNear, 1); x.leaves {
			return
		}
		stood, m, here := !t.walking(), &t.m.mind, t.legs().Pos
		there := t.lanceArrives(o, here)
		if t.mount != nil { // it moves on once more before it hears of this
			if there = t.lanceArrives(o, plus(here, x.pace)); there {
				t.halt()
			}
			here = plus(here, overlay(x.pace, lanceGlides, 0, lanceGlides))
		}
		if !there || t.walking() {
			if t.legs().OnGround || t.m.fluids.Water > 0 || t.m.fluids.Lava > 0 { // one that has just appeared would wait after its first try
				t.chase(o, t.rushes(), 1)
				t.centers()
			}
		} else if stood && m.from != blockAt(here) && t.mayLook() { // the way from here is another one
			t.walk(o.Body.Pos, t.rushes(), 1)
			m.way = slices.Insert(m.way, 0, m.from)
		}
	}, end: func(t *thought) {
		of(t).held = 0
		t.plan(deed{do: draws})
		standsDown(t)
	}}
}

// lanceArrives reports whether a being at some place has come to the end of its way to somebody, in the block next to that one.
func (t *thought) lanceArrives(o *entity.Entity, at geom.Vec3) bool {
	mid, half := middle(blockAt(o.Body.Pos)), t.leeway()
	x, z := math.Abs(at.X-mid.X), math.Abs(at.Z-mid.Z)
	return t.m.mind.at >= len(t.m.mind.way)-1 && min(x, z) < half && max(x, z) < 1+half
}

// lanceLeaves starts to walk away from somebody who is some blocks away, as far as there is a way. Where it wants to be may lie behind a wall.
func (t *thought) lanceLeaves(o *entity.Entity, far, least, more float64) bool {
	if !t.mayLook() {
		return false
	}
	if least -= far; t.mount != nil {
		least += lanceRides
	}
	here, most, dice := blockAt(t.b.Pos), least+more, &t.m.mind.dice
	least = max(least, 0)
	away := math.Atan2(t.b.Pos.Z-o.Body.Pos.Z, t.b.Pos.X-o.Body.Pos.X)
	for range lanceTries {
		sin, cos := math.Sincos(away + (dice.share()-0.5)*math.Pi)
		long := (least + math.Sqrt(dice.share())*(most-least)) * math.Sqrt2
		if x, z := long*cos, long*sin; max(math.Abs(x), math.Abs(z)) <= most {
			return t.leave(middle(geom.BlockPos{X: here.X + int32(math.Floor(x)), Y: here.Y, Z: here.Z + int32(math.Floor(z))}), t.rushes())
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
	eyes, way := e.Body.Pos, geom.Rot{Yaw: e.Body.HeadYaw, Pitch: e.Body.Rot.Pitch}.Direction()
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
		if o != e && (hittable(o) || s.reacts(o)) && o.ID != e.Vehicle && o.Vehicle != e.ID && (o.Vehicle == 0 || o.Vehicle != e.Vehicle) && !x.spares(o.ID) && pierces(o.Body.Box(), margin, from, to) {
			victims = append(victims, o)
		}
		return true
	})
	along := func(v geom.Vec3) float64 { return (v.X*way.X + v.Y*way.Y + v.Z*way.Z) * perSecond }
	held, own, hit := int32(d.n)-number(about, "delay_ticks", 0), along(x.pace), false
	for _, o := range victims {
		if !s.still(r, e, m) || !s.in(r, o) {
			continue
		}
		gap := max(own-along(paceOf(o)), 0)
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
		x.touched[o.ID] = contact{x.held + number(about, "contact_cooldown_ticks", 10), true}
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
		if unseats && s.in(r, o) && s.reacts(o) {
			s.unseats(o)
		}
		return false
	}
	if s.in(r, o) && s.in(r, e) && pushes { // the harm of spears itself pushes nobody
		s.shove(o, e, float32(hitPush/pushShare)+s.punch(st, o, src, float32(m.Value(s.known.attackPush))), ShovedByHit)
	}
	if s.in(r, o) && unseats {
		s.unseats(o)
	}
	if s.in(r, o) {
		s.aftermath(o, src, st)
	}
	return true
}
