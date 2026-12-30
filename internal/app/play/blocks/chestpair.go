package blocks

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// joinedChest makes a chest a half of a single one beside it that faces the same way.
func (l *level) joinedChest(p pos, s state) state {
	t := l.b.table
	way := t.Facing(s)
	for i, side := range [...]face{block.Right(way), block.Left(way)} {
		other := l.get(block.Next(p, side))
		if l.kind(other).is(chest) && l.sameChest(s, other) && t.Get(other, block.Type) == block.ChestSingle && t.Facing(other) == way {
			return t.With(l.b.mixedChest(s, other), block.Type, [...]int{block.ChestLeft, block.ChestRight}[i])
		}
	}
	return s
}

// mixedChest is s as a half of a double chest with other: copper is as new as the newer half, and has wax only when both do.
func (b *Blocks) mixedChest(s, other state) state {
	x, y := b.table.Block(s), b.table.Block(other)
	if x == y {
		return s
	}
	xName, xWaxed := strings.CutPrefix(strings.TrimPrefix(string(b.data.Blocks[x].Key), "minecraft:"), "waxed_")
	yName, yWaxed := strings.CutPrefix(strings.TrimPrefix(string(b.data.Blocks[y].Key), "minecraft:"), "waxed_")
	for _, name := range [...]string{"copper_chest", "exposed_copper_chest", "weathered_copper_chest", "oxidized_copper_chest"} {
		if name != xName && name != yName {
			continue
		}
		if xWaxed && yWaxed {
			name = "waxed_" + name
		}
		if to, ok := b.table.Find(key.MC(name)); ok {
			return b.table.Copy(s, to)
		}
	}
	return s
}
