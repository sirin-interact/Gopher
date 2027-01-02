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

// leftovers are what is left of a turn when a worker has done the rest of it. All of it is left where a worker cannot do anything.
type leftovers uint8

const (
	mustEat    leftovers = 1 << iota // fares
	mustSway                         // sways
	mustTell                         // news
	everything leftovers = 0xFF
)

// whirling is where others may feel the spin of a player in this tick.
type whirling struct {
	p   *Player
	r   *room
	box geom.AABB
}

const spinFelt = 8.0 // blocks around a spin in which the blow of any weapon does something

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
	s.whirling = slices.DeleteFunc(s.whirling, func(w whirling) bool { return w.p.spin.left <= 0 || w.p.left })
	for i := range s.whirling {
		w := &s.whirling[i]
		if w.r = s.roomOf(w.p.Entity); w.p.Dead() {
			w.r = nil
		}
		back := geom.Vec3{X: -w.p.went.X, Y: -w.p.went.Y, Z: -w.p.went.Z}
		w.box = entity.Grow(sweptBox(w.p.Body.Box(), back), spinFelt, spinFelt, spinFelt)
	}
	n := s.shareTurns()
	s.left = append(s.left[:0], make([]leftovers, len(s.turn))...)
	return n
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
		if p := s.turn[i]; !alive(p.Entity) {
			s.left[i] = everything // somebody may bring it back before its turn
		} else {
			r := s.roomOf(p.Entity)
			w.enter(s, r)
			s.left[i] = s.idles(w.space, r, p)
		}
	}
}

func (x turns) Run(*tick.Tick) {
	s := x.s
	for i, p := range s.turn {
		if left := s.left[i]; left != 0 && alive(p.Entity) {
			s.complete(p, left)
		}
	}
	clear(s.turn)
}

// complete does what a worker has left over, in the order of tickPlayer.
func (s *Entities) complete(p *Player, left leftovers) {
	r := s.roomOf(p.Entity)
	switch {
	case left == everything:
		s.tickPlayer(r, p)
		return
	case p.Dead(): // since the worker has looked
	case left&mustEat != 0:
		s.fares(p, p.Mode == Spectator)
	case left&mustSway != 0:
		if s.sways(r, p); s.hears&Clashes != 0 && alive(p.Entity) { // whoever was asked may have put it among others
			s.cramp(s.roomOf(p.Entity), p)
		}
	}
	s.news(p)
}

// idles is tickPlayer as far as a worker can do it, for a player to whom next to nothing happens. It returns what is left, and has
// changed nothing when that is everything. It touches nothing but the player.
func (s *Entities) idles(sp *entity.Space, r *room, p *Player) (left leftovers) {
	e, l, k, now := p.Entity, &p.Living, &s.known, p.Age+1
	if p.Mode == Spectator || l.Dead() || l.Jumping || l.jumpWait > 0 || p.coasting || p.velocityDue || p.sleeps || p.mounted || e.Vehicle != 0 || p.using.what != idle || p.spin.left > 0 || e.Flag(k.living, spinsFlag) ||
		l.fitted != l.rev || l.Fire > 0 || l.Air != l.MostAir() || e.Flag(k.flags, flagGliding|flagSwimming) || r.void(e.Body.Pos.Y) || s.chilly(e, l, false) {
		return everything
	}
	if n, _ := e.Meta[k.arrows].(int32); n > 0 {
		return everything
	}
	if !p.dressed || p.worn != (outfit{p.Inventory.Rev(), p.Held}) || l.charms.due(e.Body.Pos) || (now+int32(p.ID))%compassEvery == 0 && s.hasLead(p) ||
		s.isItem(l.Gear[Head], turtleHelmet) {
		return everything
	}
	if slices.ContainsFunc(p.pauses, func(x pause) bool { return x.until <= now }) {
		return everything
	}
	if p.combat.ends(now) || p.lent || p.lending || slices.ContainsFunc(s.whirling, func(w whirling) bool { return w.r == r && entity.Overlap(w.box, e.Body.Box()) }) {
		return everything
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
		return everything
	}
	if _, ok := s.presses(r, p); ok {
		return everything
	}
	f := s.feel(sp, newWay(e.Body.Size, e.Body.Pos, e.Body.Pos, geom.Vec3{}), l.Fallen)
	if f.noticed = false; f != (felt{}) || e.Body.OnGround && !sneaks && s.heat(sp, e.Body.Pos) > 0 || s.finds(r, p) || p.Mode != Spectator && s.cramped(r, p.Entity, e.Body.Box(), r.around) || !e.Posed && !s.fits(sp, p, pose) {
		return everything
	}

	food, digested, tired := &p.Food, int32(0), p.Food.Exhaustion > hungerStep
	wait, _ := s.digestion(p, r.heals)
	if wait != 0 {
		digested = food.timer + 1
	}
	if wait != 0 && digested >= wait || tired && food.Saturation <= 1 || r.feasts && now%peacefulFeed == 0 {
		left |= mustEat
	} else if next, alone := s.swaysAlone(sp, r, p); alone {
		p.sway = next
	} else {
		left |= mustSway
	}
	if !p.levelTold.known || p.levelTold.level != p.XP.Level || p.stale() || !p.informed() {
		left |= mustTell
	}
	e.Age = now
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
	if left&mustEat == 0 {
		food.timer = digested
		if tired {
			food.Exhaustion -= hungerStep
			food.Saturation--
		}
	}
	return left
}

// finds reports whether there is something that a player may pick up.
func (s *Entities) finds(r *room, p *Player) (found bool) {
	r.ents.OthersNear(r.grasp(p), func(e *entity.Entity) bool {
		found = gathers(e)
		return !found
	})
	return found
}
