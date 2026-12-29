package bind

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Numbers of the bridge.
const (
	cookingBurn = iota
	cookingStart
	cookingFinish
)

const (
	portalByFire = iota
	portalPaired
)

func (l Events) Wearing(p blocks.Player, off bool, usual, points int32) int32 {
	if !l.Bus.Wants(event.KindItemWear) {
		return points
	}
	e := event.ItemWear{P: idOfPlayer(p), It: p.Held(off), Slot: hand(off), Orb: nobody, Usual: usual, Points: points}
	l.Bus.Fire(&e)
	if e.Cancelled {
		return 0
	}
	return e.Points
}

func (l Events) Signing(p blocks.Player, at blocks.Place, front bool, why string) bool {
	if !l.Bus.Wants(event.KindPlayerOpenSign) {
		return true
	}
	e := event.PlayerOpenSign{P: idOfPlayer(p), Block: at.Pos, Front: front, Cause: why}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Pouring(at blocks.Place, to *registry.State, why blocks.Pour, by *entity.Entity) bool {
	if !l.Bus.Wants(event.KindCauldronLevel) {
		return true
	}
	e := event.CauldronLevel{W: int32(at.Level.Index), Block: at.Pos, By: idOf(by), Reason: uint8(why), To: *to}
	lives := l.asks(&e, by)
	*to = e.To
	return lives && !e.Cancelled
}

func (l Events) Ringing(at blocks.Place, side geom.Face, by *entity.Entity) bool {
	if !l.Bus.Wants(event.KindBellRing) {
		return true
	}
	e := event.BellRing{W: int32(at.Level.Index), Block: at.Pos, Face: uint8(side), By: idOf(by)}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Blessing(at blocks.Place, p *entity.Entity, x *blocks.Blessing) bool {
	if !l.Bus.Wants(event.KindBeaconEffect) {
		return true
	}
	const usual = 1 | 2 | 4 // ambient, with particles and an icon
	effects := l.Data.Reg["minecraft:mob_effect"]
	e := event.BeaconEffect{W: int32(at.Level.Index), Block: at.Pos, P: idOf(p), Primary: x.Primary,
		Now: event.EffectState{Type: int32(effects.ID(x.Effect)), Ticks: x.Ticks, Amp: x.Level, Flags: usual}}
	l.Bus.Fire(&e)
	x.Effect, x.Ticks, x.Level = effects.Key(registry.ID(e.Now.Type)), e.Now.Ticks, e.Now.Amp
	return !e.Cancelled
}

func (l Events) Harvesting(p blocks.Player, at blocks.Place, off bool, drops *[]item.Stack) bool {
	if !l.Bus.Wants(event.KindHarvest) {
		return true
	}
	e := event.Harvest{P: idOfPlayer(p), Block: at.Pos, Hand: hand(off), Drops: *drops}
	l.Bus.Fire(&e)
	*drops = e.Drops
	return !e.Cancelled
}

func (l Events) Shearing(p blocks.Player, at blocks.Place, tool item.Stack, off bool, drops *[]item.Stack) bool {
	if !l.Bus.Wants(event.KindShearBlock) {
		return true
	}
	e := event.ShearBlock{P: idOfPlayer(p), Block: at.Pos, Tool: tool, Hand: hand(off), Drops: *drops}
	l.Bus.Fire(&e)
	*drops = e.Drops
	return !e.Cancelled
}

func (l Events) Potting(p blocks.Player, at blocks.Place, plant item.Stack, in bool) bool {
	if !l.Bus.Wants(event.KindFlowerPot) {
		return true
	}
	e := event.FlowerPot{P: idOfPlayer(p), Block: at.Pos, It: plant, Places: in}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Opening(w *tick.Level, by *entity.Entity, paired bool, changes *[]blocks.Change) bool {
	if !l.Bus.Wants(event.KindPortalCreate) {
		return true
	}
	e := event.PortalCreate{W: int32(w.Index), By: idOf(by), Reason: portalByFire, Blocks: toSets(*changes)}
	if paired {
		e.Reason = portalPaired
	}
	before := slices.Clone(e.Blocks)
	l.Bus.Fire(&e)
	if !slices.Equal(before, e.Blocks) {
		*changes = fromSets(e.Blocks)
	}
	return !e.Cancelled
}

func (l Events) Working(at blocks.Place) blocks.Worker { return worker{l, at} }

// worker asks about one furnace or brewing stand.
type worker struct {
	Events
	at blocks.Place
}

func (w worker) cook(what uint8, it item.Stack) event.Cook {
	return event.Cook{W: int32(w.at.Level.Index), Block: w.at.Pos, What: what, It: it, Uses: true, Lit: true}
}

func (w worker) Burning(fuel item.Stack, ticks int32) (lasts int32, uses, ok bool) {
	if !w.Bus.Wants(event.KindCook) {
		return ticks, true, true
	}
	e := w.cook(cookingBurn, fuel)
	e.Ticks = ticks
	w.Bus.Fire(&e)
	return e.Ticks, e.Uses, !e.Cancelled && e.Lit
}

func (w worker) Starting(in item.Stack, recipe key.Key, ticks int32) int32 {
	if !w.Bus.Wants(event.KindCook) {
		return ticks
	}
	e := w.cook(cookingStart, in)
	e.Recipe, e.Ticks = string(recipe), ticks
	w.Bus.Fire(&e)
	return e.Ticks
}

func (w worker) Cooking(in item.Stack, recipe key.Key, made item.Stack) (item.Stack, bool) {
	if !w.Bus.Wants(event.KindCook) {
		return made, true
	}
	e := w.cook(cookingFinish, in)
	e.Recipe, e.Made = string(recipe), made
	w.Bus.Fire(&e)
	return e.Made, !e.Cancelled
}

func (w worker) Fueling(fuel item.Stack, times int32) (lasts int32, uses, ok bool) {
	if !w.Bus.Wants(event.KindBrew) {
		return times, true, true
	}
	e := event.Brew{W: int32(w.at.Level.Index), Block: w.at.Pos, Fuel: true, It: fuel, Power: times, Uses: true}
	w.Bus.Fire(&e)
	return e.Power, e.Uses, !e.Cancelled
}

func (w worker) Brewing(made []item.Stack, fuel int32) bool {
	if !w.Bus.Wants(event.KindBrew) {
		return true
	}
	e := event.Brew{W: int32(w.at.Level.Index), Block: w.at.Pos, Made: slices.Clone(made), Power: fuel, Uses: true}
	w.Bus.Fire(&e)
	for i := range made {
		made[i] = item.Stack{}
		if i < len(e.Made) {
			made[i] = e.Made[i]
		}
	}
	return !e.Cancelled
}
