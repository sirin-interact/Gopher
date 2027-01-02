package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Minor is the part of a Listener for what happens in the course of a life. False forbids what is about to happen here, too.
type Minor interface {
	// Wants returns the frequent events to report. It is asked once per tick.
	Wants() Frequent
	// Entered tells that an entity is in a level now, and Going that it is about to leave it.
	Entered(e *entity.Entity, l *tick.Level)
	// Crossed comes before Entered when an entity goes on as another one in the level that it has come to.
	Crossed(from, to *entity.Entity)
	Going(e *entity.Entity, l *tick.Level, why Exit)
	// Shedding is asked before an entity leaves an item that is no part of its death.
	Shedding(e, dropped *entity.Entity) bool
	// Planning is asked before a being is made that would appear by itself. cage is the spawner it comes from, or nil. stop keeps
	// others of its group from appearing, too.
	Planning(l *tick.Level, at geom.Vec3, kind registry.ID, why Reason, cage *geom.BlockPos) (ok, stop bool)
	// Luring is asked in every tick in which beings may appear by themselves around a player, when Wants has Arrivals. It may change how
	// many chunks around the player count. False lets nothing appear because of this player, who still keeps beings away from close by.
	Luring(p *Player, reach *int32) bool
	// Fusing is asked before an orb becomes a part of another one.
	Fusing(orb, into *entity.Entity) bool
	Posed(e *entity.Entity, pose uint8)

	// Moving is asked about the steps of beings that are no players, when Wants has Moves. It may change both places.
	Moving(e *entity.Entity, from, to *Place) bool
	// Breathing is asked before a being has another amount of air, when Wants has Breaths.
	Breathing(e *entity.Entity, air *int32) bool
	// Lodging is asked before another number of arrows sticks in a body. anew says that a new life begins.
	Lodging(e *entity.Entity, was int32, now *int32, anew bool) bool
	// Bumping tells of a block that stops a vehicle when Wants has BlockBumps.
	Bumping(e *entity.Entity, at geom.BlockPos, speed geom.Vec3)
	// Meeting asks about an entity that a vehicle touches when Wants has EntityBumps.
	// takes says whether it takes that along, pushes whether that pushes it.
	Meeting(e, other *entity.Entity, takes, pushes *bool)
	// Offering is asked before a villager gets an offer, or fills up one that has been used. It may change the offer.
	Offering(e *entity.Entity, o *item.Offer, fills bool) bool
	// Hiring is asked before a villager takes up a profession. It may choose another one.
	Hiring(e *entity.Entity, job *registry.ID) bool
	// Ticked tells of every vehicle in every tick, when Wants has Drives.
	Ticked(e *entity.Entity)
}

// Frequent is a set of events that are too frequent to report them to nobody.
type Frequent uint16

const (
	Moves Frequent = 1 << iota
	Breaths
	BlockBumps
	EntityBumps
	Drives
	Hops
	Ways
	Bounces
	Stares
	Clashes
	Landings
	Pangs
	Lures
	Arrivals

	Bumps = BlockBumps | EntityBumps
)

// Exit says why an entity leaves a level, in the words of the plugin API. It is empty when it only goes to another one.
type Exit string

const (
	Died        Exit = "DEATH"
	Despawned   Exit = "DESPAWN"
	Exploded    Exit = "EXPLODE"
	HitTarget   Exit = "HIT"
	Merged      Exit = "MERGE"
	LostInVoid  Exit = "OUT_OF_WORLD"
	Taken       Exit = "PICKUP"
	LeftBehind  Exit = "PLAYER_QUIT"
	Erased      Exit = "PLUGIN"
	Transformed Exit = "TRANSFORMATION"
	PutAway     Exit = "UNLOAD"
	Dropped     Exit = "DISCARD"
	AsItem      Exit = "DROP"
	GoneInside  Exit = "ENTER_BLOCK"
)

// exits are those that travel in intents.
var exits = [...]Exit{"", Dropped, Despawned, LostInVoid, Merged}

const removalBits = 8

func removeLater(id entity.ID, why Exit) tick.Intent {
	return tick.Intent{Kind: tick.RemoveEntity, Entity: id, State: registry.State(entity.Discarded) | registry.State(slices.Index(exits[:], why))<<removalBits}
}

func usualExit(why entity.Removal) Exit {
	switch why {
	case entity.Killed:
		return Died
	case entity.Unloaded:
		return PutAway
	case entity.Quit:
		return LeftBehind
	case entity.ChangedWorld:
		return ""
	}
	return Dropped
}

// tellExit reports whether an entity is still there after others have heard that it goes.
func (s *Entities) tellExit(e *entity.Entity, l *tick.Level, why entity.Removal, as Exit) bool {
	if s.departs(e) != nil {
		return true
	}
	n := len(s.going)
	s.going = append(s.going, departure{e.ID, why})
	s.env.Listener.Going(e, l, as)
	if alive(e) && why != entity.Unloaded {
		s.Free(e)
	}
	if why == entity.Killed || why == entity.Discarded {
		if r := s.roomOf(e); alive(e) && r != nil && r.leadOf(e) != nil && !r.leadOf(e).taken {
			s.leavesLead(r, r.leadOf(e))
		}
	}
	s.going = s.going[:n]
	return alive(e)
}

// Erase takes an entity that is no player out of the world, and says why.
func (s *Entities) Erase(e *entity.Entity, why Exit) {
	if alive(e) && !isPlayer(e) {
		s.exitAs(e, entity.Discarded, why)
	}
}

// shed lets an entity leave an item that is no part of its death.
func (s *Entities) shed(e *entity.Entity, l *tick.Level, at, speed geom.Vec3, st item.Stack) {
	s.shedAfter(e, l, at, speed, st, pickedAfter)
}

// shedAfter is shed for an item that nobody can pick up for some ticks.
func (s *Entities) shedAfter(e *entity.Entity, l *tick.Level, at, speed geom.Vec3, st item.Stack, delay int32) {
	if st.Count <= 0 {
		return
	}
	x := s.newItem(at, speed, st, delay)
	x.Dim = l.Dim.Key
	if s.env.Listener.Shedding(e, x) && alive(x) {
		s.release(x, l, x.Logic.(*Item).Stack)
	}
}

// askMove asks whether a being may go where it is about to go.
func (s *Entities) askMove(l *tick.Level, e *entity.Entity) {
	was := e.Body
	x := s.moves.Take()
	defer s.moves.Give(x)
	x.from = Place{Level: l, Pos: was.Pos, Rot: was.Rot}
	x.to = Place{Level: l, Pos: e.Next.Pos, Rot: e.Next.Rot}
	goal := x.to
	ok := s.env.Listener.Moving(e, &x.from, &x.to)
	switch to := x.to; {
	case !alive(e) || s.Level(e) != l:
	case e.Body.Pos != was.Pos: // it was sent elsewhere meanwhile
		e.Next = e.Body
	case !ok:
		e.Next.Pos, e.Next.Rot = x.from.Pos, x.from.Rot
	case to.Level != l:
		e.Next = e.Body
		s.Move(e, to)
	case to != goal:
		e.Next.Pos, e.Next.Rot = to.Pos, to.Rot
	}
}

// setAir changes how much air a being has left.
func (s *Entities) setAir(e *entity.Entity, l *Living, air int32) {
	if air != l.Air && s.hears&Breaths != 0 {
		to := s.breaths.Take()
		defer s.breaths.Give(to)
		*to = air
		if !s.env.Listener.Breathing(e, to) {
			return
		}
		air = *to
	}
	l.Air = air
}

const fallAtOnce = 30

// falling returns the count before an arrow or stinger falls, or zero.
// With none left the clock stops. A count of thirty or more can leave
// a negative delay, which is observable until it starts again.
func falling(e *entity.Entity, slot entity.Slot, left *int32) int32 {
	if int(slot) >= len(e.Meta) {
		return 0
	}
	n, _ := e.Meta[slot].(int32)
	if n <= 0 {
		return 0
	}
	if *left <= 0 {
		*left = perSecond * (fallAtOnce - n)
	}
	(*left)--
	if *left <= 0 {
		return n
	}
	return 0
}

// lodge changes how many arrows stick in a body.
func (s *Entities) lodge(e *entity.Entity, to int32, anew bool) {
	was, _ := e.Meta[s.known.arrows].(int32)
	if to == was {
		return
	}
	if n := to; s.env.Listener.Lodging(e, was, &n, anew) && alive(e) {
		e.SetInt(s.known.arrows, max(n, 0))
	}
}

// bumps remembers what a vehicle runs into during a move, for those who want to know.
type bumps struct {
	wall  geom.BlockPos
	hit   bool
	speed geom.Vec3
}

// hits reports whether a block has stopped a move, and notes which one.
func (h *Hull) hits(w *worker, b *entity.Body, speed geom.Vec3, c *entity.Contact) bool {
	if !c.X && !c.Z || w.s.hears&BlockBumps == 0 {
		return (c.X || c.Z) && !c.Being
	}
	at := blockAt(b.Pos)
	switch {
	case c.X && speed.X > 0:
		at.X++
	case c.X:
		at.X--
	case speed.Z > 0:
		at.Z++
	default:
		at.Z--
	}
	h.bumps = bumps{wall: at, hit: true, speed: speed} // also when a being is in front of it
	w.bumped = true
	return !c.Being
}

// tellBumps reports what stopped a vehicle in its last move.
func (s *Entities) tellBumps(l *tick.Level, e *entity.Entity, h *Hull) {
	x := h.bumps
	h.bumps.hit = false
	if x.hit && s.hears&BlockBumps != 0 {
		if state, ok := l.Blocks.Get(x.wall); ok && s.data.States[state].Flags&registry.Air == 0 {
			s.env.Listener.Bumping(e, x.wall, x.speed)
		}
	}
	c, ok := e.Logic.(*Cart)
	if !ok || c.glide == nil || s.hears&EntityBumps == 0 {
		return
	}
	met := slices.Clone(c.met)
	c.met = c.met[:0]
	for _, id := range met {
		o := l.Ents.ByID(id)
		if !alive(e) || !alive(o) {
			continue
		}
		m := bodyOf(o)
		mounts := m != nil && c.canTake && o.Vehicle == 0 && len(o.Riders) == 0 && o.Body.Size.Width < e.Body.Size.Width && s.seats(e, o, m)
		if !mounts && !slices.Contains(c.nudge, id) && !slices.Contains(c.felt, id) {
			continue // it was only near enough to get in, and somebody else did
		}
		takes, pushes := mounts, !mounts
		s.env.Listener.Meeting(e, o, &takes, &pushes)
		switch {
		case !alive(e) || !alive(o):
		case mounts && takes:
			c.canTake = !s.Mount(o, e)
		case !pushes || !s.clash(e, o):
		default:
			c.meets(e, o)
		}
	}
}

func (Quiet) Wants() Frequent                                  { return 0 }
func (Quiet) Entered(*entity.Entity, *tick.Level)              {}
func (Quiet) Crossed(_, _ *entity.Entity)                      {}
func (Quiet) Going(*entity.Entity, *tick.Level, Exit)          {}
func (Quiet) Shedding(_, _ *entity.Entity) bool                { return true }
func (Quiet) Luring(*Player, *int32) bool                      { return true }
func (Quiet) Fusing(_, _ *entity.Entity) bool                  { return true }
func (Quiet) Posed(*entity.Entity, uint8)                      {}
func (Quiet) Moving(_ *entity.Entity, _, _ *Place) bool        { return true }
func (Quiet) Breathing(*entity.Entity, *int32) bool            { return true }
func (Quiet) Lodging(*entity.Entity, int32, *int32, bool) bool { return true }
func (Quiet) Bumping(*entity.Entity, geom.BlockPos, geom.Vec3) {}
func (Quiet) Meeting(_, _ *entity.Entity, _, _ *bool)          {}
func (Quiet) Ticked(*entity.Entity)                            {}
func (Quiet) Offering(*entity.Entity, *item.Offer, bool) bool  { return true }
func (Quiet) Hiring(*entity.Entity, *registry.ID) bool         { return true }
func (Quiet) Planning(*tick.Level, geom.Vec3, registry.ID, Reason, *geom.BlockPos) (ok, stop bool) {
	return true, false
}
