// Package wire reads and writes the primitive types of the Minecraft protocol.
package wire

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var (
	ErrTruncated = errors.New("wire: unexpected end of packet")
	ErrVarInt    = errors.New("wire: varint too long")
	ErrTooLong   = errors.New("wire: length exceeds limit")
	ErrTrailing  = errors.New("wire: trailing data")
)

const MaxString = 32767

// Reader decodes one packet. The first error sticks and later reads return zero values.
type Reader struct {
	buf []byte
	pos int
	err error
}

func NewReader(b []byte) *Reader { return &Reader{buf: b} }

func (r *Reader) Reset(b []byte) { *r = Reader{buf: b} }
func (r *Reader) Err() error     { return r.err }
func (r *Reader) Remaining() int { return len(r.buf) - r.pos }

// Close reports the first error, or ErrTrailing if bytes are left.
func (r *Reader) Close() error {
	if r.err == nil && r.pos != len(r.buf) {
		r.err = ErrTrailing
	}
	return r.err
}

func (r *Reader) Fail(err error) {
	if r.err == nil {
		r.err = err
	}
	r.pos = len(r.buf)
}

// Take returns a view of the next n bytes.
func (r *Reader) Take(n int) []byte {
	if n < 0 || n > len(r.buf)-r.pos {
		r.Fail(ErrTruncated)
		return nil
	}
	b := r.buf[r.pos : r.pos+n : r.pos+n]
	r.pos += n
	return b
}

func (r *Reader) Rest() []byte { return r.Take(r.Remaining()) }

func (r *Reader) U8() uint8 {
	if r.pos >= len(r.buf) {
		r.Fail(ErrTruncated)
		return 0
	}
	b := r.buf[r.pos]
	r.pos++
	return b
}

func (r *Reader) I8() int8   { return int8(r.U8()) }
func (r *Reader) Bool() bool { return r.U8() != 0 }

func (r *Reader) U16() uint16 {
	if b := r.Take(2); b != nil {
		return binary.BigEndian.Uint16(b)
	}
	return 0
}

func (r *Reader) I16() int16 { return int16(r.U16()) }

func (r *Reader) I32() int32 {
	if b := r.Take(4); b != nil {
		return int32(binary.BigEndian.Uint32(b))
	}
	return 0
}

func (r *Reader) I64() int64 {
	if b := r.Take(8); b != nil {
		return int64(binary.BigEndian.Uint64(b))
	}
	return 0
}

func (r *Reader) F32() float32 { return math.Float32frombits(uint32(r.I32())) }
func (r *Reader) F64() float64 { return math.Float64frombits(uint64(r.I64())) }

func (r *Reader) VarInt() int32 {
	var v uint32
	for shift := 0; shift < 35; shift += 7 {
		b := r.U8()
		v |= uint32(b&0x7F) << shift
		if b < 0x80 {
			return int32(v)
		}
	}
	r.Fail(ErrVarInt)
	return 0
}

func (r *Reader) VarLong() int64 {
	var v uint64
	for shift := 0; shift < 70; shift += 7 {
		b := r.U8()
		v |= uint64(b&0x7F) << shift
		if b < 0x80 {
			return int64(v)
		}
	}
	r.Fail(ErrVarInt)
	return 0
}

// Len reads a count and fails if it is negative or above limit.
func (r *Reader) Len(limit int) int {
	n := int(r.VarInt())
	if n < 0 || n > limit {
		r.Fail(ErrTooLong)
		return 0
	}
	return n
}

// Count reads the length of a list whose elements occupy at least minSize bytes each.
func (r *Reader) Count(limit, minSize int) int {
	n := r.Len(limit)
	if n > r.Remaining()/max(minSize, 1) {
		r.Fail(ErrTruncated)
		return 0
	}
	return n
}

// String reads text of at most limit UTF-16 units.
func (r *Reader) String(limit int) string {
	s := string(r.Take(r.Len(3 * limit)))
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	if len(s) > limit && UTF16Len(s) > limit {
		r.Fail(ErrTooLong)
		return ""
	}
	return s
}

// UTF16Len counts the UTF-16 units of s, an invalid byte as one.
func UTF16Len(s string) int { return text.Units(s) }

// Identifier reads a namespaced key and adds the default namespace when it is missing.
func (r *Reader) Identifier() string {
	s := r.String(MaxString)
	if r.err == nil && strings.IndexByte(s, ':') < 0 {
		return "minecraft:" + s
	}
	return s
}

// Bytes returns a view of a length-prefixed byte array.
func (r *Reader) Bytes(limit int) []byte { return r.Take(r.Len(limit)) }

func (r *Reader) UUID() (u [16]byte) {
	copy(u[:], r.Take(16))
	return u
}

func (r *Reader) BlockPos() (x, y, z int32) {
	v := r.I64()
	return int32(v >> 38), int32(v << 52 >> 52), int32(v << 26 >> 38)
}

func (r *Reader) Angle() float32 { return float32(r.I8()) * 360 / 256 }

// NBT reads a nameless value of at most nbt.MaxSize. A single end tag yields nil.
func (r *Reader) NBT() any {
	v, _ := r.SizedNBT(nbt.MaxSize)
	return v
}

// SizedNBT also returns the size, which must not exceed limit.
func (r *Reader) SizedNBT(limit int) (v any, size int) {
	if r.err != nil {
		return nil, 0
	}
	v, n, size, err := nbt.DecodeUntrusted(r.buf[r.pos:], limit)
	if err != nil {
		r.Fail(err)
		return nil, size
	}
	r.pos += n
	return v, size
}
