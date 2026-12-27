package wire

import (
	"encoding/binary"
	"math"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Writer appends to B.
type Writer struct{ B []byte }

func (w *Writer) Reset() { w.B = w.B[:0] }

func (w *Writer) Raw(b []byte) { w.B = append(w.B, b...) }
func (w *Writer) U8(v uint8)   { w.B = append(w.B, v) }
func (w *Writer) I8(v int8)    { w.B = append(w.B, byte(v)) }

func (w *Writer) Bool(v bool) {
	if v {
		w.B = append(w.B, 1)
	} else {
		w.B = append(w.B, 0)
	}
}

func (w *Writer) U16(v uint16)  { w.B = binary.BigEndian.AppendUint16(w.B, v) }
func (w *Writer) I16(v int16)   { w.U16(uint16(v)) }
func (w *Writer) I32(v int32)   { w.B = binary.BigEndian.AppendUint32(w.B, uint32(v)) }
func (w *Writer) I64(v int64)   { w.B = binary.BigEndian.AppendUint64(w.B, uint64(v)) }
func (w *Writer) F32(v float32) { w.I32(int32(math.Float32bits(v))) }
func (w *Writer) F64(v float64) { w.I64(int64(math.Float64bits(v))) }

func (w *Writer) VarInt(v int32)    { w.B = AppendVarInt(w.B, v) }
func (w *Writer) VarLong(v int64)   { w.B = AppendVarLong(w.B, v) }
func (w *Writer) Bytes(b []byte)    { w.VarInt(int32(len(b))); w.Raw(b) }
func (w *Writer) UUID(u [16]byte)   { w.B = append(w.B, u[:]...) }
func (w *Writer) NBT(v any)         { w.B = nbt.EncodeNetwork(w.B, v) }
func (w *Writer) Angle(deg float32) { w.U8(PackAngle(deg)) }

func (w *Writer) String(s string) {
	w.VarInt(int32(len(s)))
	w.B = append(w.B, s...)
}

func (w *Writer) BlockPos(x, y, z int32) { w.I64(PackBlockPos(x, y, z)) }

// BitSet writes the little-endian byte form without trailing zero bytes.
func (w *Writer) BitSet(words []uint64) {
	n := 0
	for i := len(words) - 1; i >= 0; i-- {
		if words[i] != 0 {
			n = 8*i + (bits.Len64(words[i])+7)/8
			break
		}
	}
	w.VarInt(int32(n))
	for i := range n {
		w.B = append(w.B, byte(words[i/8]>>(i%8*8)))
	}
}

const (
	maxVelocity = 1.7179869183e10
	minVelocity = 3.051944088384301e-5
)

// Velocity writes a vector in the compact low-precision form.
func (w *Writer) Velocity(x, y, z float64) {
	x, y, z = clampVelocity(x), clampVelocity(y), clampVelocity(z)
	m := max(math.Abs(x), math.Abs(y), math.Abs(z))
	if m < minVelocity {
		w.U8(0)
		return
	}
	scale := math.Ceil(m)
	n := uint64(scale)
	word := n&3 | quantize(x, scale)<<3 | quantize(y, scale)<<18 | quantize(z, scale)<<33
	if n > 3 {
		word |= 4
	}
	w.B = append(w.B, byte(word), byte(word>>8))
	w.I32(int32(uint32(word >> 16)))
	if n > 3 {
		w.VarInt(int32(uint32(n >> 2)))
	}
}

func clampVelocity(v float64) float64 {
	if v != v {
		return 0
	}
	return min(max(v, -maxVelocity), maxVelocity)
}

func quantize(v, scale float64) uint64 {
	return uint64(math.Floor((v/scale*0.5+0.5)*32766 + 0.5))
}

// Velocity is the inverse of Writer.Velocity.
func (r *Reader) Velocity() (x, y, z float64) {
	first := r.U8()
	if first == 0 {
		return 0, 0, 0
	}
	word := uint64(first) | uint64(r.U8())<<8
	word |= uint64(uint32(r.I32())) << 16
	n := word & 3
	if word&4 != 0 {
		n |= uint64(uint32(r.VarInt())) << 2
	}
	scale := float64(n)
	axis := func(shift uint) float64 {
		return (float64(min(word>>shift&0x7FFF, 32766))*2/32766 - 1) * scale
	}
	return axis(3), axis(18), axis(33)
}

func PackAngle(deg float32) uint8 { return uint8(int32(math.Floor(float64(deg) * 256 / 360))) }

func PackBlockPos(x, y, z int32) int64 {
	return int64(x)<<38 | int64(z&0x3FFFFFF)<<12 | int64(y&0xFFF)
}

func PackSectionPos(x, y, z int32) int64 {
	return int64(x)<<42 | int64(z&0x3FFFFF)<<20 | int64(y&0xFFFFF)
}

func PackChunkPos(x, z int32) int64 { return int64(z)<<32 | int64(uint32(x)) }

func AppendVarInt(b []byte, v int32) []byte {
	u := uint32(v)
	for u >= 0x80 {
		b = append(b, byte(u)|0x80)
		u >>= 7
	}
	return append(b, byte(u))
}

func AppendVarLong(b []byte, v int64) []byte {
	u := uint64(v)
	for u >= 0x80 {
		b = append(b, byte(u)|0x80)
		u >>= 7
	}
	return append(b, byte(u))
}

func VarIntSize(v int32) int { return (bits.Len32(uint32(v)|1) + 6) / 7 }
