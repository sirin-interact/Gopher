package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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
	case "swings": // for how many ticks, or -1
		began, rang := x.rung[at]
		if since := x.world.Time - began; rang && since < bellSwings {
			return since, class == "BellBlock"
		}
		return int64(-1), class == "BellBlock"
	case "open":
		return b.LidHeld(l, at), true
	case "dispense":
		if d := x.storageAt(at); class != "DispenserBlock" || d == nil || d.Inventory == nil || isEmpty(d.Inventory) {
			return false, class == "DispenserBlock"
		}
		tickDispenser(x, at, s)
		return true, true
	case "conduit":
		if d, ok := x.dataAt(at).(*conduit); ok {
			return d.about(at), true
		}
		return nil, false
	case "drop":
		if class != "DropperBlock" {
			return nil, false
		}
		tickDropper(x, at, s)
	case "page":
		if class != "LecternBlock" {
			return nil, false
		}
		x.turned(at)
	case "shriek":
		d, ok := x.dataAt(at).(*sculk)
		if !ok || d.ear {
			return nil, false
		}
		by, _ := v.Int32("by")
		x.shriek(at, s, d, l.Ents.ByID(entity.ID(by)))
	case "bloom":
		e := x.earAt(at)
		if _, ok := x.dataAt(at).(*catalyst); !ok || e == nil {
			return nil, false
		}
		to, _ := v.Get("at")
		p, _ := to.([]int32)
		if points, _ := v.Int32("charge"); len(p) == 3 {
			x.bloom(e, pos{X: p[0], Y: p[1], Z: p[2]}, points)
		}
	case "wobble":
		if class != "DecoratedPotBlock" {
			return nil, false
		}
		style, _ := v.Int32("style")
		x.announce(at, s, 1, uint8(style))
	case "creaking", "resin":
		if d, ok := x.dataAt(at).(*heart); ok {
			return x.orderHeart(at, d, what), true
		}
		return nil, false
	case "noise": // a game event, whatever block is there
		what, named := v.Int32("event")
		if !named || what < 0 {
			return nil, false
		}
		var from geom.Vec3
		from.X, _ = v.Float64("x")
		from.Y, _ = v.Float64("y")
		from.Z, _ = v.Float64("z")
		if by, _ := v.Int32("by"); x.noises() {
			x.spread(registry.ID(what), from, l.Ents.ByID(entity.ID(by)), 0)
		}
	case "contest":
		// The rules of a trial spawner, written out where the block only knows their name.
		name, _ := v.String("name")
		rules := b.trialRules(name)
		return rules, rules != nil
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
