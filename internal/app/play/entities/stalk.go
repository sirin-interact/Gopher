package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// stalker is how those get on that sneak up to their prey and are shy of whoever feeds them. Natures embed it.
type stalker struct {
	gait  uint8 // that others see
	lured bool
	seen  entity.Body // whoever feeds it, before that came close
}

func (x *stalker) stalks() *stalker { return x }

func (x *stalker) takesOver(_ *Entities, was nature) {
	if old, ok := was.(interface{ stalks() *stalker }); ok {
		*x = *old.stalks()
	}
}

func stalkerOf(m *Mob) *stalker {
	return m.Nature.(interface{ stalks() *stalker }).stalks()
}

const (
	stalkWalks  uint8 = iota
	stalkSneaks       // crouches
	stalkRuns         // sprints
)

const (
	stalkSlow   = 0.6
	stalkUsual  = 0.8
	stalkFast   = 1.33
	stalkSpurt  = 4 // blocks to the prey from which on it runs
	stalkReach  = 15
	stalkHop    = 0.3  // blocks per tick upwards
	stalkWary   = 6    // blocks within which whoever feeds it has to stand still
	stalkFlinch = 0.1  // blocks
	stalkGlance = 5    // degrees
	stalkTires  = 57   // ticks in which it pushes against its prey
	stalkAwe    = 16.0 // blocks that it keeps away from players
)

// stalkMoves shows others how fast a being walks.
func stalkMoves(t *thought) {
	x, now := stalkerOf(t.m), stalkWalks
	if t.walking() {
		switch t.m.mind.pace {
		case stalkSlow:
			now = stalkSneaks
		case stalkFast:
			now = stalkRuns
		}
	}
	if now == x.gait {
		return
	}
	if w := &t.m.mind.want; w.on && now == stalkRuns {
		w.pace *= 1 + sprinting.Amount // others see it a tick later
	} else if w.on && x.gait == stalkRuns {
		w.pace /= 1 + sprinting.Amount
	}
	t.plan(deed{do: stalkShows, n: float32(now)})
}

func stalkShows(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if m.Dead() {
		return
	}
	gait := uint8(d.n)
	stalkerOf(m).gait = gait
	if e.SetFlag(s.known.flags, flagSprinting, gait == stalkRuns); gait == stalkRuns {
		m.Modify(s.known.speed, sprinting, true)
	} else {
		m.Unmodify(s.known.speed, sprinting.Key)
	}
	pose := s.known.standing
	if gait == stalkSneaks {
		pose = s.known.crouching
	}
	s.poses(e, m, pose)
}

// stalkPrey makes a being sneak up to its target, run the last blocks and hit it.
func stalkPrey(rank int8) goal {
	hunting := func(t *thought) bool { return t.prey() != nil }
	return goal{name: "ocelot_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !hunting(t) {
			return false
		}
		t.m.mind.retry = 0
		return true
	}, stay: hunting, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if m.rest > 0 {
			m.rest--
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		near := t.reaches(o)
		pace := stalkUsual
		switch {
		case near:
			pace = stalkSlow
		case petNear(o.Body.Pos, t.b.Pos, stalkSpurt):
			pace = stalkFast
		case petNear(o.Body.Pos, t.b.Pos, stalkReach):
			pace = stalkSlow
		}
		t.stalksUpTo(o, pace, near)
		m.pace = pace
		if m.rest == 0 && near && t.sees(o) {
			m.rest = strikePause
			t.plan(deed{do: hits, other: o.ID})
		}
	}, end: halts}
}

// stalksUpTo goes to the block beside a prey and stays there. One that has slid into the block of the prey pushes on for a while.
func (t *thought) stalksUpTo(o *entity.Entity, pace float64, near bool) {
	m, here, there := &t.m.mind, blockAt(t.b.Pos), blockAt(o.Body.Pos)
	switch {
	case t.walking() && blockAt(m.goal) == there:
		if near && m.slow >= stalkTires {
			t.halt()
		}
	case here == there:
		t.setsOut()
		m.way, m.at, m.goal, m.from, m.origin, m.slow = append(m.way[:0], here), 0, o.Body.Pos, here, t.b.Pos, 0
	case !t.odd() && (!near || !t.sees(o)):
		t.chase(o, pace, 1)
	}
}

// stalkLured is tempted, but one that is shy stops for a while when whoever feeds it moves or turns close by.
func stalkLured(rank int8, shy func(*thought) bool) goal {
	g := tempted(rank, stalkSlow)
	g.name = "ocelot_tempt"
	begin, stay, end := g.begin, g.stay, g.end
	g.begin = func(t *thought) bool {
		if !begin(t) {
			return false
		}
		x := stalkerOf(t.m)
		x.lured, x.seen = true, t.player(t.m.mind.feeder).Body
		return true
	}
	g.stay = func(t *thought) bool {
		if !stay(t) {
			return false
		}
		x, now := stalkerOf(t.m), &t.player(t.m.mind.feeder).Body
		was := x.seen
		if x.seen.Rot = now.Rot; !petNear(now.Pos, t.b.Pos, stalkWary) {
			x.seen.Pos = now.Pos
			return true
		}
		turned := max(math.Abs(float64(between180(now.Rot.Yaw-was.Rot.Yaw))), math.Abs(float64(now.Rot.Pitch-was.Rot.Pitch)))
		return !shy(t) || petNear(now.Pos, was.Pos, stalkFlinch) && turned <= stalkGlance
	}
	g.end = func(t *thought) {
		stalkerOf(t.m).lured = false
		end(t)
	}
	return g
}

// stalkNear lets a being hunt some prey only when it is close enough.
func (f *petFinds) stalkNear(t *thought, o *entity.Entity, m *Mob) bool {
	return petNear(o.Body.Pos, t.b.Pos, stalkReach) && f.petBabies(t, o, m)
}
