package codec

import (
	"cmp"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Shape converts one value between its persistent form, as on disk, and its network form.
type Shape struct {
	Write func(*Encoder, any)
	Read  func(*Decoder) any
}

// maxElements bounds lists for which the game sets no limit.
const maxElements = 4096

// What lists and compounds take beside their contents.
const (
	elementMemory  = 32
	compoundMemory = 128
)

var (
	VarInt     = integer((*Encoder).VarInt, (*Decoder).VarInt)
	Int        = integer((*Encoder).I32, (*Decoder).I32)
	UByte      = Shape{writeUByte, func(d *Decoder) any { return int8(min(max(d.VarInt(), 0), 255)) }}
	Color      = Shape{writeColor, Int.Read}
	Float      = Shape{writeFloat, readFloat}
	Double     = Shape{writeDouble, readDouble}
	Bool       = Shape{writeBool, func(d *Decoder) any { return d.Bool() }}
	String     = StringOf(math.MaxInt16)
	Identifier = Shape{writeIdentifier, func(d *Decoder) any { return d.Identifier() }}
	Position   = Shape{writePosition, readPosition}
	assetPath  = Shape{writeAssetPath, readAssetPath}
	UUID       = Shape{writeUUID, readUUID}
	Unit       = Shape{func(*Encoder, any) {}, func(*Decoder) any { return item.Unit{} }}
	Compound   = Shape{writeCompound, readCompound}
)

func integer(write func(*Encoder, int32), read func(*Decoder) int32) Shape {
	return Shape{
		func(e *Encoder, v any) {
			n, ok := number(v)
			if !ok {
				e.want("a number", v)
			}
			write(e, int32(n))
		},
		func(d *Decoder) any { return read(d) },
	}
}

// writeUByte undoes the sign that the persistent form gives to numbers above 127.
func writeUByte(e *Encoder, v any) {
	n, ok := number(v)
	if !ok {
		e.want("a number", v)
	}
	e.VarInt(int32(uint8(n)))
}

func number(v any) (int64, bool) {
	if b, ok := v.(bool); ok {
		return int64(flag(b)), true
	}
	return nbt.AsInt64(v)
}

func flag(b bool) int8 {
	if b {
		return 1
	}
	return 0
}

func writeFloat(e *Encoder, v any) {
	f, ok := nbt.AsFloat64(v)
	if !ok {
		e.want("a number", v)
	}
	e.F32(float32(f))
}

func writeDouble(e *Encoder, v any) {
	f, ok := nbt.AsFloat64(v)
	if !ok {
		e.want("a number", v)
	}
	e.F64(f)
}

// Clients could spread a number that is none to everybody who sees their items.
func readFloat(d *Decoder) any {
	if d.untrusted {
		return d.Finite32()
	}
	return d.F32()
}

func readDouble(d *Decoder) any {
	if d.untrusted {
		return d.Finite()
	}
	return d.F64()
}

func writeBool(e *Encoder, v any) {
	n, ok := number(v)
	if !ok {
		e.want("a boolean", v)
	}
	e.Bool(n != 0)
}

// writeColor also takes the list of three or four floats that datapacks may use.
func writeColor(e *Encoder, v any) {
	l, ok := v.(*nbt.List)
	if !ok {
		Int.Write(e, v)
		return
	}
	argb := uint32(0xFF)
	for i := range l.Items {
		f, ok := nbt.AsFloat64(unwrap(l.Items[i]))
		if !ok || len(l.Items) < 3 || len(l.Items) > 4 {
			e.want("a colour", v)
			return
		}
		c := uint32(math.Floor(min(max(f, 0), 1) * 255))
		if i == 3 {
			argb = argb&0xFFFFFF | c<<24
		} else {
			argb = argb<<8 | c
		}
	}
	e.I32(int32(argb))
}

// Between is a VarInt from lo to hi.
func Between(lo, hi int32) Shape {
	return Shape{
		func(e *Encoder, v any) {
			if n, ok := number(v); !ok || n < int64(lo) || n > int64(hi) {
				e.want(fmt.Sprintf("a number from %d to %d", lo, hi), v)
			}
			VarInt.Write(e, v)
		},
		func(d *Decoder) any {
			n := d.VarInt()
			if n < lo || n > hi {
				d.Failf("number %d is not between %d and %d", n, lo, hi)
			}
			return n
		},
	}
}

// StringOf is text of at most limit UTF-16 units.
func StringOf(limit int) Shape {
	return Shape{
		func(e *Encoder, v any) {
			s, ok := v.(string)
			if !ok {
				e.want("a string", v)
			}
			e.StringMax(s, limit)
		},
		func(d *Decoder) any { return d.String(limit) },
	}
}

func writeIdentifier(e *Encoder, v any) {
	s, ok := v.(string)
	if !ok {
		e.want("an identifier", v)
		return
	}
	e.Key(key.Key(canonical(s)))
}

func writeAssetPath(e *Encoder, v any) {
	s, ok := v.(string)
	if !ok || !validKey(":"+s) {
		e.want("a path", v)
		return
	}
	e.String(s)
}

func readAssetPath(d *Decoder) any {
	s := d.String(math.MaxInt16)
	if !validKey(":" + s) {
		d.Fail(ErrKey)
	}
	return s
}

func writePosition(e *Encoder, v any) {
	x, n := elements(v)
	if n != 3 {
		e.want("a block position", v)
		return
	}
	var p [3]int64
	for i := range p {
		var ok bool
		if p[i], ok = number(x(i)); !ok {
			e.want("a coordinate", x(i))
		}
	}
	e.BlockPos(int32(p[0]), int32(p[1]), int32(p[2]))
}

func readPosition(d *Decoder) any {
	x, y, z := d.BlockPos()
	return []int32{x, y, z}
}

func writeUUID(e *Encoder, v any) {
	x, n := elements(v)
	if n != 4 {
		e.want("a uuid", v)
		return
	}
	for i := range 4 {
		part, ok := number(x(i))
		if !ok {
			e.want("a part of a uuid", x(i))
		}
		e.I32(int32(part))
	}
}

func readUUID(d *Decoder) any { return []int32{d.I32(), d.I32(), d.I32(), d.I32()} }

// writeCompound also takes text in the notation of commands, as the game does.
func writeCompound(e *Encoder, v any) {
	if s, ok := v.(string); ok {
		parsed, err := nbt.Parse(s)
		if err != nil {
			e.Fail(err)
			return
		}
		v = parsed
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		e.want("a compound", v)
	}
	e.NBT(c)
}

func readCompound(d *Decoder) any {
	c, ok := d.NBT().(*nbt.Compound)
	if !ok {
		d.Failf("want a compound")
	}
	return c
}

// NBT sends the persistent value itself. It must fit check, because clients parse it strictly.
func NBT(check Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			if _, ok := v.(item.Unit); ok {
				v = nbt.NewCompound()
			}
			if _, ok := nbt.KindOf(v); !ok {
				e.want("nbt", v)
				return
			}
			at := len(e.B)
			if check.Write(e, v); e.strict || e.err != nil {
				return
			}
			e.B = e.B[:at]
			e.NBT(v)
		},
		func(d *Decoder) any {
			v := d.NBT()
			if d.untrusted {
				d.fits(check, v)
			}
			return v
		},
	}
}

// Names is an enum that counts from zero. Numbers without a name read as the first one.
func Names(names ...string) Shape {
	codes := make(map[string]int32, len(names))
	for i, n := range names {
		codes[n] = int32(i)
	}
	return Codes(names[0], codes)
}

// Codes is an enum with arbitrary numbers.
func Codes(fallback string, codes map[string]int32) Shape {
	names := make(map[int32]string, len(codes))
	for n, c := range codes {
		names[c] = n
	}
	return Shape{
		func(e *Encoder, v any) {
			s, _ := v.(string)
			c, ok := codes[s]
			if !ok {
				e.want("one of "+fmt.Sprint(names), v)
			}
			e.VarInt(c)
		},
		func(d *Decoder) any {
			if n, ok := names[d.VarInt()]; ok {
				return n
			}
			return fallback
		},
	}
}

// List holds at most limit elements. Zero means no limit of the game.
func List(elem Shape, limit int) Shape {
	return Shape{
		func(e *Encoder, v any) {
			at, n := elements(v)
			if n < 0 || limit > 0 && n > limit {
				e.want("a list", v)
				return
			}
			e.VarInt(int32(n))
			for i := 0; i < n && e.err == nil; i++ {
				elem.Write(e, at(i))
			}
		},
		func(d *Decoder) any {
			n := d.Count(cmp.Or(limit, maxElements), 1)
			d.spend(n * elementMemory)
			items := make([]any, 0, min(n, 64))
			for i := 0; i < n && d.Err() == nil; i++ {
				items = append(items, elem.Read(d))
			}
			if d.Err() != nil {
				return nil
			}
			return pack(items)
		},
	}
}

// Fixed is a list without a count on the wire.
func Fixed(elem Shape, n int) Shape {
	return Shape{
		func(e *Encoder, v any) {
			at, have := elements(v)
			if have != n {
				e.want(fmt.Sprintf("a list of %d", n), v)
				return
			}
			for i := range n {
				elem.Write(e, at(i))
			}
		},
		func(d *Decoder) any {
			items := make([]any, n)
			for i := range items {
				items[i] = elem.Read(d)
			}
			if d.Err() != nil {
				return nil
			}
			return pack(items)
		},
	}
}

// Compact is a list whose persistent form drops the brackets around a single element.
func Compact(elem Shape) Shape {
	list := List(elem, 0)
	return Shape{
		func(e *Encoder, v any) {
			if _, n := elements(v); n < 0 {
				v = nbt.NewList(nbt.End, v)
			}
			list.Write(e, v)
		},
		func(d *Decoder) any {
			v := list.Read(d)
			if at, n := elements(v); n == 1 {
				return at(0)
			}
			return v
		},
	}
}

// Map has keys of one shape and values of another. The persistent form is a compound.
func Map(k, v Shape) Shape {
	return Shape{
		func(e *Encoder, x any) {
			c, ok := x.(*nbt.Compound)
			if !ok {
				e.want("a compound", x)
			}
			e.VarInt(int32(c.Len()))
			for name, value := range c.All() {
				if e.err != nil {
					return
				}
				k.Write(e, name)
				v.Write(e, value)
			}
		},
		func(d *Decoder) any {
			n := d.Count(maxElements, 2)
			d.spend(compoundMemory + 2*n*elementMemory)
			c := nbt.NewCompound()
			for i := 0; i < n && d.Err() == nil; i++ {
				name, _ := k.Read(d).(string)
				put(c, name, v.Read(d))
			}
			return c
		},
	}
}

// Field is one part of a Record, in wire order.
type Field struct {
	name     string
	shape    Shape
	fallback any
	optional bool
	always   bool
}

// Req is a field that must be present.
func Req(name string, s Shape) Field { return Field{name: name, shape: s} }

// Def is a field that the persistent form leaves out when it equals fallback.
func Def(name string, s Shape, fallback any) Field {
	return Field{name: name, shape: s, fallback: fallback}
}

// Always is a field that may be missing on disk but is always written.
func Always(name string, s Shape, fallback any) Field {
	return Field{name: name, shape: s, fallback: fallback, always: true}
}

// Opt is a field with a presence flag on the wire.
func Opt(name string, s Shape) Field { return Field{name: name, shape: s, optional: true} }

// empty is the default of list fields.
var empty = &nbt.List{}

// Record is a compound with known fields.
func Record(fields ...Field) Shape {
	return Shape{
		func(e *Encoder, v any) {
			c, ok := v.(*nbt.Compound)
			if !ok {
				e.want("a compound", v)
				return
			}
			for i := range fields {
				fields[i].write(e, c)
			}
		},
		func(d *Decoder) any {
			d.spend(compoundMemory)
			c := nbt.NewCompound()
			for i := range fields {
				fields[i].read(d, c)
			}
			return c
		},
	}
}

func (f *Field) write(e *Encoder, c *nbt.Compound) {
	v, ok := c.Get(f.name)
	if f.optional {
		if e.Bool(ok); !ok {
			return
		}
	}
	if !ok {
		if v = f.fallback; v == nil {
			e.Fail(fmt.Errorf("field %s is missing", f.name))
			return
		}
	}
	f.shape.Write(e, v)
}

func (f *Field) read(d *Decoder, c *nbt.Compound) {
	if f.optional && !d.Bool() || d.Err() != nil {
		return
	}
	v := plain(f.shape.Read(d))
	if f.fallback != nil && !f.always && same(v, f.fallback) {
		return
	}
	put(c, f.name, v)
}

func same(v, fallback any) bool {
	if fallback == any(empty) {
		_, n := elements(v)
		return n == 0
	}
	return nbt.Equal(v, fallback)
}

// put stores v in the form NBT has for it. Nothing is stored after a read error.
func put(c *nbt.Compound, name string, v any) {
	v = plain(v)
	if _, ok := nbt.KindOf(v); ok {
		c.Put(name, v)
	}
}

func plain(v any) any {
	switch v := v.(type) {
	case bool:
		return flag(v)
	case item.Unit:
		return nbt.NewCompound()
	}
	return v
}

// pack builds the list the game would write: arrays for integers and booleans, wrapped elements when kinds differ.
func pack(items []any) any {
	if len(items) == 0 {
		return &nbt.List{}
	}
	var kind nbt.Kind
	mixed := false
	for i := range items {
		items[i] = plain(items[i])
		k, _ := nbt.KindOf(items[i])
		mixed = mixed || i > 0 && k != kind
		kind = k
	}
	switch {
	case mixed:
		for i, v := range items {
			if _, ok := v.(*nbt.Compound); !ok {
				items[i] = nbt.NewCompound().Put("", v)
			}
		}
		return &nbt.List{Kind: nbt.CompoundKind, Items: items}
	case kind == nbt.Int:
		out := make([]int32, len(items))
		for i, v := range items {
			out[i] = v.(int32)
		}
		return out
	case kind == nbt.Byte:
		out := make([]byte, len(items))
		for i, v := range items {
			out[i] = byte(v.(int8))
		}
		return out
	}
	return &nbt.List{Kind: kind, Items: items}
}

// elements gives access to anything the game reads as a list. The count is negative for other values.
func elements(v any) (at func(int) any, n int) {
	switch v := v.(type) {
	case *nbt.List:
		return func(i int) any { return unwrap(v.Items[i]) }, v.Len()
	case []int32:
		return func(i int) any { return v[i] }, len(v)
	case []byte:
		return func(i int) any { return int8(v[i]) }, len(v)
	case []int64:
		return func(i int) any { return v[i] }, len(v)
	}
	return nil, -1
}

func unwrap(v any) any {
	if c, ok := v.(*nbt.Compound); ok && c.Len() == 1 {
		if x, ok := c.Get(""); ok {
			return x
		}
	}
	return v
}
