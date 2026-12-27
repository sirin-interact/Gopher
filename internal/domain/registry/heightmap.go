package registry

import "slices"

const (
	heightmapSurface  uint8 = 1<<0 | 1<<1
	heightmapFloor    uint8 = 1<<2 | 1<<3
	heightmapBlocking uint8 = 1 << 4
	heightmapNoLeaves uint8 = 1 << 5
)

// HeightmapMasks returns for every state one bit per heightmap type id that counts the state as ground.
func (d *Data) HeightmapMasks() []uint8 {
	tags := d.Tags["minecraft:block"]
	blocking, tagged := tags["minecraft:blocks_motion_in_heightmap"]
	blockingNoLeaves, leaves := tags["minecraft:blocks_motion_in_heightmap_no_leaves"], tags["minecraft:leaves"]
	in := func(tag []ID, block ID) bool {
		_, ok := slices.BinarySearch(tag, block)
		return ok
	}
	masks := make([]uint8, len(d.States))
	for i := range d.States {
		s := &d.States[i]
		wet := s.Fluid != 0
		var ground, noLeaves bool
		if tagged {
			ground, noLeaves = in(blocking, s.Block), wet || in(blockingNoLeaves, s.Block)
		} else {
			// Versions without the tags decide by class and never count leaves, not even waterlogged ones.
			class := d.Blocks[s.Block].Class
			ground = s.Flags&Solid != 0 && class != "WebBlock" && class != "BambooSaplingBlock"
			noLeaves = (ground || wet) && !in(leaves, s.Block)
		}
		if s.Flags&Air == 0 {
			masks[i] |= heightmapSurface
		}
		if ground {
			masks[i] |= heightmapFloor
		}
		if ground || wet {
			masks[i] |= heightmapBlocking
		}
		if noLeaves {
			masks[i] |= heightmapNoLeaves
		}
	}
	return masks
}
