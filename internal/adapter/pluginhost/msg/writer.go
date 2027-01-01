// Package msg encodes and decodes the values of bridge messages.
package msg

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	removedMark = "!"
	opaqueMark  = "#"
)

// Table holds what item stacks and state ids are checked and translated with.
type Table struct {
	states, items atomic.Uint32
	// Component turns the disk form of a component into the one of package item. Nil keeps the NBT value.
	Component func(id registry.ID, disk any) any

	names, removed, opaque []string
	ids                    map[string]registry.ID
}

func NewTable(d *registry.Data) *Table {
	t := &Table{ids: map[string]registry.ID{}}
	t.Limits(d)
	types := d.Reg[key.MC("data_component_type")]
	if types == nil {
		return t
	}
	for i, k := range types.Keys {
		t.names = append(t.names, string(k))
		t.removed = append(t.removed, removedMark+string(k))
		t.opaque = append(t.opaque, opaqueMark+string(k))
		t.ids[string(k)] = registry.ID(i)
	}
	return t
}

// Limits publishes the validated sizes after bootstrap, before the plugins can access
// a world. The session's main and asynchronous readers already share the same table.
func (t *Table) Limits(d *registry.Data) {
	t.states.Store(uint32(len(d.States)))
	t.items.Store(uint32(len(d.Items)))
}

// Writer builds the payload of one message. A Writer with a grown buffer does not allocate.
type Writer struct {
	B     []byte
	Table *Table
}

func (w *Writer) Reset() { w.B = w.B[:0] }

func (w *Writer) Bool(v bool) {
	if v {
		w.B = append(w.B, 1)
	} else {
		w.B = append(w.B, 0)
	}
}

func (w *Writer) U8(v uint8)             { w.B = append(w.B, v) }
func (w *Writer) I8(v int8)              { w.B = append(w.B, byte(v)) }
func (w *Writer) U16(v uint16)           { w.B = binary.LittleEndian.AppendUint16(w.B, v) }
func (w *Writer) I16(v int16)            { w.U16(uint16(v)) }
func (w *Writer) U32(v uint32)           { w.B = binary.LittleEndian.AppendUint32(w.B, v) }
func (w *Writer) I32(v int32)            { w.U32(uint32(v)) }
func (w *Writer) I64(v int64)            { w.B = binary.LittleEndian.AppendUint64(w.B, uint64(v)) }
func (w *Writer) F32(v float32)          { w.U32(math.Float32bits(v)) }
func (w *Writer) F64(v float64)          { w.B = binary.LittleEndian.AppendUint64(w.B, math.Float64bits(v)) }
func (w *Writer) UUID(v [16]byte)        { w.B = append(w.B, v[:]...) }
func (w *Writer) State(v registry.State) { w.U32(uint32(v)) }

func (w *Writer) Str(v string) {
	w.U32(uint32(len(v)))
	w.B = append(w.B, v...)
}

func (w *Writer) Bytes(v []byte) {
	w.U32(uint32(len(v)))
	w.B = append(w.B, v...)
}

func (w *Writer) Pos(v geom.BlockPos) {
	w.I32(v.X)
	w.I32(v.Y)
	w.I32(v.Z)
}

func (w *Writer) Vec(v geom.Vec3) {
	w.F64(v.X)
	w.F64(v.Y)
	w.F64(v.Z)
}

func (w *Writer) Text(v text.Text) { w.NBT(v.Value) }

// NBT writes a nameless value. Nil has length zero.
func (w *Writer) NBT(v any) {
	at := len(w.B)
	w.U32(0)
	if v != nil {
		w.B = nbt.EncodeNetwork(w.B, v)
	}
	w.close(at)
}

func (w *Writer) close(at int) {
	binary.LittleEndian.PutUint32(w.B[at:], uint32(len(w.B)-at-4))
}

// Item writes the id, or -1 for an empty stack, the count and the component patch. A patch of length zero means defaults only.
func (w *Writer) Item(s item.Stack) {
	if s.Count <= 0 {
		w.I32(-1)
		w.I32(0)
		w.U32(0)
		return
	}
	w.I32(int32(s.Item))
	w.I32(s.Count)
	at := len(w.B)
	w.U32(0)
	if s.Patch != nil && len(s.Patch.Set)+len(s.Patch.Removed) > 0 {
		w.B = append(w.B, byte(nbt.CompoundKind))
		for _, c := range s.Patch.Set {
			w.component(c)
		}
		for _, id := range s.Patch.Removed {
			w.B = nbt.AppendHeader(w.B, nbt.CompoundKind, w.name(w.Table.removed, id))
			w.B = append(w.B, byte(nbt.End))
		}
		w.B = append(w.B, byte(nbt.End))
	}
	w.close(at)
}

func (w *Writer) name(list []string, id registry.ID) string {
	if id < 0 || int(id) >= len(list) {
		panic(fmt.Sprintf("msg: component id %d is not in the registry", id))
	}
	return list[id]
}

func (w *Writer) component(c item.Value) {
	switch v := c.Data.(type) {
	case item.Opaque:
		w.B = nbt.AppendHeader(w.B, nbt.ByteArray, w.name(w.Table.opaque, c.Type))
		w.B = append(nbt.AppendInt(w.B, int32(len(v))), v...)
	case item.Unit:
		w.B = append(nbt.AppendHeader(w.B, nbt.CompoundKind, w.name(w.Table.names, c.Type)), byte(nbt.End))
	case bool:
		w.B = nbt.AppendHeader(w.B, nbt.Byte, w.name(w.Table.names, c.Type))
		w.Bool(v)
	default:
		kind, ok := nbt.KindOf(v)
		if !ok {
			panic(fmt.Sprintf("msg: component %s holds a %T", w.name(w.Table.names, c.Type), v))
		}
		w.B = nbt.AppendValue(nbt.AppendHeader(w.B, kind, w.name(w.Table.names, c.Type)), v)
	}
}
