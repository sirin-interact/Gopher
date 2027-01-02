package codec

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	lightSize    = 2048
	maxLight     = 256 // light sections of the highest possible world
	maxBlockData = 1<<21 - 1
)

// chunkLayout holds everything in which the chunks of the versions differ.
type chunkLayout struct {
	blocks, biomes container
	fluids         bool // sections count their fluids
	longSets       bool // bit sets travel as longs instead of bytes
}

// container describes a palette container. Cells wider than widest have no palette and take direct bits.
type container struct {
	cells                     int
	narrowest, widest, direct uint8
	display                   *[1 << 16]uint16 // only blocks on servers with additions
	check                     uint64           // bits that can distinguish added ids from low vanilla ids
}

func chunkLayoutOf(d *registry.Data) chunkLayout {
	l := chunkLayout{
		blocks:   container{cells: 4096, narrowest: 4, widest: 8, direct: d.StateBits},
		biomes:   container{cells: 4096, narrowest: 1, widest: 8, direct: d.BiomeBits},
		fluids:   d.Version.Protocol >= 775,
		longSets: d.Version.Protocol < 777,
	}
	if len(d.DisplayStates) != 0 {
		// Build once per codec. A fixed table removes bounds and range checks
		// from the inner loop over 4096 cells, including the 65535th id.
		l.blocks.display = new([1 << 16]uint16)
		first := d.ClientStateCount()
		for i := range first {
			l.blocks.display[i] = uint16(i)
		}
		copy(l.blocks.display[first:], d.DisplayStates)
		// Any lane below the largest power of two <= first needs no lookup.
		high := ^uint16(0) << (bits.Len(uint(max(first, 1))) - 1)
		l.blocks.check = uint64(high) * 0x0001000100010001
	}
	if d.BiomeSize == 64 {
		l.biomes.cells, l.biomes.widest = 64, 3
	}
	return l
}

// Cells is the storage of the blocks or biomes of a section, the first cell in the lowest bits.
type Cells struct {
	Bits    uint8  // 0, 2, 4, 8 or 16 for each cell
	Single  uint16 // the value of every cell when Bits is 0
	Palette []uint16
	Words   []uint64
}

// Views reads the memory of a column. Sections count from the one below the world.
type Views struct {
	Blocks, Biomes func(c *world.Column, section int) Cells
	Sky, Glow      func(c *world.Column, section int) *[lightSize]byte
}

// ClientData is implemented by block entity data that clients see, such as the text of a sign.
type ClientData interface{ ClientData() *nbt.Compound }

// sentHeightmaps are WORLD_SURFACE, MOTION_BLOCKING and MOTION_BLOCKING_NO_LEAVES.
var sentHeightmaps = [...]uint8{1, 4, 5}

func (e *Encoder) chunk(c *world.Column) {
	e.I32(c.Pos.X)
	e.I32(c.Pos.Z)
	e.heightmaps(c)
	e.sections(c)
	e.blockEntities(c)
	e.columnLight(c)
}

func (e *Encoder) heightmaps(c *world.Column) {
	perLong := 64 / bits.Len32(uint32(c.Dim.Sections)*16)
	longs := (256 + perLong - 1) / perLong
	if longs > len(c.HeightMap(sentHeightmaps[0])) {
		e.want("a world of at most 254 sections", c.Dim.Sections)
		return
	}
	e.VarInt(int32(len(sentHeightmaps)))
	for _, kind := range sentHeightmaps {
		e.VarInt(int32(kind))
		e.VarInt(int32(longs))
		e.Words(c.HeightMap(kind)[:longs])
	}
}

// sections writes blocks and biomes from bottom to top behind their total size.
func (e *Encoder) sections(c *world.Column) {
	const sizeBytes = 3
	at, layout := len(e.B), &e.codec.chunk
	e.B = append(e.B, 0, 0, 0)
	for i := 1; i < len(c.Sec)-1; i++ {
		e.U16(c.Sec[i].NonAir)
		if layout.fluids {
			e.U16(c.Sec[i].WithFluid)
		}
		e.cells(e.codec.views.Blocks(c, i), &layout.blocks)
		e.cells(e.codec.views.Biomes(c, i), &layout.biomes)
	}
	size := len(e.B) - at - sizeBytes
	if size > maxBlockData {
		e.want("less than 2 MiB of blocks", size)
		return
	}
	head := wire.AppendVarInt(e.B[at:at], int32(size))
	if len(head) < sizeBytes {
		e.B = append(e.B[:at+len(head)], e.B[at+sizeBytes:]...)
	}
}

func (e *Encoder) cells(c Cells, as *container) {
	switch {
	case c.Bits == 0:
		if as.display != nil {
			c.Single = as.display[c.Single]
		}
		e.single(c.Single)
	case len(c.Words) != as.cells/64*int(c.Bits):
		e.Fail(fmt.Errorf("%d words of %d bits for %d cells", len(c.Words), c.Bits, as.cells))
	case c.Bits == 16:
		if as.display != nil && e.compact(c.Words, as) {
			return
		}
		// Clients find out the width themselves, but a small number here would announce a palette.
		e.U8(max(as.direct, as.widest+1))
		e.direct(c.Words, as)
	case c.Bits < as.narrowest || c.Bits > as.widest:
		e.Fail(fmt.Errorf("a palette of %d bits, supported are %d to %d", c.Bits, as.narrowest, as.widest))
	case as.display != nil && len(c.Palette) > 1 && as.uniform(c.Palette):
		// All states look the same. Omit the palette and its 4096 indices.
		e.single(as.display[c.Palette[0]])
	default:
		e.U8(c.Bits)
		e.VarInt(int32(len(c.Palette)))
		for _, v := range c.Palette {
			if as.display != nil {
				v = as.display[v]
			}
			e.VarInt(int32(v))
		}
		e.Words(c.Words)
	}
}

func (e *Encoder) single(id uint16) {
	e.U8(0)
	e.VarInt(int32(id))
}

// A direct section can still have a single visible block. Probe the
// two ends first so most mixed terrain needs no second pass.
func (e *Encoder) compact(words []uint64, as *container) bool {
	display := as.display
	const repeat = 0x0001000100010001
	same := uint64(display[uint16(words[0])]) * repeat
	if mappedWord(words[0], display, 16) != same {
		last := mappedWord(words[len(words)-1], display, 16)
		same = uint64(uint16(last)) * repeat
		if last != same {
			return false
		}
	}
	for i, w := range words {
		if w != same && mappedWord(w, display, 16) != same {
			return e.sparse(words, as, same, i)
		}
	}
	e.single(uint16(same))
	return true
}

// A few edits to an otherwise uniform display can use a four-bit palette.
// Bound the search to 16 exceptional words. Don't write anything until the
// palette fits so a mixed section can fall back to direct encoding.
func (e *Encoder) sparse(words []uint64, as *container, same uint64, from int) bool {
	var indices [256]uint64
	palette := [16]uint16{uint16(same)}
	n, changed := 1, 0
	for i := from; i < len(words); i++ {
		w := mappedWord(words[i], as.display, 16)
		if w == same {
			continue
		}
		if changed++; changed > 16 {
			return false
		}
		for lane := range 4 {
			id := uint16(w >> (lane * 16))
			if id == palette[0] {
				continue
			}
			k := slices.Index(palette[:n], id)
			if k < 0 {
				if n == len(palette) {
					return false
				}
				palette[n] = id
				k = n
				n++
			}
			indices[i/4] |= uint64(k) << (i%4*16 + lane*4)
		}
	}
	e.U8(4)
	e.VarInt(int32(n))
	for _, id := range palette[:n] {
		e.VarInt(int32(id))
	}
	e.Words(indices[:])
	return true
}

func (as *container) uniform(palette []uint16) bool {
	first := as.display[palette[0]]
	for _, id := range palette[1:] {
		if as.display[id] != first {
			return false
		}
	}
	return true
}

func (e *Encoder) Words(words []uint64) {
	at := len(e.B)
	e.B = slices.Grow(e.B, 8*len(words))[:at+8*len(words)]
	dst := e.B[at:]
	for _, w := range words {
		binary.BigEndian.PutUint64(dst[:8], w)
		dst = dst[8:]
	}
}

// direct repacks 16-bit cells to the given width, which leaves the upper bits of each word unused.
func (e *Encoder) direct(words []uint64, as *container) {
	width, display := int(as.direct), as.display
	if display != nil && (width == 15 || width == 16) {
		e.mapped(words, as)
		return
	}
	if width == 16 && display == nil {
		e.Words(words)
		return
	}
	perLong := 64 / width
	if perLong == 4 { // as many as in the storage
		e.B = slices.Grow(e.B, 8*len(words))
		if display != nil {
			for _, w := range words {
				e.I64(int64(mappedWord(w, display, uint(width))))
			}
			return
		}
		for _, w := range words {
			e.I64(int64(w&0xFFFF | w>>16&0xFFFF<<(width&63) | w>>32&0xFFFF<<(2*width&63) | w>>48<<(3*width&63)))
		}
		return
	}
	var packed uint64
	n := 0
	for i := range 4 * len(words) {
		v := uint16(words[i/4] >> (i % 4 * 16))
		if display != nil {
			v = display[v]
		}
		packed |= uint64(v) << (n * width)
		if n++; n == perLong || i == 4*len(words)-1 {
			e.I64(int64(packed))
			packed, n = 0, 0
		}
	}
}

// mapped checks four lanes at once. Most words even on a server with custom
// blocks contain only low vanilla ids. Current clients take 15 or 16 bits.
func (e *Encoder) mapped(words []uint64, as *container) {
	at := len(e.B)
	e.B = slices.Grow(e.B, 8*len(words))[:at+8*len(words)]
	dst := e.B[at:]
	display, check := as.display, as.check
	if as.direct == 16 {
		for _, w := range words {
			if w&check != 0 {
				w = mappedWord(w, display, 16)
			}
			binary.BigEndian.PutUint64(dst[:8], w)
			dst = dst[8:]
		}
		return
	}
	for _, w := range words {
		if w&check != 0 {
			w = mappedWord(w, display, 15)
		} else {
			w = w&0xffff | w>>16&0xffff<<15 | w>>32&0xffff<<30 | w>>48<<45
		}
		binary.BigEndian.PutUint64(dst[:8], w)
		dst = dst[8:]
	}
}

func mappedWord(w uint64, display *[1 << 16]uint16, width uint) uint64 {
	return uint64(display[uint16(w)]) | uint64(display[uint16(w>>16)])<<width |
		uint64(display[uint16(w>>32)])<<(2*width) | uint64(display[uint16(w>>48)])<<(3*width)
}

func (e *Encoder) blockEntities(c *world.Column) {
	e.VarInt(int32(len(c.Entities)))
	for _, b := range c.Entities {
		e.U8(uint8(b.Pos.X&15<<4 | b.Pos.Z&15))
		e.I16(int16(b.Pos.Y))
		e.ID(blockEntityTypes, b.Type)
		if d, ok := b.Data.(ClientData); ok {
			if v := d.ClientData(); v != nil {
				e.NBT(v)
				continue
			}
		}
		e.NBT(nil)
	}
}

// BitSet writes a set without its trailing zeros, in the form of the version.
func (e *Encoder) BitSet(words []uint64) {
	if !e.codec.chunk.longSets {
		e.Writer.BitSet(words)
		return
	}
	for len(words) > 0 && words[len(words)-1] == 0 {
		words = words[:len(words)-1]
	}
	e.VarInt(int32(len(words)))
	e.Words(words)
}

// States of the light of a section, as in world.Section.Light. The remaining one means that nothing is known.
const (
	lightZero = 1 + iota
	lightFull
	lightArray
)

func (e *Encoder) columnLight(c *world.Column) {
	if len(c.Sec) > maxLight {
		e.want("at most 254 sections", len(c.Sec))
		return
	}
	var masks [4][maxLight / 64]uint64
	var arrays [2]int32
	for i := range c.Sec {
		word, bit := i/64, uint64(1)<<(i%64)
		for layer := range 2 {
			switch c.Sec[i].Light >> (2 * layer) & 3 {
			case lightZero:
				masks[2+layer][word] |= bit
			case lightFull, lightArray:
				masks[layer][word] |= bit
				arrays[layer]++
			}
		}
	}
	for i := range masks {
		e.BitSet(masks[i][:])
	}
	for layer, view := range [2]func(*world.Column, int) *[lightSize]byte{e.codec.views.Sky, e.codec.views.Glow} {
		e.VarInt(arrays[layer])
		for i := range c.Sec {
			if masks[layer][i/64]>>(i%64)&1 != 0 {
				e.Bytes(view(c, i)[:])
			}
		}
	}
}
