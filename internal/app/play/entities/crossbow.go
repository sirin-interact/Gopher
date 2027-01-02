package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	crossbowWait  = 20   // ticks, and up to as many more, from loading to the shot
	crossbowFalls = 0.05 // blocks lower than arrows that rockets start
	outOfSight    = 60   // ticks until it stops to load
	crossbowSure  = 5    // ticks that a pillager sees its target before it loads
)

// What a being does with its crossbow, in mind.strafe.
const (
	unloaded = iota
	loading
	ready
)

// firesCrossbow makes a being go near its target, load its crossbow, wait and shoot. Before it loads it sees its target for some ticks. One that
// keeps its shot has it ready for the next target, but loads a crossbow again that somebody else has loaded.
func firesCrossbow(rank int8, pace, within float64, sure int32, keeps bool) goal {
	armed := func(t *thought) bool { return t.prey() != nil && t.holds(crossbow) }
	return goal{name: "ranged_crossbow_attack", rank: rank, uses: walks | looks, each: true, begin: armed, stay: armed, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if o == nil {
			return
		}
		seen, was := t.sees(o), m.sighted
		if m.sighted = max(m.sighted, 0) + 1; seen { // less than 0 while it sees it
			m.sighted = min(was, 0) - 1
		}
		if seen && between(o.Body.Pos, t.b.Pos) <= within*within {
			t.halt()
			t.face(o)
		} else {
			step := pace
			if m.strafe == loading {
				step /= 2
			}
			t.chase(o, step, 0)
		}
		t.lookAtEntity(o, 30)
		switch m.strafe {
		case unloaded:
			if m.sighted <= -sure && between(o.Body.Pos, t.b.Pos) <= within*within {
				m.strafe, m.aiming = loading, 0
				t.plan(deed{do: cranks, n: 1 + float32(switched(keeps))})
			}
		case loading:
			if m.sighted > outOfSight || m.aiming > 0 && t.usesFor() < 0 { // a plugin may have stopped it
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
		t.m.mind.sighted, t.m.mind.aiming = 0, 0
		if !keeps || t.m.mind.strafe != ready {
			t.m.mind.strafe = unloaded
			t.plan(deed{do: cranks})
		}
		standsDown(t)
	}}
}

// cranks starts to load a crossbow, or stops it. n is 1 for one that may be loaded already, and 2 for one that is loaded again in any case.
func cranks(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	st, on := m.Gear[MainHand], d.n > 0
	if d.n == 1 && len(s.bolts(st)) > 0 { // since it lost sight of somebody
		m.mind.strafe, m.mind.rest = ready, crossbowWait
		s.grasp(e, m, false)
		return
	}
	s.cranking(e, on)
	if on && s.isItem(st, crossbow) {
		m.mind.aiming = max(s.loadTime(st)-(e.Age-m.grasped), 1)
	}
}

// strains lets everybody hear how a crossbow is drawn. All mobs share what has been heard, so several that load at once can be heard more often.
func strains(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	st := m.Gear[MainHand]
	total := s.loadTime(st)
	gone := float32(total - m.mind.aiming - 1)
	if !s.isItem(st, crossbow) {
		return
	}
	for n, share := range [...]float32{windStart, windMiddle} {
		if from := share * float32(total); gone < windStart*float32(total) {
			s.strained[n] = false
		} else if gone >= from && !s.strained[n] {
			s.strained[n] = true
			s.creaks(e, st, n)
		}
	}
}

func (s *Entities) cranking(e *entity.Entity, on bool) {
	if m, ok := e.Logic.(*Mob); ok {
		s.grasp(e, m, on)
	}
	s.mark(e, "Pillager", "IS_CHARGING_CROSSBOW", on)
	s.mark(e, "Piglin", "DATA_IS_CHARGING_CROSSBOW", on)
}

// loadsBolt puts an arrow of the other hand into a crossbow, for pillagers also a rocket, or an arrow that costs nothing.
func loadsBolt(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if s.cranking(e, false); s.isItem(m.Gear[MainHand], crossbow) && !s.loaded(m.Gear[MainHand]) {
		s.arms(e, &m.Living, false)
	}
}

// arms loads the crossbow in a hand with what is in the other one.
func (s *Entities) arms(e *entity.Entity, l *Living, off bool) {
	gear, beside := handOf(off), handOf(!off)
	st, arrow, other := l.Gear[gear], s.one("minecraft:arrow"), l.Gear[beside]
	uses := other.Count > 0 && s.data.Tagged(itemTypes, "minecraft:arrows", other.Item) || s.isItem(other, rocketItem) && RaiderOf(e) != nil
	if uses {
		arrow = other.WithCount(1)
	}
	takes := true
	if !s.env.Listener.Loading(e, st, off, &takes) || !alive(e) || l.Dead() || l.Gear[gear] != st || l.Gear[beside] != other {
		return
	}
	if uses && takes && other.Count > 0 {
		other = shrunk(other)
	}
	count := s.volley(st)
	list := nbt.NewList(nbt.CompoundKind, s.env.Items.Encode(arrow))
	for range count - 1 {
		list.Append(s.env.Items.Encode(s.with(arrow, freeArrow, nbt.NewCompound())))
	}
	full := s.withPart(st, loadedPart, list)
	s.dress(e, l, func(slot uint8) item.Stack {
		switch slot {
		case gear:
			return full
		case beside:
			return other
		}
		return l.Gear[slot]
	})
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
	left, broke, ok := s.scuffs(e, m, MainHand, s.withPart(st, loadedPart, nbt.NewList(nbt.CompoundKind)), wear)
	if !ok {
		return
	}
	if broke {
		s.shatter(e, MainHand)
	}
	s.rearm(e, m, MainHand, left)
}

// rearm changes one piece of what a being holds or wears.
func (s *Entities) rearm(e *entity.Entity, m *Mob, gear uint8, st item.Stack) {
	s.wear(e, &m.Living, gear, st)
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
