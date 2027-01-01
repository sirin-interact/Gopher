package game

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const bonusLoot = "minecraft:chests/spawn_bonus_chest"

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
	for _, i := range g.rand.Perm(256) {
		x, z := spawn.X&^15+int32(i&15), spawn.Z&^15+int32(i>>4)
		p := geom.BlockPos{X: x, Y: c.Height(world.MotionBlockingNoLeaves, x, z), Z: z}
		if !free(p) {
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
