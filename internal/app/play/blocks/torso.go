package blocks

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// torso is a golem that only lacks its head.
type torso struct {
	kind  key.Key
	why   string
	at    geom.Vec3
	parts []pos // that go with the head
	free  []pos // that have to be empty
	chest pos   // of copper
	box   state // what it becomes, air when there is none
}

// The ways in which the body of a golem can lie, seen from its head, in the order in which the official server tries them.
var (
	spines  = [...]face{geom.South, geom.North, geom.East, geom.West, geom.Up, geom.Down}
	crosses = [...]struct{ down, arm face }{
		{geom.North, geom.East}, {geom.South, geom.East}, {geom.Up, geom.East}, {geom.Down, geom.East},
		{geom.West, geom.Up}, {geom.East, geom.Up}, {geom.South, geom.Up}, {geom.North, geom.Up},
		{geom.East, geom.South}, {geom.West, geom.South}, {geom.Down, geom.South}, {geom.Up, geom.South},
	}
)

// torsoAt finds the body that a head at p would bring to life.
func (l *level) torsoAt(p pos) (torso, bool) {
	k := &l.b.known
	stands := func(p pos) geom.Vec3 {
		return geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 0.05, Z: float64(p.Z) + 0.5}
	}
	for _, down := range spines {
		chest, feet := block.Next(p, down), block.Far(p, down, 2)
		if l.b.is(l.get(chest), k.snowBlock) && l.b.is(l.get(feet), k.snowBlock) {
			return torso{kind: "minecraft:snow_golem", why: "BUILD_SNOWMAN", at: stands(feet), parts: []pos{chest, feet}}, true
		}
	}
	for _, c := range crosses {
		chest, feet := block.Next(p, c.down), block.Far(p, c.down, 2)
		left, right := block.Next(chest, c.arm), block.Next(chest, block.Opposite(c.arm))
		iron := func(p pos) bool { return l.b.is(l.get(p), k.ironBlock) }
		beside := func(p pos) [2]pos { return [2]pos{block.Next(p, c.arm), block.Next(p, block.Opposite(c.arm))} }
		free := func(p pos) bool { return l.air(beside(p)[0]) && l.air(beside(p)[1]) }
		if iron(chest) && iron(feet) && iron(left) && iron(right) && free(p) && free(feet) {
			return torso{kind: "minecraft:iron_golem", why: "BUILD_IRONGOLEM", at: stands(feet), parts: []pos{chest, left, right, feet}, free: []pos{
				beside(p)[0], beside(p)[1], beside(feet)[0], beside(feet)[1],
			}}, true
		}
	}
	for _, down := range spines {
		chest := block.Next(p, down)
		if box, ok := l.b.copperBox(l.get(chest)); ok {
			return torso{kind: "minecraft:copper_golem", why: "BUILD_COPPERGOLEM", at: stands(p), chest: chest, box: box}, true
		}
	}
	return torso{}, false
}

// CopperOf returns the block of copper that a head at p brings to life.
func (b *Blocks) CopperOf(at *tick.Level, p geom.BlockPos) (state registry.State, ok bool) {
	l := b.of(at)
	if g, ok := l.torsoAt(p); ok && g.box != block.Air {
		return l.get(g.chest), true
	}
	return block.Air, false
}

// copperBox returns the chest that a plain block of copper becomes when a golem leaves it. It loses the wax up to 26.1.
func (b *Blocks) copperBox(s state) (state, bool) {
	name := strings.TrimPrefix(string(b.data.Blocks[b.table.Block(s)].Key), "minecraft:")
	plain := strings.TrimPrefix(name, "waxed_")
	switch plain {
	case "copper_block", "exposed_copper", "weathered_copper", "oxidized_copper":
		if b.entityNamed("minecraft:sulfur_cube") == registry.None {
			name = plain
		}
		return b.table.Find(key.MC(strings.TrimSuffix(name, "_block") + "_chest"))
	}
	return block.Air, false
}
