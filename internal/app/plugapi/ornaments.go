package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// EntityHang answers false when the thing could not hang that way.
func (o ops) EntityHang(id int32, face uint8, variant string, force bool) (bool, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return false, err
	}
	if _, ok := e.Logic.(*entities.Hanging); !ok || face > uint8(geom.East) {
		return false, fmt.Errorf("%w: %s cannot hang towards %d", ErrArgument, o.api.data.Entities[e.Type].Key, face)
	}
	art := registry.None
	if variant != "" {
		if art = o.api.data.ID("minecraft:painting_variant", key.Key(variant)); art == registry.None {
			return false, fmt.Errorf("%w: no painting %q", ErrArgument, variant)
		}
	}
	return o.api.game.Entities.Rehang(e, geom.Face(face), art, force), nil
}

// EntityLead puts an entity on a lead that somebody holds, or takes it off.
func (o ops) EntityLead(id, holder int32) (bool, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return false, err
	}
	by, err := o.api.optional(holder)
	if err != nil {
		return false, err
	}
	return o.api.game.Entities.Lead(e, by), nil
}

const cloudLasts = 600 // ticks

// ornament finds out how a frame or painting hangs that a plugin puts somewhere without saying so.
func (a *API) ornament(kind int32, at entities.Place, saved *nbt.Compound) {
	info := &a.data.Entities[kind]
	// A file without a duration means for ever, but a new cloud goes after a while.
	if info.Class == "AreaEffectCloud" && !saved.Has("Duration") {
		saved.Put("Duration", int32(cloudLasts))
	}
	if !info.Is("HangingEntity") {
		return
	}
	p := blockAt(at.Pos)
	if _, ok := saved.Get("block_pos"); !ok {
		saved.Put("block_pos", []int32{p.X, p.Y, p.Z})
	}
	name := "Facing"
	if !info.Is("ItemFrame") {
		name = "facing"
	}
	if _, ok := saved.Get(name); ok {
		return
	}
	side := a.game.Entities.WallFor(at.Level, registry.ID(kind), p)
	if name == "facing" {
		saved.Put(name, int8([...]int{geom.South: 0, geom.West: 1, geom.North: 2, geom.East: 3}[side]))
	} else {
		saved.Put(name, int8(side))
	}
}

func (b beings) Placing(p *entities.Player, e *entity.Entity, on geom.BlockPos, side geom.Face, off bool, st item.Stack) bool {
	_, stands := e.Logic.(*entities.Stand)
	kind := event.KindHangingPlace
	if stands {
		kind = event.KindEntityPlace
	}
	if !b.bus.Wants(kind) {
		return true
	}
	return b.introducing(e, func() bool {
		if stands {
			x := event.EntityPlace{P: idOf(p.Entity), ID: idOf(e), Block: on, Face: uint8(side), Hand: handOf(off)}
			b.bus.Fire(&x)
			return !x.Cancelled
		}
		x := event.HangingPlace{P: idOf(p.Entity), ID: idOf(e), Block: on, Face: uint8(side), Hand: handOf(off), It: st}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Unhanging(e, by *entity.Entity, why entities.Unhanging) bool {
	if !b.bus.Wants(event.KindHangingBreak) {
		return true
	}
	x := event.HangingBreak{ID: idOf(e), By: idOf(by), Cause: uint8(why)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Framing(p *entities.Player, e *entity.Entity, st *item.Stack, how entities.FrameDeed) bool {
	if !b.bus.Wants(event.KindPlayerFrameChange) {
		return true
	}
	x := event.PlayerFrameChange{P: idOf(p.Entity), ID: idOf(e), It: *st, What: uint8(how)}
	b.bus.Fire(&x)
	*st = x.It
	return !x.Cancelled
}

func (b beings) Arming(p *entities.Player, stand *entity.Entity, held, worn item.Stack, gear uint8, off bool) bool {
	if !b.bus.Wants(event.KindPlayerArmorStand) {
		return true
	}
	x := event.PlayerArmorStand{P: idOf(p.Entity), ID: idOf(stand), Held: held, Worn: worn, Slot: gear, Hand: handOf(off)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Tying(e, holder *entity.Entity, p *entities.Player, off bool) bool {
	if !b.bus.Wants(event.KindEntityLeash) {
		return true
	}
	x := event.EntityLeash{ID: idOf(e), Holder: idOf(holder), P: idOf(p.Entity), Hand: handOf(off)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Untying(e *entity.Entity, p *entities.Player, why entities.Untying, off bool, drops *bool) bool {
	if !b.bus.Wants(event.KindEntityUnleash) {
		return true
	}
	x := event.EntityUnleash{ID: idOf(e), P: nobody, Reason: string(why), Hand: handOf(off), Drop: *drops}
	if p != nil {
		x.P = idOf(p.Entity)
	}
	b.bus.Fire(&x)
	*drops = x.Drop
	return !x.Cancelled
}
