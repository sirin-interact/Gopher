package codec

import (
	"fmt"
	"math"
	"reflect"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Encoder writes one message. The first error sticks and makes the whole message fail.
type Encoder struct {
	wire.Writer
	codec    *Codec
	ids      []int32
	err      error
	batch    bool
	bundle   bool
	parts    int // packets in the batch so far
	part     int
	strict   bool // refuse persistent values that a client might fail to parse
	limits   bool // refuse numbers that the game does not take from clients and commands
	checking bool // validate a shape inside a value that is sent whole
}

// Packet starts the packet with the given position among the names the message was registered with.
func (e *Encoder) Packet(i int) {
	e.begin()
	e.VarInt(e.ids[i])
}

func (e *Encoder) begin() {
	if e.batch {
		e.closePart()
		e.B, e.part = wire.BeginPart(e.B)
		e.parts++
	}
}

// Batch allows a message to consist of any number of packets.
func (e *Encoder) Batch() {
	if !e.batch {
		e.batch, e.part, e.parts = true, -1, 0
		e.B = wire.BeginBatch(e.B)
	}
}

func (e *Encoder) closePart() {
	if e.batch && e.part >= 0 {
		e.B = wire.EndPart(e.B, e.part)
		e.part = -1
	}
}

func (e *Encoder) message(m out.Message) {
	entry, ok := e.codec.out[reflect.TypeOf(m)]
	if !ok {
		return
	}
	outer := e.ids
	e.ids = entry.ids
	if entry.single {
		e.Packet(0)
	}
	entry.write(e, m)
	e.ids = outer
}

func (e *Encoder) Fail(err error) {
	if e.err == nil {
		e.err = err
	}
}

func (e *Encoder) want(what string, got any) {
	switch kind, _ := nbt.KindOf(got); kind {
	case nbt.ByteArray, nbt.IntArray, nbt.LongArray, nbt.ListKind, nbt.CompoundKind:
		e.Fail(fmt.Errorf("want %s, got %s", what, kind))
	default:
		e.Fail(fmt.Errorf("want %s, got %T %.80s", what, got, fmt.Sprint(got)))
	}
}

func (e *Encoder) String(s string) { e.StringMax(s, math.MaxInt16) }

// StringMax writes text and fails when it has more than limit UTF-16 units, which would disconnect the client.
func (e *Encoder) StringMax(s string, limit int) {
	if len(s) > limit && wire.UTF16Len(s) > limit {
		e.Fail(fmt.Errorf("text %.32q... is longer than %d characters", s, limit))
		return
	}
	if !e.checking {
		e.Writer.String(s)
	}
}

// check runs the same field checks as a write. Discard the small fixed fields
// and skip copying strings and encoding nested NBT altogether.
func (e *Encoder) check(s Shape, v any) {
	outer, at := e.checking, len(e.B)
	e.checking = true
	s.Write(e, v)
	e.checking, e.B = outer, e.B[:at]
}

func (e *Encoder) NBT(v any) {
	if !e.checking {
		e.Writer.NBT(v)
	}
}

// Key fails for keys that would disconnect the client.
func (e *Encoder) Key(k key.Key) {
	if !validKey(string(k)) {
		e.Fail(fmt.Errorf("%w %.80q", ErrKey, k))
		return
	}
	e.String(string(k))
}

// Component writes a chat component. The zero Text is empty. One that would disconnect the client loses its form.
func (e *Encoder) Component(t text.Text) {
	if t.Value == nil {
		t.Value = ""
	}
	if _, plain := t.Value.(string); !plain && e.err == nil {
		if checkText(e, t.Value); e.err != nil {
			e.codec.warn(fmt.Errorf("a text: %w", e.err))
			e.err, t.Value = nil, new(command.Lang).Plain(t)
		}
	}
	e.NBT(t.Value)
}

func (e *Encoder) OptComponent(t *text.Text) {
	if e.Bool(t != nil); t != nil {
		e.Component(*t)
	}
}

func (e *Encoder) Pos(p geom.BlockPos) { e.BlockPos(p.X, p.Y, p.Z) }

func (e *Encoder) Vec(v geom.Vec3) {
	e.F64(v.X)
	e.F64(v.Y)
	e.F64(v.Z)
}

// ID writes a registry entry that must exist.
func (e *Encoder) ID(reg key.Key, id registry.ID) { e.entry(e.codec.data.Reg[reg], reg, id) }

// entry is ID for a registry that is known already.
func (e *Encoder) entry(r *registry.Registry, reg key.Key, id registry.ID) {
	if r == nil || id < 0 || int(id) >= len(r.Keys) {
		e.Fail(fmt.Errorf("%s has no entry %d", reg, id))
		return
	}
	e.VarInt(int32(id))
}

// Holder writes a registry entry in the form that leaves room for inline values.
func (e *Encoder) Holder(reg key.Key, id registry.ID) {
	if r := e.codec.data.Reg[reg]; r == nil || id < 0 || int(id) >= len(r.Keys) {
		e.Fail(fmt.Errorf("%s has no entry %d", reg, id))
		return
	}
	e.VarInt(int32(id) + 1)
}

// Named writes the id of a registry entry given by name.
func (e *Encoder) Named(reg key.Key, name string) {
	id, ok := e.codec.lookup(reg, name)
	if !ok {
		e.Fail(fmt.Errorf("%s has no entry %.80q", reg, name))
		return
	}
	e.VarInt(int32(id))
}

// Tag fails for tags that clients do not know, which would disconnect them.
func (e *Encoder) Tag(reg, tag key.Key) {
	if _, ok := e.codec.data.TagsOf(reg)[tag]; !ok {
		e.Fail(fmt.Errorf("%s has no tag %.80q", reg, tag))
		return
	}
	e.Key(tag)
}

// Enum writes a neutral constant as the ordinal it has in this version.
func (e *Encoder) Enum(name string, neutral uint8) {
	e.VarInt(int32(e.Ordinal(name, neutral)))
}

func (e *Encoder) Ordinal(name string, neutral uint8) uint8 {
	m := e.codec.toWire[name]
	if int(neutral) >= len(m) || m[neutral] < 0 {
		e.Fail(fmt.Errorf("%s has no constant %d", name, neutral))
		return 0
	}
	return uint8(m[neutral])
}
