// Package worldtest reads worlds from a directory in the way another process does. It only knows the numbers that one is given.
package worldtest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sync/atomic"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var constants = func() map[string]int {
	m := map[string]int{}
	for _, c := range world.DirectoryConstants() {
		m[c.Name] = int(c.Value)
	}
	return m
}()

// of panics for a name that does not exist, because a test would not notice a zero.
func of(name string) int {
	v, ok := constants[name]
	if !ok {
		panic("no constant " + name)
	}
	return v
}

var (
	place, placeTurn, placeRows     = of("PLACE"), of("PLACE_TURN"), of("PLACE_ROWS")
	placeWorld, placeX, placeZ      = of("PLACE_WORLD"), of("PLACE_X"), of("PLACE_Z")
	placeLowest, placeCount         = of("PLACE_LOWEST"), of("PLACE_COUNT")
	row, rowContent, rowBlocks      = of("ROW"), of("ROW_CONTENT"), of("ROW_BLOCKS")
	rowSingle, rowBiome, rowKind    = of("ROW_SINGLE"), of("ROW_BIOME"), of("ROW_KIND")
	rowBiomes, rowBiomeAt           = of("ROW_BIOMES"), of("ROW_BIOME_AT")
	rowLight, rowSky, rowGlow       = of("ROW_LIGHT"), of("ROW_SKY"), of("ROW_GLOW")
	head, groupShift, tries         = of("HEAD"), of("GROUP_SHIFT"), of("TRIES")
	refShift, largestSlot           = of("REF_SHIFT"), of("LARGEST_SLOT")
	fourBitPalette, eightBitPalette = of("FOUR_BIT_PALETTE"), of("EIGHT_BIT_PALETTE")
	twoBitPalette                   = of("TWO_BIT_PALETTE")
	fourBit, eightBit, direct       = of("FOUR_BIT"), of("EIGHT_BIT"), of("DIRECT")
	biomeTwo, biomeFour, biomeEight = of("BIOME_TWO"), of("BIOME_FOUR"), of("BIOME_EIGHT")
	biomeDirect, biomeNoise         = of("BIOME_DIRECT"), of("BIOME_NOISE")
)

// Reader sees the front with the directory and, behind it, the slots.
type Reader struct {
	front, slots []byte
	groups       uint32
}

// NewReader takes memory in which a directory was made. Nothing is ever written to it.
func NewReader(front, slots []byte) (*Reader, error) {
	if got := binary.LittleEndian.Uint64(front); got != uint64(of("MAGIC")) {
		return nil, fmt.Errorf("worldtest: %#x is not a directory", got)
	}
	if got := binary.LittleEndian.Uint32(front[of("OFF_VERSION"):]); got != uint32(of("VERSION")) {
		return nil, fmt.Errorf("worldtest: the directory has version %d", got)
	}
	return &Reader{front, slots, binary.LittleEndian.Uint32(front[of("OFF_GROUPS"):])}, nil
}

func load(b []byte) uint32 { return atomic.LoadUint32((*uint32)(unsafe.Pointer(&b[0]))) }

var mixX, mixZ, mixWorld = uint32(of("MIX_X")), uint32(of("MIX_Z")), uint32(of("MIX_WORLD"))

var barrier atomic.Uint32

// settled keeps the loads before it from being late, which an atomic load alone does not.
func settled() { barrier.Add(1) }

func (r *Reader) places(number int32, p geom.ChunkPos) (found []byte, turn uint32) {
	h := uint32(p.X>>groupShift)*mixX ^ uint32(p.Z>>groupShift)*mixZ ^ uint32(number)*mixWorld
	h = (h ^ h>>16) * mixZ
	h = (h ^ h>>13) * mixWorld
	h ^= h >> 16
	mask := 1<<groupShift - 1
	for n := range uint32(tries) {
		group := int((h + n*(h>>20|1)) & (r.groups - 1))
		b := r.front[head+(group<<(2*groupShift)+(int(p.Z)&mask)<<groupShift+int(p.X)&mask)*place:][:place]
		for {
			turn = load(b)
			if turn == 0 {
				return nil, 0
			}
			ours := i32(b, placeWorld) == number && i32(b, placeX) == p.X && i32(b, placeZ) == p.Z
			if settled(); turn&1 == 0 && ours && load(b) == turn {
				return b, turn
			}
			if load(b) == turn {
				break
			}
		}
	}
	return nil, 0
}

func i32(b []byte, at int) int32  { return int32(binary.LittleEndian.Uint32(b[at:])) }
func u16(b []byte, at int) uint16 { return binary.LittleEndian.Uint16(b[at:]) }

// Section is a copy of a section at one moment.
type Section struct {
	Blocks, Biomes [world.Volume]uint16
	Content        uint32 // the version of both
	Sky, Glow      world.Levels
	Light          uint32
	Retries        int
}

// Listed reports whether a chunk can be found, with the section y of its first row and the number of rows.
func (r *Reader) Listed(number int32, p geom.ChunkPos) (lowest int32, rows int, ok bool) {
	b, turn := r.places(number, p)
	if b == nil {
		return 0, 0, false
	}
	lowest, rows = i32(b, placeLowest), int(i32(b, placeCount))
	settled()
	return lowest, rows, load(b) == turn
}

// Versions are those of the content and the light of a section right now, for whoever writes to it.
func (r *Reader) Versions(number int32, p geom.ChunkPos, y int32) (content, light uint32) {
	b, _ := r.places(number, p)
	w := r.slots[int(i32(b, placeRows))<<refShift+int(y-i32(b, placeLowest))*row:]
	return load(w[rowContent:]), load(w[rowLight:])
}

// Read copies the section at y, which counts sections. It fails when the chunk is not there, or goes meanwhile.
func (r *Reader) Read(s *Section, number int32, p geom.ChunkPos, y int32) bool {
	b, turn := r.places(number, p)
	if b == nil {
		return false
	}
	at, i := int(i32(b, placeRows))<<refShift, y-i32(b, placeLowest)
	if count := i32(b, placeCount); i < 0 || i >= count || at < 0 || at+int(count)*row > len(r.slots) {
		if settled(); load(b) == turn {
			panic(fmt.Sprintf("worldtest: section %d of %v is not one of %d, or its row is outside", y, p, count))
		}
		return false
	}
	w := r.slots[at+int(i)*row:][:row]
	s.Retries = -1
	for again := true; again; {
		s.Retries++
		s.Content = load(w[rowContent:])
		if s.Content&1 == 0 {
			r.blocks(&s.Blocks, w)
			r.biomes(&s.Biomes, w)
		}
		settled()
		again = s.Content&1 != 0 || load(w[rowContent:]) != s.Content
		if load(b) != turn {
			return false
		}
	}
	for again := true; again; {
		s.Light = load(w[rowLight:])
		if s.Light&1 == 0 {
			r.levels(&s.Sky, w, rowSky)
			r.levels(&s.Glow, w, rowGlow)
		}
		settled()
		again = s.Light&1 != 0 || load(w[rowLight:]) != s.Light
		if load(b) != turn {
			return false
		}
	}
	return true
}

// Cells reads single cells of a section at one moment, which is so quick that it often falls between the parts of a write.
func (r *Reader) Cells(blocks, biomes []uint16, number int32, p geom.ChunkPos, y int32, cells []int) (content uint32) {
	b, _ := r.places(number, p)
	w := r.slots[int(i32(b, placeRows))<<refShift+int(y-i32(b, placeLowest))*row:][:row]
	for {
		if content = load(w[rowContent:]); content&1 != 0 {
			continue
		}
		kind, single, from := int(w[rowKind]), u16(w, rowSingle), r.slot(w, rowBlocks)
		other, biome, fromOther := int(w[rowBiomes]), u16(w, rowBiome), r.slot(w, rowBiomeAt)
		for n, i := range cells {
			blocks[n], biomes[n] = block(kind, single, from, i), biomeOf(other, biome, fromOther, i)
		}
		if settled(); load(w[rowContent:]) == content {
			return content
		}
	}
}

// slot is empty for a reference that cannot be right, which then was not meant to be read.
func (r *Reader) slot(w []byte, at int) []byte {
	if ref := int(binary.LittleEndian.Uint32(w[at:])) << refShift; ref+largestSlot <= len(r.slots) {
		return r.slots[ref:][:largestSlot]
	}
	return nothing[:]
}

var nothing = bytes.Repeat([]byte{0xFF}, largestSlot) // which no test expects

func block(kind int, single uint16, b []byte, i int) uint16 {
	switch kind {
	case fourBit:
		return u16(b, fourBitPalette+2*int(b[i>>1]>>(i&1*4)&15))
	case eightBit:
		return u16(b, eightBitPalette+2*int(b[i]))
	case direct:
		return u16(b, 2*i)
	}
	return single
}

func biomeOf(kind int, single uint16, b []byte, i int) uint16 {
	switch kind {
	case biomeTwo:
		return u16(b, twoBitPalette+2*int(b[i>>2]>>(i&3*2)&3))
	case biomeFour:
		return u16(b, fourBitPalette+2*int(b[i>>1]>>(i&1*4)&15))
	case biomeEight:
		return u16(b, eightBitPalette+2*int(b[i]))
	case biomeDirect:
		return u16(b, 2*i)
	case biomeNoise:
		return u16(b, 2*(i>>10<<4|i>>6&3<<2|i>>2&3))
	}
	return single
}

func (r *Reader) blocks(to *[world.Volume]uint16, w []byte) {
	kind, single, b := int(w[rowKind]), u16(w, rowSingle), r.slot(w, rowBlocks)
	for i := range to {
		to[i] = block(kind, single, b, i)
	}
}

func (r *Reader) biomes(to *[world.Volume]uint16, w []byte) {
	kind, single, b := int(w[rowBiomes]), u16(w, rowBiome), r.slot(w, rowBiomeAt)
	for i := range to {
		to[i] = biomeOf(kind, single, b, i)
	}
}

func (r *Reader) levels(to *world.Levels, w []byte, at int) {
	switch ref := int(binary.LittleEndian.Uint32(w[at:])); {
	case ref == of("LIGHT_FULL"):
		*to = *world.Uniform(true)
	case ref < of("LIGHT_ARRAY"):
		*to = *world.Uniform(false)
	default:
		copy(to[:], r.slot(w, at))
	}
}
