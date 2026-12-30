package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	crossbowWait  = 20   // ticks, and up to as many more, from loading to the shot
	crossbowFalls = 0.05 // blocks lower than arrows that rockets start
	outOfSight    = 60   // ticks until it stops to load
)

// What a being does with its crossbow, in mind.strafe.
const (
	unloaded = iota
	loading
	ready
)

// firesCrossbow makes a being go near its target, load its crossbow, wait and shoot.
func firesCrossbow(rank int8, pace, within float64) goal {
	armed := func(t *thought) bool { return t.prey() != nil && t.holds(crossbow) }
	return goal{name: "ranged_crossbow_attack", rank: rank, uses: walks | looks, each: true, begin: armed, stay: armed, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if o == nil {
			return
		}
		seen := t.sees(o)
		if m.sighted++; seen {
			m.sighted = 0
		}
		if seen && between(o.Body.Pos, t.b.Pos) <= within*within {
			t.halt()
			t.face(o)
		} else if !t.odd() {
			step := pace
			if m.strafe == loading {
				step /= 2
			}
			t.chase(o, step, 0)
		}
		t.lookAtEntity(o, 30)
		switch m.strafe {
		case unloaded:
			if seen && between(o.Body.Pos, t.b.Pos) <= within*within {
				m.strafe, m.aiming = loading, 0
				t.plan(deed{do: cranks, n: 1})
			}
		case loading:
			if m.sighted > outOfSight {
				m.strafe = unloaded
				t.plan(deed{do: cranks})
			} else if m.aiming > 0 {
				if m.aiming--; m.aiming == 0 {
					m.strafe, m.rest = ready, crossbowWait+1+m.dice.below(crossbowWait)
					t.plan(deed{do: loadsBolt})
				} else {
					t.plan(deed{do: strains})
				}
			}
		case ready:
			if m.rest--; m.rest <= 0 && seen {
				m.strafe = unloaded
				t.plan(deed{do: shootsBolt, other: o.ID})
			}
		}
	}, end: func(t *thought) {
		t.m.mind.sighted, t.m.mind.aiming, t.m.mind.strafe = 0, 0, unloaded
		t.plan(deed{do: cranks})
		standsDown(t)
	}}
}

// cranks starts to load a crossbow, or stops it.
func cranks(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	st, on := m.Gear[MainHand], d.n > 0
	if on && len(s.bolts(st)) > 0 { // since it lost sight of somebody
		m.mind.strafe, m.mind.rest = ready, crossbowWait
		return
	}
	s.cranking(e, on)
	if on && s.isItem(st, crossbow) {
		m.mind.aiming = max(s.loadTime(st), 1)
	}
}

// strains lets everybody hear how a crossbow is drawn.
func strains(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	st := m.Gear[MainHand]
	total := s.loadTime(st)
	gone := float32(total - m.mind.aiming - 1)
	for n, share := range [...]float32{windStart, windMiddle} {
		if from := share * float32(total); gone >= from && gone-1 < from && s.isItem(st, crossbow) {
			s.creaks(e, st, n)
		}
	}
}

func (s *Entities) cranking(e *entity.Entity, on bool) {
	e.SetFlag(s.known.living, usesItem, on)
	s.mark(e, "Pillager", "IS_CHARGING_CROSSBOW", on)
	s.mark(e, "Piglin", "DATA_IS_CHARGING_CROSSBOW", on)
}

// loadsBolt puts an arrow of the other hand into a crossbow, for pillagers also a rocket, or an arrow that costs nothing.
func loadsBolt(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.cranking(e, false)
	st, arrow, off := m.Gear[MainHand], s.one("minecraft:arrow"), m.Gear[OffHand]
	if !s.isItem(st, crossbow) {
		return
	}
	uses := off.Count > 0 && s.data.Tagged(itemTypes, "minecraft:arrows", off.Item) || s.isItem(off, rocketItem) && RaiderOf(e) != nil
	if uses {
		arrow = off.WithCount(1)
	}
	if !s.env.Listener.Loading(e, st, false, &uses) || !alive(e) || m.Dead() || m.Gear[MainHand] != st || m.Gear[OffHand] != off {
		return
	}
	if uses && off.Count > 0 {
		s.rearm(e, m, OffHand, shrunk(off))
	}
	count := int(min(max(s.env.Spells.Change(loot.ProjectileCount, "", st, 1, &loot.Context{Rand: s.rand, Tool: st}), 1), mostLoaded))
	list := nbt.NewList(nbt.CompoundKind, s.env.Items.Encode(arrow))
	for range count - 1 {
		list.Append(s.env.Items.Encode(s.with(arrow, "minecraft:intangible_projectile", nbt.NewCompound())))
	}
	s.rearm(e, m, MainHand, s.withPart(st, loadedPart, list))
	s.clicks(e, st)
}

// bolts returns the arrows in a crossbow.
func (s *Entities) bolts(st item.Stack) (arrows []item.Stack) {
	list, _ := s.part(st, loadedPart).(*nbt.List)
	for c := range compounds(list) {
		if arrow, err := s.env.Items.Decode(c); err == nil && arrow.Count > 0 && len(arrows) < mostLoaded {
			arrows = append(arrows, arrow)
		}
	}
	return arrows
}

// shootsBolt shoots what is in the crossbow of a pillager or piglin. Their arrows are never critical, unlike those of players.
func shootsBolt(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o, st := s.roomOf(e).ents.ByID(d.other), m.Gear[MainHand]
	arrows := s.bolts(st)
	if !alive(o) || len(arrows) == 0 || !s.isItem(st, crossbow) {
		return
	}
	at, way := s.sights(e, m, o)
	level, wear := float64(s.env.Rules.Difficulty(s.Level(e))), int32(0)
	for i, arrow := range arrows {
		turn := float64((i+1)/2) * crossbowPitch
		if i%2 == 0 {
			turn = -turn
		}
		sin, cos := math.Sincos(turn * math.Pi / 180)
		shot := Shot{
			Kind: s.arrowKind(arrow), By: e, Item: arrow, Weapon: st, At: at, Way: geom.Vec3{X: way.X*cos - way.Z*sin, Y: way.Y, Z: way.X*sin + way.Z*cos}, Force: 1.6, Spread: float32(14 - 4*level),
			Bow: &BowShot{Bow: st, Arrow: arrow, Force: 1},
		}
		pitch, costs := float32(1), int32(1)
		if i > 0 {
			shot.Pickup, pitch = CreativeOnly, 0.865+0.2*float32(i%2)+0.12*s.rand.Float32()
		}
		if s.isItem(arrow, rocketItem) {
			shot.Kind, costs = s.Types.ID(rocketItem), rocketWear
			shot.At.Y -= crossbowFalls
		}
		flew := s.Shoot(s.Level(e), shot)
		if !alive(e) || m.Gear[MainHand] != st {
			return
		}
		if flew != nil {
			wear += costs
			s.play(e, "minecraft:item.crossbow.shoot", 1, pitch, true)
		}
	}
	left, broke := s.scuffed(e, s.withPart(st, loadedPart, nbt.NewList(nbt.CompoundKind)), wear)
	if broke {
		s.shatter(e, MainHand)
	}
	s.rearm(e, m, MainHand, left)
}

// rearm changes one piece of what a being holds or wears.
func (s *Entities) rearm(e *entity.Entity, m *Mob, gear uint8, st item.Stack) {
	s.dress(e, &m.Living, func(slot uint8) item.Stack {
		if slot == gear {
			return st
		}
		return m.Gear[slot]
	})
}

const arrowLob = 0.2 // blocks that archers aim higher for each block to the target

// sights returns from where and in which direction a being shoots at another one, so that an arrow gets there.
func (s *Entities) sights(e *entity.Entity, m *Mob, o *entity.Entity) (at, way geom.Vec3) {
	at = e.Body.Pos
	at.Y += float64(m.eyes) - mouthGap
	way = geom.Vec3{X: o.Body.Pos.X - e.Body.Pos.X, Y: o.Body.Pos.Y + float64(o.Body.Size.Height)/3 - at.Y, Z: o.Body.Pos.Z - e.Body.Pos.Z}
	way.Y += math.Hypot(way.X, way.Z) * arrowLob
	return at, way
}
