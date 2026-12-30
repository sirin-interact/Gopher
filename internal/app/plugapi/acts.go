package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func (b beings) worldOf(e *entity.Entity) int32 { return int32(b.game.Entities.Level(e).Index) }

func (b beings) Escaping(e *entity.Entity, from entities.Scare) bool {
	if !b.bus.Wants(event.KindEndermanEscapes) {
		return true
	}
	x := event.EndermanEscapes{ID: idOf(e), From: uint8(from)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Homebound(e *entity.Entity) bool {
	if !b.bus.Wants(event.KindTurtleGoes) {
		return true
	}
	x := event.TurtleGoes{ID: idOf(e)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Digging(e *entity.Entity, at geom.BlockPos) bool {
	if !b.bus.Wants(event.KindTurtleDigs) {
		return true
	}
	x := event.TurtleDigs{ID: idOf(e), W: b.worldOf(e), Block: at}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Laying(e *entity.Entity, at geom.BlockPos, eggs *int) bool {
	if !b.bus.Wants(event.KindTurtleLays) {
		return true
	}
	x := event.TurtleLays{ID: idOf(e), W: b.worldOf(e), Block: at, Eggs: int32(*eggs)}
	b.bus.Fire(&x)
	*eggs = int(x.Eggs)
	return !x.Cancelled
}

func (b beings) Potioning(e, at *entity.Entity, how entities.Potioning, potion *item.Stack) bool {
	if !b.bus.Wants(event.KindWitchPotion) {
		return true
	}
	x := event.WitchPotion{ID: idOf(e), What: uint8(how), Target: idOf(at), It: *potion}
	b.bus.Fire(&x)
	*potion = x.It
	return !x.Cancelled
}

func (b beings) Puffing(e *entity.Entity, size int32) bool {
	if !b.bus.Wants(event.KindFishPuffs) {
		return true
	}
	x := event.FishPuffs{ID: idOf(e), Size: size}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Spitting(dragon, ball *entity.Entity) bool {
	if !b.bus.Wants(event.KindDragonSpits) {
		return true
	}
	return b.introducing(ball, func() bool {
		x := event.DragonSpits{ID: idOf(dragon), Ball: idOf(ball)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Splitting(ball, cloud *entity.Entity, near []*entity.Entity) bool {
	if !b.bus.Wants(event.KindDragonBallHits) {
		return true
	}
	return b.introducing(cloud, func() bool {
		x := event.DragonBallHits{ID: idOf(ball), Cloud: idOf(cloud), Near: idsOf(near)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Flaming(dragon, cloud *entity.Entity) bool {
	if !b.bus.Wants(event.KindDragonBreathes) {
		return true
	}
	return b.introducing(cloud, func() bool {
		x := event.DragonBreathes{ID: idOf(dragon), Cloud: idOf(cloud)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}
