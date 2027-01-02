package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// turns is the system in which all players get older. In most ticks nothing happens to most of them, and that is what the workers
// find out.
type turns struct{ s *Entities }

const playersPerItem = 32

func (turns) Name() string { return "players" }

func (x turns) Items(t *tick.Tick) int {
	s := x.s
	s.frozen = t.Still
	for _, r := range s.rooms {
		if r != nil {
			r.heals, r.around = s.rule(r.Level, regeneration), s.mostAround(r)
			r.feasts = r.heals && s.env.Rules.Difficulty(r.Level) == peaceful
			r.ents.Ready()
		}
	}
	return s.shareTurns()
}

// shareTurns begins a system in which the workers first look for the players to whom nothing happens. It returns the number of items.
func (s *Entities) shareTurns() int {
	s.turn = append(s.turn[:0], s.players...)
	s.quiet = append(s.quiet[:0], make([]bool, len(s.turn))...)
	return (len(s.turn) + playersPerItem - 1) / playersPerItem
}

// turnsOf returns which turns an item has.
func (s *Entities) turnsOf(item int) (from, to int) {
	return item * playersPerItem, min((item+1)*playersPerItem, len(s.turn))
}

func (x turns) Ahead(_ *tick.Tick, n, item int) {
	s, w := x.s, &x.s.workers[n]
	for i, to := s.turnsOf(item); i < to; i++ {
		if p := s.turn[i]; alive(p.Entity) {
			r := s.roomOf(p.Entity)
			w.enter(s, r)
			s.quiet[i] = s.idles(w.space, r, p)
		}
	}
}

func (x turns) Run(*tick.Tick) {
	s := x.s
	for i, p := range s.turn {
		if !s.quiet[i] && alive(p.Entity) {
			s.tickPlayer(s.roomOf(p.Entity), p)
		}
	}
	clear(s.turn)
}

// idles is tickPlayer for a player to whom nothing happens. It reports false, and has changed nothing, when something may.
// It runs on the workers, so it touches nothing but the player.
func (s *Entities) idles(sp *entity.Space, r *room, p *Player) bool {
	e, l, k, now := p.Entity, &p.Living, &s.known, p.Age+1
	if p.Mode == Spectator || l.Dead() || l.Jumping || l.jumpWait > 0 || p.coasting || p.velocityDue || p.sleeps || p.mounted || e.Vehicle != 0 || p.using.what != idle || p.spin.left > 0 || e.Flag(k.living, spinsFlag) ||
		l.fitted != l.rev || l.Fire > 0 || l.Air != l.MostAir() || e.Flag(k.flags, flagGliding|flagSwimming) || r.void(e.Body.Pos.Y) || s.chilly(e, l, false) {
		return false
	}
	if n, _ := e.Meta[k.arrows].(int32); n > 0 {
		return false
	}
	if !p.dressed || p.worn != (outfit{p.Inventory.Rev(), p.Held}) || l.charms.due(e.Body.Pos) || (now+int32(p.ID))%compassEvery == 0 && s.hasLead(p) ||
		s.isItem(l.Gear[Head], turtleHelmet) {
		return false
	}
	if slices.ContainsFunc(p.pauses, func(x pause) bool { return x.until <= now }) {
		return false
	}
	food, digested, tired := &p.Food, int32(0), p.Food.Exhaustion > hungerStep
	if tired && food.Saturation <= 1 || r.feasts && now%peacefulFeed == 0 {
		return false
	}
	if wait, _ := s.digestion(p, r.heals); wait != 0 {
		if digested = food.timer + 1; digested >= wait {
			return false
		}
	}
	if !p.levelTold.known || p.levelTold.level != p.XP.Level || p.combat.ends(now) || p.lent || p.lending || p.stale() || !p.informed() {
		return false
	}
	sneaks := e.Flag(k.flags, flagSneaking)
	pose := k.standing
	if e.Posed {
		pose = e.Body.Pose
	} else if sneaks && !p.Abilities.Flying {
		pose = k.crouching
	}
	eye := s.eye(e)
	if e.Body.Pose != pose || sp.Immerse(&e.Body, eye) != (entity.Immersion{}) || s.stifled(sp, &e.Body, eye) {
		return false
	}
	if _, ok := s.presses(r, p); ok {
		return false
	}
	f := s.feel(sp, newWay(e.Body.Size, e.Body.Pos, e.Body.Pos, geom.Vec3{}), l.Fallen)
	if f.noticed = false; f != (felt{}) || e.Body.OnGround && !sneaks && s.heat(sp, e.Body.Pos) > 0 || s.finds(r, p) || p.Mode != Spectator && s.cramped(r, p.Entity, e.Body.Box(), r.around) || !e.Posed && !s.fits(sp, p, pose) {
		return false
	}
	next, alone := s.swaysAlone(sp, r, p)
	if !alone {
		return false
	}

	e.Age, p.sway = now, next
	if p.orbPause > 0 {
		p.orbPause--
	}
	if l.pause > 0 {
		l.pause--
	}
	p.glided, p.flew = 0, geom.Vec3{}
	l.fluids = entity.Immersion{}
	s.tellAir(e, l)
	s.flame(e, false)
	l.Fire = -playerFirePause
	p.dread.turn()
	p.pace, p.went, p.facing = p.went, geom.Vec3{}, e.Body.Rot.Yaw
	p.rests()
	p.swung++
	p.coastAtRest(k)
	if food.timer = digested; tired {
		food.Exhaustion -= hungerStep
		food.Saturation--
	}
	return true
}

// finds reports whether there is something that a player may pick up.
func (s *Entities) finds(r *room, p *Player) (found bool) {
	r.ents.OthersNear(r.grasp(p), func(e *entity.Entity) bool {
		found = gathers(e)
		return !found
	})
	return found
}
