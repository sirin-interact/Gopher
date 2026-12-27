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
		for _, v := range c.Heights[kind][:longs] {
			e.I64(int64(v))
		}
	}
}

// Sections writes blocks and biomes from bottom to top behind their total size.
func (e *Encoder) Sections(c *world.Column) {
	const sizeBytes = 3
	at := len(e.B)
	e.B = append(e.B, 0, 0, 0)
	for i := range c.Sec[1 : len(c.Sec)-1] {
		s := &c.Sec[i+1]
		e.U16(s.NonAir)
		e.U16(s.WithFluid)
		e.Blocks(s)
		e.Biomes(s)
	}
	size := len(e.B) - at - sizeBytes
	if size > maxBlockData {
		e.want("at most 2 MiB of blocks", size)
	}
	head := wire.AppendVarInt(e.B[at:at], int32(size))
	if len(head) < sizeBytes {
		e.B = append(e.B[:at+len(head)], e.B[at+sizeBytes:]...)
	}
}

func (e *Encoder) Blocks(s *world.Section) {
	switch s.Kind {
	case 0:
		e.U8(0)
		e.VarInt(int32(s.Single))
	case 1:
		e.palette(4, e.codec.slot(s.Blocks, world.Slot4), 2048, int(s.Single))
	case 2:
		e.palette(8, e.codec.slot(s.Blocks, world.Slot8), 4096, int(s.Single))
	default:
		e.direct(e.codec.slot(s.Blocks, world.Slot16), e.codec.data.StateBits)
	}
}

func (e *Encoder) Biomes(s *world.Section) {
	switch s.Light >> 4 & 7 {
	case 0:
		e.U8(0)
		e.VarInt(int32(s.Biome))
	case 1:
		e.palette(2, e.codec.slot(s.Biomes, world.Slot2), 1024, int(s.Biome))
	case 2:
		e.palette(4, e.codec.slot(s.Biomes, world.Slot4), 2048, int(s.Biome))
	case 3:
		e.palette(8, e.codec.slot(s.Biomes, world.Slot8), 4096, int(s.Biome))
	case 4:
		e.direct(e.codec.slot(s.Biomes, world.Slot16), e.codec.data.BiomeBits)
	default:
		e.want("one biome per block", s.Light>>4)
	}
}

// palette writes a container whose slot holds size bytes of indices and then the palette. Slots are little-endian.
func (e *Encoder) palette(width uint8, slot []byte, size, entries int) {
	e.U8(width)
	e.VarInt(int32(entries))
	for i := range entries {
		e.VarInt(int32(binary.LittleEndian.Uint16(slot[size+2*i:])))
	}
	e.swapped(slot[:size])
}

// swapped writes 64-bit words with the opposite byte order.
func (e *Encoder) swapped(words []byte) {
	at := len(e.B)
	e.B = slices.Grow(e.B, len(words))[:at+len(words)]
	dst := e.B[at:]
	for len(words) >= 8 && len(dst) >= 8 {
		binary.BigEndian.PutUint64(dst, binary.LittleEndian.Uint64(words))
		words, dst = words[8:], dst[8:]
	}
}

// direct writes 16-bit values with the given number of bits each.
func (e *Encoder) direct(slot []byte, width uint8) {
	e.U8(width)
	if width == 16 {
		e.swapped(slot[:2*cells])
		return
	}
	perLong := 64 / int(width)
	var word uint64
	n := 0
	for i := range cells {
		word |= uint64(binary.LittleEndian.Uint16(slot[2*i:])) << (n * int(width))
		if n++; n == perLong || i == cells-1 {
			e.I64(int64(word))
			word, n = 0, 0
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

const (
	lightZero = 1 + iota
	lightFull
	lightArray
)

func (e *Encoder) ColumnLight(c *world.Column) {
	var masks [4][maxLight / 64]uint64
	if len(c.Sec) > maxLight {
		e.want("at most 254 sections", len(c.Sec))
		return
	}
	for i := range c.Sec {
		word, bit := i/64, uint64(1)<<(i%64)
		sky, glow := c.Sec[i].Light&3, c.Sec[i].Light>>2&3
		if sky >= lightFull {
			masks[0][word] |= bit
		} else if sky == lightZero {
			masks[2][word] |= bit
		}
		if glow >= lightFull {
			masks[1][word] |= bit
		} else if glow == lightZero {
			masks[3][word] |= bit
		}
	}
	for i := range masks {
		e.BitSet(masks[i][:])
	}
	for layer := range 2 {
		arrays := 0
		for _, w := range masks[layer] {
			arrays += bits.OnesCount64(w)
		}
		e.VarInt(int32(arrays))
		for i := range c.Sec {
			s := &c.Sec[i]
			ref := s.Sky
			if layer == 1 {
				ref = s.Glow
			}
			switch s.Light >> (2 * layer) & 3 {
			case lightFull:
				e.Bytes(fullLight[:])
			case lightArray:
				e.Bytes(e.codec.slot(ref, world.SlotLight)[:lightSize])
			}
		}
	}
}

var fullLight = func() (b [lightSize]byte) {
	for i := range b {
		b[i] = 0xFF
	}
	return b
}()
