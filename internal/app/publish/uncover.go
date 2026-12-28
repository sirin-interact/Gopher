package publish

import (
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Directions count the 3x3 chunks around a chunk by z, then x. The bit after them is for blocks that players touch.
const byTouch = 9

func direction(d int) (x, z int32) { return int32(d%3 - 1), int32(d/3 - 1) }

// sideOf is the index in sides of the directions that are one.
var sideOf = [9]int{-1, 2, -1, 0, -1, 1, -1, 3, -1}

// Uncover tells clients what is behind a block that somebody begins to dig. The caller has checked that it is in reach.
func (p *Publisher) Uncover(l *tick.Level, at geom.BlockPos) {
	v := p.levelOf(l).veil
	if v == nil || len(v.touched) == maxTouched || slices.Contains(v.touched, at) || v.full(at.Chunk()) == nil || v.covered(at, solid) {
		return
	}
	v.touched = append(v.touched, at)
}

// spread wakes the chunks in which the changes of col, or its arrival, may uncover something.
func (l *level) spread(col *world.Column) {
	near := l.veil.nearBorder(col)
	for d := range 9 {
		x, z := direction(d)
		c := l.cells[geom.ChunkPos{X: col.Pos.X + x, Z: col.Pos.Z + z}]
		if c == nil || c.mask == nil {
			continue
		}
		back := 8 - d // where col is from there
		side := sideOf[back]
		if near>>d&1 != 0 || side >= 0 && c.mask.beside[side] != col {
			c.mask.due |= 1 << back
			l.hit(c)
		}
	}
}

// nearBorder returns the directions in which changes are so close to the border that they concern the next chunk.
func (v *veil) nearBorder(col *world.Column) (near uint16) {
	for s := col.ChangedSections(); s != 0; s &= s - 1 {
		i := bits.TrailingZeros64(s)
		if i > v.top+1 {
			break
		}
		var rows [4]uint64
		for w, word := range col.ChangedCells(i) {
			rows[w&3] |= word
		}
		all := rows[0] | rows[1] | rows[2] | rows[3]
		west, east := all&0x0003000300030003 != 0, all&0xC000C000C000C000 != 0
		north, south := rows[0]&0xFFFFFFFF != 0, rows[3]>>32 != 0
		for d := range 9 {
			x, z := direction(d)
			if all != 0 && (x == 0 || x < 0 && west || x > 0 && east) && (z == 0 || z < 0 && north || z > 0 && south) {
				near |= 1 << d
			}
		}
	}
	return near
}

// wakeTouched wakes the chunks around the blocks that players began to dig.
func (l *level) wakeTouched() {
	for _, p := range l.veil.touched {
		for d := range 9 {
			x, z := direction(d)
			c := l.cells[geom.ChunkPos{X: (p.X + x*mostReach) >> 4, Z: (p.Z + z*mostReach) >> 4}]
			if c != nil && c.mask != nil {
				c.mask.due |= 1 << byTouch
				l.hit(c)
			}
		}
	}
}

// uncover appends the blocks of a chunk that came to light in this tick.
func (w *worker) uncover(dst []byte, c *cell) []byte {
	m, v, h := c.mask, c.mask.veil, w.tools()
	due := m.due
	m.due = 0
	if c.column != nil {
		m.sent(c.column)
	}
	if due == 0 {
		return dst
	}
	own := v.full(c.pos)
	if own == nil {
		return dst
	}
	var found uint64
	for d := range 9 {
		if due>>d&1 == 0 {
			continue
		}
		x, z := direction(d)
		col := v.full(geom.ChunkPos{X: c.pos.X + x, Z: c.pos.Z + z})
		if col == nil {
			continue
		}
		found |= m.opened(h, col, x<<4, z<<4)
		if side := sideOf[d]; side >= 0 && m.beside[side] != col {
			m.beside[side] = col
			found |= m.arrived(h, col, side)
		}
	}
	if due>>byTouch != 0 {
		for _, p := range v.touched {
			found |= m.reveal(h, p.X-c.pos.X<<4, p.Y-v.lowest+16, p.Z-c.pos.Z<<4)
		}
	}
	if found != 0 {
		c.chunk.old = true
	}
	for ; found != 0; found &= found - 1 {
		i := bits.TrailingZeros64(found)
		w.cells = w.cells[:0]
		h.shown[i].Each(func(at int) {
			w.cells = append(w.cells, out.Cell{Index: wireIndex(at), State: own.StateAt(i, at)})
		})
		h.shown[i] = world.Cells{}
		dst = w.blocks(dst, own, v.lowest>>4+int32(i)-1)
	}
	return dst
}

// sent takes the changed blocks of the chunk out of the mask, because clients get all of them.
func (m *mask) sent(col *world.Column) {
	for s := col.ChangedSections(); s != 0; s &= s - 1 {
		i := bits.TrailingZeros64(s)
		if i >= len(m.wrong) || m.wrong[i] == nil {
			continue
		}
		for k, word := range col.ChangedCells(i) {
			m.wrong[i][k] &^= word
		}
		if *m.wrong[i] == (world.Cells{}) {
			m.wrong[i] = nil
		}
	}
}

// opened reveals the blocks around every change of col that does not cover. x and z lead from the chunk of the mask to col.
func (m *mask) opened(h *hiding, col *world.Column, x, z int32) (found uint64) {
	for s := col.ChangedSections(); s != 0; s &= s - 1 {
		i := bits.TrailingZeros64(s)
		if i > m.veil.top+1 {
			break
		}
		near := m.near(i)
		if near == 0 {
			continue // clients know everything there
		}
		col.ChangedCells(i).Each(func(at int) {
			if near>>(at>>8)&1 != 0 && m.veil.kinds[col.StateAt(i, at)]&covers == 0 {
				found |= m.reveal(h, int32(at&15)+x, int32(i<<4|at>>8), int32(at>>4&15)+z)
			}
		})
	}
	return found
}

// near has a bit for every layer of a section from which an opening can reach a block that clients may have wrong.
func (m *mask) near(section int) (layers uint16) {
	for y := range 16 {
		for up := section<<4 + y - mostReach; up <= section<<4+y+mostReach; up++ {
			if i := up >> 4; i < len(m.wrong) && m.wrong[i] != nil && [4]uint64(m.wrong[i][up&15<<2:]) != [4]uint64{} {
				layers |= 1 << y
				break
			}
		}
	}
	return layers
}

// arrived reveals the blocks at the border to a chunk that has just come.
func (m *mask) arrived(h *hiding, col *world.Column, side int) (found uint64) {
	for i, wrong := range m.wrong {
		if wrong == nil {
			continue
		}
		for k := range wrong {
			for b := wrong[k] & border(side, k); b != 0; b &= b - 1 {
				at := k<<6 | bits.TrailingZeros64(b)
				if m.veil.kinds[col.StateAt(i, across(side, at))]&covers == 0 {
					wrong[k] &^= b & -b
					setBit(&h.shown[i], at)
					found |= 1 << i
				}
			}
		}
	}
	return found
}

// reveal takes what is close to a place out of the mask. y counts from the section below the world.
func (m *mask) reveal(h *hiding, x, y, z int32) (found uint64) {
	if x < -mostReach || z < -mostReach || x > 15+mostReach || z > 15+mostReach {
		return 0
	}
	for _, d := range m.veil.reach {
		x, y, z := x+d.X, y+d.Y, z+d.Z
		i := int(y >> 4)
		if uint32(x) > 15 || uint32(z) > 15 || i < 1 || i >= len(m.wrong) || m.wrong[i] == nil {
			continue
		}
		if at := int(y&15<<8 | z<<4 | x); m.wrong[i].Has(at) {
			m.wrong[i][at>>6] &^= 1 << (at & 63)
			setBit(&h.shown[i], at)
			found |= 1 << i
		}
	}
	return found
}
