package blocks

import (
	"encoding/json"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const bellSwings = 50 // ticks

// Order lets a block do at once what a plugin wants. It is false for a block that cannot do that.
func (b *Blocks) Order(l *tick.Level, at geom.BlockPos, what string, v *nbt.Compound) (answer any, ok bool) {
	x := b.of(l)
	s := x.get(at)
	class := b.data.BlockOf(s).Class
	switch what {
	case "tick":
		x.runBlock(world.ScheduledTick{Pos: at, Target: b.table.Block(s)})
	case "randomTick":
		if x.kind(s).random != nil {
			x.ripen(at, s)
		}
	case "fluidTick":
		if f := b.data.States[s].Fluid; b.table.Fluid(s).Amount > 0 {
			x.tickFluid(world.ScheduledTick{Pos: at, Target: b.data.Fluids[f].Fluid})
		}
	case "ring":
		if class != "BellBlock" {
			return nil, false
		}
		side := b.table.Facing(s)
		if n, named := v.Int32("face"); named && n >= int32(geom.North) && n <= int32(geom.East) {
			side = geom.Face(n)
		}
		id, _ := v.Int32("by")
		return x.ring(at, s, side, l.Ents.ByID(entity.ID(id))), true
	case "swings":
		began, rang := x.rung[at]
		if !rang {
			return int64(0), class == "BellBlock"
		}
		return max(began+bellSwings-x.world.Time, 0), class == "BellBlock"
	case "dispense":
		if d := x.storageAt(at); class != "DispenserBlock" || d == nil || d.Inventory == nil || isEmpty(d.Inventory) {
			return false, class == "DispenserBlock"
		}
		tickDispenser(x, at, s)
		return true, true
	case "drop":
		if class != "DropperBlock" {
			return nil, false
		}
		tickDropper(x, at, s)
	case "wobble":
		if class != "DecoratedPotBlock" {
			return nil, false
		}
		style, _ := v.Int32("style")
		x.announce(at, s, 1, uint8(style))
	case "contest":
		// The rules of a trial spawner, written out where the block only knows their name.
		name, _ := v.String("name")
		space, path, _ := strings.Cut(name, ":")
		doc, _ := b.data.File("data/" + space + "/trial_spawner/" + path + ".json")
		var tree map[string]any
		if json.Unmarshal(doc, &tree) != nil {
			return nil, false
		}
		return treeOf(tree), true
	default:
		return nil, false
	}
	return nil, true
}

// ring reports whether a bell rings.
func (l *level) ring(p pos, s state, side face, by being) bool {
	before := l.rung[p]
	delete(l.rung, p)
	ringBell(l, p, s, side, by)
	_, rings := l.rung[p]
	if !rings && before != 0 {
		l.rung[p] = before
	}
	return rings
}

// swing remembers when a bell began to swing.
func (l *level) swing(p pos) {
	if l.rung == nil {
		l.rung = map[pos]int64{}
	}
	for q, at := range l.rung {
		if at+bellSwings < l.world.Time {
			delete(l.rung, q)
		}
	}
	l.rung[p] = l.world.Time
}
