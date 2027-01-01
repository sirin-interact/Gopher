package session

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const playersPerItem = 32

// stroll is what a worker has done for a player. Most of them only walk over level ground most of the time, which nobody else
// notices before the tick is over unless plugins want to hear of it. So the workers deal with the messages of everybody until there is one
// that needs the turn of the player.
type stroll struct{ done, crossed bool }

// Ahead lets a worker deal with some players.
func (s *Service) Ahead(_ *tick.Tick, worker, item int) {
	for i := item * playersPerItem; i < min((item+1)*playersPerItem, len(s.turns)); i++ {
		if p := s.turns[i]; !p.gone {
			s.strolls[i] = p.stroll(worker)
		}
	}
}

func (p *Player) stroll(worker int) (x stroll) {
	p.walk.begin(p)
	list, n := p.hear(), 0
	for ; n < len(list); n++ {
		ok, crosses := p.quietly(worker, list[n])
		if !ok {
			break
		}
		x.crossed = x.crossed || crosses
	}
	x.done = n == len(list) && p.endsQuietly(worker)
	p.begun, p.rest = !x.done, list[n:]
	return x
}

// quietly handles a message that concerns nobody but the player. It reports false, and has done nothing, for all others.
func (p *Player) quietly(worker int, m in.Message) (ok, crosses bool) {
	switch m := m.(type) {
	case in.TickEnd:
		if p.s.tickEnds {
			return false, false
		}
		p.walk.steps = 0
		return true, false
	case in.BatchDone:
		p.viewer.Answered(m.ChunksPerTick)
		return true, false
	case *in.Move:
		return p.walks(worker, *m)
	case in.Move:
		return p.walks(worker, m)
	}
	return false, false
}

// walks is move for the ways that Game.Stroll takes.
func (p *Player) walks(worker int, m in.Move) (ok, crosses bool) {
	w, from := &p.walk, &p.body.Body
	if !m.OnGround || !finite(m.Pos.X, m.Pos.Y, m.Pos.Z, float64(m.Rot.Yaw), float64(m.Rot.Pitch)) || m.HasPos && p.s.strict && w.steps > 0 ||
		!w.loaded || w.pending != 0 || w.held || p.mode == spectator || p.body.Vehicle != 0 || from.Pose == poseSleeping || from.Pose == poseGliding {
		return false, false
	}
	to, rot, moves := from.Pos, from.Rot, w.moves
	if m.HasRot {
		rot = geom.Rot{Yaw: wrap(m.Rot.Yaw), Pitch: float32(clamp(float64(m.Rot.Pitch), 90))}
	}
	if m.HasPos {
		to = geom.Vec3{X: clamp(m.Pos.X, farthest), Y: clamp(m.Pos.Y, highest), Z: clamp(m.Pos.Z, farthest)}
		if moves++; to != from.Pos && p.hurries(from, to, moves) {
			return false, false
		}
	}
	// The listener must see the previous position. Leave this message and all that follow it untouched.
	far := w.far(to, rot)
	if far && p.s.follows {
		return false, false
	}
	active := m.HasRot && m.Rot != from.Rot || m.HasPos && m.Pos != from.Pos
	if ok, crosses = p.s.opt.Game.Stroll(worker, p.level, p.body, to, rot); !ok {
		return false, false
	}
	w.moves = moves
	if active {
		p.active = p.s.now
	}
	if m.HasPos {
		w.steps++
		w.floating = true // as far as this message says
	}
	if far {
		w.told, w.toldAngle = to, rot
	}
	return true, crosses
}

// endsQuietly is the end of a turn in which nothing happens. It reports false, and has done nothing, when something may.
func (p *Player) endsQuietly(worker int) bool {
	w, set := &p.walk, p.s.Settings()
	if p.proof.flooded || p.talk.wanted != nil || p.hat() != p.tab.hat || !w.loaded || w.pending != 0 || p.sleeps(set) || p.saves(set) ||
		w.floating && p.body.Vehicle == 0 && p.mode != spectator && !set.AllowFlight && !p.s.opt.Game.Rests(worker, p.level, p.body) {
		return false
	}
	w.airborne = 0
	p.talk.cool()
	return true
}
