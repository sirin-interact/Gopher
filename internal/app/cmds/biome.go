package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	biomeRegistry = "minecraft:worldgen/biome"
	biomeCell     = 4 // blocks along each side that share a biome
)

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
	low, high := boxOf(cellOf(from), cellOf(to))
	limit := int32(defaultFillLimit)
	if c.env.Rules != nil {
		limit = c.env.Rules.Rule(src.Level, "minecraft:max_block_modifications")
	}
	if size := uint64(high.X-low.X+1) * uint64(high.Y-low.Y+1) * uint64(high.Z-low.Z+1); size > uint64(max(limit, 0)) {
		return 0, command.Fail("commands.fillbiome.toobig", limit, size)
	}
	for x := low.X >> 4; x <= high.X>>4; x++ {
		for z := low.Z >> 4; z <= high.Z>>4; z++ {
			if src.Level.Blocks.Column(geom.ChunkPos{X: x, Z: z}) == nil {
				return 0, command.Fail("argument.pos.unloaded")
			}
		}
	}
	filter, filtered := command.Optional[[]registry.ID](line, "filter")
	next, n := command.Value[registry.ID](line, "biome"), 0
	touched := map[geom.ChunkPos]bool{}
	for x := low.X; x <= high.X; x += biomeCell {
		for z := low.Z; z <= high.Z; z += biomeCell {
			at := geom.BlockPos{X: x, Z: z}.Chunk()
			col := src.Level.Blocks.Column(at)
			for y := low.Y; y <= high.Y; y += biomeCell {
				was := col.Biome(x, y, z)
				if filtered && !slices.Contains(filter, was) || !paint(src.Level, geom.BlockPos{X: x, Y: y, Z: z}, next) {
					continue
				}
				n++
				touched[at] = true
			}
		}
	}
	if n == 0 && c.env.Lang.Has("commands.fillbiome.no_changes") {
		return 0, command.Fail("commands.fillbiome.no_changes")
	}
	for at := range touched {
		c.env.Repaint(src.Level, at)
	}
	c.report(src, "commands.fillbiome.success.count", n, low.X, low.Y, low.Z, high.X, high.Y, high.Z)
	return n, nil
}

// cellOf returns the lowest corner of the cell around a block.
func cellOf(p geom.BlockPos) geom.BlockPos {
	return geom.BlockPos{X: p.X &^ (biomeCell - 1), Y: p.Y &^ (biomeCell - 1), Z: p.Z &^ (biomeCell - 1)}
}

// paint gives a cell a biome.
func paint(l *tick.Level, at geom.BlockPos, biome registry.ID) (changed bool) {
	c := l.Blocks.Column(at.Chunk())
	for x := range int32(biomeCell) {
		for y := range int32(biomeCell) {
			for z := range int32(biomeCell) {
				if c.Biome(at.X+x, at.Y+y, at.Z+z) != biome {
					changed = c.SetBiome(at.X+x, at.Y+y, at.Z+z, biome) || changed
				}
			}
		}
	}
	c.Dirty = c.Dirty || changed
	return changed
}
