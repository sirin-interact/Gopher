package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// prey returns whom a being hunts, as long as it may.
func (t *thought) prey() *entity.Entity {
	if t.m.mind.target == 0 {
		return nil
	}
	return t.fair(t.w.room.ents.ByID(t.m.mind.target))
}

// fair returns o when a being may attack it, or nil.
func (t *thought) fair(o *entity.Entity) *entity.Entity {
	if o == nil || o == t.e || t.spares(o) {
		return nil
	}
	switch l := o.Logic.(type) {
	case *Player:
		if l.Dead() || l.Abilities.Invulnerable || l.Mode == Spectator || t.w.room.difficulty == peaceful {
			return nil
		}
		return o
	case *Mob:
		if _, ghast := l.Nature.(*Ghast); !ghast && !l.Dead() && !l.Invulnerable { // nobody hunts ghasts
			return o
		}
	case *Mannequin:
		if !l.Dead() && !l.Invulnerable {
			return o
		}
	}
	return nil
}

const (
	leadAnswers = 5 // blocks from the holder of its lead in which a being strikes back

	forgets    = 30 // half ticks without seeing a target
	sneakSight = 0.8
	headSight  = 0.5 // of one with a head that fools it, where items do not say so themselves
	mostSight  = 10  // times the usual distance, whatever somebody wears
	leastSight = 2
	longMemory = 150 // half ticks, in place of forgets
)

// keeps reports whether a being goes on hunting its target.
func keeps(t *thought) bool {
	m, o := &t.m.mind, t.prey()
	if o == nil {
		return false
	}
	if reach := t.sight(); between(o.Body.Pos, t.b.Pos) > reach*reach {
		return false
	}
	if t.sees(o) {
		m.lost = 0
	} else if m.lost++; m.lost > forgets {
		return false
	}
	return true
}

// persists is keeps for those that never forget somebody behind a wall.
func persists(t *thought) bool {
	o, reach := t.prey(), t.sight()
	return o != nil && between(o.Body.Pos, t.b.Pos) <= reach*reach
}

// remembers makes a being hunt somebody whom it has found until that one is too far away.
func remembers(g goal) goal {
	g.stay = persists
	return g
}

// keepsLong is keeps for those that do not forget a target soon. One that others have called looks for it until it has seen it.
func keepsLong(t *thought) bool {
	m, o, most := &t.m.mind, t.prey(), int32(longMemory)
	if m.called {
		if most = forgets; o != nil && m.lost < 0 && !t.sees(o) {
			return true
		}
	}
	if !persists(t) {
		return false
	}
	if m.lost++; t.sees(o) {
		m.lost = 0
	}
	return m.lost <= most
}

func gives(t *thought) {
	if t.m.mind.target != 0 && !t.aimed { // a goal that begins may have found another target
		t.m.mind.target, t.m.mind.lost = 0, 0
		t.plan(deed{do: forgetsTarget})
	}
}

func (t *thought) aim(o *entity.Entity, why Aim) {
	t.m.mind.target, t.m.mind.lost, t.m.mind.called, t.aimed, t.found = o.ID, 0, false, true, o.ID
	t.plan(deed{do: asksForTarget, other: o.ID, name: key.Key(why)})
}

// asksForTarget lets listeners object to whom a being hunts. It then does nothing of what it has planned because of that one.
func asksForTarget(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if o == nil || m.mind.target != d.other {
		return
	}
	to := o
	if s.env.Listener.Targeting(e, &to, Aim(d.name)) && to == o {
		return
	}
	for i := range m.deeds {
		if m.deeds[i].other == d.other {
			m.deeds[i].do = nil
		}
	}
	if to == o || to == nil || !alive(to) || to == e {
		m.mind.target = 0
		return
	}
	m.mind.target = to.ID
}

func forgetsTarget(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	var to *entity.Entity
	if s.env.Listener.Targeting(e, &to, Forgotten); alive(to) && to != e {
		m.hunt(to)
	}
}

// hunt makes a being hunt somebody whom none of its goals has chosen. One that never hunts does not.
func (m *Mob) hunt(o *entity.Entity) bool {
	if m.kind == nil || len(m.kind.hunts) == 0 {
		return false
	}
	m.mind.target, m.mind.lost, m.mind.called = o.ID, 0, false
	m.mind.hunts |= 1
	return true
}

// SetTarget makes a being hunt somebody, or nobody when o is nil. It returns false when it does not hunt, or somebody objects.
func (s *Entities) SetTarget(e, o *entity.Entity, why Aim) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || !s.env.Listener.Targeting(e, &o, why) || !alive(e) {
		return false
	}
	if o == nil {
		m.mind.target = 0
		return true
	}
	return s.roomOf(o) == s.roomOf(e) && LivingOf(o) != nil && m.hunt(o)
}

// TargetOf returns whom a being hunts, or 0.
func TargetOf(e *entity.Entity) entity.ID {
	if m, ok := e.Logic.(*Mob); ok {
		return m.mind.target
	}
	return 0
}

// Hunts notes whom a being hunts that somebody else moves, 0 for nobody.
func Hunts(e *entity.Entity, whom entity.ID) {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.target = whom
	}
}

// strikesBack makes a being hunt whoever hurt it, for a long time also without seeing them. With calls it asks its own kind for help.
func strikesBack(rank int8, calls bool) goal {
	return goal{name: "hurt_by", rank: rank, uses: aims, begin: func(t *thought) bool {
		m := t.m
		by := m.attacker
		if m.blamedAt == m.mind.noted {
			by = m.mind.grudge
		}
		if by == 0 || t.e.Age-m.blamedAt > blameTicks {
			return false
		}
		o := t.fair(t.w.room.ents.ByID(by))
		if o == nil || !t.mayAnswer(o) {
			return false
		}
		m.mind.noted, m.mind.grudge = m.blamedAt, 0
		t.aim(o, AtAttacker)
		if calls {
			t.plan(deed{do: callsForHelp, other: o.ID, at: t.b.Pos})
		}
		return true
	}, stay: keepsLong, end: gives}
}

// mayAnswer reports whether a being strikes back at somebody. On a lead it does so only close to who holds it.
func (t *thought) mayAnswer(o *entity.Entity) bool {
	l := t.w.room.leadOf(t.e)
	if l == nil || l.holder == nil {
		return true
	}
	a, b := blockAt(l.holder.Body.Pos), blockAt(o.Body.Pos)
	x, y, z := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return x*x+y*y+z*z < leadAnswers*leadAnswers
}

// callsForHelp reaches as far as the call did where the being was struck, before it was thrown any further.
func callsForHelp(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	reach := m.Value(s.known.followRange)
	r := s.roomOf(e)
	var others []*entity.Entity
	block := geom.AABB{Min: d.at, Max: plus(d.at, geom.Vec3{X: 1, Y: 1, Z: 1})}
	r.ents.InBox(entity.Grow(block, reach, 10, reach), func(o *entity.Entity) bool {
		if x, ok := o.Logic.(*Mob); ok && o != e && (o.Type == e.Type || slices.Contains(m.kind.helped, s.Types.Info(o.Type).Key)) && x.mind.target == 0 && !x.Dead() {
			others = append(others, o)
		}
		return true
	})
	for _, o := range others {
		if victim := r.ents.ByID(d.other); victim != nil && s.in(r, o) && s.SetTarget(o, victim, ForOthers) {
			x := &o.Logic.(*Mob).mind
			x.called, x.lost = true, -1
		}
	}
}

const huntOdds = 5

// visible returns how far away a player can be noticed, as a share of the usual distance.
func (t *thought) visible(p *Player) float64 { return t.shows(p.Entity, &p.Living) }

// shows is visible for everybody who lives.
func (t *thought) shows(o *entity.Entity, l *Living) float64 {
	return t.w.s.Shows(o, t.m.kind.keen) * t.w.s.disguise(l, t.e.Type, t.m.kind.fooled)
}

// Shows returns how far away somebody living can be noticed, as a share of the usual distance. The keen see who is invisible.
func (s *Entities) Shows(e *entity.Entity, keen bool) float64 {
	share := 1.0
	if e.Flag(s.known.flags, flagSneaking) {
		share = sneakSight
	}
	if e.Flag(s.known.flags, flagInvisible) && !keen {
		worn := 0.0
		for _, st := range LivingOf(e).Gear[Feet : Head+1] {
			if st.Count > 0 {
				worn += 0.25
			}
		}
		share *= 0.7 * max(worn, 0.1)
	}
	return share
}

// picksPlayer makes a being now and then hunt the closest player that it notices and that fits. when may be nil.
func (t *thought) picksPlayer(sight float64, when func(*thought) bool, fits func(*thought, *Player) bool) bool {
	if t.m.mind.dice.below(huntOdds) != 0 || when != nil && !when(t) {
		return false
	}
	var best *entity.Entity
	most := math.Inf(1)
	for _, g := range t.w.humans(sight) {
		d := between(g.at, t.b.Pos)
		if d >= most || d > sight*sight { // nothing makes anybody seen from further away
			continue
		}
		p := t.w.room.players[g.who]
		if reach := max(sight*t.visible(p), min(sight, leastSight)); d <= reach*reach && t.fair(p.Entity) != nil && fits(t, p) {
			best, most = p.Entity, d
		}
	}
	if best == nil {
		return false
	}
	t.aim(best, AtPlayer)
	return true
}

func seesPlayer(t *thought, p *Player) bool { return t.sees(p.Entity) }

// huntsPlayers makes a being hunt the closest player it sees.
func huntsPlayers(rank int8, when func(*thought) bool) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool { return t.picksPlayer(t.sight(), when, seesPlayer) }, stay: keeps, end: gives}
}

// hunts makes a being hunt the closest one of a class that it sees. On the official servers not even zombies find villagers through walls.
func hunts(rank int8, class string, when func(*thought) bool) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool {
		kinds := t.w.s.classes[class]
		if t.m.mind.dice.below(huntOdds) != 0 || when != nil && !when(t) || !t.w.room.has(kinds) {
			return false
		}
		sight := t.sight()
		o := t.closestOf(kinds, sight, 4, func(o *entity.Entity, m *Mob) bool {
			reach := max(sight*t.shows(o, &m.Living), min(sight, leastSight))
			return between(o.Body.Pos, t.b.Pos) <= reach*reach && t.fair(o) != nil && t.sees(o)
		})
		if o == nil {
			return false
		}
		t.aim(o, AtPrey)
		return true
	}, stay: keeps, end: gives}
}

var strikeReach = math.Sqrt(float64(float32(2.04))) - float64(float32(0.6))

// reaches reports whether a being can hit another one from where it is, with a weapon that has a range of its own, or else its hands. The range
// of a spear is for a run at somebody, so it does not count here.
func (t *thought) reaches(o *entity.Entity) bool {
	least, most := 0.0, strikeReach
	weapon := t.m.Gear[MainHand]
	if about := t.w.s.compoundPart(weapon, rangePart); about != nil && t.w.s.part(weapon, kineticPart) == nil {
		share := decimal(about, "mob_factor", 1)
		least, most = decimal(about, "min_reach", 0)*share, decimal(about, "max_reach", 3)*share
	}
	own, other := t.b.Box(), o.Body.Box()
	return entity.Overlap(entity.Grow(own, most, 0, most), other) && (least <= 0 || !entity.Overlap(entity.Grow(own, least, 0, least), other))
}

const (
	strikePause = 20 // ticks
	boutPause   = 20 // ticks between two looks whether a fight can begin
	bracePause  = 5  // ticks until a zombie raises its arms
)

// fighting is how beings hit others.
type fighting struct {
	pause int32 // ticks between two hits
	hit   func(*Entities, *entity.Entity, *Mob, *deed)
	waits bool  // looks only now and then whether it can begin, and hits at once when it does
	rests bool  // when its way is over, until the next look
	arms  bool  // are down after a hit, and raised for the next one
	seeks int32 // one of so many ticks in which it looks for a new way to somebody who stays, 40 without a number
}

// fights makes a being run to its target and hit it.
func fights(rank int8, pace float64, when func(*thought) bool) goal {
	return fightsWith(rank, pace, when, fighting{pause: strikePause, hit: strikes})
}

// bouts is fights for those who rest once they have got to their target.
func bouts(rank int8, pace float64, when func(*thought) bool) goal {
	return fightsWith(rank, pace, when, fighting{pause: strikePause, hit: strikes, waits: true, rests: true})
}

// swipes is bouts for zombies of all kinds.
func swipes(rank int8, when func(*thought) bool, pause int32) goal {
	return fightsWith(rank, 1, when, fighting{pause: pause, hit: strikes, waits: true, rests: true, arms: true})
}

func fightsWith(rank int8, pace float64, when func(*thought) bool, f fighting) goal {
	may := func(t *thought) bool { return t.prey() != nil && (when == nil || when(t)) }
	return goal{name: "melee_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		m := &t.m.mind
		if f.waits && !t.asksAgain() || !may(t) || f.rests && !t.comes(t.prey(), pace) && !t.reaches(t.prey()) {
			return false
		}
		if m.retry = 0; f.waits {
			m.rest = 0
		}
		m.braced, m.raised = 0, true
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: func(t *thought) bool { return may(t) && (!f.rests || t.walking()) }, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if m.rest > 0 {
			m.rest--
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if f.waits {
			t.hounds(o, pace, f.seeks)
		} else if !t.odd() {
			t.chase(o, pace, 0)
		}
		if m.rest == 0 && t.reaches(o) && t.sees(o) {
			m.rest = f.pause
			t.plan(deed{do: f.hit, other: o.ID})
		}
		if m.braced++; f.arms && m.raised != (m.braced >= bracePause && m.rest < f.pause/2) {
			m.raised = !m.raised
			d := deed{do: threatens}
			if m.raised {
				d.n = 1
			}
			t.plan(d)
		}
	}, end: standsDown}
}

// asksAgain reports whether it is time to look whether a fight can begin.
func (t *thought) asksAgain() bool {
	m, now := &t.m.mind, t.w.s.clock+1
	if m.asked > 0 && now-m.asked < boutPause || t.prey() != nil && !t.mayLook() {
		return false
	}
	m.asked = now
	return true
}

// comes looks for a way to somebody, or as close as it gets. One to the same place that is not over yet is kept, and until
// 26.3 given more time.
func (t *thought) comes(o *entity.Entity, pace float64) bool {
	m := &t.m.mind
	if t.walking() && blockAt(m.goal) == blockAt(o.Body.Pos) {
		if m.pace, m.since, t.looked = pace, t.w.s.clock, true; t.w.s.data.Version.Data <= version263 {
			m.origin, m.slow = t.b.Pos, 0
		}
		return true
	}
	t.after = o.ID
	t.walk(o.Body.Pos, pace, 0)
	if t.after = 0; t.looked && !t.walking() {
		m.way = append(m.way, blockAt(t.b.Pos)) // it cannot get closer, so it goes to the middle of its own block
	}
	return t.looked && t.walking()
}

// hounds goes after somebody who may move, and does not look for a new way just because the last one is over.
func (t *thought) hounds(o *entity.Entity, pace float64, seeks int32) {
	if seeks == 0 {
		seeks = 40
	}
	m := &t.m.mind
	if m.retry--; m.retry > 0 || between(o.Body.Pos, m.goal) < 1 && m.dice.below(seeks) != 0 || !t.mayLook() {
		return
	}
	m.retry = 4 + m.dice.below(7)
	if far := between(o.Body.Pos, t.b.Pos); far > 32*32 {
		m.retry += 10
	} else if far > 16*16 {
		m.retry += 5
	}
	if !t.comes(o, pace) {
		m.retry += 15
	}
}

func standsDown(t *thought) {
	t.halt()
	t.plan(deed{do: threatens})
}

// threatens shows others whether a being fights, by its raised arms or its bow.
func threatens(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	e.SetFlag(s.known.mobFlags, mobAngry, d.n > 0)
}

// draws shows others whether a being draws its bow.
func draws(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	e.SetFlag(s.known.living, usesItem, d.n > 0)
}

// leapsAt makes a being jump at its target.
func leapsAt(rank int8, up float64) goal {
	return goal{name: "leap_at", rank: rank, uses: walks | jumps, begin: func(t *thought) bool {
		o := t.prey()
		if o == nil || !t.b.OnGround {
			return false
		}
		if d := between(o.Body.Pos, t.b.Pos); d < 4 || d > 16 || t.m.mind.dice.below(3) != 0 {
			return false
		}
		way := geom.Vec3{X: o.Body.Pos.X - t.b.Pos.X, Z: o.Body.Pos.Z - t.b.Pos.Z}
		if n := math.Hypot(way.X, way.Z); n > boxMargin {
			way = geom.Vec3{X: way.X/n*0.4 + t.b.Vel.X*0.2, Z: way.Z/n*0.4 + t.b.Vel.Z*0.2}
		}
		t.b.Vel = geom.Vec3{X: way.X, Y: up, Z: way.Z}
		return true
	}, stay: func(t *thought) bool { return !t.b.OnGround }}
}

const (
	bowReach    = 15
	bowDrawn    = 20 // ticks to draw a bow
	bowPause    = 40 // ticks between two shots
	bowPauseTop = 20 // the same in hard worlds
)

func (t *thought) holds(name key.Key) bool {
	return t.w.s.isItem(t.m.Gear[MainHand], name)
}

func (s *Entities) isItem(st item.Stack, name key.Key) bool {
	return st.Count > 0 && s.data.Items[st.Item].Key == name
}

const bow key.Key = "minecraft:bow"

// shoots makes a being keep some distance to its target and shoot arrows at it.
func shoots(rank int8, pace float64) goal {
	armed := func(t *thought) bool { return t.prey() != nil && t.holds(bow) }
	return goal{name: "ranged_bow_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !armed(t) {
			return false
		}
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: armed, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if o == nil {
			return
		}
		far, seen := between(o.Body.Pos, t.b.Pos), t.sees(o)
		if seen != (m.sighted > 0) {
			m.sighted = 0
		}
		if seen {
			m.sighted++
		} else {
			m.sighted--
		}
		if far <= bowReach*bowReach && m.sighted >= 20 {
			t.halt()
			m.strafe++
		} else {
			if !t.odd() {
				t.chase(o, pace, 0)
			}
			m.strafe = 0
		}
		if m.strafe >= 20 {
			if m.dice.share() < 0.3 {
				m.around = !m.around
			}
			if m.dice.share() < 0.3 {
				m.back = !m.back
			}
			m.strafe = 1
		}
		if m.strafe > 0 {
			if far > bowReach*bowReach*0.75 {
				m.back = false
			} else if far < bowReach*bowReach*0.25 {
				m.back = true
			}
			m.want = steering{sideways: true, pace: 1, ahead: pace / 2, side: pace / 2}
			if m.back {
				m.want.ahead = -m.want.ahead
			}
			if !m.around {
				m.want.side = -m.want.side
			}
			t.face(o)
		}
		t.lookAtEntity(o, 30)
		switch {
		case m.aiming > 0:
			if !seen && m.sighted < -60 {
				m.aiming = 0
				t.plan(deed{do: draws})
			} else if m.aiming++; seen && m.aiming > bowDrawn {
				t.plan(deed{do: shootsArrow, other: o.ID, n: drawn(m.aiming - 1)})
				t.plan(deed{do: draws})
				m.aiming, m.rest = 0, t.reload()-1 // it draws again in the tick after the rest
			}
		case m.rest > 0:
			m.rest--
		case m.sighted >= -60:
			m.aiming = 1
			t.plan(deed{do: draws, n: 1})
		}
	}, end: func(t *thought) {
		t.m.mind.sighted, t.m.mind.aiming, t.m.mind.strafe = 0, 0, 0
		t.plan(deed{do: draws})
		standsDown(t)
	}}
}

// drawn returns the share of the full force a bow has after some ticks.
func drawn(ticks int32) float32 {
	share := float32(ticks) / bowDrawn
	return min((share*share+share*2)/3, 1)
}

// face turns the body to another being.
func (t *thought) face(o *entity.Entity) {
	d := geom.Vec3{X: o.Body.Pos.X - t.b.Pos.X, Z: o.Body.Pos.Z - t.b.Pos.Z}
	t.b.Rot.Yaw = turned(geom.Rot{Yaw: towards(t.b.Rot.Yaw, yawTo(d), 30)}).Yaw
}

// hidesFromSun makes a burning being look for shade.
func hidesFromSun(rank int8, pace float64) goal {
	return goal{name: "flee_sun", rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.prey() != nil || !t.w.room.sunny || t.m.Fire <= 0 || t.m.Gear[Head].Count > 0 || !t.w.room.Open(blockAt(t.b.Pos)) || !t.mayLook() {
			return false
		}
		for range placeTries {
			m := &t.m.mind
			here := blockAt(t.b.Pos)
			p := geom.BlockPos{X: here.X + m.dice.below(20) - 10, Y: here.Y + m.dice.below(6) - 3, Z: here.Z + m.dice.below(20) - 10}
			if t.w.paths.Stands(p) && !t.w.room.Open(p) {
				return t.leave(middle(p), pace)
			}
		}
		return false
	}, stay: walking, end: halts}
}
