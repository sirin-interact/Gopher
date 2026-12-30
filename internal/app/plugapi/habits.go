package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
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

func (b beings) Phasing(e *entity.Entity, was uint8, now *uint8) bool {
	if !b.bus.Wants(event.KindDragonPhase) {
		return true
	}
	x := event.DragonPhase{ID: idOf(e), Was: was, Now: *now}
	b.bus.Fire(&x)
	*now = x.Now
	return !x.Cancelled
}
