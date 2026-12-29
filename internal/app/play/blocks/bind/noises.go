package bind

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (l Events) Noising(on *tick.Level, what registry.ID, at geom.Vec3, by *entity.Entity, radius *int32) bool {
	if !l.Bus.Wants(event.KindGameNoise) {
		return true
	}
	e := event.GameNoise{At: event.Loc{W: int32(on.Index), X: at.X, Y: at.Y, Z: at.Z}, What: int32(what), By: idOf(by), Radius: *radius}
	l.Bus.Fire(&e)
	*radius = min(e.Radius, 1<<10)
	return !e.Cancelled
}

func (l Events) Hearing(at blocks.Place, what registry.ID, by *entity.Entity) bool {
	if !l.Bus.Wants(event.KindBlockHears) {
		return true
	}
	e := event.BlockHears{W: int32(at.Level.Index), Block: at.Pos, What: int32(what), By: idOf(by)}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Blooming(at blocks.Place, charge *int32) bool {
	if !l.Bus.Wants(event.KindSculkBloom) {
		return true
	}
	e := event.SculkBloom{W: int32(at.Level.Index), Block: at.Pos, Charge: *charge}
	l.Bus.Fire(&e)
	*charge = e.Charge
	return !e.Cancelled
}
