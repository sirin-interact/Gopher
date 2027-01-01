package feature

import "math/bits"

// Places of a drawing that are no blocks.
const (
	Hole   State = 0xFFFF // stays as it is
	Hollow State = 0xFFFE // becomes cave air where there is something
)

// Lay puts a box of blocks, given by y, z and x, into the middle chunk and leaves out what lies outside of it. It is much faster than Set
// for each block, since it looks for the chunk once and at the height maps once for each column.
func (a *Area) Lay(x, y, z, wide, tall, deep int32, cells []State) {
	c := a.Chunks[4]
	left, back := c.X<<4, c.Z<<4
	x0, x1 := max(x, left), min(x+wide, left+16)
	y0, y1 := max(y, a.Bottom+1), min(y+tall, a.Top)
	z0, z1 := max(z, back), min(z+deep, back+16)
	if x0 >= x1 || y0 >= y1 || z0 >= z1 {
		return
	}
	if len(c.Tiles) > 0 {
		a.clearTiles(c, func(t *Tile) bool {
			if t.X < x0 || t.X >= x1 || t.Y < y0 || t.Y >= y1 || t.Z < z0 || t.Z >= z1 {
				return false
			}
			s := cells[((t.Y-y)*deep+t.Z-z)*wide+t.X-x]
			return s == Hollow || s != Hole && a.Block(s) != a.Block(a.Get(t.X, t.Y, t.Z))
		})
	}
	n := x1 - x0
	for h := y0; h < y1; h++ {
		for w := z0; w < z1; w++ {
			from := cells[((h-y)*deep+w-z)*wide+x0-x:][:n]
			to := c.States[(h-a.Bottom)<<8|(w&15)<<4|x0&15:][:n]
			for i, s := range from {
				if s < Hollow {
					to[i] = s
				} else if s == Hollow && !a.IsAir(to[i]) {
					to[i] = a.CaveAir
				}
			}
		}
	}
	for w := z0; w < z1; w++ {
		for i := x0; i < x1; i++ {
			a.remeasure(c, (w&15)<<4|i&15, y1)
		}
	}
}

func (a *Area) clearTiles(c *Chunk, gone func(t *Tile) bool) {
	l := c.Tiles[:0]
	for i := range c.Tiles {
		if !gone(&c.Tiles[i]) {
			l = append(l, c.Tiles[i])
		}
	}
	c.Tiles = l
}

// remeasure finds the heights of a column again after changes below a height. Where something counts at that height or above, nothing changes.
func (a *Area) remeasure(c *Chunk, column, below int32) {
	left := uint8(0)
	for kinds := uint8(living); kinds != 0; kinds &= kinds - 1 {
		if kind := bits.TrailingZeros8(kinds); c.Heights[kind][column] <= below {
			left |= 1 << kind
		}
	}
	for y := below - 1; left != 0; y-- {
		if y < a.Bottom {
			for ; left != 0; left &= left - 1 {
				c.Heights[bits.TrailingZeros8(left)][column] = a.Bottom
			}
			return
		}
		for found := a.counts(c.States[(y-a.Bottom)<<8|column]) & left; found != 0; found &= found - 1 {
			kind := bits.TrailingZeros8(found)
			c.Heights[kind][column] = y + 1
			left &^= 1 << kind
		}
	}
}

// Pillar puts a block at a place of the middle chunk and below it, for as long as the ground is soft.
func (a *Area) Pillar(x, y, z int32, s State, soft *Set) {
	c := a.Chunks[4]
	if x>>4 != c.X || z>>4 != c.Z || y >= a.Top {
		return
	}
	column, h := z&15<<4|x&15, y
	for ; h > a.Bottom+1; h-- {
		at := &c.States[(h-a.Bottom)<<8|column]
		if !soft.Has(*at) {
			break
		}
		*at = s
	}
	if h < y {
		a.remeasure(c, column, y+1)
	}
}

// Stack fills a column from a height to below another with one state that holds nothing. It looks for the chunk and at the height maps only once.
func (a *Area) Stack(x, z, from, to int32, s State) {
	c := a.chunk(x, z)
	from, to = max(from, a.Bottom), min(to, a.Top)
	if c == nil || from >= to {
		return
	}
	if len(c.Tiles) > 0 {
		a.clearTiles(c, func(t *Tile) bool { return t.X == x && t.Z == z && t.Y >= from && t.Y < to })
	}
	column := z&15<<4 | x&15
	for i := int(from-a.Bottom)<<8 | int(column); i < int(to-a.Bottom)<<8; i += 256 {
		c.States[i] = s
	}
	now := a.counts(s)
	for kinds := uint8(living); kinds != 0; kinds &= kinds - 1 {
		kind := bits.TrailingZeros8(kinds)
		top := &c.Heights[kind][column]
		if now>>kind&1 != 0 {
			*top = max(*top, to)
		} else if *top > from && *top <= to {
			h := from
			for h > a.Bottom && a.counts(c.States[(h-1-a.Bottom)<<8|column])>>kind&1 == 0 {
				h--
			}
			*top = h
		}
	}
}
