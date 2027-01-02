package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func walking(t *thought) bool { return t.walking() }

func halts(t *thought) { t.halt() }

// onlyWhen lets a goal begin only while something is so.
func onlyWhen(so func(*thought) bool, g goal) goal {
	begin := g.begin
	g.begin = func(t *thought) bool { return so(t) && begin(t) }
	return g
}

// readFluids learns what water is good for. Versions without the tags, some of which came with 26.3 and some with 26.4, mean water.
func (s *Entities) readFluids() {
	water := s.data.ID(fluids, "minecraft:water")
	for tag, to := range map[key.Key]*bool{"minecraft:entity_floatable": &s.buoys, "minecraft:swimmable": &s.swims, "minecraft:axolotl_tries_to_find": &s.lures} {
		*to = !s.data.Knows(fluids, tag) || s.data.Tagged(fluids, tag, water)
	}
}

func swimming(t *thought) bool {
	im := &t.m.fluids
	return im.Lava > 0 || t.w.s.buoys && im.Water > t.m.wades()
}

// wades returns the depth up to which a being walks through water. Small ones and cubes swim in any.
func (m *Mob) wades() float64 {
	if _, cube := m.Nature.(*Slime); cube {
		return 0
	}
	return wadesAt(m.eyes)
}

// staysAfloat keeps the head of a being above the surface.
func staysAfloat(rank int8) goal {
	return goal{name: "float", rank: rank, uses: jumps, each: true, begin: swimming, stay: swimming, run: func(t *thought) {
		if t.m.mind.dice.share() < 0.8 {
			t.gait.jump = true
		}
	}}
}

const strollOdds = 60 // one of so many looks, which come every other tick

// stroll takes a being somewhere now and then, while a player is not too far away.
func stroll(rank int8, pace float64) goal { return strolls(rank, pace, strollOdds) }

func strolls(rank int8, pace float64, every int32) goal {
	const patience = 100
	return goal{name: "water_avoiding_random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		m := &t.m.mind
		return (m.idle < patience || t.m.kind.roves) && m.dice.below(every) == 0 && t.saunters(pace)
	}, stay: walking, end: halts}
}

// saunters sets out to some place around.
func (t *thought) saunters(pace float64) bool {
	if len(t.e.Riders) > 0 && t.player(t.e.Riders[0]) == nil && !t.m.kind.wilful || !t.mayLook() {
		return false
	}
	side := int32(10)
	if t.m.fluids.Water > 0 && (!t.m.kind.strict || t.m.kind.tamely) {
		side = 15
	}
	to, ok := t.spot(side, 7, nil, true)
	return ok && t.leave(to, pace)
}

const (
	lookOdds  = 0.02
	rareLooks = 0.007 // Estimate. Of villagers, traders and ravagers
)

// watches makes a being look at a player close by now and then.
func watches(rank int8, reach float64) goal { return watchesAt(rank, reach, lookOdds) }

// beholds makes a being look at a player close by all the time.
func beholds(rank int8, reach float64) goal {
	g := watchesAt(rank, reach, 1)
	g.stay = func(t *thought) bool {
		m := &t.m.mind
		p := t.player(m.watch)
		if p == nil || between(p.Body.Pos, t.b.Pos) > reach*reach {
			return false
		}
		if m.watching <= 0 && t.sees(p.Entity) {
			m.watching = 20 + m.dice.below(20)
		}
		return m.watching > 0
	}
	return g
}

func watchesAt(rank int8, reach, odds float64) goal {
	return goal{name: "look_at_player", rank: rank, uses: looks, begin: func(t *thought) bool {
		m := &t.m.mind
		if m.dice.share() >= odds {
			return false
		}
		p, far := t.nearest()
		if p == nil || far > reach*reach || !t.sees(p.Entity) {
			return false
		}
		m.watch, m.watching = p.ID, 20+m.dice.below(20)
		return true
	}, stay: func(t *thought) bool {
		p := t.player(t.m.mind.watch)
		return p != nil && t.m.mind.watching > 0 && between(p.Body.Pos, t.b.Pos) <= reach*reach
	}, run: func(t *thought) {
		t.m.mind.watching--
		t.lookAtEntity(t.player(t.m.mind.watch).Entity, headTurn)
	}}
}

// glances makes a being look around.
func glances(rank int8) goal {
	return goal{name: "random_look_around", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		m := &t.m.mind
		if m.dice.share() >= lookOdds {
			return false
		}
		sin, cos := math.Sincos(2 * math.Pi * m.dice.share())
		m.glance, m.watching = geom.Vec3{X: cos, Z: sin}, 10+m.dice.below(10)
		return true
	}, stay: func(t *thought) bool { return t.m.mind.watching > 0 }, run: func(t *thought) {
		t.m.mind.watching--
		at := plus(t.b.Pos, t.m.mind.glance)
		at.Y += float64(t.m.eyes)
		t.lookAt(at, headTurn)
	}}
}

// player returns a living player of the level, or nil.
func (t *thought) player(id entity.ID) *Player {
	if e := t.w.room.ents.ByID(id); e != nil {
		if p, ok := e.Logic.(*Player); ok && !p.Dead() && p.Mode != Spectator {
			return p
		}
	}
	return nil
}

func (t *thought) mob(id entity.ID) (*entity.Entity, *Mob) {
	if e := t.w.room.ents.ByID(id); e != nil {
		if m, ok := e.Logic.(*Mob); ok && !m.Dead() {
			return e, m
		}
	}
	return nil, nil
}

// panics makes a being run from what hurts it.
func panics(rank int8, pace float64) goal {
	return goal{name: "panic", rank: rank, uses: walks, begin: func(t *thought) bool {
		return (t.e.Age < t.m.scared || t.m.Fire > 0) && t.bolts(pace)
	}, stay: walking, end: halts}
}

// bolts sets out to some place close by, or to water when a being is on fire.
func (t *thought) bolts(pace float64) bool {
	if !t.mayLook() {
		return false
	}
	if t.m.Fire > 0 {
		if at, ok := t.water(5); ok {
			return t.leave(at, pace)
		}
	}
	to, ok := t.place(5, 4, nil)
	return ok && t.leave(to, pace)
}

// water finds the closest water around a being on its own level.
func (t *thought) water(reach int32) (at geom.Vec3, found bool) {
	here, best := blockAt(t.b.Pos), int32(math.MaxInt32)
	for dx := -reach; dx <= reach; dx++ {
		for dz := -reach; dz <= reach; dz++ {
			for dy := int32(-1); dy <= 1; dy++ {
				p := geom.BlockPos{X: here.X + dx, Y: here.Y + dy, Z: here.Z + dz}
				state, _ := t.w.room.Blocks.Get(p)
				if far := dx*dx + dy*dy + dz*dz; far < best && t.w.s.shapes.Water(state) {
					best, at, found = far, middle(p), true
				}
			}
		}
	}
	return at, found
}

func (k *species) eats(st item.Stack) bool {
	return st.Count > 0 && k.food != nil && contains(k.food, st.Item)
}

const temptSight = 64 // more than any being can be tempted from

// tempted makes a being follow a player who holds its food.
func tempted(rank int8, pace float64) goal { return tempts(rank, pace, temptedNear) }

const temptedNear = 2.5 // blocks from the food at which most beings stop

// tempts is tempted for a being that stops at some distance.
func tempts(rank int8, pace, near float64) goal {
	return lured(goal{name: "tempt", rank: rank, run: func(t *thought) {
		o, near := t.feeder(), near
		if t.m.Baby() {
			near = temptedNear
		}
		t.lookAtEntity(o, mostHeadTurn+20)
		if t.m.kind.nudges && t.free() {
			t.chase(o, pace, 0)
		} else if between(o.Body.Pos, t.b.Pos) < near*near {
			t.halt()
		} else if t.m.kind.wings != nil && !t.walking() && t.m.mind.from != blockAt(t.b.Pos) { // it has glided on into another block
			if t.mayLook() {
				t.headsFor(o, pace, 1)
			}
		} else if t.legs().OnGround || t.m.fluids.Water > 0 || t.m.fluids.Lava > 0 || t.glides(o.Body.Pos) { // no way is found in the air
			t.chase(o, pace, 1)
		}
	}, end: halts}, func(t *thought) (best *Player) {
		reach := t.m.Value(t.w.s.known.temptRange)
		if reach > temptSight {
			if _, far := t.nearest(); far > sq(temptSight) {
				return nil
			}
		}
		most := reach * reach
		for _, g := range t.w.humans(reach) {
			if d := between(g.at, t.b.Pos); d < most {
				p := t.w.room.players[g.who]
				noticed := max(reach*t.visible(p), min(reach, leastSight))
				if (t.craves(p.Gear[MainHand]) || t.craves(p.Gear[OffHand])) && d < noticed*noticed {
					best, most = p, d
				}
			}
		}
		return best
	})
}

// craves reports whether a being follows who holds something.
func (t *thought) craves(st item.Stack) bool {
	return t.m.kind.eats(st) || t.m.kind.bait != "" && t.w.s.isItem(st, t.m.kind.bait)
}

const (
	temptCalm = 50 // looks after it has followed somebody that a being takes before it does so again
	lureLasts = 3  // ticks for which an answer counts before a being sets out
)

// lured is a goal to go after the player that finds returns, as long as it returns one.
func lured(g goal, finds func(*thought) *Player) goal {
	comes := func(t *thought, sure bool) bool {
		p := finds(t)
		if p == nil {
			return false
		}
		o := t.comesTo(p, sure)
		if o != nil {
			t.m.mind.feeder = o.ID
		}
		return o != nil
	}
	end := g.end
	g.uses = walks | looks
	g.begin = func(t *thought) bool {
		if m := &t.m.mind; m.calm > 0 {
			m.calm--
			return false
		}
		return comes(t, false)
	}
	g.stay = func(t *thought) bool { return comes(t, true) }
	g.end = func(t *thought) {
		t.m.mind.calm = temptCalm
		end(t)
	}
	return g
}

// comesTo returns whom a being follows for what a player holds, or nil. Others who want a say are asked about the next time, and may choose somebody
// else. sure is for one that follows somebody already.
func (t *thought) comesTo(p *Player, sure bool) *entity.Entity {
	if t.w.s.hears&Lures == 0 {
		return p.Entity
	}
	o := t.feeder()
	if sure && o == nil {
		return nil
	}
	if slow := t.m.kind.senses || t.m.Baby() && happyOf(t.e) != nil; !slow || t.brainLook() {
		t.plan(deed{do: asksForLure, other: p.ID})
	}
	if !sure && !t.allowed() {
		return nil
	}
	return o
}

// allowed reports whether others have just let a being follow somebody.
func (t *thought) allowed() bool {
	return t.w.s.hears&Lures != 0 && t.m.mind.feeder != 0 && t.e.Age-t.m.mind.allowed < lureLasts
}

func asksForLure(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if o == nil {
		return
	}
	to := o
	if !s.env.Listener.Targeting(e, &to, AtFood) || !alive(to) || LivingOf(to) == nil || m.kind.senses && !isPlayer(to) {
		to = nil // those with senses follow players only
	}
	m.mind.feeder, m.mind.allowed = idOf(to), e.Age
}

// feeder returns whom a being follows for food, or nil.
func (t *thought) feeder() *entity.Entity {
	o := t.w.room.ents.ByID(t.m.mind.feeder)
	if o == nil || o == t.e {
		return nil
	}
	if l := LivingOf(o); l == nil || l.Dead() {
		return nil
	}
	if p, ok := o.Logic.(*Player); ok && p.Mode == Spectator {
		return nil
	}
	return o
}

// closest finds the nearest being around that fits.
func (t *thought) closest(side, up float64, fits func(*entity.Entity, *Mob) bool) (best *entity.Entity) {
	t.w.room.ents.Around(entity.Grow(t.e.Body.Box(), side, up, side), t.closer(&best, fits))
	return best
}

// pursues reports whether a being has begun a goal of that name.
func (t *thought) pursues(name string) bool {
	for i := range t.m.kind.goals {
		if t.m.mind.goals>>i&1 != 0 && t.m.kind.goals[i].name == name {
			return true
		}
	}
	return false
}

// closestOf is closest for beings of some types.
func (t *thought) closestOf(kinds []registry.ID, side, up float64, fits func(*entity.Entity, *Mob) bool) (best *entity.Entity) {
	if t.w.room.has(kinds) {
		set := entity.KindsOf(kinds)
		t.w.room.ents.AroundOf(&set, entity.Grow(t.e.Body.Box(), side, up, side), t.closer(&best, fits))
	}
	return best
}

func (t *thought) closer(best **entity.Entity, fits func(*entity.Entity, *Mob) bool) func(*entity.Entity) bool {
	most := math.Inf(1)
	return func(o *entity.Entity) bool {
		d := between(o.Body.Pos, t.e.Body.Pos)
		if m := bodyOf(o); m != nil && d < most && o != t.e && !m.Dead() && fits(o, m) {
			*best, most = o, d
		}
		return true
	}
}

// ready reports whether a being looks for a partner.
func (m *Mob) ready() bool { return m.Love > 0 && m.Growth == 0 }

// breeds brings two of a kind together. One goes on without love of its own for as long as the other one is in love, and both choose again when
// it takes too long.
func breeds(rank int8, pace float64) goal {
	const reach, near, needed, most = 8, 9, 30, 60
	return goal{name: "breed", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		if !t.m.ready() {
			return false
		}
		o := t.closest(reach, reach, func(o *entity.Entity, m *Mob) bool { return couple(t.m, t.e, o) && m.ready() })
		if o == nil {
			return false
		}
		t.m.mind.mate, t.m.mind.courting = o.ID, 0
		return true
	}, stay: func(t *thought) bool {
		_, m := t.mob(t.m.mind.mate)
		return m != nil && m.ready() && t.m.Growth == 0 && t.m.mind.courting < most
	}, run: func(t *thought) {
		o, _ := t.mob(t.m.mind.mate)
		t.lookAtEntity(o, headTurn)
		to := o.Body.Pos
		if o.ID < t.e.ID {
			to = plus(to, o.Body.Vel) // it goes first, or both would change places again and again
		}
		// Those who have met stand still, also when they have pushed each other a bit apart.
		same := blockAt(t.m.mind.goal) == blockAt(to) && (t.walking() || t.m.mind.from == blockAt(t.b.Pos) && between(o.Body.Pos, t.b.Pos) < near)
		if (t.b.OnGround || t.m.fluids.Water > 0 || t.m.kind.wings != nil) && !same && t.mayLook() {
			t.after = o.ID
			t.walk(to, pace, 1)
			t.centers()
			t.after = 0
		}
		if t.m.mind.courting++; t.m.mind.courting >= needed && between(o.Body.Pos, t.b.Pos) < near {
			t.plan(deed{do: givesBirth, other: o.ID})
		}
	}, end: halts}
}

// followsParent keeps babies close to somebody grown up, now and then also while they run from a blow or go to their food.
func followsParent(rank int8, pace float64) goal {
	const side, up, near, far = 8, 4, 9, 256
	return goal{name: "follow_parent", rank: rank, begin: func(t *thought) bool {
		if !t.m.Baby() {
			return false
		}
		o := t.closest(side, up, func(o *entity.Entity, m *Mob) bool { return o.Type == t.e.Type && !m.Baby() })
		if o == nil || between(o.Body.Pos, t.b.Pos) < near {
			return false
		}
		t.m.mind.parent, t.m.mind.retry = o.ID, 0
		return true
	}, stay: func(t *thought) bool {
		o, _ := t.mob(t.m.mind.parent)
		if o == nil || !t.m.Baby() {
			return false
		}
		d := between(o.Body.Pos, t.b.Pos)
		return d >= near && d <= far
	}, run: func(t *thought) {
		if t.m.mind.retry--; t.m.mind.retry <= 0 && t.mayLook() {
			t.m.mind.retry = 5
			o, _ := t.mob(t.m.mind.parent)
			t.walk(o.Body.Pos, pace, 1)
		}
	}}
}

// grazesOn makes sheep eat grass, which lets their wool grow again.
func grazesOn(rank int8) goal {
	const lasts, bite = 20, 2
	const grown, young = 1000, 50 // one of so many ticks is the one
	return goal{name: "eat_block", rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		odds := int32(grown)
		if t.m.Baby() {
			odds = young
		}
		if t.m.mind.dice.below(odds/2) != 0 { // it is asked in every second tick
			return false
		}
		if _, _, ok := t.w.s.grass(t.w.room, t.b.Pos); !ok {
			return false
		}
		t.m.mind.chew = lasts
		t.halt()
		t.plan(deed{do: chews})
		return true
	}, stay: func(t *thought) bool { return t.m.mind.chew > 0 }, run: func(t *thought) {
		if t.m.mind.chew--; t.m.mind.chew == bite {
			t.plan(deed{do: bites})
		}
	}}
}

// grass finds what there is to eat at somebody's feet and what is left of it.
func (s *Entities) grass(r *room, feet geom.Vec3) (at geom.BlockPos, left registry.State, ok bool) {
	at = blockAt(feet)
	if state, _ := r.Blocks.Get(at); s.fodder[s.data.States[state].Block] {
		return at, 0, true
	}
	at.Y--
	if state, _ := r.Blocks.Get(at); s.lawn[s.data.States[state].Block] && s.known.dirt != 0 {
		return at, s.known.dirt, true
	}
	return at, 0, false
}

func chews(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.eatGrass})
}

// shuns keeps a being away from others it is afraid of.
func shuns(rank int8, class string, reach, slow, fast float64) goal {
	return avoids(rank, slow, fast, func(t *thought) *entity.Entity {
		if o := t.menaced(class, reach); o != nil && between(o.Body.Pos, t.b.Pos) <= reach*reach {
			return o
		}
		return nil
	})
}

// avoids keeps a being away from the one that find returns, or nil for nobody. It hurries while that one is close.
func avoids(rank int8, slow, fast float64, find func(t *thought) *entity.Entity) goal {
	return goal{name: "avoid_entity", rank: rank, uses: walks, begin: func(t *thought) bool {
		o := find(t)
		if o == nil || !t.mayLook() {
			return false
		}
		to, ok := t.hideout(o.Body.Pos)
		if !ok {
			return false
		}
		t.m.mind.feared = o.ID
		return t.leave(to, slow)
	}, stay: walking, run: func(t *thought) {
		t.m.mind.pace = slow
		if o := t.w.room.ents.ByID(t.m.mind.feared); o != nil && between(o.Body.Pos, t.b.Pos) < 49 {
			t.m.mind.pace = fast
		}
	}, end: halts}
}

// hideout is farther for those who keep away from somebody. Only firm ground will do, and 16 of 25 such places that they draw.
func (t *thought) hideout(from geom.Vec3) (geom.Vec3, bool) {
	to, ok := t.draws(16, 7, &from, func(p geom.BlockPos, y int32) bool { return t.firm(p, y) && t.m.mind.dice.below(25) < 16 })
	return to, ok && between(to, from) >= between(t.b.Pos, from)
}

// farther finds a place to walk to that is not closer to another one than the being is now.
func (t *thought) farther(from geom.Vec3) (geom.Vec3, bool) {
	to, ok := t.place(16, 7, &from)
	return to, ok && between(to, from) >= between(t.b.Pos, from)
}

// has reports whether one of the given types is in the level.
func (r *room) has(kinds []registry.ID) bool {
	for _, k := range kinds {
		if r.ents.Count(k) > 0 {
			return true
		}
	}
	return false
}

func contains(sorted []registry.ID, id registry.ID) bool {
	for _, x := range sorted {
		if x == id {
			return true
		}
	}
	return false
}
