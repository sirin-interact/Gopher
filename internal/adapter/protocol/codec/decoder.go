package codec

import (
	"errors"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// maxDepth limits how deep items may contain items.
const maxDepth = 64

// maxMemory limits what one packet may decode to, in the measure of nbt.MaxSize. A few compressed bytes can ask for much more.
const maxMemory = 2 * nbt.MaxSize

var (
	ErrDepth     = errors.New("nesting too deep")
	ErrMemory    = errors.New("content too large")
	ErrNotFinite = errors.New("number is not finite")
	ErrOrdinal   = errors.New("unknown enum constant")
	ErrID        = errors.New("unknown registry id")
	ErrTag       = errors.New("unknown tag")
	ErrKey       = errors.New("malformed identifier")
)

// leftOut reports whether an item of a client only loses a component for this, because the game allows it: what nobody here can check,
// and what would be too much for the clients that see it. Whatever else is wrong ends the connection, as in the game.
func leftOut(err error) bool {
	return errors.Is(err, errUnchecked) || errors.Is(err, ErrNotFinite) || errors.Is(err, ErrMemory) || errors.Is(err, ErrDepth)
}

// Decoder reads one packet. The first error sticks and later reads return zero values.
type Decoder struct {
	wire.Reader
	codec     *Codec
	depth     int
	memory    int
	untrusted bool // the values will be shown to other clients
	limits    bool // refuse what the game does not take from clients
	scratch   Encoder
	move      in.Move
}

func (d *Decoder) Failf(format string, args ...any) {
	if d.Err() == nil {
		d.Fail(fmt.Errorf(format, args...))
	}
}

func (d *Decoder) spend(n int) {
	if d.memory += n; d.memory > maxMemory {
		d.Fail(ErrMemory)
	}
}

func (d *Decoder) NBT() any {
	left := maxMemory - d.memory
	v, size := d.SizedNBT(min(nbt.MaxSize, left))
	if left < nbt.MaxSize && errors.Is(d.Err(), nbt.ErrSize) { // alone it might be small enough
		d.Reset(nil)
		d.Fail(ErrMemory)
	}
	d.spend(size)
	return v
}

// elements reads the length of a list for which the game sets no limit.
func (d *Decoder) elements(minSize int) int {
	n := d.Count(math.MaxInt32, minSize)
	if n > maxElements {
		d.Fail(ErrMemory)
		return 0
	}
	return n
}

func (d *Decoder) enter() bool {
	if d.depth++; d.depth > maxDepth {
		d.Fail(ErrDepth)
		return false
	}
	return true
}

func (d *Decoder) leave() { d.depth-- }

// fits fails unless the persistent value v can be written in shape s.
func (d *Decoder) fits(s Shape, v any) {
	if d.Err() != nil {
		return
	}
	d.scratch = Encoder{Writer: wire.Writer{B: d.scratch.B[:0]}, codec: d.codec, strict: true, limits: d.limits}
	if s.Write(&d.scratch, v); d.scratch.err != nil {
		d.Fail(d.scratch.err)
	}
}

func (d *Decoder) Finite() float64 {
	v := d.F64()
	if math.IsNaN(v) || math.IsInf(v, 0) {
		d.Fail(ErrNotFinite)
		return 0
	}
	return v
}

func (d *Decoder) Finite32() float32 {
	v := d.F32()
	if v != v || v > math.MaxFloat32 || v < -math.MaxFloat32 {
		d.Fail(ErrNotFinite)
		return 0
	}
	return v
}

func (d *Decoder) Vec() geom.Vec3 { return geom.Vec3{X: d.Finite(), Y: d.Finite(), Z: d.Finite()} }

func (d *Decoder) Rot() geom.Rot { return geom.Rot{Yaw: d.Finite32(), Pitch: d.Finite32()} }

// anyVec and anyRot leave it to the receiver to refuse what is not finite.
func (d *Decoder) anyVec() geom.Vec3 { return geom.Vec3{X: d.F64(), Y: d.F64(), Z: d.F64()} }

func (d *Decoder) anyRot() geom.Rot { return geom.Rot{Yaw: d.F32(), Pitch: d.F32()} }

func (d *Decoder) Pos() geom.BlockPos {
	x, y, z := d.BlockPos()
	return geom.BlockPos{X: x, Y: y, Z: z}
}

// Identifier reads a key and rejects characters that other clients would refuse.
func (d *Decoder) Identifier() string {
	s := d.Reader.Identifier()
	if d.Err() == nil && !validKey(s) {
		d.Fail(ErrKey)
		return ""
	}
	return s
}

func (d *Decoder) Key() key.Key { return key.Key(d.Identifier()) }

func validKey(s string) bool { return key.Key(s).Valid() }

// ID reads an entry that must exist in the registry.
func (d *Decoder) ID(reg key.Key) registry.ID {
	id := registry.ID(d.VarInt())
	if r := d.codec.data.Reg[reg]; r == nil || id < 0 || int(id) >= len(r.Keys) {
		d.Fail(ErrID)
		return 0
	}
	return id
}

// Name reads an entry that must exist in the registry and returns its key.
func (d *Decoder) Name(reg key.Key) string {
	id := d.ID(reg)
	if d.Err() != nil {
		return ""
	}
	return string(d.codec.data.Reg[reg].Keys[id])
}

// Enum reads the ordinal of a constant and returns its neutral number.
func (d *Decoder) Enum(name string) uint8 {
	n, m := d.VarInt(), d.codec.fromWire[name]
	if n < 0 || int(n) >= len(m) || m[n] < 0 {
		d.Fail(ErrOrdinal)
		return 0
	}
	return uint8(m[n])
}

// Choice reads an enum with n constants. Numbers outside of it mean the first one.
func (d *Decoder) Choice(n int32) uint8 {
	if v := d.VarInt(); v >= 0 && v < n {
		return uint8(v)
	}
	return 0
}

// Wrapped reads an enum with n constants. Numbers outside of it wrap around.
func (d *Decoder) Wrapped(n int32) uint8 { return uint8((d.VarInt()%n + n) % n) }
