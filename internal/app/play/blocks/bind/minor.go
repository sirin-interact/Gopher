package bind

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (l Events) Fitting(p blocks.Player, at blocks.Place, off, fits bool) bool {
	if !l.Bus.Wants(event.KindBlockFits) {
		return fits
	}
	e := event.BlockFits{P: idOfPlayer(p), W: int32(at.Level.Index), Block: at.Pos, S: at.State, Hand: hand(off), Fits: fits}
	l.Bus.Fire(&e)
	return e.Fits
}

func (l Events) Yielding(p blocks.Player, was blocks.Place, items []*entity.Entity) []*entity.Entity {
	if l.Yields == nil || !l.Bus.Wants(event.KindBlockDrops) {
		return items
	}
	return l.Yields(p.Body(), was, items)
}

func (l Events) Aborting(p blocks.Player, at blocks.Place) {
	if l.Bus.Wants(event.KindDigAborted) {
		l.Bus.Fire(&event.DigAborted{P: idOfPlayer(p), Block: at.Pos, It: p.Held(false)})
	}
}

func (l Events) Cracking(p blocks.Player, at blocks.Place, stage int8) {
	if l.Bus.Wants(event.KindDigStage) {
		l.Bus.Fire(&event.DigStage{P: idOfPlayer(p), Block: at.Pos, Stage: uint8(stage)})
	}
}

func (l Events) Wrecking(at blocks.Place, x *blocks.Wreck) bool {
	if !l.Bus.Wants(event.KindBlockDestroyed) {
		return true
	}
	e := event.BlockDestroyed{W: int32(at.Level.Index), Block: at.Pos, To: x.To, Effect: x.Pieces, XP: x.Experience, Drops: x.Drops, Shows: x.Shown}
	l.Bus.Fire(&e)
	x.Pieces, x.Experience, x.Drops, x.Shown = e.Effect, e.XP, e.Drops, e.Shows
	return !e.Cancelled
}

func (l Events) Ousting(at blocks.Place, by geom.BlockPos, drops *[]item.Stack, points *int32) {
	if !l.Bus.Wants(event.KindBlockOusted) {
		return
	}
	e := event.BlockOusted{W: int32(at.Level.Index), Block: at.Pos, Source: by, Drops: *drops, XP: *points}
	l.Bus.Fire(&e)
	*drops, *points = e.Drops, e.XP
}

func (l Events) Levelling(at blocks.Place, to *registry.State) bool {
	if !l.Bus.Wants(event.KindFluidLevel) {
		return true
	}
	e := event.FluidLevel{W: int32(at.Level.Index), Block: at.Pos, To: *to}
	l.Bus.Fire(&e)
	*to = e.To
	return !e.Cancelled
}

func (l Events) Soaking(at blocks.Place, changes *[]blocks.Change) bool {
	if !l.Bus.Wants(event.KindSpongeSoaks) {
		return true
	}
	e := event.SpongeSoaks{W: int32(at.Level.Index), Block: at.Pos, Blocks: toSets(*changes)}
	l.Bus.Fire(&e)
	*changes = fromSets(e.Blocks)
	return !e.Cancelled
}

func (l Events) Playing(at blocks.Place, now *registry.State) bool {
	if !l.Bus.Wants(event.KindNotePlays) {
		return true
	}
	e := event.NotePlays{W: int32(at.Level.Index), Block: at.Pos, Now: *now}
	l.Bus.Fire(&e)
	*now = e.Now
	return !e.Cancelled
}

func (l Events) Lighting(at blocks.Place, why blocks.Fuse, by *entity.Entity, from geom.BlockPos) bool {
	if !l.Bus.Wants(event.KindTntLit) {
		return true
	}
	e := event.TntLit{W: int32(at.Level.Index), Block: at.Pos, Why: uint8(why), By: idOf(by), From: from}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Grilling(at blocks.Place, food item.Stack, recipe key.Key, ticks int32) int32 {
	return l.begins(at, food, recipe, ticks)
}

func (l Events) begins(at blocks.Place, it item.Stack, recipe key.Key, ticks int32) int32 {
	if !l.Bus.Wants(event.KindWorkBegins) {
		return ticks
	}
	e := event.WorkBegins{W: int32(at.Level.Index), Block: at.Pos, It: it, Recipe: string(recipe), Ticks: ticks}
	l.Bus.Fire(&e)
	return e.Ticks
}

func (w worker) Mixing(reagent item.Stack, ticks int32) int32 {
	return w.begins(w.at, reagent, "", ticks)
}

func (l Events) Aiming(at blocks.Place, side geom.Face, by *entity.Entity, power *int) bool {
	if by == nil || !l.Bus.Wants(event.KindTargetHit) {
		return true
	}
	e := event.TargetHit{ID: idOf(by), Block: at.Pos, Face: uint8(side), Power: int32(*power)}
	l.Bus.Fire(&e)
	*power = int(e.Power)
	return !e.Cancelled
}

func (l Events) Composting(at blocks.Place, s item.Stack, by *entity.Entity, layers *int32) bool {
	if !l.Bus.Wants(event.KindCompost) {
		return true
	}
	e := event.Compost{W: int32(at.Level.Index), Block: at.Pos, It: s, By: idOf(by), Layers: *layers}
	l.Bus.Fire(&e)
	*layers = e.Layers
	return !e.Cancelled
}

func (l Events) Shining(at blocks.Place, on bool) {
	if l.Bus.Wants(event.KindBeaconShines) {
		l.Bus.Fire(&event.BeaconShines{W: int32(at.Level.Index), Block: at.Pos, On: on})
	}
}

func (l Events) Choosing(at blocks.Place, slot int, s item.Stack) bool {
	if !l.Bus.Wants(event.KindDispenserPicks) {
		return true
	}
	e := event.DispenserPicks{W: int32(at.Level.Index), Block: at.Pos, It: s, Slot: int32(slot)}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Missing(at blocks.Place) bool {
	if !l.Bus.Wants(event.KindDispenserPicks) {
		return true
	}
	e := event.DispenserPicks{W: int32(at.Level.Index), Block: at.Pos, Slot: -1, Clicks: true}
	l.Bus.Fire(&e)
	return e.Clicks
}

func (l Events) Ejecting(at blocks.Place, p blocks.Player, table key.Key, loot *[]item.Stack) bool {
	if !l.Bus.Wants(event.KindLootEjected) {
		return true
	}
	e := event.LootEjected{P: idOfPlayer(p), W: int32(at.Level.Index), Block: at.Pos, Table: string(table), Items: *loot}
	l.Bus.Fire(&e)
	*loot = slices.DeleteFunc(slices.Clone(e.Items), func(s item.Stack) bool { return s.Count <= 0 })
	return !e.Cancelled
}

func (l Events) Displaying(at blocks.Place, s *item.Stack) bool {
	if !l.Bus.Wants(event.KindVaultShows) {
		return true
	}
	e := event.VaultShows{W: int32(at.Level.Index), Block: at.Pos, It: *s}
	l.Bus.Fire(&e)
	*s = e.It
	return !e.Cancelled
}

func (l Events) Entering(e *entity.Entity, at blocks.Place) bool {
	if !l.Bus.Wants(event.KindPortalTouch) {
		return true
	}
	x := event.PortalTouch{ID: idOf(e), W: int32(at.Level.Index), Block: at.Pos}
	if l.Data != nil {
		x.Kind_ = PortalKind(l.Data, at.State)
	}
	l.Bus.Fire(&x)
	return !x.Cancelled
}

// Kinds of portals, as the bridge counts them.
const (
	NetherPortal uint8 = iota
	EndPortal
	EndGateway
)

// PortalKind tells which portal a block belongs to.
func PortalKind(d *registry.Data, s registry.State) uint8 {
	switch d.BlockOf(s).Class {
	case "NetherPortalBlock":
		return NetherPortal
	case "EndGatewayBlock":
		return EndGateway
	}
	return EndPortal
}

func (l Events) Crossing(e *entity.Entity, at blocks.Place) bool {
	if !l.Bus.Wants(event.KindInsideBlock) {
		return true
	}
	x := event.InsideBlock{ID: idOf(e), W: int32(at.Level.Index), Block: at.Pos}
	l.Bus.Fire(&x)
	return !x.Cancelled
}

func (l Events) Turning(at blocks.Place, p blocks.Player, to int) bool {
	if !l.Bus.Wants(event.KindVaultTurns) {
		return true
	}
	e := event.VaultTurns{P: idOfPlayer(p), W: int32(at.Level.Index), Block: at.Pos, Now: uint8(to)}
	if l.Data != nil {
		b := l.Data.BlockOf(at.State)
		if name, ok := b.Value(at.State, "vault_state"); ok {
			for _, p := range b.Props {
				if p.Name == "vault_state" {
					e.Was = uint8(max(slices.Index(p.Values, name), 0))
				}
			}
		}
	}
	l.Bus.Fire(&e)
	return !e.Cancelled
}
