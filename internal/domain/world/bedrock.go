package world

import "github.com/sirin-interact/gopher/internal/domain/registry"

const (
	layer        = 256 // cells
	roughBedrock = 5   // layers in which the game mixes it with other blocks
)

// LevelBedrock leaves a single layer of the bedrock at the bottom of a new column, and one of that at the top if the land has a roof
// of it. The rest becomes another solid block. The column must not be in a world yet.
func (c *Column) LevelBedrock(bedrock, other registry.State) error {
	last := (len(c.Sec)-2)*16 - 1
	if c.allOf(0, bedrock) {
		if err := c.swap(1, roughBedrock-1, bedrock, other); err != nil {
			return err
		}
	}
	for y := last; y > 2*roughBedrock; y-- {
		if y&15 == 15 && c.uniform(y>>4+1) {
			y -= 15
			continue
		}
		if c.allOf(y, bedrock) {
			return c.swap(y-roughBedrock+1, y-1, bedrock, other)
		}
		if !c.allOf(y, c.StateAt(y>>4+1, (y&15)<<8)) {
			break
		}
	}
	return nil
}

// uniform reports whether a section has only one kind of block.
func (c *Column) uniform(section int) bool { return c.Blocks(section).Bits == 0 }

// allOf reports whether a layer, counted from the lowest one, has only one kind of block.
func (c *Column) allOf(y int, s registry.State) bool {
	for i := range layer {
		if c.StateAt(y>>4+1, (y&15)<<8|i) != s {
			return false
		}
	}
	return true
}

// swap replaces a block in some layers.
func (c *Column) swap(from, to int, old, now registry.State) error {
	for section := from>>4 + 1; section <= to>>4+1; section++ {
		var cells [Volume]uint16
		c.Blocks(section).Unpack(cells[:])
		for i, v := range cells {
			if y := (section-1)<<4 | i>>8; y >= from && y <= to && registry.State(v) == old {
				cells[i] = uint16(now)
			}
		}
		if err := c.Fill(section, &cells); err != nil {
			return err
		}
	}
	return nil
}
