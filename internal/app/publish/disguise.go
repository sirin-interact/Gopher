package publish

import (
	"encoding/binary"
	"hash/maphash"
	"math/bits"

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
		v.replace(&here.cells, &wrong, c.pos, i)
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

// copyOf returns a column that shares all memory with col. It has only what clients get, as others may write to the rest meanwhile.
func (h *hiding) copyOf(col *world.Column) *world.Column {
	h.shadow = world.Column{Pos: col.Pos, Dim: col.Dim, Status: col.Status, Sec: append(h.shadow.Sec[:0], col.Sec...), Heights: col.Heights, Entities: col.Entities}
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
func (v *veil) replace(cells *[world.Volume]uint16, wrong *world.Cells, p geom.ChunkPos, section int) {
	if v.mixed == nil {
		fill := v.fill[1]
		if v.lowest+int32(section-1)<<4 < 0 {
			fill = v.fill[0]
		}
		wrong.Each(func(i int) { cells[i] = fill })
		return
	}
	var pos [12]byte
	binary.LittleEndian.PutUint32(pos[:], uint32(p.X))
	binary.LittleEndian.PutUint32(pos[4:], uint32(p.Z))
	binary.LittleEndian.PutUint32(pos[8:], uint32(section))
	seed := maphash.Bytes(v.seed, pos[:])
	n := uint64(len(v.mixed))
	pick := func(x uint64) uint16 { return v.mixed[x&0xFFFF*n>>16] }
	var layer [16]uint16
	if v.layers {
		for y := range layer {
			layer[y] = v.mixed[mixPosition(seed+uint64(y))>>32*n>>32]
		}
	}
	for w, word := range wrong {
		if word == 0 {
			continue
		}
		dst := cells[w*64 : w*64+64]
		if v.layers {
			fillWord(dst, word, layer[w>>2])
			continue
		}
		// Four neighbours share a hash. A partial word uses the same 16 bits
		// for each cell as a full word, even when earlier cells were skipped.
		base := seed + uint64(w*64)
		if word == ^uint64(0) {
			for i := 0; i < 64; i += 4 {
				four := mixPosition(base + uint64(i))
				dst[i] = pick(four)
				dst[i+1] = pick(four >> 16)
				dst[i+2] = pick(four >> 32)
				dst[i+3] = pick(four >> 48)
			}
			continue
		}
		for ; word != 0; word &= word - 1 {
			i := bits.TrailingZeros64(word)
			four := mixPosition(base + uint64(i&^3))
			dst[i] = pick(four >> (16 * (i & 3)))
		}
	}
}

// mixPosition applies the SplitMix64 finalizer to a position in a seeded section.
func mixPosition(x uint64) uint64 {
	x = (x ^ x>>30) * 0xBF58476D1CE4E5B9
	x = (x ^ x>>27) * 0x94D049BB133111EB
	return x ^ x>>31
}

// fillWord gives the marked cells of a layer the same block.
func fillWord(dst []uint16, word uint64, fill uint16) {
	if word == ^uint64(0) {
		for i := 0; i < 64; i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = fill, fill, fill, fill
		}
		return
	}
	for ; word != 0; word &= word - 1 {
		dst[bits.TrailingZeros64(word)] = fill
	}
}
