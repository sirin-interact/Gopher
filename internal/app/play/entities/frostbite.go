package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	iceBallItem key.Key = "minecraft:ice_ball"

	frostThrowers = 0.25 // share of frostbites that hold an ice ball
	frostReach    = 16   // blocks
	frostStrikes  = 3    // blocks up to which they use their hands
	frostPause    = 30   // ticks between two blows
	frostChill    = 60   // ticks that a blow makes others freeze
	frostForce    = 1.6  // of a throw
	frostLob      = 0.12 // blocks that they aim higher for each block to the target
	frostStrolls  = 120  // odds of a stroll, half of those of others
)

// frostReload are the ticks between two ice balls, by difficulty: right in front of somebody and at the end of the reach.
var frostReload = [...][2]float64{peaceful: {60, 60}, easy: {60, 60}, normal: {20, 40}, hard: {15, 30}}

func frostbite(zombie *species) *species {
	k := zombie.like("frostbite")
	k.light, k.spawns, k.costs[path.Snow] = true, strayCold, 0
	k.goals = []goal{frostThrowsAt(2, 1), swipes(3, func(t *thought) bool { return !frostThrows(t) }, frostPause), battersAtOnce(1), strolls(7, 1, frostStrolls), watches(8, 8), glances(8)}
	k.likes = frostLikes
	k.hit = func(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) {
		kindles(s, e, m, victim)
		s.undeadHurts(e, victim, "minecraft:freezing", frostChill)
	}
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		if s.rand.Float64() < babyZombies {
			s.SetGrowth(e, forever)
		}
		if zombieGains(s, e, m, b); s.rand.Float64() < frostThrowers {
			m.Gear[MainHand] = s.one(iceBallItem)
		}
	}
	return k
}

// frostThrows reports whether a frostbite is too far away from its target to hit it, and has something to throw that gets there.
func frostThrows(t *thought) bool {
	o := t.prey()
	if o == nil || !t.holds(iceBallItem) {
		return false
	}
	far := between(o.Body.Pos, t.b.Pos)
	return far > frostStrikes*frostStrikes && far <= frostReach*frostReach
}

// frostThrowsAt makes a being run to its target and throw what it holds.
func frostThrowsAt(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !frostThrows(t) {
			return false
		}
		t.m.mind.retry, t.m.mind.aiming = 0, 0
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: frostThrows, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if !t.odd() {
			t.chase(o, pace, 1)
		}
		if m.aiming > 1 {
			m.aiming--
			return
		}
		if !t.sees(o) {
			return
		}
		if m.aiming == 1 {
			t.plan(deed{do: frostThrowsBall, other: o.ID})
		}
		times := frostReload[min(t.w.room.difficulty, hard)]
		m.aiming = int32(times[0] + (times[1]-times[0])*math.Sqrt(between(o.Body.Pos, t.b.Pos))/frostReach)
	}, end: func(t *thought) { t.plan(deed{do: threatens}) }} // it goes on to where it hits
}

func frostThrowsBall(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) || !s.isItem(m.Gear[MainHand], iceBallItem) {
		return
	}
	at, way := s.sights(e, m, o)
	way.Y += math.Hypot(way.X, way.Z) * (frostLob - arrowLob)
	s.swing(e, m)
	spread := float32(14 - 4*int32(s.env.Rules.Difficulty(s.Level(e))))
	if s.Shoot(s.Level(e), Shot{Kind: s.Types.ID(iceBallItem), By: e, Item: m.Gear[MainHand].WithCount(1), At: at, Way: way, Force: frostForce, Spread: spread}) != nil {
		s.play(e, "minecraft:entity.frostbite.throw", 1, 0.4/(s.rand.Float32()*0.4+0.8), true)
	}
}
