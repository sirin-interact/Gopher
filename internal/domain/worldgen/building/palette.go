package building

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// palette holds the states of the blocks that the structures place by name. Every one of them is read once, when the
// planner learns, so that nothing has to parse a name while a piece is put into a chunk.
type palette struct {
	cobblestone uint16 // what a mansion stands on
	caveAir     uint16

	oakPlanks, oakLog, oakFence             uint16 // of a mineshaft of one kind of wood
	darkOakPlanks, darkOakLog, darkOakFence uint16

	ironChain, cobweb, rail, wallTorch uint16 // of a mineshaft
	lava                               uint16

	spawner           uint16 // of a mineshaft
	ladder, snowBlock uint16 // of an igloo
	driedGhast        uint16 // of a fossil

	chest, water uint16 // of an ocean ruin
	sand         uint16 // of a buried treasure

	crackedStoneBricks, mossyStoneBricks, cryingObsidian uint16 // of an old portal
	mossyStoneBrickSlab, mossyStoneBrickWall             uint16
	stoneBrickStairs, mossyStoneBrickStairs              uint16
	stoneSlab, stoneBrickSlab                            uint16

	obsidian, netherrack, magmaBlock, vine, jungleLeaves uint16 // of a portal
}

// newPalette reads all the names of a palette. It returns an error for a name that the version does not have.
func newPalette(b *feature.Book) (palette, error) {
	p := palette{}
	for _, e := range [...]struct {
		dst  *uint16
		name string
	}{
		{&p.cobblestone, "cobblestone"},
		{&p.caveAir, "cave_air"},
		{&p.oakPlanks, "oak_planks"},
		{&p.oakLog, "oak_log"},
		{&p.oakFence, "oak_fence"},
		{&p.darkOakPlanks, "dark_oak_planks"},
		{&p.darkOakLog, "dark_oak_log"},
		{&p.darkOakFence, "dark_oak_fence"},
		{&p.ironChain, "iron_chain"},
		{&p.cobweb, "cobweb"},
		{&p.rail, "rail"},
		{&p.wallTorch, "wall_torch"},
		{&p.lava, "lava"},
		{&p.spawner, "spawner"},
		{&p.ladder, "ladder"},
		{&p.snowBlock, "snow_block"},
		{&p.driedGhast, "dried_ghast"},
		{&p.chest, "chest"},
		{&p.water, "water"},
		{&p.sand, "sand"},
		{&p.crackedStoneBricks, "cracked_stone_bricks"},
		{&p.mossyStoneBricks, "mossy_stone_bricks"},
		{&p.cryingObsidian, "crying_obsidian"},
		{&p.mossyStoneBrickSlab, "mossy_stone_brick_slab"},
		{&p.mossyStoneBrickWall, "mossy_stone_brick_wall"},
		{&p.stoneBrickStairs, "stone_brick_stairs"},
		{&p.mossyStoneBrickStairs, "mossy_stone_brick_stairs"},
		{&p.stoneSlab, "stone_slab"},
		{&p.stoneBrickSlab, "stone_brick_slab"},
		{&p.obsidian, "obsidian"},
		{&p.netherrack, "netherrack"},
		{&p.magmaBlock, "magma_block"},
		{&p.vine, "vine"},
		{&p.jungleLeaves, "jungle_leaves"},
	} {
		if err := p.read(b, e.dst, e.name); err != nil {
			return p, err
		}
	}
	return p, nil
}

// read is one name of a palette.
func (p *palette) read(b *feature.Book, dst *uint16, name string) error {
	s, err := b.Parse("minecraft:" + name)
	if err != nil {
		return fmt.Errorf("a structure needs %s: %w", name, err)
	}
	*dst = uint16(s)
	return nil
}
