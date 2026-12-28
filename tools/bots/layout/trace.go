package layout

import (
	"encoding/hex"
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// trace collects what a reader sees, one word for each value.
type trace struct {
	words []string
	name  func(registry key.Key, id int32) string // of an entry of a registry that the server has sent
}

// Trace reads the body of a packet that Check has accepted and returns its values as words, in the order on the wire. The entries of
// registries get their names, those that the server has sent through the function.
func (r *Reader) Trace(s State, id int32, name func(registry key.Key, id int32) string) []string {
	body := r.Rest()
	r.Reset(body)
	r.trace = &trace{name: name}
	r.version.received[s][id].fields(r)
	words := r.trace.words
	r.trace = nil
	r.Reset(body)
	return words
}

func (r *Reader) note(word string) {
	if r.trace != nil {
		r.trace.words = append(r.trace.words, word)
	}
}

func (r *Reader) noteInt(v int64) {
	if r.trace != nil {
		r.note(strconv.FormatInt(v, 10))
	}
}

func (r *Reader) noteFloat(v float64, size int) {
	if r.trace != nil {
		r.note(strconv.FormatFloat(v, 'g', 6, size))
	}
}

// rename puts the name of an entry in the place of the number that was just read.
func (r *Reader) rename(slot int, id int32) {
	if r.trace == nil || r.Err() != nil {
		return
	}
	name := ""
	if reg := r.version.data.Reg[slots[slot]]; reg != nil && !reg.Synced {
		name = string(reg.Keys[id])
	} else {
		name = r.trace.name(slots[slot], id)
	}
	r.trace.words[len(r.trace.words)-1] = strings.TrimPrefix(name, "minecraft:")
}

func (r *Reader) renameState(v int32) {
	if r.trace != nil && r.Err() == nil {
		name := r.version.data.AppendState(nil, registry.State(v))
		r.trace.words[len(r.trace.words)-1] = strings.TrimPrefix(string(name), "minecraft:")
	}
}

// join makes one word of those from the given one on.
func (r *Reader) join(from int) {
	if r.trace != nil {
		r.trace.words = append(r.trace.words[:from], strings.Join(r.trace.words[from:], ":"))
	}
}

func (r *Reader) words() int {
	if r.trace == nil {
		return 0
	}
	return len(r.trace.words)
}

// The methods below hide those of the wire reader to tell the trace what they return.

func (r *Reader) U8() uint8 {
	v := r.Reader.U8()
	r.noteInt(int64(v))
	return v
}

func (r *Reader) I8() int8 {
	v := r.Reader.I8()
	r.noteInt(int64(v))
	return v
}

func (r *Reader) Bool() bool { return r.U8() != 0 }

func (r *Reader) U16() uint16 { return uint16(r.I16()) }

func (r *Reader) I16() int16 {
	v := r.Reader.I16()
	r.noteInt(int64(v))
	return v
}

func (r *Reader) I32() int32 {
	v := r.Reader.I32()
	r.noteInt(int64(v))
	return v
}

func (r *Reader) I64() int64 {
	v := r.Reader.I64()
	r.noteInt(v)
	return v
}

func (r *Reader) F32() float32 {
	v := r.Reader.F32()
	r.noteFloat(float64(v), 32)
	return v
}

func (r *Reader) F64() float64 {
	v := r.Reader.F64()
	r.noteFloat(v, 64)
	return v
}

func (r *Reader) VarInt() int32 {
	v := r.Reader.VarInt()
	r.noteInt(int64(v))
	return v
}

func (r *Reader) VarLong() int64 {
	v := r.Reader.VarLong()
	r.noteInt(v)
	return v
}

func (r *Reader) Take(n int) []byte {
	b := r.Reader.Take(n)
	if r.trace != nil {
		r.note(hex.EncodeToString(b))
	}
	return b
}

func (r *Reader) Bytes(limit int) []byte {
	b := r.Reader.Bytes(limit)
	if r.trace != nil {
		r.note(strconv.Quote(string(b)))
	}
	return b
}

func (r *Reader) Velocity() (x, y, z float64) {
	x, y, z = r.Reader.Velocity()
	for _, v := range [...]float64{x, y, z} {
		r.noteFloat(math.Round(v*1e4)/1e4, 64)
	}
	return x, y, z
}

func (r *Reader) BlockPos() (x, y, z int32) {
	x, y, z = r.Reader.BlockPos()
	if r.trace != nil {
		r.note(strconv.Itoa(int(x)) + "," + strconv.Itoa(int(y)) + "," + strconv.Itoa(int(z)))
	}
	return x, y, z
}

func (r *Reader) NBT() any {
	v := r.Reader.NBT()
	if r.trace != nil {
		r.note(nbt.Format(v))
	}
	return v
}

// message writes a component in short: what it says, its arguments in brackets, its looks and what a click does behind it.
func message(b *strings.Builder, v any) {
	switch v := v.(type) {
	case string:
		b.WriteString(v)
	case *nbt.List:
		for _, part := range v.Items {
			message(b, part)
		}
	case *nbt.Compound:
		if inner, ok := v.Get(""); ok && v.Len() == 1 {
			message(b, inner)
			return
		}
		for _, name := range textContents {
			if s, ok := v.String(name); ok {
				b.WriteString(s)
				break
			}
		}
		if with, ok := v.List("with"); ok {
			b.WriteByte('(')
			for i, argument := range with.Items {
				if i > 0 {
					b.WriteString(", ")
				}
				message(b, argument)
			}
			b.WriteByte(')')
		}
		if extra, ok := v.Get("extra"); ok {
			message(b, extra)
		}
		if color, ok := v.String("color"); ok {
			b.WriteString("<" + color + ">")
		}
		for _, name := range textFlags {
			if on, ok := v.Get(name); ok {
				b.WriteString("<" + name + "=" + nbt.Format(on) + ">")
			}
		}
		if click, ok := v.Get("click_event"); ok {
			if action, ok := click.(*nbt.Compound).String("action"); ok {
				b.WriteString("<" + action + ">")
			}
		}
	default:
		if n, ok := nbt.AsFloat64(v); ok {
			b.WriteString(strconv.FormatFloat(n, 'g', -1, 64))
		} else {
			b.WriteString(nbt.Format(v))
		}
	}
}
