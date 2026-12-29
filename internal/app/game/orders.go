package game

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// display shows something to one player for a command.
type display struct{ *Game }

func (display) Show(p cmds.Player, m out.Message) { personIn(p).Send(m) }

// bodily is what commands do to beings and their pockets.
type bodily struct{ *Game }

func (b bodily) Hurt(e *entity.Entity, damage registry.ID, amount float32, at *geom.Vec3, direct, by *entity.Entity) bool {
	return b.entities.Hurt(e, entities.Source{Type: damage, By: by, Direct: direct, At: at}, amount)
}

func (bodily) Attributes(e *entity.Entity) cmds.Attributes {
	if l := entities.LivingOf(e); l != nil {
		return &l.Attributes
	}
	return nil
}

func (b bodily) Ride(rider, vehicle *entity.Entity) bool { return b.entities.Mount(rider, vehicle) }
func (b bodily) Dismount(rider *entity.Entity) bool      { return b.entities.Dismount(rider) }

// gearSlots are the slots of commands for what everybody wears.
var gearSlots = map[int]uint8{
	command.SlotMainHand: entities.MainHand, command.SlotOffHand: entities.OffHand, command.SlotFeet: entities.Feet, command.SlotLegs: entities.Legs,
	command.SlotChest: entities.Chest, command.SlotHead: entities.Head, command.SlotBody: entities.BodyArmor, command.SlotSaddle: entities.Saddle,
}

// pocket finds the slot of a player's inventory, or of its ender chest.
func pocket(p *person, slot int) (from entities.Inventory, i int) {
	const carried, ender, armor = 36, 27, 36
	switch {
	case slot >= 0 && slot < carried:
		return p.body.Inventory, slot
	case slot >= command.SlotEnder && slot < command.SlotEnder+ender && p.body.Ender != nil:
		return p.body.Ender, slot - command.SlotEnder
	case slot == command.SlotMainHand:
		return p.body.Inventory, p.body.Held
	case slot == command.SlotOffHand:
		return p.body.Inventory, armor + 4
	case slot >= command.SlotFeet && slot <= command.SlotHead:
		return p.body.Inventory, armor + slot - command.SlotFeet
	}
	return nil, 0
}

func (b bodily) Slot(e *entity.Entity, slot int) (item.Stack, bool) {
	if p := b.personOf(e); p != nil {
		from, i := pocket(p, slot)
		if from == nil {
			return item.Stack{}, false
		}
		return from.Get(i), true
	}
	l := entities.LivingOf(e)
	gear, ok := gearSlots[slot]
	if l == nil || !ok {
		return item.Stack{}, false
	}
	return l.Gear[gear], true
}

func (b bodily) SetSlot(e *entity.Entity, slot int, s item.Stack) bool {
	if p := b.personOf(e); p != nil {
		to, i := pocket(p, slot)
		if to != nil {
			to.Set(i, s)
		}
		return to != nil
	}
	gear, ok := gearSlots[slot]
	if entities.LivingOf(e) == nil || !ok {
		return false
	}
	b.entities.Wear(e, gear, s)
	return true
}

// chests are the slots of blocks.
type chests struct{ *Game }

func (c chests) SetSaved(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool {
	if c.blocks.Saved(l, at) == nil {
		return false
	}
	c.blocks.SetEntityData(l, at, data)
	return true
}

func (c chests) Inventory(l *tick.Level, at geom.BlockPos, whole bool) (parts []*inventory.Inventory) {
	for _, x := range c.blocks.Inventories(l, at, whole) {
		if v, ok := x.(*inventory.Inventory); ok {
			parts = append(parts, v)
		}
	}
	return parts
}

const (
	perSecond = 20
	pulses    = 15 * 60 // seconds that the rates look back
)

// pulse remembers when each second of the game began.
type pulse struct {
	began [pulses + 1]time.Duration
	n     int
}

func (p *pulse) beat(tick uint64) {
	if tick%perSecond == 0 {
		p.began[p.n%len(p.began)] = clock.Now()
		p.n++
	}
}

// rate returns the ticks per second over the last seconds of the game.
func (p *pulse) rate(seconds int) float64 {
	seconds = min(seconds, p.n-1, pulses)
	if seconds < 1 {
		return perSecond
	}
	last := p.n - 1
	took := p.began[last%len(p.began)] - p.began[(last-seconds)%len(p.began)]
	return min(float64(seconds*perSecond)/max(took.Seconds(), 1e-3), perSecond)
}

func (g *Game) rates() cmds.Rates {
	return cmds.Rates{TPS: [3]float64{g.pulse.rate(60), g.pulse.rate(5 * 60), g.pulse.rate(15 * 60)}, MSPT: g.opt.Engine.Stats().MSPT}
}
