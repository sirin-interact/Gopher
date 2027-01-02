package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Causes of teleports that begin here, in the words of the plugin API.
const (
	ThroughNether  = "NETHER_PORTAL"
	ThroughEnd     = "END_PORTAL"
	ThroughGateway = "END_GATEWAY"
	OffVehicle     = "DISMOUNT"
	OutOfBed       = "EXIT_BED"
)

// Place is a spot in a level.
type Place struct {
	Level *tick.Level
	Pos   geom.Vec3
	Rot   geom.Rot
	Nudge bool // the client of a player adds the way to where it is by now
}

// edit changes a body and what a running move is going to make of it, so that the move does not undo the change.
func edit(e *entity.Entity, change func(*entity.Body)) {
	change(&e.Body)
	change(&e.Next)
}

const (
	farthest = 3e7 // blocks from the middle of the world
	highest  = 2e7
)

func bounded(p geom.Vec3) geom.Vec3 {
	keep := func(v, limit float64) float64 {
		if math.IsNaN(v) {
			return 0
		}
		return min(max(v, -limit), limit)
	}
	return geom.Vec3{X: keep(p.X, farthest), Y: keep(p.Y, highest), Z: keep(p.Z, farthest)}
}

func turned(r geom.Rot) geom.Rot {
	yaw, pitch := math.Mod(float64(r.Yaw), 360), float64(r.Pitch)
	if math.IsNaN(yaw) || math.IsNaN(pitch) {
		return geom.Rot{}
	}
	return geom.Rot{Yaw: float32(yaw), Pitch: float32(min(max(pitch, -90), 90))}
}

func (s *Entities) setPlace(e *entity.Entity, p geom.Vec3, r geom.Rot) {
	p, r = bounded(p), turned(r)
	switch x := e.Logic.(type) {
	case *Hanging:
		x.At = blockAt(p)
		s.hang(e, x)
		return
	case *Knot:
		s.fasten(e, blockAt(p))
		return
	}
	edit(e, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw = p, r, r.Yaw })
	faces(e)
}

// faces makes a being forget how it stood before somebody else put or turned it.
func faces(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.posture = posture{}
	}
}

// bound is logic that keeps a reference to its entity and level.
type bound interface {
	bind(s *Entities, l *tick.Level, id entity.ID)
}

func (s *Entities) enter(e *entity.Entity, l *tick.Level) { s.enterAs(e, e, l) }

// enterAs is enter for what was somebody else until now.
func (s *Entities) enterAs(e, was *entity.Entity, l *tick.Level) {
	r := s.rooms[l.Index]
	if was == e && !e.Stored {
		e.Origin = e.Body.Pos
	}
	r.ents.Add(e)
	s.recount(r, e, 1)
	if b := LivingOf(e); b != nil && len(b.ailments) > 0 {
		s.listAiling(e, b)
	}
	r.beacons.welcome(e)
	switch x := e.Logic.(type) {
	case *Player:
		r.players = append(r.players, x)
	case bound:
		x.bind(s, l, e.ID)
		if v := villagerOf(e); v != nil {
			s.confirms(e, v)
		}
		if h, ok := x.(*Hanging); ok && h.frame {
			s.framedNow(e)
		}
	}
	if e.Extra != nil {
		s.setTrap(e, l)
		s.remindLead(r, e)
	}
	if was != e {
		s.env.Listener.Crossed(was, e)
	}
	s.env.Listener.Entered(e, l)
}

// Dismiss takes an entity out of the world without a trace of it.
func (s *Entities) Dismiss(e *entity.Entity) {
	if alive(e) && !isPlayer(e) {
		s.exit(e, entity.Discarded)
	}
}

func (s *Entities) exit(e *entity.Entity, why entity.Removal) { s.exitAs(e, why, usualExit(why)) }

// exitAs is exit for something else than the usual reason.
func (s *Entities) exitAs(e *entity.Entity, why entity.Removal, as Exit) {
	if d := s.departs(e); d != nil && d.why == entity.Unloaded && as != Taken && as != Merged {
		return // its file gets everything that it carries
	}
	if s.tellExit(e, s.Level(e), why, as) {
		s.remove(e, why)
	}
}

func (s *Entities) remove(e *entity.Entity, why entity.Removal) {
	r := s.roomOf(e)
	if why == entity.Killed || why == entity.Discarded || why == entity.Unloaded && Fleeting(e) {
		s.folkParts(e, false)
	}
	s.recount(r, e, -1)
	s.letGo(r, e)
	r.ents.Remove(e.ID, why)
	if l := LivingOf(e); l != nil && why != entity.ChangedWorld {
		l.fight = nil // or those who hit each other would keep all others in memory
	}
	if t := r.leadOf(e); t != nil {
		switch why {
		case entity.Unloaded:
			r.cutLead(e)
		case entity.ChangedWorld: // where it looks for its holder
			if r.cutLead(e); t.holder != nil {
				s.freeKnot(r, t.holder)
			}
		default:
			s.untie(r, e, !t.lost && !t.taken)
		}
	}
	if p, ok := e.Logic.(*Player); ok {
		r.players = slices.DeleteFunc(r.players, func(o *Player) bool { return o == p })
	}
	s.empty(e, r.Level, why)
}

// leaves reports whether others hear right now that an entity goes. It goes nowhere else then, or there would be two of it. A player does so
// only when it leaves the game, because its file is written already.
func (s *Entities) leaves(e *entity.Entity) bool {
	if p, ok := e.Logic.(*Player); ok {
		return s.quits(p)
	}
	r := s.roomOf(e)
	return s.departs(e) != nil || r != nil && r.held
}

// Hold keeps everybody but the players in a level, or lets them go again.
func (s *Entities) Hold(l *tick.Level, on bool) {
	r := s.rooms[l.Index]
	if r.held = on; on {
		s.partFleeting(r)
	}
}

// Part comes before the last save of all levels.
func (s *Entities) Part() {
	for _, r := range s.rooms {
		if r != nil {
			s.partFleeting(r)
		}
	}
}

// partFleeting frees the places of villagers that are not saved, or they would be taken for ever.
func (s *Entities) partFleeting(r *room) {
	for e := range r.ents.All() {
		if villagerOf(e) != nil && Fleeting(e) {
			s.folkParts(e, false)
		}
	}
}

type departure struct {
	id  entity.ID
	why entity.Removal
}

func (s *Entities) departs(e *entity.Entity) *departure {
	for i := range s.going {
		if s.going[i].id == e.ID {
			return &s.going[i]
		}
	}
	return nil
}

// quits reports whether others hear right now that a player leaves. Its file is written already, so it gives nothing away any more.
func (s *Entities) quits(p *Player) bool { return p.left }

// followed returns what an entity has become in another level if a plugin has just sent it there, or else the entity itself.
func (s *Entities) followed(e *entity.Entity) *entity.Entity {
	if e.Removed == entity.ChangedWorld {
		for _, r := range s.rooms {
			if r == nil {
				continue
			}
			if o := r.ents.ByUUID(e.UUID); alive(o) {
				return o
			}
		}
	}
	return e
}

// Move puts an entity somewhere else without asking a plugin or telling a client. In another level it is a new entity,
// which Move returns; only players stay the same. It returns e when that is gone or about to go, or the other level is closed.
func (s *Entities) Move(e *entity.Entity, to Place) *entity.Entity {
	if s.leaves(e) {
		return e
	}
	if l := LivingOf(e); l != nil && !l.keepsFall {
		l.Fallen = 0
	}
	if p, ok := e.Logic.(*Player); ok && p.sleeps && (to.Pos != e.Body.Pos || to.Level != s.Level(e)) { // a client may be sent back into its bed
		s.getsUp(p, upElsewhere)
		p.put = false
	}
	if p, ok := e.Logic.(*Player); ok {
		p.flew, p.went, p.pace, p.sway = geom.Vec3{}, geom.Vec3{}, geom.Vec3{}, sway{} // or its client would fall on
	}
	if t := treadOf(e); t != nil {
		t.last = bounded(to.Pos) // nobody has walked there
	}
	if m, ok := e.Logic.(*Mob); ok {
		m.ground, m.rest = entity.Contact{}, rest{}
		m.mind.way, m.mind.at = m.mind.way[:0], 0
	}
	if x, ok := e.Logic.(*Boat); ok {
		x.start = to.Pos
	}
	if s.Level(e) == to.Level {
		r := s.roomOf(e)
		s.unseat(r, e)
		was := e.Body.Rot.Yaw
		s.shifts(e)
		s.setPlace(e, to.Pos, to.Rot)
		r.ents.Moved(e)
		s.turnRiders(r, e, e.Body.Rot.Yaw-was)
		s.sit(r, e)
		return e
	}
	if l := LivingOf(e); l != nil && l.handles != nil {
		s.Ends(e)
	}
	if s.tellExit(e, s.Level(e), entity.ChangedWorld, usualExit(entity.ChangedWorld)) {
		if r := s.rooms[to.Level.Index]; r == nil || r.shut { // whoever has heard of it has closed the other level
			if !isPlayer(e) { // who has been sent elsewhere before, or the level would not be closed
				s.env.Listener.Entered(e, s.Level(e))
			}
			return e
		}
		s.remove(e, entity.ChangedWorld)
	}
	if e.Removed != entity.ChangedWorld && !alive(e) {
		return e
	}
	was := e
	if !isPlayer(e) {
		copied := *e
		e = &copied
		e.ID, e.Seen = s.NewID(), false
		s.reserve(e)
		e.Meta, e.Tags = slices.Clone(e.Meta), slices.Clone(e.Tags)
		if f, ok := e.Filed.(*filed); ok {
			f.who = e
		}
		s.loosens(e)
		if m, ok := e.Logic.(*Mob); ok {
			m.mind.target = 0 // it forgets whom it hunted in the other level, and nobody hears of that
		}
	}
	s.setPlace(e, to.Pos, to.Rot)
	s.enterAs(e, was, to.Level)
	if carried(e) {
		x := e.Logic.(*Projectile)
		if by := s.throwerOf(e, x); by != nil {
			s.follow(e, by, x)
		}
	}
	return e
}

// loosens gives an entity that comes into another level the pose that it would have after a restart. Nobody has seen it there yet.
func (s *Entities) loosens(e *entity.Entity) {
	e.Posed = false
	if _, ok := e.Logic.(*Mannequin); ok || e.Body.Pose == s.known.standing { // the file of a mannequin says its pose
		return
	}
	edit(e, func(b *entity.Body) { b.Pose = s.known.standing })
	e.Set(s.known.pose, s.known.standing)
	s.reshape(e)
	s.ownPose(e)
}

// ownPose shows the pose that comes from what a mob does.
func (s *Entities) ownPose(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		switch m.Nature.(type) {
		case *Villager, *Camel, *Warden: // who sleep, sit or dig
			m.Nature.show(s, e)
		}
	}
}

// Teleport is Move after asking plugins. It returns nil when they refuse or e is gone. Riders come along, but into another level not through
// portals, where they follow on their own.
func (s *Entities) Teleport(e *entity.Entity, to Place, cause string) *entity.Entity {
	if p, ok := e.Logic.(*Player); ok && alive(e) && s.env.Travel != nil && s.byBody[e.ID] == p {
		if !s.env.Travel(p, to, cause) || !alive(e) {
			return nil
		}
		return e
	}
	if !alive(e) || s.leaves(e) || !s.env.Listener.Teleporting(e, &to, cause) || !alive(e) || to.Level == nil {
		return nil
	}
	if !s.Departs(e) {
		return e
	}
	was := e
	riders := s.bringsAlong(e, to, cause)
	if !alive(e) {
		return nil
	}
	if e = s.Move(e, to); !alive(e) || s.Level(e) != to.Level {
		return nil
	}
	for _, rider := range riders {
		if alive(rider) && rider.Vehicle == 0 {
			if came := s.Teleport(rider, s.Along(rider, was, e), cause); alive(came) {
				s.Board(came, e)
			}
		}
	}
	if x, ok := e.Logic.(interface{ Travels() }); ok && !to.Nudge {
		x.Travels()
	}
	return e
}

// bringsAlong tells of those who ride on something that goes to another place. When that is in another level it returns them, and they have got off.
func (s *Entities) bringsAlong(e *entity.Entity, to Place, cause string) (off []*entity.Entity) {
	if s.Level(e) == to.Level {
		there := *e
		there.Body.Pos, there.Body.Rot = to.Pos, to.Rot
		for _, x := range s.Party(e) {
			at := s.along(x.Entity, e, &there, to.Level)
			s.env.Listener.Teleporting(x.Entity, &at, cause) // it stays on its seat whatever they say
		}
		return nil
	}
	if cause == ThroughNether || cause == ThroughEnd || cause == ThroughGateway {
		return nil
	}
	for _, id := range e.Riders {
		if rider := s.roomOf(e).ents.ByID(id); rider != nil && rider.Vehicle == e.ID {
			s.Dismount(rider)
			off = append(off, rider)
		}
	}
	return off
}

// Along is the place beside on for somebody who was beside was, or sat there, before that became on.
func (s *Entities) Along(e, was, on *entity.Entity) Place { return s.along(e, was, on, s.Level(on)) }

func (s *Entities) along(e, was, on *entity.Entity, l *tick.Level) Place {
	a, b, c := &e.Body, &was.Body, &on.Body
	return Place{Level: l, Pos: plus(c.Pos, a.Pos.Minus(b.Pos)), Rot: turned(geom.Rot{Yaw: c.Rot.Yaw + a.Rot.Yaw - b.Rot.Yaw, Pitch: c.Rot.Pitch + a.Rot.Pitch - b.Rot.Pitch})}
}

// setsDown puts a player beside what it got off or out of. Listeners may choose another place in the same level, whatever level they name.
// When they object it goes back to where it was, also if they have teleported it meanwhile.
func (s *Entities) setsDown(p *Player, at geom.Vec3, rot geom.Rot, cause string) {
	e, here, was, slept := p.Entity, s.Level(p.Entity), p.Body, p.sleeps
	to := Place{Level: here, Pos: at, Rot: rot}
	goal := to
	lets := s.env.Listener.Teleporting(e, &to, cause)
	if !alive(e) || s.Level(e) != here || e.Vehicle != 0 || p.sleeps && !slept {
		return
	}
	if !lets {
		to.Pos, to.Rot = was.Pos, was.Rot
	}
	edit(e, func(b *entity.Body) { b.Pos, b.Vel, b.Rot = bounded(to.Pos), geom.Vec3{}, turned(to.Rot) })
	s.roomOf(e).ents.Moved(e)
	p.put, p.eyesFree = true, lets && to == goal && cause == OffVehicle
}

const quickest = 50 // blocks per tick in one direction

// limited returns a speed that can be simulated, or none and false for what is no number.
func limited(v geom.Vec3) (geom.Vec3, bool) {
	keep := func(v float64) float64 { return min(max(v, -quickest), quickest) }
	if math.IsNaN(v.X) || math.IsNaN(v.Y) || math.IsNaN(v.Z) {
		return geom.Vec3{}, false
	}
	return geom.Vec3{X: keep(v.X), Y: keep(v.Y), Z: keep(v.Z)}, true
}

// VelocityOf is what a plugin reads. Keep the small downward speed of a
// standing player separate from the speed of a push which game logic uses.
func VelocityOf(e *entity.Entity) geom.Vec3 {
	v := e.Body.Vel
	if p, ok := e.Logic.(*Player); ok && v == (geom.Vec3{}) {
		v.Y = p.restY
	}
	return v
}

// SpeedOf is VelocityOf with the fall or the flight of a player whose client moves it.
func (s *Entities) SpeedOf(e *entity.Entity) geom.Vec3 {
	if isPlayer(e) && !e.Body.OnGround {
		return s.paceOf(e)
	}
	return VelocityOf(e)
}

// OfferVelocity applies a plugin's change at once. The last change before
// the player's turn is the one to ask listeners about and send to the client.
func (s *Entities) OfferVelocity(e *entity.Entity, v geom.Vec3) {
	p, player := e.Logic.(*Player)
	if !player {
		s.SetVelocity(e, v)
		return
	}
	if v, ok := limited(v); ok {
		p.coasting, p.restY, p.sway.vel = true, 0, v
		edit(e, func(b *entity.Body) { b.Vel = v })
		s.owe(p)
	}
}

// KeepFall lets a being go on with its fall wherever it is moved until end is called. Otherwise Move forgets how deep it was. Plugins may still
// change that while they hear of the way.
func KeepFall(e *entity.Entity) (end func()) {
	l := LivingOf(e)
	if l == nil {
		return func() {}
	}
	kept := l.keepsFall
	l.keepsFall = true
	return func() { l.keepsFall = kept }
}

// Brake is what a teleport by plugins does besides changing the place: it takes the speed of an entity away, except for the directions that it
// keeps. Nobody is asked or told.
func (s *Entities) Brake(e *entity.Entity, x, y, z bool) {
	v := e.Body.Vel
	if !x {
		v.X = 0
	}
	if !y {
		v.Y = 0
	}
	if !z {
		v.Z = 0
	}
	edit(e, func(b *entity.Body) { b.Vel = v })
	if p, ok := e.Logic.(*Player); ok {
		if p.sway.vel = v; !y {
			p.restY = 0
		}
	}
}

// owe lets the client of a player hear of its speed in its next turn.
func (s *Entities) owe(p *Player) { p.velocityDue, p.late = true, p.late || s.amid }

// sendVelocity tells the client of a player its speed. Up to 26.3 whoever was pushed during a tick has taken a step before that. Since then a
// vehicle has carried its riders on, who stay in their seats.
func (p *Player) sendVelocity(s *Entities) {
	v, old := s.paceOf(p.Entity), s.data.Version.Data <= version263
	switch {
	case p.Vehicle != 0 && !old:
		v = geom.Vec3{}
	case p.Body.Vel != (geom.Vec3{}):
		if !p.coasting { // explosions change nothing else
			p.sway.vel = p.Body.Vel
		}
		if p.late && old {
			v = s.slowed(p, v)
		}
	}
	s.tellSpeed(p, v, v)
}

// tellSpeed asks listeners first, who hear of the speed shown. When they refuse they are asked again in the next turn, as on Paper.
func (s *Entities) tellSpeed(p *Player, v, shown geom.Vec3) bool {
	r := s.roomOf(p.Entity)
	p.velocityDue = false
	now, ok := s.env.Listener.Hurling(p, shown)
	if !s.in(r, p.Entity) {
		return false
	}
	if !ok {
		if !p.velocityDue && p.Body.Vel != (geom.Vec3{}) {
			p.coasting = true
			edit(p.Entity, func(b *entity.Body) { b.Vel = v })
		}
		p.velocityDue, p.late = true, false
		return false
	}
	if now, ok = limited(now); !ok {
		return false
	}
	if now != shown {
		v = now
		p.coasting, p.restY, p.sway.vel = true, 0, v
		edit(p.Entity, func(b *entity.Body) { b.Vel = v })
	} else if p.velocityDue { // a listener has set another one and left the question alone
		v = s.paceOf(p.Entity)
	}
	p.velocityDue, p.late = false, false
	p.send(&out.EntityVelocity{ID: int32(p.ID), Vel: v})
	return true
}

// SetVelocity replaces the speed of an entity. The client of a player moves its body, so a player keeps it only until its client was told.
func (s *Entities) SetVelocity(e *entity.Entity, v geom.Vec3) {
	v, ok := limited(v)
	if !ok || isShulker(e) { // which holds on
		return
	}
	edit(e, func(b *entity.Body) { b.Vel = v })
	if p, ok := e.Logic.(*Player); ok {
		p.restY, p.coasting, p.sway.vel = 0, false, v
		s.owe(p)
	}
}

// Fling adds to the speed of somebody whom another being pushes, if nobody objects.
func (s *Entities) Fling(e, by *entity.Entity, why Shove, strength float64, push geom.Vec3) {
	if s.Rooted(e) {
		return
	}
	l := s.Level(e)
	if push, ok := s.env.Listener.Shoving(e, by, why, strength, push); ok && alive(e) && s.Level(e) == l {
		s.SetVelocity(e, plus(e.Body.Vel, push))
	}
}

// Look turns an entity.
func (s *Entities) Look(e *entity.Entity, r geom.Rot) {
	s.shifts(e)
	r = turned(r)
	edit(e, func(b *entity.Body) { b.Rot, b.HeadYaw = r, r.Yaw })
	faces(e)
}

// TurnBody turns a mob below its head, which follows in its own time, and everybody else as a whole.
func (s *Entities) TurnBody(e *entity.Entity, yaw float32) {
	head := e.Body.HeadYaw
	if s.Look(e, geom.Rot{Yaw: yaw, Pitch: e.Body.Rot.Pitch}); bodyOf(e) != nil {
		edit(e, func(b *entity.Body) { b.HeadYaw = head })
	}
}

// Walk takes over where a client says its player is now. The caller has checked that it may be there. It returns false
// when the player is dead, gone or in another place afterwards.
func (s *Entities) Walk(p *Player, to geom.Vec3, ground bool) bool {
	e, r := p.Entity, s.roomOf(p.Entity)
	if !alive(e) || p.Dead() || p.sleeps {
		return false
	}
	to = bounded(to)
	from := e.Body.Pos
	d := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	stays := func(at geom.Vec3) bool { return s.in(r, e) && !p.Dead() && e.Body.Pos == at } // every step may ask a listener
	if e.Body.OnGround && !ground && d.Y > 0 {
		if p.jump(s); !stays(from) {
			return false
		}
	}
	edit(e, func(b *entity.Body) { b.Pos, b.OnGround = to, ground })
	p.sway.aloft = false
	r.ents.Moved(e)
	p.went = plus(p.went, d)
	p.strides(d)
	if p.tread(s, d); !stays(to) {
		return false
	}
	if ground && d.Y < 0 && !p.Abilities.Flying {
		s.springs(r, e, p.Fallen-d.Y)
	}
	if s.fall(r, e, &p.Living, d); s.in(r, e) && !p.Dead() {
		s.crash(r, p, d)
	}
	return stays(to)
}

// Stroll is Look and Walk for a player on level ground whose way has no other effects. It reports false, and has changed nothing, for
// all others. Several goroutines may call it, each for its own players, and Strolled has to follow when a player crosses into another chunk.
func (s *Entities) Stroll(p *Player, to geom.Vec3, rot geom.Rot) (ok, crosses bool) {
	e, l, from := p.Entity, &p.Living, &p.Body
	if !alive(e) || l.Dead() || p.sleeps || e.Vehicle != 0 || !from.OnGround || to.Y != from.Pos.Y || to != bounded(to) || l.Fallen != 0 ||
		l.fluids != (entity.Immersion{}) || p.cushion != nil || s.fades(p) || p.Flag(s.known.flags, flagGliding) {
		return false, false
	}
	d := geom.Vec3{X: to.X - from.Pos.X, Z: to.Z - from.Pos.Z}
	cost, why := p.effort(s, d)
	if why != "" && s.env.Listener.Tires() {
		return false, false
	}
	if rot != from.Rot {
		s.Look(e, rot)
	}
	edit(e, func(b *entity.Body) { b.Pos, b.OnGround = to, true })
	p.sway.aloft = false
	p.went = plus(p.went, d)
	p.strides(d)
	p.exhaust(cost)
	p.flew = d
	return true, !s.roomOf(e).ents.Shifted(e)
}

func (s *Entities) Strolled(p *Player) { s.roomOf(p.Entity).ents.Moved(p.Entity) }

func (p *Player) jump(s *Entities) {
	h := s.hunger(p)
	if p.Flag(s.known.flags, flagSprinting) {
		s.Tire(p, h.SprintJump, SprintJumps)
	} else {
		s.Tire(p, h.Jump, Jumping)
	}
}

// tread is the effort of a way.
func (p *Player) tread(s *Entities, d geom.Vec3) {
	if p.Vehicle == 0 {
		if cost, why := p.effort(s, d); why != "" {
			s.Tire(p, cost, why)
		}
	}
}

// effort returns why a way makes a player tired, "" when it does not.
func (p *Player) effort(s *Entities, d geom.Vec3) (exhaustion float32, why Effort) {
	flat := math.Hypot(d.X, d.Z)
	h := s.hunger(p)
	cost, way := float32(0), flat
	switch {
	case p.Flag(s.known.flags, flagSwimming):
		cost, way, why = h.Swim, math.Sqrt(flat*flat+d.Y*d.Y), Swims
	case p.fluids.EyesWet:
		cost, way, why = h.Swim, math.Sqrt(flat*flat+d.Y*d.Y), Dives
	case p.fluids.Water > 0:
		cost, why = h.Swim, Wades
	case p.Body.OnGround && p.Flag(s.known.flags, flagSprinting):
		cost, why = h.Sprint, Sprinting
	case p.Body.OnGround && p.Flag(s.known.flags, flagSneaking):
		cost, why = h.Walk, Crouching
	case p.Body.OnGround:
		cost, why = h.Walk, Walking
	}
	cm := math.Round(way * 100)
	if cm <= 0 {
		return 0, ""
	}
	return cost * float32(cm) * 0.01, why
}
