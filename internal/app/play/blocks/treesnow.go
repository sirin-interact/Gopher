package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const snowMelts = 10 // light of lamps from which on no snow lies

// TreeSnow returns what lays snow on the trees of new land and on the ground below them, where the game has left it out. It follows
// the tags as they are now, and it gets colder above the sea. Any goroutine may call it.
func (b *Blocks) TreeSnow(sea int32) func(*world.Column) error {
	t, climate, snow, leaves, never, always := b.table, b.known.climate, b.known.snow, b.tags.Leaves, b.tags.NoSnow, b.tags.SnowAnyway
	return func(c *world.Column) error {
		if snow == block.Air {
			return nil
		}
		changes := map[int]map[int]state{} // by section and cell
		put := func(x, y, z int32, s state) {
			rel := y - c.Dim.MinY
			section := int(rel>>4) + 1
			if changes[section] == nil {
				changes[section] = map[int]state{}
			}
			changes[section][int(rel&15)<<8|int(z)<<4|int(x)] = s
		}
		for i := range int32(256) {
			x, z := i&15, i>>4
			for y := c.Height(world.WorldSurface, x, z); y > c.Dim.MinY && y < c.Dim.MinY+int32(len(c.Sec)-2)*16; y-- {
				here, below := c.Get(x, y, z), c.Get(x, y-1, z)
				if !t.Any(here, registry.Air) {
					if t.In(here, leaves) || t.Block(here) == t.Block(snow) {
						continue
					}
					break
				}
				if t.Any(below, registry.Air) || !bearsSnow(t, below, never, always) || c.LightAt(world.Glow, x, y, z) >= snowMelts {
					continue
				}
				if !climate(c.Biome(x, y, z)).Snows(c.Pos.X<<4|x, y, c.Pos.Z<<4|z, sea) {
					continue
				}
				put(x, y, z, snow)
				if t.Has(below, block.Snowy) {
					put(x, y-1, z, t.Put(below, block.Snowy, true))
				}
			}
		}
		if len(changes) == 0 {
			return nil
		}
		for section, cells := range changes {
			var all [world.Volume]uint16
			c.Blocks(section).Unpack(all[:])
			for at, s := range cells {
				all[at] = uint16(s)
			}
			if err := c.Fill(section, &all); err != nil {
				return err
			}
		}
		c.BuildHeights()
		return nil
	}
}
