package entities

import (
	"cmp"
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
	if stand, ok := o.Logic.(*Stand); ok {
		if _, hates := t.m.Nature.(*Zoglin); hates && !stand.Dead() && !stand.Invulnerable && !t.w.s.like(o, standMarker) {
			return o
		}
	} else if t.w.room.mayBeHunted(o, t.m.kind.ghasts) {
		return o
	}
	return nil
}

// chooses is fair for a new target, which is nobody of the own team. Whom a being hunts already may join that.
func (t *thought) chooses(o *entity.Entity) *entity.Entity {
	if o = t.fair(o); o != nil && o.ID != t.m.mind.target && t.w.s.Allied(t.e, o) {
		return nil
	}
	return o
}

// Allied reports whether two entities are in the same team.
func (s *Entities) Allied(a, b *entity.Entity) bool {
	side := s.team(a)
	return side != "" && side == s.team(b)
}

// mayBeHunted reports whether anybody may attack somebody. Hardly anybody hunts ghasts.
func (r *room) mayBeHunted(o *entity.Entity, ghasts bool) bool {
	switch l := o.Logic.(type) {
	case *Player:
		return !l.Dead() && !l.Abilities.Invulnerable && l.Mode != Spectator && r.difficulty != peaceful
	case *Mob:
		_, ghast := l.Nature.(*Ghast)
		return (!ghast || ghasts) && !l.Dead() && !l.Invulnerable
	case *Mannequin:
		return !l.Dead() && !l.Invulnerable
	}
	return false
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
	} else if m.lost++; m.lost > t.recalls() {
		return false
	}
	return true
}

// reviews is how often a being reconsiders its goals in two ticks.
func (t *thought) reviews() int32 {
	if t.m.kind.alert {
		return 2
	}
	return 1
}

// recalls returns how many looks a being hunts somebody whom it does not see.
func (t *thought) recalls() int32 { return cmp.Or(t.m.kind.recalls, forgets) * t.reviews() }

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

// whileSeen makes a being give up at once when somebody is out of its sight.
func whileSeen(g goal) goal {
	g.stay = func(t *thought) bool { return persists(t) && t.sees(t.prey()) }
	return g
}

// keepsLong is keeps for those that do not forget a target soon. One that others have called looks for it until it has seen it.
func keepsLong(t *thought) bool {
	m, o, most := &t.m.mind, t.prey(), longMemory*t.reviews()
	if m.called {
		if most = t.recalls(); o != nil && m.lost < 0 && !t.sees(o) {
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
	if !t.aimed { // a goal that begins may have found another target
		t.forgets()
	}
}

func (t *thought) forgets() { t.forgetsAs("") }

// forgetsAs is forgets with a reason of its own for a target that it still may hunt.
func (t *thought) forgetsAs(why Aim) {
	if was := t.m.mind.target; was != 0 {
		t.m.mind.target, t.m.mind.lost = 0, 0
		t.plan(deed{do: forgetsTarget, other: was, name: key.Key(why)})
	}
}

// forgives makes a being forget a target that no goal of it looks after as soon as it cannot hunt that one any more.
func (t *thought) forgives() {
	if t.m.mind.target != 0 && t.m.mind.hunts == 0 && t.prey() == nil {
		t.forgets()
	}
}

func (t *thought) aim(o *entity.Entity, why Aim) {
	t.m.mind.target, t.m.mind.lost, t.m.mind.called, t.m.mind.kept, t.aimed, t.found = o.ID, 0, false, false, true, o.ID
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

// forgetsTarget asks about a target that a being does not hunt any more. It goes on hunting it when somebody objects and it still may.
func forgetsTarget(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	if r == nil {
		return
	}
	var to *entity.Entity
	was, why := s.Loses(e, d.other, func(o *entity.Entity) bool {
		_, stand := o.Logic.(*Stand)
		return stand || r.mayBeHunted(o, m.kind.ghasts)
	})
	if was != nil && d.name != "" {
		why = Aim(d.name)
	}
	if m.mind.target == 0 && (was != nil || why == Forgotten || why == TargetElsewhere || s.data.Version.Protocol < saysWhyLost) {
		m.mind.target = d.other // others still see whom it gives up
	}
	if !s.env.Listener.Targeting(e, &to, why) {
		to = was
	}
	if m.mind.target == d.other {
		m.mind.target = 0
	}
	if !alive(e) || !alive(to) || to == e || !m.hunt(to) {
		return
	}
	if !m.kind.senses { // none of its goals looks whether that one is still close
		m.mind.hunts, m.mind.kept = 0, true
	}
}

// forgets is for what happens to a being outside of its thoughts.
func (s *Entities) forgets(e *entity.Entity, m *Mob) {
	if was := m.mind.target; was != 0 {
		m.mind.target = 0
		forgetsTarget(s, e, m, &deed{other: was, name: key.Key(Forgotten)})
	}
}

const saysWhyLost = 775 // protocol of the first version in which goals tell the dead and the barred from those that are far away

// Loses says why a being does not hunt somebody any more, and returns whom if it still may. To those with senses everybody is invalid whom they do
// not see in their level.
func (s *Entities) Loses(e *entity.Entity, id entity.ID, may func(o *entity.Entity) bool) (*entity.Entity, Aim) {
	gone, barred, away, far := TargetDied, TargetBarred, Forgotten, Forgotten
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.senses {
		gone, away, far = TargetBarred, TargetElsewhere, TargetBarred
	} else if s.data.Version.Protocol < saysWhyLost {
		gone, barred = Forgotten, Forgotten
	}
	o := s.roomOf(e).ents.ByID(id)
	switch p := s.PlayerByID(id); {
	case o == nil && p != nil && !p.Dead():
		return nil, away
	case o == nil || LivingOf(o) != nil && LivingOf(o).Dead():
		return nil, gone
	case !may(o):
		return nil, barred
	}
	return o, far
}

// hunt makes a being hunt somebody whom none of its goals has chosen. One that never hunts does not.
func (m *Mob) hunt(o *entity.Entity) bool {
	if m.kind == nil || len(m.kind.hunts) == 0 {
		return false
	}
	m.mind.target, m.mind.lost, m.mind.called, m.mind.kept = o.ID, 0, false, false
	if x := m.mind.rule; x == nil || x.hunts&1 == 0 && x.allows(&m.kind.hunts[0]) {
		m.mind.hunts |= 1
	}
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
		s.ShowBeam(e, false)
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
		o := t.chooses(t.w.room.ents.ByID(by))
		if o == nil || !t.mayAnswer(o) {
			return false
		}
		if isPlayer(o) && t.blamesAll() {
			if o = t.anyone(); o == nil {
				return false
			}
		}
		m.mind.noted, m.mind.grudge = m.blamedAt, 0
		t.aim(o, AtAttacker)
		if calls {
			t.plan(deed{do: callsForHelp, other: o.ID, at: t.b.Pos})
		}
		return true
	}, stay: keepsLong, end: gives}
}

// blamesAll reports whether all players pay for what one of them does to somebody.
func (t *thought) blamesAll() bool {
	return t.w.s.rule(t.w.room.Level, "minecraft:universal_anger")
}

// anyone returns the closest player for a being that gets angry at all of them, now and then. Nobody else strikes back at a player then.
func (t *thought) anyone() *entity.Entity {
	if _, angry := t.m.Nature.(interface{ fury() *Fury }); !angry || t.m.mind.dice.below(huntOdds) != 0 {
		return nil
	}
	return t.closestPlayer()
}

// closestPlayer returns the closest player that a being sees and may attack, or nil.
func (t *thought) closestPlayer() (best *entity.Entity) {
	reach := t.sight()
	most := reach * reach
	for _, g := range t.w.humans(reach) {
		p := t.w.room.players[g.who]
		if far := between(g.at, t.b.Pos); far < most && t.chooses(p.Entity) != nil && t.sees(p.Entity) {
			best, most = p.Entity, far
		}
	}
	return best
}

// mayAnswer reports whether a being strikes back at somebody. On a lead it does so only close to who holds it.
func (t *thought) mayAnswer(o *entity.Entity) bool { return t.w.room.mayAnswer(t.e, o) }

func (r *room) mayAnswer(e, o *entity.Entity) bool {
	l := r.leadOf(e)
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
	victim := r.ents.ByID(d.other)
	if victim == nil {
		return
	}
	var others []*entity.Entity
	block := geom.AABB{Min: d.at, Max: plus(d.at, geom.Vec3{X: 1, Y: 1, Z: 1})}
	r.ents.InBox(entity.Grow(block, reach, 10, reach), func(o *entity.Entity) bool {
		if x, ok := o.Logic.(*Mob); ok && o != e && (o.Type == e.Type || slices.Contains(m.kind.helped, s.Types.Info(o.Type).Key)) && x.mind.target == 0 && !x.Dead() && !s.Allied(o, victim) && (m.kind.aids == nil || m.kind.aids(s, e, o, victim)) {
			others = append(others, o)
		}
		return true
	})
	for _, o := range others {
		if s.in(r, victim) && s.in(r, o) && s.SetTarget(o, victim, ForOthers) {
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
	if t.m.mind.dice.below(huntOdds*t.reviews()) != 0 || when != nil && !when(t) {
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
		if reach := max(sight*t.visible(p), min(sight, leastSight)); d <= reach*reach && t.chooses(p.Entity) != nil && fits(t, p) {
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
		if t.m.mind.dice.below(huntOdds*t.reviews()) != 0 || when != nil && !when(t) {
			return false
		}
		kinds := t.w.s.classes[class]
		if !t.w.room.has(kinds) {
			return false
		}
		sight := t.sight()
		o := t.closestOf(kinds, sight, sight, func(o *entity.Entity, m *Mob) bool {
			reach := max(sight*t.shows(o, &m.Living), min(sight, leastSight))
			return between(o.Body.Pos, t.b.Pos) <= reach*reach && t.chooses(o) != nil && t.sees(o)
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
	if t.mount != nil { // from the side of what it rides
		legs := t.legs().Box()
		own.Min.X, own.Min.Z = min(own.Min.X, legs.Min.X), min(own.Min.Z, legs.Min.Z)
		own.Max.X, own.Max.Z = max(own.Max.X, legs.Max.X), max(own.Max.Z, legs.Max.Z)
	}
	return entity.Overlap(entity.Grow(own, most, 0, most), other) && (least <= 0 || !entity.Overlap(entity.Grow(own, least, 0, least), other))
}

const strikePause = 20 // ticks

func standsDown(t *thought) {
	t.halt()
	t.m.mind.pursuit.over = true // but who can climb still goes where it wanted to
	t.plan(deed{do: threatens})
}

// threatens shows others whether a being fights, by its raised arms or its bow.
func threatens(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	e.SetFlag(s.known.mobFlags, mobAngry, d.n > 0)
}

// draws shows others whether a being draws its bow.
func draws(s *Entities, e *entity.Entity, m *Mob, d *deed) { s.grasp(e, m, d.n > 0) }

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
			t.chase(o, pace, 0)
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
		switch used := t.usesFor(); {
		case used >= 0:
			if !seen && m.sighted < -60 {
				t.plan(deed{do: draws})
			} else if used++; seen && used >= bowDrawn {
				t.plan(deed{do: shootsArrow, other: o.ID, n: drawn(used)})
				t.plan(deed{do: draws})
				m.rest = t.reload() - 1 // it draws again in the tick after the rest
			}
		case m.rest > 0:
			m.rest--
		case m.sighted >= -60:
			t.plan(deed{do: draws, n: 1})
		}
	}, end: func(t *thought) {
		t.m.mind.sighted, t.m.mind.strafe = 0, 0
		t.plan(deed{do: draws})
		standsDown(t)
	}}
}

// usesFor returns for how many ticks a being has used what it holds, below 0 for one that does not.
func (t *thought) usesFor() int32 {
	switch {
	case !t.e.Flag(t.w.s.known.living, usesItem):
		return -1
	case t.m.handles != nil:
		return t.m.handles.ticks
	}
	return t.e.Age - t.m.grasped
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
