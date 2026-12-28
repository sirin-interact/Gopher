package publish

import (
	"encoding/binary"
	"math/bits"
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func (h *hiding) plane(v *veil, col *world.Column, i int) *plane {
	p := &h.planes[i%3]
	if p.section != i {
		p.section = i
		v.read(col, i, p)
	}
	return p
}

// read sorts the blocks of a section. Outside of the build height there is air.
func (v *veil) read(col *world.Column, i int, p *plane) {
	if i < 1 || i > len(col.Sec)-2 {
		p.solid, p.secret = world.Cells{}, world.Cells{}
		return
	}
	b := col.Blocks(i)
	b.Unpack(p.cells[:])
	if b.Bits == 0 {
		k := uint64(v.kinds[b.Single])
		for w := range p.solid {
			p.solid[w], p.secret[w] = -(k & 1), -(k >> 1 & 1)
		}
		return
	}
	for w := range p.solid {
		var solid, hidden uint64
		for j, s := range p.cells[w*64 : w*64+64] {
			k := uint64(v.kinds[s])
			solid |= k & 1 << j
			hidden |= k >> 1 & 1 << j
		}
		p.solid[w], p.secret[w] = solid, hidden
	}
}

// mayHide reports whether a section has secret blocks, or had some.
func (v *veil) mayHide(col *world.Column, i int) bool {
	b := col.Blocks(i)
	if b.Bits == 0 {
		return v.kinds[b.Single]&secret != 0
	}
	for _, s := range b.Palette {
		if v.kinds[s]&secret != 0 {
			return true
		}
	}
	return b.Palette == nil
}

// disguise returns col as clients may see it, and a column to release once that is encoded, nil when nothing is hidden.
func (w *worker) disguise(v *veil, c *cell, col *world.Column) (shown, spare *world.Column, err error) {
	h, m := w.tools(), c.mask
	if m == nil {
		m = &mask{veil: v, wrong: make([]*world.Cells, v.top+1)}
		c.mask = m
	}
	for i, d := range sides {
		m.beside[i] = v.full(geom.ChunkPos{X: c.pos.X + d.X, Z: c.pos.Z + d.Z})
	}
	for i := range h.planes {
		h.planes[i].section = -1
	}
	shown = col
	read := 0
	for i := 1; i <= v.top; i++ {
		if !v.mayHide(col, i) {
			continue
		}
		read++
		below, here, above := h.plane(v, col, i-1), h.plane(v, col, i), h.plane(v, col, i+1)
		wrong := here.secret
		inside(&wrong, &below.solid, &here.solid, &above.solid)
		v.atBorder(&wrong, &m.beside, i)
		if wrong == (world.Cells{}) {
			continue
		}
		if spare == nil {
			spare, shown = col.Dim.NewColumn(col.Pos), h.copyOf(col)
		}
		v.replace(&h.picks, &here.cells, &wrong, c.pos, i)
		if err = spare.Fill(i, &here.cells); err != nil {
			spare.Release()
			return nil, nil, err
		}
		to, from := &shown.Sec[i], &spare.Sec[i]
		to.Blocks, to.Kind, to.Single, to.NonAir, to.WithFluid = from.Blocks, from.Kind, from.Single, from.NonAir, from.WithFluid
		if m.wrong[i] == nil {
			m.wrong[i] = new(world.Cells)
		}
		for k := range wrong {
			m.wrong[i][k] |= wrong[k]
		}
	}
	w.encoded += (read + sectionsPerEncode - 1) / sectionsPerEncode
	if spare != nil && len(col.Entities) > 0 {
		clear(h.entities)
		for at, b := range col.Entities {
			if p := b.Pos; shown.Get(p.X, p.Y, p.Z) == col.Get(p.X, p.Y, p.Z) {
				h.entities[at] = b
			}
		}
		shown.Entities = h.entities
	}
	return shown, spare, nil
}

// copyOf returns a column that shares all memory with col.
func (h *hiding) copyOf(col *world.Column) *world.Column {
	sections := append(h.shadow.Sec[:0], col.Sec...)
	h.shadow = *col
	h.shadow.Sec = sections
	return &h.shadow
}

// inside keeps the cells whose neighbours in the chunk are solid. Those behind the border of the chunk count as solid.
func inside(cells, below, here, above *world.Cells) {
	const west, east = 0x0001000100010001, 0x8000800080008000
	for w := range cells {
		if cells[w] == 0 {
			continue
		}
		o := here[w]
		down, up := &here[(w-4)&63], &here[(w+4)&63]
		if w < 4 {
			down = &below[w+60]
		}
		if w >= 60 {
			up = &above[w-60]
		}
		north, south := o<<16|0xFFFF, o>>16|0xFFFF<<48
		if w&3 != 0 {
			north = o<<16 | here[w-1]>>48
		}
		if w&3 != 3 {
			south = o>>16 | here[w+1]<<48
		}
		cells[w] &= *down & *up & (o<<1 | west) & (o>>1 | east) & north & south
	}
}

// atBorder drops the cells that can be seen from the chunks around.
func (v *veil) atBorder(cells *world.Cells, beside *[4]*world.Column, section int) {
	for side, col := range beside {
		if col == nil {
			continue
		}
		for w := range cells {
			for h := cells[w] & border(side, w); h != 0; h &= h - 1 {
				if at := w<<6 | bits.TrailingZeros64(h); v.kinds[col.StateAt(section, across(side, at))]&covers == 0 {
					cells[w] &^= h & -h
				}
			}
		}
	}
}

// replace puts other blocks into the given cells. The same place gets the same block every time, so that chunks can be sent again.
func (v *veil) replace(r *rand.ChaCha8, cells *[world.Volume]uint16, wrong *world.Cells, p geom.ChunkPos, section int) {
	if v.mixed == nil {
		fill := v.fill[1]
		if v.lowest+int32(section-1)<<4 < 0 {
			fill = v.fill[0]
		}
		wrong.Each(func(i int) { cells[i] = fill })
		return
	}
	seed := v.seed
	binary.LittleEndian.PutUint32(seed[20:], uint32(p.X))
	binary.LittleEndian.PutUint32(seed[24:], uint32(p.Z))
	binary.LittleEndian.PutUint32(seed[28:], uint32(section))
	r.Seed(seed)
	n := uint64(len(v.mixed))
	if v.layers {
		var layer [16]uint16
		for y := range layer {
			layer[y] = v.mixed[r.Uint64()>>32*n>>32]
		}
		wrong.Each(func(i int) { cells[i] = layer[i>>8] })
		return
	}
	for w := range wrong {
		for part := 0; part < 64; part += 4 {
			four := r.Uint64()
			for j := part; j < part+4; j++ {
				if wrong[w]>>j&1 != 0 {
					cells[w<<6|j] = v.mixed[four&0xFFFF*n>>16]
				}
				four >>= 16
			}
		}
	}
}
