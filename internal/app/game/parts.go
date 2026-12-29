package game

import (
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// parts is what only execute, data, loot and function need.
func (g *Game) parts() cmds.Parts {
	sky := heavens{g}
	return cmds.Parts{
		Saved:     func(name key.Key) (*nbt.Compound, error) { return g.levels.Saved(g.main().dim, name) },
		BlockData: yard{g}, Rewriter: g.entities, Drops: g.entities, Slots: gear{g}, Loot: g.goods.Loot, Subject: g.entities.About, Remains: g.remains,
		Related: g.related, Active: g.chunks.Active, Raining: sky.Raining, Thundering: sky.Thundering, FunctionLevel: g.opt.FunctionLevel,
		Repaint: g.publisher.Refresh, Swing: g.showSwing,
	}
}

// remains names the loot table of an entity.
func (g *Game) remains(e *entity.Entity) (key.Key, bool) {
	table := g.data.Entities[e.Type].Loot
	if own, ok := e.Extra.String("DeathLootTable"); ok {
		table = key.Key(item.Canonical(own))
	}
	if table == "" {
		return "", false
	}
	_, err := g.goods.Loot.Table(table)
	return table, err == nil
}

// related finds whom an entity has to do with. The owners of tame animals are still missing.
func (g *Game) related(e *entity.Entity, relation string) []*entity.Entity {
	l := g.entities.Level(e)
	if l == nil {
		return nil
	}
	var found *entity.Entity
	switch relation {
	case "attacker":
		if b := entities.LivingOf(e); b != nil {
			found = l.Ents.ByID(b.Attacker())
		}
	case "controller":
		if _, ok := e.Logic.(*entities.Boat); ok && len(e.Riders) > 0 {
			found = l.Ents.ByID(e.Riders[0])
		}
	case "leasher":
		found = g.entities.HolderOf(e)
	case "target":
		found = l.Ents.ByID(entities.TargetOf(e))
	case "origin":
		switch x := e.Logic.(type) {
		case *entities.Projectile:
			found = l.Ents.ByUUID(x.Owner)
		case *entities.Cloud:
			found = l.Ents.ByUUID(x.Owner)
		case *blocks.Primed:
			found = l.Ents.ByUUID(x.By)
		}
	}
	if found == nil {
		return nil
	}
	return []*entity.Entity{found}
}

// gear is what entities carry, by the numbers of the commands.
type gear struct{ *Game }

var gearSlots = map[int]uint8{
	command.SlotMainHand: entities.MainHand, command.SlotOffHand: entities.OffHand, command.SlotFeet: entities.Feet, command.SlotLegs: entities.Legs,
	command.SlotChest: entities.Chest, command.SlotHead: entities.Head, command.SlotBody: entities.BodyArmor, command.SlotSaddle: entities.Saddle,
}

// of finds a slot of a player or of a vehicle with cargo.
func (k gear) of(e *entity.Entity, n int) (hold entities.Hold, i int) {
	p := k.personOf(e)
	switch {
	case p == nil:
		if hold = k.entities.Cargo(e); hold != nil && n < hold.Len() {
			return hold, n
		}
	case n < inventory.MainSize:
		return p.screen.Inv, n
	case n == command.SlotMainHand:
		return p.screen.Inv, p.body.Held
	case n == command.SlotOffHand:
		return p.screen.Inv, inventory.Offhand
	case n >= command.SlotFeet && n <= command.SlotHead:
		return p.screen.Inv, inventory.Feet + n - command.SlotFeet
	case n >= command.SlotEnder && n < command.SlotEnder+enderSlots:
		if ender, ok := p.body.Ender.(*inventory.Inventory); ok {
			return ender, n - command.SlotEnder
		}
	}
	return nil, 0
}

func (k gear) Slot(e *entity.Entity, n int) (item.Stack, bool) {
	if hold, i := k.of(e, n); hold != nil {
		return hold.Get(i), true
	}
	if p := k.personOf(e); p != nil {
		if n == command.SlotCarried {
			return p.screen.Window().Carried, true
		}
		return item.Stack{}, false
	}
	slot, ok := gearSlots[n]
	if l := entities.LivingOf(e); l != nil && ok {
		return l.Gear[slot], true
	}
	return item.Stack{}, false
}

func (k gear) SetSlot(e *entity.Entity, n int, s item.Stack) bool {
	if hold, i := k.of(e, n); hold != nil {
		hold.Set(i, s)
		return true
	}
	if p := k.personOf(e); p != nil {
		if n == command.SlotCarried {
			p.screen.SetCursor(s)
		}
		return n == command.SlotCarried
	}
	slot, ok := gearSlots[n]
	if entities.LivingOf(e) == nil || !ok {
		return false
	}
	k.entities.Wear(e, slot, s)
	return true
}

// turnFunctions runs what datapacks do in every tick.
func (g *Game) turnFunctions(*tick.Tick) {
	if len(g.lands) > 0 && g.main().level != nil {
		g.commands.Tick()
	}
}
