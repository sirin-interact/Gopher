package game

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	bonusLoot  = "minecraft:chests/spawn_bonus_chest"
	bonusDepth = 16 // blocks above and below the spawn in which the chest has to be under a roof
)

// roofed reports whether the highest block of a dimension is no place for players, as in the Nether.
func (g *Game) roofed(d *world.Dimension) bool {
	types := g.data.Reg["minecraft:dimension_type"]
	if types == nil || d.Type < 0 || int(d.Type) >= len(types.Values) {
		return false
	}
	roof, _ := types.Values[d.Type].Bool("has_ceiling")
	return roof
}

// putBonusChest puts the chest for the first players somewhere near the spawn of a new world, with torches around it.
func (g *Game) putBonusChest(l *tick.Level, spawn geom.BlockPos) {
	table := g.blocks.Table()
	chest, isChest := table.Find("minecraft:chest")
	torch, isTorch := table.Find("minecraft:torch")
	c := l.Blocks.Column(spawn.Chunk())
	if c == nil || !isChest {
		return
	}
	free := func(p geom.BlockPos) bool {
		here, ok := l.Blocks.Get(p)
		below, _ := l.Blocks.Get(block.Next(p, geom.Down))
		return ok && table.Any(here, registry.Air) && table.Any(below, registry.Conducts)
	}
	roofed := g.roofed(l.Dim)
	floor := func(x, z int32) (p geom.BlockPos, ok bool) {
		p = geom.BlockPos{X: x, Y: c.Height(world.MotionBlockingNoLeaves, x, z), Z: z}
		if !roofed {
			return p, free(p)
		}
		for far := range int32(bonusDepth) {
			for _, y := range [...]int32{spawn.Y - far, spawn.Y + far} {
				p.Y = y
				if above, _ := l.Blocks.Get(block.Next(p, geom.Up)); free(p) && table.Any(above, registry.Air) { // or the chest stays shut
					return p, true
				}
			}
		}
		return p, false
	}
	for _, i := range g.rand.Perm(256) {
		p, ok := floor(spawn.X&^15+int32(i&15), spawn.Z&^15+int32(i>>4))
		if !ok {
			continue
		}
		g.blocks.Set(l, p, chest, true)
		g.blocks.SetEntityData(l, p, nbt.NewCompound().Put("LootTable", bonusLoot).Put("LootTableSeed", g.rand.Int64()))
		for _, side := range block.Sides {
			if at := block.Next(p, side); isTorch && free(at) {
				g.blocks.Set(l, at, torch, true)
			}
		}
		return
	}
	g.log.Warnf("There is no room for the bonus chest near the spawn")
}
