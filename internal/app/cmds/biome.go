package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const biomeRegistry = "minecraft:worldgen/biome"

// biomeCell is how many blocks along each side share a biome.
func (c *Commands) biomeCell() int32 {
	if c.env.Data.BiomeSize == 4096 {
		return 1
	}
	return 4
}

func (c *Commands) addBiomes() {
	if c.env.Repaint == nil {
		return
	}
	run := c.inLevel(c.fillBiome)
	c.add(builtin("fillbiome", command.Gamemaster).Then(command.Arg("from", command.BlockPos()).Then(command.Arg("to", command.BlockPos()).Then(
		command.Arg("biome", command.Entry(c.env.Data, biomeRegistry)).Do(run).Then(
			command.Word("replace").Then(command.Arg("filter", command.Entries(c.env.Data, biomeRegistry)).Do(run)))))))
}

func (c *Commands) fillBiome(src *Source, line *command.Context) (int, error) {
	from, err := c.loaded(src, line, "from")
	if err != nil {
		return 0, err
	}
	to, err := c.loaded(src, line, "to")
	if err != nil {
		return 0, err
	}
	cell := c.biomeCell()
	low, high := boxOf(cellOf(from, cell), cellOf(to, cell))
	limit := int32(defaultFillLimit)
	if c.env.Rules != nil {
		limit = c.env.Rules.Rule(src.Level, "minecraft:max_block_modifications")
	}
	size := uint64(high.X-low.X+1) * uint64(high.Y-low.Y+1) * uint64(high.Z-low.Z+1)
	if size > uint64(max(limit, 0)) {
		return 0, command.Fail("commands.fillbiome.toobig", limit, size)
	}
	for x := low.X >> 4; x <= high.X>>4; x++ {
		for z := low.Z >> 4; z <= high.Z>>4; z++ {
			if src.Level.Blocks.Column(geom.ChunkPos{X: x, Z: z}) == nil {
				return 0, command.Fail("argument.pos.unloaded")
			}
		}
	}
	if !c.work(int(size/uint64(cell*cell*cell)/filledPerWork) + 1) {
		return 0, errVoid
	}
	filter, filtered := command.Optional[[]registry.ID](line, "filter")
	next, n := command.Value[registry.ID](line, "biome"), 0
	strict := c.env.Lang.Has("commands.fillbiome.no_changes") // from 26.3 on what has the biome already does not count
	for x := low.X >> 4; x <= high.X>>4; x++ {
		for z := low.Z >> 4; z <= high.Z>>4; z++ {
			fits, changed := paint(src.Level.Blocks.Column(geom.ChunkPos{X: x, Z: z}), low, high, cell, next, func(was registry.ID) bool {
				return !filtered || slices.Contains(filter, was)
			})
			if n += changed; !strict {
				n += fits - changed
			}
			if changed > 0 {
				c.env.Repaint(src.Level, geom.ChunkPos{X: x, Z: z})
			}
		}
	}
	if n == 0 && strict {
		return 0, command.Fail("commands.fillbiome.no_changes")
	}
	c.report(src, "commands.fillbiome.success.count", n, low.X, low.Y, low.Z, high.X, high.Y, high.Z)
	return n, nil
}

// cellOf returns the lowest corner of the cell around a block.
func cellOf(p geom.BlockPos, cell int32) geom.BlockPos {
	return geom.BlockPos{X: p.X &^ (cell - 1), Y: p.Y &^ (cell - 1), Z: p.Z &^ (cell - 1)}
}

// paint gives the cells of a box that lie in a column another biome. It returns how many fit, and how many of these are different then.
func paint(col *world.Column, low, high geom.BlockPos, cell int32, next registry.ID, fits func(registry.ID) bool) (fit, changed int) {
	x0, z0 := col.Pos.X<<4, col.Pos.Z<<4
	for x := max(low.X, x0); x <= min(high.X, x0+15); x += cell {
		for z := max(low.Z, z0); z <= min(high.Z, z0+15); z += cell {
			for y := low.Y; y <= high.Y; y += cell {
				was := col.Biome(x, y, z)
				if !fits(was) {
					continue
				}
				if fit++; was != next && col.SetBiome(x, y, z, next) {
					changed++
				}
			}
		}
	}
	col.Dirty = col.Dirty || changed > 0
	return fit, changed
}
