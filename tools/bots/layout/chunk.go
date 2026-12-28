package layout

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	maxChunkData = 2 << 20
	cells        = 4096
	lightBytes   = 2048
)

var (
	errChunk   = errors.New("invalid chunk")
	errHeights = errors.New("wrong height map")
)

// Heightmap types, which are also the bits of a state in Version.traits. Bit 0 marks fluids.
const (
	worldSurface    = 1
	motionBlocking  = 4
	motionNoLeaves  = 5
	hasFluid        = 1 << 0
	sentHeights     = 1<<worldSurface | 1<<motionBlocking | 1<<motionNoLeaves
	columnsPerChunk = 256
)

// Dimension is what a client has to know about a world to read its chunks.
type Dimension struct {
	MinY     int32
	Sections int32
}

func (d Dimension) Height() int32 { return d.Sections * 16 }

// Chunk holds the blocks of a chunk. It never changes, so any number of bots can share it.
type Chunk struct {
	Sections []Section // from bottom to top
}

type Section struct {
	bits    uint8 // of a cell, 0 when all cells hold the first entry of the palette
	palette []uint16
	words   []uint64
}

// At returns the state of a cell, counted by x, then z, then y.
func (s *Section) At(i int) registry.State {
	if s.bits == 0 {
		return registry.State(s.palette[0])
	}
	perWord := 64 / int(s.bits)
	v := s.words[i/perWord] >> (i % perWord * int(s.bits)) & (1<<s.bits - 1)
	if s.palette == nil {
		return registry.State(v)
	}
	return registry.State(s.palette[v])
}

// ReadChunk reads the body of level_chunk_with_light behind the position.
func (r *Reader) ReadChunk(d Dimension) (*Chunk, error) {
	heights := r.heightmaps(d)
	data := r.Bytes(maxChunkData)
	if r.Err() != nil {
		return nil, fmt.Errorf("%w: height maps: %w", errChunk, r.Err())
	}
	inner := Reader{version: r.version, sizes: r.sizes}
	inner.Reset(data)
	c := &Chunk{Sections: make([]Section, d.Sections)}
	for i := range c.Sections {
		if err := inner.section(&c.Sections[i]); err != nil {
			return nil, fmt.Errorf("%w: section %d: %w", errChunk, i, err)
		}
	}
	if err := inner.Close(); err != nil {
		return nil, fmt.Errorf("%w: sections: %w", errChunk, err)
	}
	if err := r.checkHeights(c, heights); err != nil {
		return nil, err
	}
	for range r.Len(1 << 16) {
		if err := r.blockEntity(c, d); err != nil {
			return nil, err
		}
	}
	if err := r.ReadLight(d); err != nil {
		return nil, fmt.Errorf("%w: %w", errChunk, err)
	}
	return c, nil
}

func (r *Reader) section(s *Section) error {
	nonAir, fluids := int(r.U16()), 0
	countsFluids := r.version.protocol >= mc26_1
	if countsFluids {
		fluids = int(r.U16())
	}
	if err := r.cells(s, blockCells, r.version.states); err != nil {
		return fmt.Errorf("blocks: %w", err)
	}
	var wantNonAir, wantFluids int
	r.count(s, func(v registry.State, n int) {
		if r.version.traits[v]&(1<<worldSurface) != 0 {
			wantNonAir += n
		}
		if r.version.traits[v]&hasFluid != 0 {
			wantFluids += n
		}
	})
	if nonAir != wantNonAir || countsFluids && fluids != wantFluids {
		return fmt.Errorf("announces %d blocks and %d fluids, holds %d and %d", nonAir, fluids, wantNonAir, wantFluids)
	}
	return r.biomes()
}

func (r *Reader) biomes() error {
	c := biomeCells
	if r.version.protocol < mc26_4 {
		c = olderBiomeCells
	}
	var ignored Section
	if err := r.cells(&ignored, c, r.sizes[biomeSlot]); err != nil {
		return fmt.Errorf("biomes: %w", err)
	}
	return nil
}

// ReadBiomes reads the biomes of a chunk in chunks_biomes behind the position.
func (r *Reader) ReadBiomes(d Dimension) error {
	inner := Reader{version: r.version, sizes: r.sizes}
	inner.Reset(r.Bytes(maxChunkData))
	for i := range d.Sections {
		if err := inner.biomes(); err != nil {
			return fmt.Errorf("%w: section %d: %w", errChunk, i, err)
		}
	}
	if err := inner.Close(); err != nil {
		return fmt.Errorf("%w: %w", errChunk, err)
	}
	return nil
}

var biomeSlot = slot("worldgen/biome")

// grid is a kind of palette container.
type grid struct {
	cells             int
	narrowest, widest uint8 // bits of a cell with a palette
}

var (
	blockCells      = grid{cells, 4, 8}
	biomeCells      = grid{cells, 1, 8}
	olderBiomeCells = grid{4 * 4 * 4, 1, 3}
)

// cells reads a palette container for values below limit. Containers without a palette use as many bits as the highest value needs.
func (r *Reader) cells(s *Section, c grid, limit int32) error {
	s.bits = r.U8()
	switch {
	case s.bits == 0:
		s.palette = []uint16{r.value(limit)}
		return r.Err()
	case s.bits < c.narrowest:
		return fmt.Errorf("a palette of %d bits", s.bits)
	case s.bits > c.widest:
		if s.bits = uint8(bits.Len32(uint32(max(limit, 1) - 1))); s.bits == 0 {
			return errors.New("direct values, although there is only one")
		}
	default:
		n := r.Count(1<<s.bits, 1)
		if n == 0 {
			return cmp.Or(r.Err(), errors.New("an empty palette"))
		}
		s.palette = make([]uint16, n)
		for i := range s.palette {
			s.palette[i] = r.value(limit)
		}
	}
	perWord := 64 / int(s.bits)
	raw := r.Take((c.cells + perWord - 1) / perWord * 8)
	if r.Err() != nil {
		return r.Err()
	}
	s.words = make([]uint64, len(raw)/8)
	highest := uint64(limit - 1)
	if s.palette != nil {
		highest = uint64(len(s.palette)) - 1
	}
	mask := uint64(1)<<s.bits - 1
	for i := range s.words {
		w := binary.BigEndian.Uint64(raw[8*i:])
		s.words[i] = w
		for range perWord {
			if w&mask > highest {
				return fmt.Errorf("a cell holds %d, the highest value is %d", w&mask, highest)
			}
			w >>= s.bits
		}
	}
	return nil
}

func (r *Reader) value(limit int32) uint16 {
	v := r.VarInt()
	if v < 0 || v >= limit {
		r.Fail(errRegistry)
		return 0
	}
	return uint16(v)
}

func (r *Reader) count(s *Section, f func(registry.State, int)) {
	switch {
	case s.bits == 0:
		f(registry.State(s.palette[0]), cells)
	case s.palette == nil:
		for i := range cells {
			f(s.At(i), 1)
		}
	default:
		var used [1 << 8]int
		perWord, mask, left := 64/int(s.bits), uint64(1)<<s.bits-1, cells
		for _, w := range s.words {
			for range min(perWord, left) {
				used[w&mask]++
				w >>= s.bits
			}
			left -= perWord
		}
		for i, v := range s.palette {
			f(registry.State(v), used[i])
		}
	}
}

type heightmaps [motionNoLeaves + 1][]uint64

func (r *Reader) heightmaps(d Dimension) (h heightmaps) {
	perWord := 64 / bits.Len32(uint32(d.Height()))
	size := (columnsPerChunk + perWord - 1) / perWord
	for range r.Len(len(h)) {
		kind := r.VarInt()
		if kind < 0 || kind > motionNoLeaves || sentHeights>>kind&1 == 0 || h[kind] != nil {
			r.Fail(errRange)
			return h
		}
		raw := r.Take(8 * r.Len(size))
		if len(raw) != 8*size {
			r.Fail(errRange)
			return h
		}
		h[kind] = make([]uint64, size)
		for i := range h[kind] {
			h[kind][i] = binary.BigEndian.Uint64(raw[8*i:])
		}
	}
	return h
}

// checkHeights compares the maps with the blocks below them.
func (r *Reader) checkHeights(c *Chunk, h heightmaps) error {
	width := bits.Len(uint(len(c.Sections) * 16))
	for kind, words := range h {
		if words == nil {
			if sentHeights>>kind&1 != 0 {
				return fmt.Errorf("%w: no height map of type %d", errChunk, kind)
			}
			continue
		}
		perWord := 64 / width
		for i := range columnsPerChunk {
			got := int(words[i/perWord] >> (i % perWord * width) & (1<<width - 1))
			if want := r.height(c, i, 1<<kind); got != want {
				return fmt.Errorf("%w: type %d says %d at x %d z %d, the blocks say %d", errHeights, kind, got, i&15, i>>4, want)
			}
		}
	}
	return nil
}

func (r *Reader) height(c *Chunk, column int, trait uint8) int {
	for i := len(c.Sections) - 1; i >= 0; i-- {
		s := &c.Sections[i]
		if s.bits == 0 && r.version.traits[s.palette[0]]&trait == 0 {
			continue
		}
		for y := 15; y >= 0; y-- {
			if r.version.traits[s.At(y<<8|column)]&trait != 0 {
				return i*16 + y + 1
			}
		}
	}
	return 0
}

func (r *Reader) blockEntity(c *Chunk, d Dimension) error {
	xz, y := int(r.U8()), int32(r.I16())-d.MinY
	kind := registry.ID(r.id(blockEntitySlot))
	if compoundOrNone(r); r.Err() != nil {
		return fmt.Errorf("%w: block entity: %w", errChunk, r.Err())
	}
	if y < 0 || y >= d.Height() {
		return fmt.Errorf("%w: block entity outside of the world", errChunk)
	}
	at := int(y&15)<<8 | xz&15<<4 | xz>>4
	block := r.version.data.BlockOf(c.Sections[y>>4].At(at))
	if block.Entity != kind {
		return fmt.Errorf("%w: %s has a block entity of type %d", errChunk, block.Key, kind)
	}
	return nil
}

var blockEntitySlot = slot("block_entity_type")

func light(r *Reader) { r.light(1 << 16) }

// ReadLight reads the light in light_update behind the position.
func (r *Reader) ReadLight(d Dimension) error {
	if r.light(d.Sections + 2); r.Err() != nil {
		return fmt.Errorf("light: %w", r.Err())
	}
	return nil
}

// light checks the light of a chunk with the given number of sections, the two outside of the world included.
func (r *Reader) light(sections int32) {
	var filled [4]int
	var sets [4][]byte
	for i := range sets {
		sets[i] = r.bitSet(lightBytes)
		if n := len(sets[i]); n > 0 && int32(8*n-bits.LeadingZeros8(sets[i][n-1])) > sections {
			r.Fail(errRange)
		}
		for _, b := range sets[i] {
			filled[i] += bits.OnesCount8(b)
		}
	}
	for layer := range 2 {
		for i := range min(len(sets[layer]), len(sets[layer+2])) {
			if sets[layer][i]&sets[layer+2][i] != 0 {
				r.Fail(errRange)
			}
		}
		if r.Len(int(sections)) != filled[layer] {
			r.Fail(errRange)
		}
		for range filled[layer] {
			if len(r.Bytes(lightBytes)) != lightBytes {
				r.Fail(errRange)
				return
			}
		}
	}
}
