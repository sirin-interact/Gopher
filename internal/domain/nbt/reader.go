package nbt

import (
	"encoding/binary"
	"math"
)

// Reader is a cursor over a byte slice. The first error sticks and later reads return zero values.
type Reader struct {
	buf  []byte
	pos  int
	err  error
	size int
	max  int
}

func NewReader(b []byte) *Reader { return &Reader{buf: b, max: math.MaxInt} }

func (r *Reader) Reset(b []byte) { *r = Reader{buf: b, max: math.MaxInt} }
func (r *Reader) Err() error     { return r.err }
func (r *Reader) Pos() int       { return r.pos }
func (r *Reader) Remaining() int { return len(r.buf) - r.pos }

func (r *Reader) fail(err error) {
	if r.err == nil {
		r.err = err
	}
	r.pos = len(r.buf)
}

// count adds to the size of the decoded values as the game measures it.
func (r *Reader) count(n int) {
	if r.size += n; r.size > r.max {
		r.fail(ErrSize)
	}
}

func (r *Reader) take(n int) []byte {
	if n < 0 || n > len(r.buf)-r.pos {
		r.fail(ErrTruncated)
		return nil
	}
	b := r.buf[r.pos : r.pos+n : r.pos+n]
	r.pos += n
	return b
}

func (r *Reader) Byte() int8 {
	if b := r.take(1); b != nil {
		return int8(b[0])
	}
	return 0
}

func (r *Reader) Short() int16 {
	if b := r.take(2); b != nil {
		return int16(binary.BigEndian.Uint16(b))
	}
	return 0
}

func (r *Reader) Int() int32 {
	if b := r.take(4); b != nil {
		return int32(binary.BigEndian.Uint32(b))
	}
	return 0
}

func (r *Reader) Long() int64 {
	if b := r.take(8); b != nil {
		return int64(binary.BigEndian.Uint64(b))
	}
	return 0
}

func (r *Reader) Float() float32  { return math.Float32frombits(uint32(r.Int())) }
func (r *Reader) Double() float64 { return math.Float64frombits(uint64(r.Long())) }

func (r *Reader) length(size int) int {
	n := int(r.Int())
	if r.err != nil {
		return 0
	}
	if n < 0 {
		r.fail(ErrLength)
		return 0
	}
	if n > r.Remaining()/size {
		r.fail(ErrTruncated)
		return 0
	}
	return n
}

// ByteArray returns a view into the input.
func (r *Reader) ByteArray() []byte { return r.take(r.length(1)) }

func (r *Reader) IntArray() []int32 {
	b := r.take(4 * r.length(4))
	out := make([]int32, len(b)/4)
	for i := range out {
		out[i] = int32(binary.BigEndian.Uint32(b[4*i:]))
	}
	return out
}

func (r *Reader) LongArray() []int64 {
	b := r.take(8 * r.length(8))
	out := make([]int64, len(b)/8)
	for i := range out {
		out[i] = int64(binary.BigEndian.Uint64(b[8*i:]))
	}
	return out
}

// LongsInto decodes a long array into dst, growing it if needed.
func (r *Reader) LongsInto(dst []uint64) []uint64 {
	b := r.take(8 * r.length(8))
	n := len(b) / 8
	if cap(dst) < n {
		dst = make([]uint64, n)
	}
	dst = dst[:n]
	for i := range dst {
		dst[i] = binary.BigEndian.Uint64(b[8*i:])
	}
	return dst
}

func (r *Reader) rawString() []byte {
	b := r.take(2)
	if b == nil {
		return nil
	}
	return r.take(int(binary.BigEndian.Uint16(b)))
}

func (r *Reader) String() string { return r.Text(r.rawString()) }

// Text decodes modified UTF-8, such as the names NextKey returns.
func (r *Reader) Text(b []byte) string {
	s, err := decodeMUTF8(b)
	if err != nil {
		r.fail(err)
	}
	return s
}

// Next reads the header of the next compound entry. It returns End after the last one or on error.
func (r *Reader) Next() (Kind, string) {
	k := r.kind()
	if k == End {
		return End, ""
	}
	name := r.String()
	if r.err != nil {
		return End, ""
	}
	return k, name
}

// NextKey is Next without a copy of the name, which stays in modified UTF-8.
func (r *Reader) NextKey() (Kind, []byte) {
	k := r.kind()
	if k == End {
		return End, nil
	}
	name := r.rawString()
	if r.err != nil {
		return End, nil
	}
	return k, name
}

// StringBytes returns a view of a string in modified UTF-8.
func (r *Reader) StringBytes() []byte { return r.rawString() }

func (r *Reader) kind() Kind {
	k := Kind(r.Byte())
	if !k.Valid() {
		r.fail(ErrLength)
		return End
	}
	return k
}

// ListHeader returns the element kind and count of a list.
func (r *Reader) ListHeader() (Kind, int) {
	k := r.kind()
	n := r.Int()
	if r.err != nil || n <= 0 {
		return k, 0
	}
	if k == End || int(n) > r.Remaining()/minSize[k] {
		r.fail(ErrLength)
		return End, 0
	}
	return k, int(n)
}

var minSize = [...]int{End: 1, Byte: 1, Short: 2, Int: 4, Long: 8, Float: 4, Double: 8, ByteArray: 4, String: 2, ListKind: 5, CompoundKind: 1, IntArray: 4, LongArray: 4}

func (r *Reader) Skip(k Kind) { r.skip(k, 0) }

func (r *Reader) skip(k Kind, depth int) {
	if depth >= MaxDepth && (k == ListKind || k == CompoundKind) {
		r.fail(ErrDepth)
		return
	}
	switch k {
	case Byte, Short, Int, Long, Float, Double:
		r.take(minSize[k])
	case ByteArray:
		r.take(r.length(1))
	case IntArray:
		r.take(4 * r.length(4))
	case LongArray:
		r.take(8 * r.length(8))
	case String:
		r.rawString()
	case ListKind:
		ek, n := r.ListHeader()
		if ek >= Byte && ek <= Double {
			r.take(n * minSize[ek])
			return
		}
		for i := 0; i < n && r.err == nil; i++ {
			r.skip(ek, depth+1)
		}
	case CompoundKind:
		for r.err == nil {
			ek := r.kind()
			if ek == End {
				return
			}
			r.rawString()
			r.skip(ek, depth+1)
		}
	default:
		r.fail(ErrLength)
	}
}

// Raw skips a payload and returns it as a view into the input.
func (r *Reader) Raw(k Kind) Raw {
	start := r.pos
	r.Skip(k)
	if r.err != nil {
		return Raw{}
	}
	return Raw{k, r.buf[start:r.pos:r.pos]}
}

func (r *Reader) Value(k Kind) any { return r.value(k, 0) }

const (
	arraySize    = 24
	listSize     = 36
	stringSize   = 36
	compoundSize = 48
	entrySize    = 28 + 36
)

var numberSize = [...]int{Byte: 9, Short: 10, Int: 12, Long: 16, Float: 12, Double: 16}

func (r *Reader) value(k Kind, depth int) any {
	if depth >= MaxDepth && (k == ListKind || k == CompoundKind) {
		r.fail(ErrDepth)
		return nil
	}
	if k >= Byte && k <= Double {
		r.count(numberSize[k])
	}
	switch k {
	case Byte:
		return r.Byte()
	case Short:
		return r.Short()
	case Int:
		return r.Int()
	case Long:
		return r.Long()
	case Float:
		return r.Float()
	case Double:
		return r.Double()
	case ByteArray:
		b := r.ByteArray()
		r.count(arraySize + len(b))
		return append([]byte{}, b...)
	case String:
		b := r.rawString()
		r.count(stringSize + 2*units(b))
		return r.Text(b)
	case IntArray:
		v := r.IntArray()
		r.count(arraySize + 4*len(v))
		return v
	case LongArray:
		v := r.LongArray()
		r.count(arraySize + 8*len(v))
		return v
	case ListKind:
		ek, n := r.ListHeader()
		r.count(listSize + 4*n)
		room := min(n, 1024)
		if r.max < math.MaxInt && r.err == nil {
			room = min(n, (r.max-r.size)/numberSize[Byte]) // no element counts less
		}
		l := &List{Kind: ek, Items: make([]any, 0, room)}
		for i := 0; i < n && r.err == nil; i++ {
			l.Items = append(l.Items, r.value(ek, depth+1))
		}
		return l
	case CompoundKind:
		r.count(compoundSize)
		c := &Compound{}
		for {
			ek := r.kind()
			if ek == End {
				return c
			}
			b := r.rawString()
			r.count(entrySize + 2*units(b))
			name := r.Text(b)
			v := r.value(ek, depth+1)
			if r.err != nil {
				return c
			}
			c.Put(name, v)
		}
	}
	r.fail(ErrLength)
	return nil
}

// Decode reads a named root compound, the form used in files.
func Decode(b []byte) (string, *Compound, error) {
	r := NewReader(b)
	k, name := r.Next()
	if r.err == nil && k != CompoundKind {
		return "", nil, ErrLength
	}
	c, _ := r.Value(CompoundKind).(*Compound)
	return name, c, r.err
}

// DecodeNetwork reads a nameless root value and returns the number of bytes consumed.
func DecodeNetwork(b []byte) (any, int, error) {
	v, n, _, err := DecodeUntrusted(b, math.MaxInt)
	return v, n, err
}

// DecodeUntrusted is DecodeNetwork for input from outside. It fails when the values count more than limit bytes, and returns that count.
// Clients use the same measure and disconnect above MaxSize.
func DecodeUntrusted(b []byte, limit int) (v any, n, size int, err error) {
	r := Reader{buf: b, max: limit}
	if k := r.kind(); k != End {
		v = r.Value(k)
	}
	return v, r.pos, r.size, r.err
}
