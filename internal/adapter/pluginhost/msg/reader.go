package msg

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var (
	// ErrMalformed means the bytes do not follow the schema, so the peer cannot be trusted any more.
	ErrMalformed = errors.New("malformed message")
	// ErrInvalid means a well-formed value names something that does not exist.
	ErrInvalid = errors.New("invalid value")
)

// Reader decodes the payload of one message. The first error sticks and later reads return zero values.
// Returned values do not borrow the message bytes.
type Reader struct {
	Table *Table

	b       []byte
	at      int
	err     error
	release func()
	texts   map[string]text.Text
}

const maxTexts = 32

// ReuseText lets the reader share small, immutable chat components across calls.
func (r *Reader) ReuseText() { r.texts = make(map[string]text.Text) }

// Reset starts a new message. release runs once, when End is called.
func (r *Reader) Reset(b []byte, release func()) {
	r.b, r.at, r.err, r.release = b, 0, nil, release
}

// End finishes the message and gives its bytes back.
func (r *Reader) End() error {
	if r.at != len(r.b) {
		r.fail()
	}
	if r.release != nil {
		r.release()
	}
	r.b, r.at, r.release = nil, 0, nil
	return r.err
}

func (r *Reader) fail() {
	r.err = ErrMalformed
	r.at = len(r.b)
}

func (r *Reader) invalid() {
	if r.err == nil {
		r.err = ErrInvalid
	}
}

// broken records an NBT value that cannot be decoded. One that is only nested too deeply does not make the message malformed.
func (r *Reader) broken(err error) {
	if errors.Is(err, nbt.ErrDepth) {
		r.invalid()
	} else {
		r.fail()
	}
}

func (r *Reader) take(n int) []byte {
	if n > len(r.b)-r.at {
		r.fail()
		return nil
	}
	b := r.b[r.at : r.at+n]
	r.at += n
	return b
}

func (r *Reader) U8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *Reader) U16() uint16 {
	if b := r.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (r *Reader) U32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (r *Reader) u64() uint64 {
	if b := r.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

func (r *Reader) I8() int8     { return int8(r.U8()) }
func (r *Reader) I16() int16   { return int16(r.U16()) }
func (r *Reader) I32() int32   { return int32(r.U32()) }
func (r *Reader) I64() int64   { return int64(r.u64()) }
func (r *Reader) F32() float32 { return math.Float32frombits(r.U32()) }
func (r *Reader) F64() float64 { return math.Float64frombits(r.u64()) }

func (r *Reader) Bool() bool { return r.Enum(2) != 0 }

// Enum reads a byte below n.
func (r *Reader) Enum(n int) uint8 {
	v := r.U8()
	if int(v) >= n {
		r.fail()
		return 0
	}
	return v
}

// Mask reads a bit mask that may only use the given bits.
func (r *Reader) Mask(allowed uint32) uint32 {
	v := r.U32()
	if v&^allowed != 0 {
		r.fail()
		return 0
	}
	return v
}

// Count reads the length of a list whose elements take at least size bytes each.
func (r *Reader) Count(size int) int {
	n := r.U32()
	if uint64(n)*uint64(size) > uint64(len(r.b)-r.at) {
		r.fail()
		return 0
	}
	return int(n)
}

func (r *Reader) view() []byte { return r.take(r.Count(1)) }

func (r *Reader) Bytes() []byte { return append([]byte{}, r.view()...) }

func (r *Reader) Str() string {
	b := r.view()
	if !utf8.Valid(b) {
		r.fail()
		return ""
	}
	return string(b)
}

func (r *Reader) UUID() (v [16]byte) {
	copy(v[:], r.take(16))
	return v
}

func (r *Reader) State() registry.State {
	v := r.U32()
	if r.Table != nil {
		if n := r.Table.states.Load(); n != 0 && v >= n {
			r.invalid()
			return 0
		}
	}
	return registry.State(v)
}

func (r *Reader) Pos() geom.BlockPos {
	return geom.BlockPos{X: r.I32(), Y: r.I32(), Z: r.I32()}
}

func (r *Reader) Vec() geom.Vec3 {
	return geom.Vec3{X: r.F64(), Y: r.F64(), Z: r.F64()}
}

func (r *Reader) NBT() any { return r.readNBT(r.view()) }

func (r *Reader) readNBT(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	v, n, err := nbt.DecodeNetwork(b)
	if err != nil || n != len(b) {
		r.broken(err)
		return nil
	}
	return v
}

func (r *Reader) Text() text.Text {
	b := r.view()
	if r.texts == nil || r.err != nil || len(b) == 0 || len(b) > 256 {
		return r.component(b)
	}
	if cached, ok := r.texts[string(b)]; ok {
		return cached
	}
	// Validate our copy. End returns the original bytes to the ring.
	key := string(b)
	v := r.component([]byte(key))
	if r.err == nil {
		if len(r.texts) >= maxTexts {
			clear(r.texts)
		}
		r.texts[key] = v
	}
	return v
}

func (r *Reader) component(b []byte) text.Text {
	switch v := r.readNBT(b).(type) {
	case nil, string, *nbt.Compound:
		return text.Text{Value: v}
	}
	r.fail()
	return text.Text{}
}

func (r *Reader) Item() item.Stack {
	id, count := r.I32(), r.I32()
	patch := r.patch(r.view())
	if r.err != nil || id == -1 {
		return item.Stack{}
	}
	var n uint32
	if r.Table != nil {
		n = r.Table.items.Load()
	}
	if id < 0 || count <= 0 || n != 0 && uint32(id) >= n {
		r.invalid()
		return item.Stack{}
	}
	return item.Stack{Item: registry.ID(id), Count: count, Patch: patch}
}

func (r *Reader) patch(b []byte) *item.Patch {
	if len(b) == 0 {
		return nil
	}
	in := nbt.NewReader(b)
	if nbt.Kind(in.Byte()) != nbt.CompoundKind {
		r.fail()
		return nil
	}
	p := &item.Patch{}
	for {
		kind, name := in.Next()
		if kind == nbt.End {
			break
		}
		value := in.Value(kind)
		plain := strings.TrimPrefix(strings.TrimPrefix(name, removedMark), opaqueMark)
		id, ok := registry.None, false
		if r.Table != nil {
			id, ok = r.Table.ids[plain]
		}
		switch {
		case !ok:
			r.invalid()
		case name[0] == removedMark[0]:
			p.Removed = append(p.Removed, id)
		case name[0] == opaqueMark[0]:
			raw, isBytes := value.([]byte)
			if !isBytes {
				r.invalid()
			}
			p.Set = append(p.Set, item.Value{Type: id, Data: item.Opaque(raw)})
		default:
			if r.Table.Component != nil {
				value = r.Table.Component(id, value)
			}
			p.Set = append(p.Set, item.Value{Type: id, Data: value})
		}
	}
	if in.Err() != nil || in.Remaining() != 0 {
		r.broken(in.Err())
		return nil
	}
	if len(p.Set)+len(p.Removed) == 0 {
		return nil
	}
	slices.SortFunc(p.Set, func(a, b item.Value) int { return int(a.Type - b.Type) })
	slices.Sort(p.Removed)
	return p
}
