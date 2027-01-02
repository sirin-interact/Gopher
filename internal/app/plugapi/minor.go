package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Wants takes the subscription snapshot that workers use for this tick. Each bit covers just the work its event needs.
func (b beings) Wants() (f entities.Frequent) {
	for _, x := range [...]struct {
		kind event.Kind
		bit  entities.Frequent
	}{
		{event.KindEntityMove, entities.Moves},
		{event.KindEntityAirChange, entities.Breaths},
		{event.KindVehicleBlockCollision, entities.BlockBumps},
		{event.KindVehicleEntityCollision, entities.EntityBumps},
		{event.KindVehicleTick, entities.Drives},
		{event.KindMobHops, entities.Hops},
		{event.KindMobPath, entities.Ways},
		{event.KindSlimeHops, entities.Bounces},
		{event.KindEndermanDares, entities.Stares},
		{event.KindClash, entities.Clashes},
		{event.KindLands, entities.Landings},
		{event.KindEffectWorks, entities.Pangs},
		{event.KindEntityTarget, entities.Lures},
		{event.KindPlayerLures, entities.Arrivals},
	} {
		if b.bus.Wants(x.kind) {
			f |= x.bit
		}
	}
	return f
}

func (b beings) joining(e *entity.Entity) bool {
	_, player := e.Logic.(*entities.Player)
	return player && b.peers.find(int32(e.ID)) == nil
}

// Entered leaves out players who join, because plugins do not know them yet. Joined tells of them.
func (b beings) Entered(e *entity.Entity, l *tick.Level) {
	if !b.bus.Wants(event.KindEntityEnters) || !b.open(l) || b.joining(e) {
		return
	}
	b.entering(e, l)
}

// Crossed tells the plugins that it is the same entity before they can meet it under its new number.
func (b beings) Crossed(from, _ *entity.Entity) { b.goodbye(from) }

func (a *API) entering(e *entity.Entity, l *tick.Level) {
	a.bus.Fire(&event.EntityEnters{Info: a.infoOf(e), W: int32(l.Index)})
}

func (b beings) Going(e *entity.Entity, l *tick.Level, why entities.Exit) {
	if e.Seen && why != "" {
		b.farewells.note(int32(e.ID), why)
	}
	if !b.bus.Wants(event.KindEntityLeaves) || b.joining(e) {
		return
	}
	b.bus.Fire(&event.EntityLeaves{ID: idOf(e), W: int32(l.Index), Why: string(why)})
}

func (b beings) Shedding(e, dropped *entity.Entity) bool {
	if !b.bus.Wants(event.KindEntitySheds) {
		return true
	}
	return b.introducing(dropped, func() bool {
		x := event.EntitySheds{ID: b.partedOf(e), It: idOf(dropped)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Planning(l *tick.Level, where geom.Vec3, kind registry.ID, why entities.Reason, cage *geom.BlockPos) (ok, stop bool) {
	if !b.bus.Wants(event.KindSpawnPlan) {
		return true, false
	}
	x := event.SpawnPlan{At: at(int32(l.Index), where, geom.Rot{}), Kind_: int32(kind), Reason: string(why), Cage: noBlock}
	if cage != nil {
		x.Cage = *cage
	}
	b.bus.Fire(&x)
	return !x.Cancelled, x.Cancelled && x.Stop
}

func (b beings) Luring(p *entities.Player, reach *int32) bool {
	if !b.bus.Wants(event.KindPlayerLures) || b.peers.find(int32(p.ID)) == nil {
		return true
	}
	x := event.PlayerLures{P: int32(p.ID), Reach: *reach}
	b.bus.Fire(&x)
	*reach = x.Reach
	return !x.Cancelled
}

func (b beings) Fusing(orb, into *entity.Entity) bool {
	if !b.bus.Wants(event.KindOrbMerge) {
		return true
	}
	x := event.OrbMerge{ID: idOf(orb), Into: idOf(into)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Posed(e *entity.Entity, pose uint8) {
	if !b.bus.Wants(event.KindPoseChange) || b.joining(e) {
		return
	}
	b.bus.Fire(&event.PoseChange{ID: idOf(e), Pose: pose})
}

func (b beings) Moving(e *entity.Entity, from, to *entities.Place) bool {
	if !b.bus.Wants(event.KindEntityMove) {
		return true
	}
	x := b.steps.Take()
	defer b.steps.Give(x)
	x.ID, x.From, x.To = idOf(e), at(int32(from.Level.Index), from.Pos, from.Rot), at(int32(to.Level.Index), to.Pos, to.Rot)
	was := *x
	b.bus.Fire(x)
	for _, end := range [...]struct {
		was, now Loc
		into     *entities.Place
	}{{was.From, x.From, from}, {was.To, x.To, to}} {
		if end.now == end.was {
			continue
		}
		l, pos, rot, err := b.place(end.now)
		if err == nil {
			_, _, err = b.chunk(end.now.W, blockAt(pos).Chunk())
		}
		if err != nil {
			return false
		}
		end.into.Level, end.into.Pos, end.into.Rot = l, pos, rot
	}
	return !x.Cancelled
}

func (b beings) Breathing(e *entity.Entity, air *int32) bool {
	if !b.bus.Wants(event.KindEntityAirChange) || b.joining(e) {
		return true
	}
	x := b.airChanges.Take()
	defer b.airChanges.Give(x)
	x.ID, x.Now = idOf(e), *air
	b.bus.Fire(x)
	*air = x.Now
	return !x.Cancelled
}

func (b beings) Lodging(e *entity.Entity, was int32, now *int32, anew bool) bool {
	if !b.bus.Wants(event.KindArrowBodyCount) || b.joining(e) {
		return true
	}
	x := b.arrowCounts.Take()
	defer b.arrowCounts.Give(x)
	x.ID, x.Was, x.Now, x.Anew = idOf(e), was, *now, anew
	b.bus.Fire(x)
	*now = x.Now
	return !x.Cancelled
}

func (b beings) Bumping(e *entity.Entity, at geom.BlockPos, speed geom.Vec3) {
	if b.bus.Wants(event.KindVehicleBlockCollision) {
		x := b.bumps.Take()
		defer b.bumps.Give(x)
		x.ID, x.Block, x.V = idOf(e), at, speed
		b.bus.Fire(x)
	}
}

func (b beings) Meeting(e, other *entity.Entity, takes, pushes *bool) {
	if !b.bus.Wants(event.KindVehicleEntityCollision) {
		return
	}
	x := b.meetings.Take()
	defer b.meetings.Give(x)
	x.ID, x.Other, x.Takes, x.Pushes = idOf(e), idOf(other), *takes, *pushes
	b.bus.Fire(x)
	*takes, *pushes = *takes && x.Takes && !x.Cancelled, *pushes && x.Pushes && !x.Cancelled
}

func (b beings) Ticked(e *entity.Entity) {
	if b.bus.Wants(event.KindVehicleTick) {
		x := b.vehicleTicks.Take()
		defer b.vehicleTicks.Give(x)
		x.ID = idOf(e)
		b.bus.Fire(x)
	}
}

// Readying asks when somebody has been in a portal for long enough. The level is nil when nothing is behind it.
func (a *API) Readying(e *entity.Entity, kind uint8, to *tick.Level) (*tick.Level, bool) {
	if !a.bus.Wants(event.KindPortalReady) {
		return to, true
	}
	x := event.PortalReady{ID: idOf(e), Kind_: kind, To: nobody}
	if to != nil {
		x.To = int32(to.Index)
	}
	was := x.To
	a.bus.Fire(&x)
	switch {
	case x.Cancelled:
		return nil, false
	case x.To == was:
		return to, true
	case x.To == nobody:
		return nil, true
	}
	l, err := a.level(x.To)
	return l, err == nil
}

// Exiting asks when something that is no player has come out of a portal. It may go somewhere else, and with another speed.
func (a *API) Exiting(e *entity.Entity, from event.Loc, before geom.Vec3, to *entities.Place) {
	if !a.bus.Wants(event.KindPortalExit) {
		return
	}
	speed := e.Body.Vel
	x := event.PortalExit{ID: idOf(e), From: from, To: a.locOf(e), Before: before, After: speed}
	was := x.To
	a.bus.Fire(&x)
	if x.Cancelled || e.Removed != entity.Alive {
		return
	}
	if x.After != speed {
		a.game.Entities.SetVelocity(e, x.After)
	}
	if x.To == was {
		return
	}
	if l, pos, rot, err := a.place(x.To); err == nil {
		if _, _, err := a.chunk(x.To.W, blockAt(pos).Chunk()); err == nil {
			*to = entities.Place{Level: l, Pos: pos, Rot: rot}
		}
	}
}

func (b beings) Offering(e *entity.Entity, o *item.Offer, fills bool) bool {
	if !b.bus.Wants(event.KindVillagerOffer) {
		return true
	}
	before := b.game.Entities.WriteOffers([]item.Offer{*o})
	x := event.VillagerOffer{ID: idOf(e), Fills: fills, Offer: before}
	b.bus.Fire(&x)
	if now, ok := x.Offer.(*nbt.Compound); ok && now != before {
		if offers, _ := b.game.Entities.ReadOffers(now); len(offers) == 1 {
			*o = offers[0]
		}
	}
	return !x.Cancelled
}

func (b beings) Hiring(e *entity.Entity, job *registry.ID) bool {
	if !b.bus.Wants(event.KindVillagerJob) {
		return true
	}
	x := event.VillagerJob{ID: idOf(e), Job: string(b.data.Reg[professions].Key(*job))}
	b.bus.Fire(&x)
	if other := b.data.ID(professions, key.Key(x.Job)); other != registry.None {
		*job = other
	}
	return !x.Cancelled
}
