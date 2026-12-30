package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	iceBallItem key.Key = "minecraft:ice_ball"

	frostThrowers = 0.25 // share of frostbites that hold an ice ball
	frostReach    = 16   // blocks
	frostStrikes  = 2    // blocks up to which they use their hands
	frostChill    = 60   // ticks that a blow makes others freeze
)

// frostPause are the ticks between two ice balls, by difficulty.
var frostPause = [...]int32{peaceful: 70, easy: 70, normal: 30, hard: 20}

func frostbite(zombie *species) *species {
	k := zombie.like("frostbite")
	k.light, k.spawns, k.costs[path.Snow] = true, strayCold, 0
	k.goals = []goal{frostThrowsAt(2, 1), fights(3, 1, func(t *thought) bool { return !frostThrows(t) }), battersAtOnce(1), stroll(7, 1), watches(8, 8), glances(8)}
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

// frostThrows reports whether a frostbite is too far away from its target to hit it, and has something to throw.
func frostThrows(t *thought) bool {
	o := t.prey()
	return o != nil && t.holds(iceBallItem) && between(o.Body.Pos, t.b.Pos) > frostStrikes*frostStrikes
}

// frostThrowsAt makes a being run to its target and throw what it holds.
func frostThrowsAt(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !frostThrows(t) {
			return false
		}
		t.m.mind.retry = 0
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: frostThrows, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if m.aiming > 0 {
			m.aiming--
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if !t.odd() {
			t.chase(o, pace, 0)
		}
		if m.aiming == 0 && between(o.Body.Pos, t.b.Pos) <= frostReach*frostReach && t.sees(o) {
			m.aiming = frostPause[min(t.w.room.difficulty, hard)]
			t.plan(deed{do: frostThrowsBall, other: o.ID})
		}
	}, end: standsDown}
}

func frostThrowsBall(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) || !s.isItem(m.Gear[MainHand], iceBallItem) {
		return
	}
	at, way := s.sights(e, m, o)
	s.swing(e)
	spread := float32(14 - 4*int32(s.env.Rules.Difficulty(s.Level(e))))
	if s.Shoot(s.Level(e), Shot{Kind: s.Types.ID(iceBallItem), By: e, Item: m.Gear[MainHand].WithCount(1), At: at, Way: way, Force: throwForce, Spread: spread}) != nil {
		s.play(e, "minecraft:entity.frostbite.throw", 0.5, 0.4/(s.rand.Float32()*0.4+0.8), true)
	}
}
