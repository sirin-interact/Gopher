package blocks

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// placedHead looks for the body of a golem below a carved pumpkin.
func placedHead(l *level, p pos, s, old state, _ bool) {
	if l.kind(old).placed != nil && l.b.data.Blocks[l.kind(old).id].Class == l.b.data.Blocks[l.kind(s).id].Class {
		return
	}
	if g, ok := l.bodyBelow(p); ok && l.assemble(g.kind, g.at, g.why) {
		l.takeApart(append([]pos{p}, g.parts...)...)
		if g.box != block.Air {
			l.set(block.Next(p, geom.Down), l.b.table.Turn(g.box, l.b.table.Facing(s)), notify)
			l.sound(p, l.b.sounds.GolemRises, 1, 1, 0)
		}
	}
}

// torso is a golem that only lacks its head.
type torso struct {
	kind  key.Key
	why   string
	at    geom.Vec3
	parts []pos // that go with it
	box   state // what is left of its chest, air for nothing
}

func (l *level) bodyBelow(p pos) (torso, bool) {
	k := &l.b.known
	chest, feet := block.Next(p, geom.Down), block.Far(p, geom.Down, 2)
	at := geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) - 1.95, Z: float64(p.Z) + 0.5}
	if l.b.is(l.get(chest), k.snowBlock) && l.b.is(l.get(feet), k.snowBlock) {
		return torso{kind: "minecraft:snow_golem", why: "BUILD_SNOWMAN", at: at, parts: []pos{chest, feet}}, true
	}
	if l.b.is(l.get(chest), k.ironBlock) && l.b.is(l.get(feet), k.ironBlock) {
		for _, side := range [2]face{geom.East, geom.South} {
			left, right := block.Next(chest, side), block.Next(chest, block.Opposite(side))
			free := func(row pos) bool {
				return l.air(block.Next(row, side)) && l.air(block.Next(row, block.Opposite(side)))
			}
			if l.b.is(l.get(left), k.ironBlock) && l.b.is(l.get(right), k.ironBlock) && free(p) && free(feet) {
				return torso{kind: "minecraft:iron_golem", why: "BUILD_IRONGOLEM", at: at, parts: []pos{chest, left, right, feet}}, true
			}
		}
	}
	if box, ok := l.b.copperBox(l.get(chest)); ok {
		at.Y = float64(p.Y) + 0.05
		return torso{kind: "minecraft:copper_golem", why: "BUILD_COPPERGOLEM", at: at, box: box}, true
	}
	return torso{}, false
}

// assemble lets a golem appear, in versions that have it.
func (l *level) assemble(kind key.Key, at geom.Vec3, why string) bool {
	return l.b.entityNamed(kind) != registry.None && l.b.env.Beings.Hatch(l.Level, kind, at, why)
}

func (l *level) takeApart(places ...pos) {
	for _, p := range places {
		s := l.get(p)
		l.set(p, block.Air, rigid)
		l.b.showBreak(l, p, s, 0)
	}
	for _, p := range places {
		l.around(p, registry.None, noFace)
	}
}

// copperBox returns the chest that a plain block of copper becomes when a golem leaves it.
func (b *Blocks) copperBox(s state) (state, bool) {
	name := strings.TrimPrefix(string(b.data.Blocks[b.table.Block(s)].Key), "minecraft:")
	plain := strings.TrimPrefix(name, "waxed_")
	switch plain {
	case "copper_block", "exposed_copper", "weathered_copper", "oxidized_copper":
		return b.table.Find(key.MC(strings.TrimSuffix(name, "_block") + "_chest"))
	}
	return block.Air, false
}
