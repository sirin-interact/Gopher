package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Taming is asked before a being belongs to a player.
func (a *API) Taming(e *entity.Entity, by *entities.Player) bool {
	if !a.bus.Wants(event.KindTame) {
		return true
	}
	x := event.Tame{ID: idOf(e), By: idOf(by.Entity)}
	a.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Bartering(e *entity.Entity, paid item.Stack, got *[]item.Stack) bool {
	if !b.bus.Wants(event.KindBarter) {
		return true
	}
	x := event.Barter{ID: idOf(e), It: paid, Items: *got}
	b.bus.Fire(&x)
	*got = x.Items
	return !x.Cancelled
}

func (b beings) Vaulting(e *entity.Entity, share float32) bool {
	if !b.bus.Wants(event.KindMountJump) {
		return true
	}
	x := event.MountJump{ID: idOf(e), Power: share}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Hiding(e *entity.Entity, at geom.BlockPos) bool {
	if !b.bus.Wants(event.KindGoesInside) {
		return true
	}
	x := event.GoesInside{ID: idOf(e), W: int32(b.game.Entities.Level(e).Index), Block: at}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Casting(e *entity.Entity, spell uint8) bool {
	if !b.bus.Wants(event.KindSpellCast) {
		return true
	}
	x := event.SpellCast{ID: idOf(e), Spell: spell}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Raging(e, target *entity.Entity, ticks *int32) bool {
	if !b.bus.Wants(event.KindPiglinRage) {
		return true
	}
	x := event.PiglinRage{ID: idOf(e), Target: idOf(target), Ticks: *ticks}
	b.bus.Fire(&x)
	*ticks = x.Ticks
	return !x.Cancelled
}

func (b beings) Fuming(e, target *entity.Entity, was int32, now *int32) bool {
	if !b.bus.Wants(event.KindWardenRage) {
		return true
	}
	x := event.WardenRage{ID: idOf(e), Target: idOf(target), Was: was, Now: *now}
	b.bus.Fire(&x)
	*now = x.Now
	return !x.Cancelled
}

func (b beings) Roosting(e *entity.Entity, on bool) bool {
	if !b.bus.Wants(event.KindBatSleeps) {
		return true
	}
	x := event.BatSleeps{ID: idOf(e), On: on}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Shivering(e *entity.Entity, on bool) bool {
	if !b.bus.Wants(event.KindStriderShivers) {
		return true
	}
	x := event.StriderShivers{ID: idOf(e), On: on}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Hopping(e *entity.Entity) bool {
	if !b.bus.Wants(event.KindMobHops) {
		return true
	}
	x := b.hops.Take()
	defer b.hops.Give(x)
	x.ID = idOf(e)
	b.bus.Fire(x)
	return !x.Cancelled
}

func (b beings) Kindling(e *entity.Entity) bool {
	if !b.bus.Wants(event.KindCreeperLit) {
		return true
	}
	x := event.CreeperLit{ID: idOf(e), Lit: true}
	b.bus.Fire(&x)
	return !x.Cancelled && x.Lit
}

func (b beings) Igniting(e *entity.Entity, fuse *int32) bool {
	if !b.bus.Wants(event.KindFuseLit) {
		return true
	}
	x := event.FuseLit{ID: idOf(e), Fuse: *fuse}
	b.bus.Fire(&x)
	*fuse = x.Fuse
	return !x.Cancelled
}

func (b beings) Springing(e *entity.Entity, near []*entities.Player) bool {
	if !b.bus.Wants(event.KindTrapSprings) {
		return true
	}
	x := event.TrapSprings{ID: idOf(e)}
	for _, p := range near {
		x.Near = append(x.Near, idOf(p.Entity))
	}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Visiting(e *entity.Entity, at geom.BlockPos) bool {
	if !b.bus.Wants(event.KindGolemVisits) {
		return true
	}
	x := event.GolemVisits{ID: idOf(e), W: int32(b.game.Entities.Level(e).Index), Block: at, Allowed: true}
	b.bus.Fire(&x)
	return x.Allowed
}

func (b beings) Routing(e, after *entity.Entity, to geom.Vec3) bool {
	x := event.MobPath{ID: idOf(e), To: at(int32(b.game.Entities.Level(e).Index), to, geom.Rot{}), Target: idOf(after)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Lunging(e *entity.Entity, level *int32) bool {
	if !b.bus.Wants(event.KindLunge) {
		return true
	}
	x := event.Lunge{ID: idOf(e), Power: *level}
	b.bus.Fire(&x)
	*level = x.Power
	return !x.Cancelled
}

func (b beings) Bouncing(e *entity.Entity, what entities.Bounce, target *entity.Entity, yaw *float32) bool {
	x := event.SlimeHops{ID: idOf(e), What: uint8(what), Target: idOf(target)}
	if yaw != nil {
		x.Yaw = *yaw
	}
	b.bus.Fire(&x)
	if yaw != nil && finite(float64(x.Yaw)) {
		*yaw = x.Yaw
	}
	return !x.Cancelled
}

func (b beings) Haunting(l *tick.Level, where geom.Vec3, about *entities.Player) (ok, stop bool) {
	if !b.bus.Wants(event.KindPhantomPlan) {
		return true, false
	}
	x := event.PhantomPlan{At: at(int32(l.Index), where, geom.Rot{}), About: idOf(about.Entity)}
	b.bus.Fire(&x)
	return !x.Cancelled, x.Cancelled && x.Stop
}

func (b beings) Daring(e *entity.Entity, p *entities.Player, stared bool) bool {
	x := event.EndermanDares{ID: idOf(e), P: idOf(p.Entity), Stared: stared}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Rooting(p *entities.Player, e *entity.Entity, st item.Stack, off, locks bool) bool {
	if !b.bus.Wants(event.KindAgeLock) {
		return true
	}
	x := event.AgeLock{P: idOf(p.Entity), ID: idOf(e), It: st, Hand: handOf(off), Locks: locks}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Phasing(e *entity.Entity, was uint8, now *uint8) bool {
	if !b.bus.Wants(event.KindDragonPhase) {
		return true
	}
	x := event.DragonPhase{ID: idOf(e), Was: was, Now: *now}
	b.bus.Fire(&x)
	*now = x.Now
	return !x.Cancelled
}

// spotIn reads three numbers called to.
func spotIn(v any) (at geom.Vec3, ok bool) {
	list, _ := asked(v).List("to")
	if list.Len() != 3 {
		return at, false
	}
	for i, to := range [...]*float64{&at.X, &at.Y, &at.Z} {
		*to, _ = nbt.AsFloat64(list.Items[i])
	}
	return at, finite(at.X, at.Y, at.Z)
}

// wayForm has the places of a way one behind the other.
func wayForm(way entities.Way) *nbt.Compound {
	places := make([]int32, 0, 3*len(way.Places))
	for _, p := range way.Places {
		places = append(places, p.X, p.Y, p.Z)
	}
	return nbt.NewCompound().Put("places", places).Put("next", int32(way.Next)).PutBool("reaches", way.Reaches)
}
