package layout

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var (
	errNumber     = errors.New("not a finite number")
	errRange      = errors.New("value out of range")
	errRegistry   = errors.New("id outside of its registry")
	errIdentifier = errors.New("malformed identifier")
	errText       = errors.New("malformed text")
	errNBT        = errors.New("wrong kind of NBT")
	errUTF8       = errors.New("malformed UTF-8")
	errEvent      = errors.New("no event of this version")
	errUnasked    = errors.New("sent although no client asked for it")
)

// Reader walks through one packet as a client that knows certain registries.
type Reader struct {
	wire.Reader
	version *Version
	sizes   []int32
	trace   *trace // nil most of the time
}

// field reads one part of a packet and fails the reader when no client could have read it.
type field func(*Reader)

// slots gives every registry that some packet refers to a fixed place in the size table.
var slots []key.Key

func slot(registry string) int {
	k := key.MC(registry)
	i := slices.Index(slots, k)
	if i < 0 {
		i = len(slots)
		slots = append(slots, k)
	}
	return i
}

// newcomers are the registries that older versions lack, with the first protocol that has them.
var newcomers = map[key.Key]int32{
	"minecraft:cat_sound_variant":       mc26_1,
	"minecraft:chicken_sound_variant":   mc26_1,
	"minecraft:cow_sound_variant":       mc26_1,
	"minecraft:pig_sound_variant":       mc26_1,
	"minecraft:world_clock":             mc26_1,
	"minecraft:block_transformer":       mc26_3,
	"minecraft:context_key_set":         mc26_3,
	"minecraft:command_suggestion_type": mc26_4,
}

// HasRegistry is false for registries that came after a protocol.
func HasRegistry(protocol int32, name key.Key) bool { return newcomers[name] <= protocol }

// since is one form from a protocol on and another one before it.
func since(protocol int32, newer, older field) field {
	return func(r *Reader) {
		if r.version.protocol >= protocol {
			newer(r)
		} else {
			older(r)
		}
	}
}

func seq(fields ...field) field {
	if len(fields) == 1 {
		return fields[0]
	}
	return func(r *Reader) {
		for _, f := range fields {
			f(r)
		}
	}
}

func boolean(r *Reader) {
	if r.U8() > 1 {
		r.Fail(errRange)
	}
}

func byte8(r *Reader)    { r.U8() }
func short(r *Reader)    { r.U16() }
func int32s(r *Reader)   { r.I32() }
func int64s(r *Reader)   { r.I64() }
func varint(r *Reader)   { r.VarInt() }
func varlong(r *Reader)  { r.VarLong() }
func uuid(r *Reader)     { r.Take(16) }
func pos(r *Reader)      { r.BlockPos() }
func chunkPos(r *Reader) { r.Take(8) }
func velocity(r *Reader) { r.Velocity() }
func rest(r *Reader)     { r.Rest() }

func float(r *Reader) {
	if f := r.F32(); f-f != 0 {
		r.Fail(errNumber)
	}
}

func health(r *Reader) { r.F32() } // Paper divides by zero for a raid that is about to begin

func double(r *Reader) {
	if f := r.F64(); f-f != 0 {
		r.Fail(errNumber)
	}
}

func natural(r *Reader) {
	if r.VarInt() < 0 {
		r.Fail(errRange)
	}
}

// below is a number from 0 to n-1, such as the position of a constant in an enum.
func below(n int32) field {
	return func(r *Reader) {
		if v := r.VarInt(); v < 0 || v >= n {
			r.Fail(errRange)
		}
	}
}

func byteBelow(n uint8) field {
	return func(r *Reader) {
		if r.U8() >= n {
			r.Fail(errRange)
		}
	}
}

func str(limit int) field { return func(r *Reader) { r.chars(limit) } }

func text8(r *Reader) { r.chars(wire.MaxString) }

// chars views a string of at most limit UTF-16 units.
func (r *Reader) chars(limit int) []byte {
	b := r.Bytes(3 * limit)
	if !utf8.Valid(b) {
		r.Fail(errUTF8)
		return nil
	}
	if len(b) > limit && wire.UTF16Len(string(b)) > limit {
		r.Fail(wire.ErrTooLong)
		return nil
	}
	return b
}

// identifier must be written with its namespace, as the game does.
func identifier(r *Reader) {
	if b := r.chars(wire.MaxString); r.Err() == nil && !validIdentifier(b) {
		r.Fail(errIdentifier)
	}
}

func validIdentifier(b []byte) bool {
	colon := -1
	for i, c := range b {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '-', c == '.':
		case c == '/' && colon >= 0:
		case c == ':' && colon < 0:
			colon = i
		default:
			return false
		}
	}
	return colon >= 0
}

func bytesUpTo(limit int) field { return func(r *Reader) { r.Bytes(limit) } }

func raw(n int) field { return func(r *Reader) { r.Take(n) } }

func opt(fields ...field) field {
	f := seq(fields...)
	return func(r *Reader) {
		switch r.U8() {
		case 0:
		case 1:
			f(r)
		default:
			r.Fail(errRange)
		}
	}
}

func either(yes, no field) field {
	return func(r *Reader) {
		switch r.U8() {
		case 0:
			no(r)
		case 1:
			yes(r)
		default:
			r.Fail(errRange)
		}
	}
}

func list(fields ...field) field { return listUpTo(math.MaxInt32, fields...) }

func listUpTo(limit int, fields ...field) field {
	f := seq(fields...)
	return func(r *Reader) {
		for range r.Len(limit) {
			if f(r); r.Err() != nil {
				return
			}
		}
	}
}

func times(n int, f field) field {
	return func(r *Reader) {
		for range n {
			f(r)
		}
	}
}

// choice is a number followed by the fields that belong to it.
func choice(cases ...field) field {
	return func(r *Reader) { pick(r, r.VarInt(), cases) }
}

func pick(r *Reader, i int32, cases []field) {
	if i < 0 || int(i) >= len(cases) {
		r.Fail(errRange)
		return
	}
	cases[i](r)
}

func none(*Reader) {}

func unasked(r *Reader) { r.Fail(errUnasked) }

func (r *Reader) id(slot int) int32 {
	v := r.VarInt()
	if v < 0 || v >= r.sizes[slot] {
		r.Fail(errRegistry)
		return 0
	}
	r.rename(slot, v)
	return v
}

func id(registry string) field {
	s := slot(registry)
	return func(r *Reader) { r.id(s) }
}

// holder is an entry of a registry, or a value of its own behind a zero.
func holder(registry string, inline ...field) field {
	s, f := slot(registry), seq(inline...)
	return func(r *Reader) {
		switch v := r.VarInt(); {
		case v == 0:
			f(r)
		case v < 0 || v > r.sizes[s]:
			r.Fail(errRegistry)
		default:
			r.rename(s, v-1)
		}
	}
}

// set is a tag or a list of entries of a registry.
func set(registry string) field {
	s := slot(registry)
	return func(r *Reader) {
		n := r.VarInt()
		if n == 0 {
			identifier(r)
			return
		}
		if n < 0 {
			r.Fail(errRange)
		}
		for i := int32(1); i < n && r.Err() == nil; i++ {
			r.id(s)
		}
	}
}

func state(r *Reader) { r.state(r.VarInt()) }

func (r *Reader) state(v int32) {
	if v < 0 || v >= r.version.states {
		r.Fail(errRegistry)
	}
	r.renameState(v)
}

// bySlot selects the fields by an entry of a registry. The names are resolved by Bind.
type bySlot struct {
	registry string
	cases    map[string]field
	other    field // of entries that need no fields of their own
}

func (b *bySlot) bind(d *registry.Data) ([]field, error) {
	keys := d.Reg[key.MC(b.registry)]
	if keys == nil {
		return nil, nil // Bind reports it unless the version is older than the registry
	}
	fields := make([]field, len(keys.Keys))
	for i, k := range keys.Keys {
		f, ok := b.cases[strings.TrimPrefix(string(k), "minecraft:")]
		if !ok {
			f = b.other
		}
		if f == nil {
			return nil, fmt.Errorf("no layout of %s in %s", k, b.registry)
		}
		fields[i] = f
	}
	return fields, nil
}
