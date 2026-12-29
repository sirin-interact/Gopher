package plugapi

import (
	"context"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// idOfPlayer returns nobody for nil.
func idOfPlayer(p *entities.Player) int32 {
	if p == nil {
		return nobody
	}
	return idOf(p.Entity)
}

// Taking shows plugins an item for the arrow, which is never in the world.
func (b beings) Taking(p *entities.Player, arrow *entity.Entity, st item.Stack, left int32) (item.Stack, bool) {
	if !b.bus.Wants(event.KindEntityPickupItem) {
		return st, true
	}
	e := b.game.Entities.Loose(b.game.Entities.Level(arrow), arrow.Body.Pos, st)
	ok := false
	b.introducing(e, func() bool {
		x := event.EntityPickupItem{ID: idOf(p.Entity), It: idOf(e), Left: left, Arrow: idOf(arrow)}
		b.bus.Fire(&x)
		ok = !x.Cancelled
		return false // it goes in any case
	})
	return e.Logic.(*entities.Item).Stack, ok
}

func (b beings) Bursting(e *entity.Entity, p *entities.Player, victim *entity.Entity, x *entities.Burst) {
	if !b.bus.Wants(event.KindShatter) {
		return
	}
	v := event.Shatter{P: idOfPlayer(p), ID: idOf(e), Hit: idOf(victim), N: x.N, On: x.Shown, Kind_: int32(x.Kind)}
	b.bus.Fire(&v)
	x.N, x.Shown, x.Kind = v.N, v.On, registry.ID(v.Kind_)
}

func (b beings) Shearing(e *entity.Entity, s *entities.Shears) bool {
	if !b.bus.Wants(event.KindEntityShear) {
		return true
	}
	x := event.EntityShear{P: idOfPlayer(s.By), ID: idOf(e), Block: s.At, Tool: s.Tool, Hand: handOf(s.Off), Drops: s.Drops}
	b.bus.Fire(&x)
	s.Drops = x.Drops
	return !x.Cancelled
}

func (b beings) Dyeing(e *entity.Entity, p *entities.Player, color *uint8) bool {
	if !b.bus.Wants(event.KindAnimal) {
		return true
	}
	x := event.Animal{What: uint8(HusbandryDye), ID: idOf(e), By: idOfPlayer(p), Mother: nobody, Father: nobody, N: int32(*color)}
	b.bus.Fire(&x)
	*color = uint8(x.N)
	return !x.Cancelled
}

func (b beings) Regrowing(e *entity.Entity) bool {
	if !b.bus.Wants(event.KindAnimal) {
		return true
	}
	x := event.Animal{What: uint8(HusbandryRegrow), ID: idOf(e), By: nobody, Mother: nobody, Father: nobody}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Courting(e *entity.Entity, p *entities.Player, ticks *int32) bool {
	if !b.bus.Wants(event.KindAnimal) {
		return true
	}
	x := event.Animal{What: uint8(HusbandryLove), ID: idOf(e), By: idOfPlayer(p), Mother: nobody, Father: nobody, N: *ticks}
	b.bus.Fire(&x)
	*ticks = x.N
	return !x.Cancelled
}

func (b beings) Breeding(child, mother, father, by *entity.Entity, meal item.Stack, points *int32) bool {
	if !b.bus.Wants(event.KindAnimal) {
		return true
	}
	return b.introducing(child, func() bool {
		x := event.Animal{What: uint8(HusbandryBreed), ID: idOf(child), By: idOf(by), Mother: idOf(mother), Father: idOf(father), It: meal, N: *points}
		b.bus.Fire(&x)
		*points = x.N
		return !x.Cancelled
	})
}

func (b beings) Dividing(e *entity.Entity, count *int32) bool {
	if !b.bus.Wants(event.KindEntityTransform) {
		return true
	}
	x := event.EntityTransform{ID: idOf(e), N: *count}
	b.bus.Fire(&x)
	*count = x.N
	return !x.Cancelled
}

func (b beings) Transforming(e *entity.Entity, into []*entity.Entity, why string) bool {
	if !b.bus.Wants(event.KindEntityTransform) {
		return true
	}
	x := event.EntityTransform{ID: idOf(e), Reason: why, N: int32(len(into))}
	b.arriving = append(b.arriving, into...)
	for _, o := range into {
		x.Into = append(x.Into, idOf(o))
	}
	b.bus.Fire(&x)
	b.arriving = slices.DeleteFunc(b.arriving, func(o *entity.Entity) bool { return slices.Contains(into, o) })
	if x.Cancelled {
		for _, o := range into {
			b.abort(o)
		}
	}
	return !x.Cancelled
}

func (b beings) Wrecking(e, by *entity.Entity) bool {
	if !b.bus.Wants(event.KindVehicleDestroy) {
		return true
	}
	x := event.VehicleDestroy{ID: idOf(e), By: idOf(by)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Setting(p *entities.Player, e *entity.Entity, at geom.BlockPos, side geom.Face, off bool) bool {
	if !b.bus.Wants(event.KindEntityPlace) {
		return true
	}
	return b.introducing(e, func() bool {
		x := event.EntityPlace{P: idOf(p.Entity), ID: idOf(e), Block: at, Face: uint8(side), Hand: handOf(off)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Wearing(p *entities.Player, st item.Stack, gear uint8, usual, points int32) int32 {
	if !b.bus.Wants(event.KindItemWear) {
		return points
	}
	x := event.ItemWear{P: idOf(p.Entity), It: st, Slot: gear, Orb: nobody, Usual: usual, Points: points}
	b.bus.Fire(&x)
	if x.Cancelled {
		return 0
	}
	return x.Points
}

func (b beings) Mending(p *entities.Player, orb *entity.Entity, st item.Stack, gear uint8, uses int32, points *int32) bool {
	if !b.bus.Wants(event.KindItemWear) {
		return true
	}
	x := event.ItemWear{P: idOf(p.Entity), It: st, Slot: gear, Orb: idOf(orb), Usual: uses, Points: *points}
	b.bus.Fire(&x)
	*points = x.Points
	return !x.Cancelled
}

func (b beings) Gathering(p *entities.Player, orb *entity.Entity) bool {
	if !b.bus.Wants(event.KindPlayerExperience) {
		return true
	}
	x := event.PlayerExperience{P: idOf(p.Entity), What: uint8(LearningOrb), Orb: idOf(orb)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Learning(p *entities.Player, orb *entity.Entity, points int32) int32 {
	if !b.bus.Wants(event.KindPlayerExperience) {
		return points
	}
	x := event.PlayerExperience{P: idOf(p.Entity), What: uint8(LearningPoints), Orb: idOf(orb), N: points}
	b.bus.Fire(&x)
	return x.N
}

func (b beings) Levelled(p *entities.Player, was int32) {
	if b.bus.Wants(event.KindPlayerExperience) {
		b.bus.Fire(&event.PlayerExperience{P: idOf(p.Entity), What: uint8(LearningLevel), Orb: nobody, Was: was, N: p.XP.Level})
	}
}

func stateOf(x entities.Effect) *EffectState {
	if x.Ticks == 0 {
		return nil
	}
	return &EffectState{Type: int32(x.ID), Ticks: x.Ticks, Amp: x.Level, Flags: x.Flags}
}

func (b beings) Afflicting(e *entity.Entity, was, now entities.Effect, x entities.Affliction, replace bool) (bool, bool) {
	if !b.bus.Wants(event.KindEntityEffect) {
		return replace, true
	}
	how := EffectedChanged
	switch {
	case x.Clear:
		how = EffectedCleared
	case now.Ticks == 0:
		how = EffectedRemoved
		if was.Ticks == 0 {
			was.Ticks = 1 // it ends right now
		}
	case was.Ticks == 0:
		how = EffectedAdded
	}
	v := event.EntityEffect{ID: idOf(e), Was: stateOf(was), Now: stateOf(now), How: uint8(how), Cause: string(x.Why), By: idOf(x.By), Replace: replace}
	b.bus.Fire(&v)
	return v.Replace, !v.Cancelled
}

func (b beings) Lingering(potion, cloud, victim *entity.Entity) bool {
	if !b.bus.Wants(event.KindCloud) {
		return true
	}
	return b.introducing(cloud, func() bool {
		x := event.Cloud{ID: idOf(cloud), Potion: idOf(potion), Hit: idOf(victim)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Clouding(cloud *entity.Entity, near []*entity.Entity) []*entity.Entity {
	if !b.bus.Wants(event.KindCloud) {
		return near
	}
	l := b.game.Entities.Level(cloud)
	x := event.Cloud{ID: idOf(cloud), Potion: nobody, Hit: nobody, Near: make([]int32, len(near))}
	for i, e := range near {
		x.Near[i] = idOf(e)
	}
	b.bus.Fire(&x)
	if x.Cancelled || l == nil {
		return nil
	}
	left := make([]*entity.Entity, 0, len(x.Near))
	for _, id := range x.Near {
		if e := l.Ents.ByID(entity.ID(id)); e != nil && entities.LivingOf(e) != nil {
			left = append(left, e)
		}
	}
	return left
}

func (b beings) Merging(e, into *entity.Entity) bool { return b.fated(e, into) }
func (b beings) Vanishing(e *entity.Entity) bool     { return b.fated(e, nil) }

func (b beings) fated(e, into *entity.Entity) bool {
	if !b.bus.Wants(event.KindItemFate) {
		return true
	}
	x := event.ItemFate{ID: idOf(e), Into: idOf(into)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Swimming(e *entity.Entity, on bool) bool { return b.posing(e, true, on) }

func (b beings) posing(e *entity.Entity, swims, on bool) bool {
	if !b.bus.Wants(event.KindEntityPose) {
		return true
	}
	x := event.EntityPose{ID: idOf(e), Swims: swims, On: on}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Rising(p *entities.Player, bed geom.BlockPos) bool {
	if !b.bus.Wants(event.KindPlayerBedLeave) {
		return true
	}
	x := event.PlayerBedLeave{P: idOf(p.Entity), Bed: bed}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Shoving(e, by *entity.Entity, why entities.Shove, strength float64, push geom.Vec3) (geom.Vec3, bool) {
	if !b.bus.Wants(event.KindEntityPush) {
		return push, true
	}
	x := event.EntityPush{ID: idOf(e), By: idOf(by), Cause: string(why), Strength: strength, Push: push}
	b.bus.Fire(&x)
	return x.Push, !x.Cancelled
}

func (b beings) Hurling(p *entities.Player, v geom.Vec3) (geom.Vec3, bool) {
	if !b.bus.Wants(event.KindPlayerVelocity) {
		return v, true
	}
	x := event.PlayerVelocity{P: idOf(p.Entity), V: v}
	b.bus.Fire(&x)
	return x.V, !x.Cancelled
}

func (b beings) Dresses() bool { return b.bus.Wants(event.KindGearChange) }

func (b beings) Dressed(e *entity.Entity, slots []uint8, was, now []item.Stack) {
	b.bus.Fire(&event.GearChange{ID: idOf(e), Slots: slots, Was: was, Now: now})
}

// --- the rest of the game -----------------------------------------------------------------------------------------------

// Swinging asks before others see the arm of a player move.
func (a *API) Swinging(p *entities.Player, off bool) bool {
	if !a.bus.Wants(event.KindPlayerSwing) {
		return true
	}
	x := event.PlayerSwing{P: idOf(p.Entity), Hand: handOf(off)}
	a.bus.Fire(&x)
	return !x.Cancelled
}

// Adjusted tells what a player has changed in the settings of the client. locale is empty when the language is the same.
func (a *API) Adjusted(p *entities.Player, locale string, hand uint8) {
	if a.bus.Wants(event.KindPlayerSettings) {
		a.bus.Fire(&event.PlayerSettings{P: idOf(p.Entity), Locale: locale, Hand: hand})
	}
}

// Unpacked tells what became of a resource pack.
func (a *API) Unpacked(p *entities.Player, m in.ResourcePack) {
	if x := a.peers.find(idOf(p.Entity)); x != nil {
		x.pack = int32(m.Status) + 1
	}
	if a.bus.Wants(event.KindClientState) {
		a.bus.Fire(&event.ClientState{P: idOf(p.Entity), Pack: m.ID, Status: m.Status})
	}
}

// tellChunks reports the chunks that clients have got or had to forget in this tick.
func (a *API) tellChunks() {
	if a.game.Publisher.Watch != a.bus.Wants(event.KindPlayerChunk) {
		a.game.Publisher.Watch = !a.game.Publisher.Watch
	}
	if !a.game.Publisher.Watch {
		return
	}
	for _, p := range slices.Clone(a.game.Sessions.Players()) {
		l := p.Level()
		for _, x := range p.Viewer().News() {
			if p.Gone() || p.Level() != l {
				break
			}
			if l.Blocks.Column(x.Pos) != nil {
				a.bus.Fire(&event.PlayerChunk{P: idOf(p.Body()), W: int32(l.Index), X: x.Pos.X, Z: x.Pos.Z, On: x.On})
			}
		}
	}
}

// Raining asks before the weather of a world changes.
func (a *API) Raining(l *tick.Level, thunder, on bool, cause string) bool {
	if !a.bus.Wants(event.KindWeather) {
		return true
	}
	x := event.Weather{W: int32(l.Index), Thunder: thunder, On: on, Cause: cause}
	a.bus.Fire(&x)
	return !x.Cancelled
}

func (c crowd) Shown(p *session.Player, late bool) {
	if c.bus.Wants(event.KindClientState) {
		c.bus.Fire(&event.ClientState{P: idOf(p.Body()), Loaded: true, Late: late})
	}
}

func (c crowd) Jumping(p *session.Player, to *session.Place) (back session.Place, ok bool) {
	if !c.bus.Wants(event.KindPlayerJump) {
		return session.Place{}, true
	}
	body := p.Body()
	x := event.PlayerJump{P: idOf(body), From: at(int32(p.Level().Index), body.Body.Pos, body.Body.Rot), To: at(int32(to.Level.Index), to.Pos, to.Rot)}
	c.bus.Fire(&x)
	if !x.Cancelled {
		return session.Place{}, true
	}
	if !c.replace(&back, x.From) {
		back = session.Place{Level: p.Level(), Pos: body.Body.Pos, Rot: body.Body.Rot}
	}
	return back, false
}

func (c crowd) Settling(p *session.Player, to *session.Place) {
	if !c.bus.Wants(event.KindPlayerSpawnPlace) {
		return
	}
	x := event.PlayerSpawnPlace{P: c.expect(p).id, At: at(int32(to.Level.Index), to.Pos, to.Rot)}
	before := x.At
	c.bus.Fire(&x)
	if x.At == before {
		return
	}
	c.begin(p.Profile().Name, to, x.At)
}

// begin lets a player join where a plugin wants it.
func (c crowd) begin(name string, to *session.Place, wanted Loc) {
	next := *to
	if !c.replace(&next, wanted) {
		return
	}
	if _, _, err := c.chunk(int32(next.Level.Index), blockAt(next.Pos).Chunk()); err != nil {
		c.log.Warnf("%s cannot join where a plugin wants it: %v", name, err)
		return
	}
	*to = next
}

func (c crowd) Arriving(ctx context.Context, a port.LoginAttempt, set in.Settings, fresh bool, find func() (session.Place, error)) (func(*session.Place), text.Text, error) {
	if !c.bus.Wants(event.KindPlayerConfigured) {
		return nil, text.Text{}, nil
	}
	place, err := find()
	if err != nil || place.Level == nil {
		return nil, text.Text{}, err
	}
	x := event.PlayerConfigured{Profile: profileOf(a.Profile), Address: a.Remote.String(), Host: a.Host, Transferred: a.Transferred, Fresh: fresh,
		Locale: set.Locale, Left: set.LeftHanded, View: int32(set.ViewDistance),
		At: at(int32(place.Level.Index), place.Pos, place.Rot)}
	before := x.At
	if err := c.bus.FireAsync(ctx, &x); err != nil {
		return nil, text.Text{}, err
	}
	if x.Kick != nil {
		return nil, *x.Kick, nil
	}
	if x.At == before {
		return nil, text.Text{}, nil
	}
	return func(to *session.Place) { c.begin(a.Profile.Name, to, x.At) }, text.Text{}, nil
}
