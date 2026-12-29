package blocks

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// placedHead looks for the body of a golem below a carved pumpkin.
func placedHead(l *level, p pos, s, old state, _ bool) {
	if l.kind(old).placed != nil && l.b.data.Blocks[l.kind(old).id].Class == l.b.data.Blocks[l.kind(s).id].Class {
		return
	}
	k := &l.b.known
	chest, feet := block.Next(p, geom.Down), block.Far(p, geom.Down, 2)
	feetAt := geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) - 1.95, Z: float64(p.Z) + 0.5}
	if l.b.is(l.get(chest), k.snowBlock) && l.b.is(l.get(feet), k.snowBlock) {
		if l.assemble("minecraft:snow_golem", feetAt, "BUILD_SNOWMAN") {
			l.takeApart(p, chest, feet)
		}
		return
	}
	if l.b.is(l.get(chest), k.ironBlock) && l.b.is(l.get(feet), k.ironBlock) {
		for _, side := range [2]face{geom.East, geom.South} {
			left, right := block.Next(chest, side), block.Next(chest, block.Opposite(side))
			free := func(row pos) bool {
				return l.air(block.Next(row, side)) && l.air(block.Next(row, block.Opposite(side)))
			}
			if l.b.is(l.get(left), k.ironBlock) && l.b.is(l.get(right), k.ironBlock) && free(p) && free(feet) {
				if l.assemble("minecraft:iron_golem", feetAt, "BUILD_IRONGOLEM") {
					l.takeApart(p, chest, left, right, feet)
				}
				return
			}
		}
	}
	if box, ok := l.b.copperBox(l.get(chest)); ok {
		if l.assemble("minecraft:copper_golem", geom.Vec3{X: feetAt.X, Y: float64(p.Y) + 0.05, Z: feetAt.Z}, "BUILD_COPPERGOLEM") {
			l.takeApart(p)
			l.set(chest, l.b.table.Turn(box, l.b.table.Facing(s)), notify)
		}
	}
}

// assemble lets a golem appear, in versions that have it.
func (l *level) assemble(kind key.Key, at geom.Vec3, why string) bool {
	if l.b.entityNamed(kind) == registry.None || !l.b.env.Beings.Hatch(l.Level, kind, at, why) {
		return false
	}
	var made being
	l.Ents.InBox(geom.AABB{Min: geom.Vec3{X: at.X - 1, Y: at.Y - 1, Z: at.Z - 1}, Max: geom.Vec3{X: at.X + 1, Y: at.Y + 1, Z: at.Z + 1}}, func(e being) bool {
		if e.Type == l.b.entityNamed(kind) {
			made = e
		}
		return made == nil
	})
	if made != nil {
		const near = 5
		for _, p := range slices.Clone(l.playersIn(entity.Grow(made.Body.Box(), near, near, near))) {
			l.b.env.Feats.Tell(p, feat.Feat{Kind: "minecraft:summoned_entity", Entity: made})
		}
	}
	return true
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
