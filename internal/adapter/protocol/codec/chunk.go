package codec

import (
	"encoding/binary"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	cells        = 4096
	lightSize    = 2048
	maxLight     = 256 // light sections of the highest possible world
	maxBlockData = 1<<21 - 1
)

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

func chunk(e *Encoder, c *world.Column) {
	e.I32(c.Pos.X)
	e.I32(c.Pos.Z)
	e.Heightmaps(c)
	e.Sections(c)
	e.BlockEntities(c)
	e.ColumnLight(c)
}

func (e *Encoder) Heightmaps(c *world.Column) {
	perLong := 64 / bits.Len32(uint32(c.Dim.Sections)*16)
	longs := (256 + perLong - 1) / perLong
	if longs > len(c.Heights[0]) {
		e.want("a world of at most 31 sections", c.Dim.Sections)
		return
	}
	e.VarInt(int32(len(sentHeightmaps)))
	for _, kind := range sentHeightmaps {
		e.VarInt(int32(kind))
		e.VarInt(int32(longs))
		e.Words(c.Heights[kind][:longs])
	}
}

// Sections writes blocks and biomes from bottom to top behind their total size.
func (e *Encoder) Sections(c *world.Column) {
	const sizeBytes = 3
	at := len(e.B)
	e.B = append(e.B, 0, 0, 0)
	for i := 1; i < len(c.Sec)-1; i++ {
		e.U16(c.Sec[i].NonAir)
		e.U16(c.Sec[i].WithFluid)
		e.Cells(e.codec.views.Blocks(c, i), e.codec.data.StateBits)
		e.Cells(e.codec.views.Biomes(c, i), e.codec.data.BiomeBits)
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

// Cells writes one container. Values without a palette take the given number of bits.
func (e *Encoder) Cells(c Cells, direct uint8) {
	switch {
	case c.Bits == 0:
		e.U8(0)
		e.VarInt(int32(c.Single))
	case len(c.Words) != cells/64*int(c.Bits):
		e.want("4096 cells", len(c.Words))
	case c.Bits == 16:
		e.U8(direct)
		e.direct(c.Words, int(direct))
	default:
		e.U8(c.Bits)
		e.VarInt(int32(len(c.Palette)))
		for _, v := range c.Palette {
			e.VarInt(int32(v))
		}
		e.Words(c.Words)
	}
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
func (e *Encoder) direct(words []uint64, width int) {
	if width == 16 {
		e.Words(words)
		return
	}
	perLong := 64 / width
	var packed uint64
	n := 0
	for i := range cells {
		packed |= words[i/4] >> (i % 4 * 16) & 0xFFFF << (n * width)
		if n++; n == perLong || i == cells-1 {
			e.I64(int64(packed))
			packed, n = 0, 0
		}
	}
}

func (e *Encoder) BlockEntities(c *world.Column) {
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

// States of the light of a section, as in world.Section.Light. The remaining one means that nothing is known.
const (
	lightZero = 1 + iota
	lightFull
	lightArray
)

func (e *Encoder) ColumnLight(c *world.Column) {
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
