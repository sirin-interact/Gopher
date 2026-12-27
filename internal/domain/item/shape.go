package item

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// shape knows the saved form of a component. NBT alone cannot tell a boolean from a byte or an array from a list, and
// data files do not say whether a number is a float. A shape returns the client's hash of v or, when keep is set, v
// with exact types and without fields that equal their default.
type shape func(v any, keep bool) (hash uint32, exact any, ok bool)

func leaf[T any](read func(any) (T, bool), hash func(T) uint32) shape {
	return func(v any, keep bool) (uint32, any, bool) {
		x, ok := read(v)
		if !ok {
			return 0, nil, false
		}
		if keep {
			return 0, x, true
		}
		return hash(x), nil, true
	}
}

func readWhole(v any) (int64, bool) {
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	return nbt.AsInt64(v)
}

func readInt(v any) (int32, bool) {
	n, ok := readWhole(v)
	return int32(n), ok
}

func readByte(v any) (int8, bool) {
	n, ok := readWhole(v)
	return int8(n), ok
}

func readBool(v any) (bool, bool) {
	n, ok := readWhole(v)
	return n != 0, ok
}

func readFloat(v any) (float32, bool) {
	f, ok := nbt.AsFloat64(v)
	return float32(f), ok
}

func readString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

// Canonical adds the namespace that names may leave out.
func Canonical(name string) string {
	if strings.Contains(name, ":") || name == "" {
		return name
	}
	return "minecraft:" + name
}

func readName(v any) (string, bool) {
	s, ok := v.(string)
	if tag, isTag := strings.CutPrefix(s, "#"); isTag {
		return "#" + Canonical(tag), ok
	}
	return Canonical(s), ok && s != ""
}

func readInts(v any) ([]int32, bool) {
	if v, ok := v.([]int32); ok {
		return v, true
	}
	n := length(v)
	if n < 0 {
		return nil, false
	}
	out := make([]int32, n)
	for i := range out {
		x, ok := readInt(element(v, i))
		if !ok {
			return nil, false
		}
		out[i] = x
	}
	return out, true
}

var (
	intShape    = leaf(readInt, hashInt)
	byteShape   = leaf(readByte, hashByte)
	longShape   = leaf(readWhole, hashLong)
	floatShape  = leaf(readFloat, hashFloat)
	doubleShape = leaf(nbt.AsFloat64, hashDouble)
	stringShape = leaf(readString, hashString)
	nameShape   = leaf(readName, hashString)
	arrayShape  = leaf(readInts, hashInts)
	colorShape  = leaf(readColor, hashInt)
)

// boolShape keeps a bare boolean, but NBT can only hold it as a byte.
var boolShape = leaf(readBool, hashBool)

func unitShape(v any, _ bool) (uint32, any, bool) {
	switch v := v.(type) {
	case Unit:
	case *nbt.Compound:
		if v.Len() > 0 {
			return 0, nil, false
		}
	default:
		return 0, nil, false
	}
	return hashUnit(struct{}{}), Unit{}, true
}

func nbtShape(v any, keep bool) (uint32, any, bool) {
	if _, ok := v.(Unit); ok {
		return unitShape(v, false)
	}
	if keep {
		_, ok := nbt.KindOf(v)
		return 0, v, ok
	}
	h, ok := hashNBT(v, 0)
	return h, v, ok
}

// readColor also takes the list of three or four floats that data files may use.
func readColor(v any) (int32, bool) {
	l, ok := v.(*nbt.List)
	if !ok {
		return readInt(v)
	}
	if l.Len() < 3 || l.Len() > 4 {
		return 0, false
	}
	argb := uint32(0xFF)
	for i := range l.Items {
		f, ok := nbt.AsFloat64(l.Items[i])
		if !ok {
			return 0, false
		}
		part := uint32(math.Floor(min(max(f, 0), 1) * 255))
		if i == 3 {
			argb = argb&0xFFFFFF | part<<24
		} else {
			argb = argb<<8 | part
		}
	}
	return int32(argb), true
}

// length counts the elements of anything that is a list in saved data, or returns -1.
func length(v any) int {
	switch v := v.(type) {
	case *nbt.List:
		return v.Len()
	case []int32:
		return len(v)
	case []byte:
		return len(v)
	case []int64:
		return len(v)
	}
	return -1
}

func element(v any, i int) any {
	switch v := v.(type) {
	case *nbt.List:
		return unwrap(v.Items[i])
	case []int32:
		return v[i]
	case []byte:
		return int8(v[i])
	case []int64:
		return v[i]
	}
	return nil
}

// unwrap undoes how lists with mixed kinds are saved.
func unwrap(v any) any {
	if c, ok := v.(*nbt.Compound); ok && c.Len() == 1 {
		if x, ok := c.Get(""); ok {
			return x
		}
	}
	return v
}

// plain is the NBT form of a value inside a compound or list.
func plain(v any) any {
	switch v := v.(type) {
	case bool:
		if v {
			return int8(1)
		}
		return int8(0)
	case Unit:
		return nbt.NewCompound()
	}
	return v
}

// pack builds the list the game would save: arrays for integers and booleans, wrapped elements when kinds differ.
func pack(items []any) any {
	if len(items) == 0 {
		return &nbt.List{}
	}
	mixed := false
	first, _ := nbt.KindOf(plain(items[0]))
	for i := range items {
		items[i] = plain(items[i])
		kind, _ := nbt.KindOf(items[i])
		mixed = mixed || kind != first
	}
	switch {
	case mixed:
		for i, v := range items {
			if _, ok := v.(*nbt.Compound); !ok {
				items[i] = nbt.NewCompound().Put("", v)
			}
		}
		return &nbt.List{Kind: nbt.CompoundKind, Items: items}
	case first == nbt.Int:
		out := make([]int32, len(items))
		for i, v := range items {
			out[i] = v.(int32)
		}
		return out
	case first == nbt.Byte:
		out := make([]byte, len(items))
		for i, v := range items {
			out[i] = byte(v.(int8))
		}
		return out
	}
	return &nbt.List{Kind: first, Items: items}
}

func listOf(elem shape) shape {
	return func(v any, keep bool) (uint32, any, bool) {
		n := length(v)
		if n < 0 {
			return 0, nil, false
		}
		sum := startNode(tagList)
		var items []any
		for i := range n {
			h, x, ok := elem(element(v, i), keep)
			if !ok {
				return 0, nil, false
			}
			if keep {
				items = append(items, x)
			} else {
				sum = sum.u32(h)
			}
		}
		if keep {
			return 0, pack(items), true
		}
		return sum.u8(tagListEnd).sum(), nil, true
	}
}

// oneOrList is a list that is saved without brackets when it has one element.
func oneOrList(elem shape) shape {
	list := listOf(elem)
	return func(v any, keep bool) (uint32, any, bool) {
		switch length(v) {
		case -1:
			return elem(v, keep)
		case 1:
			return elem(element(v, 0), keep)
		}
		return list(v, keep)
	}
}

// setShape is a tag, a name or a list of names.
var setShape = oneOrList(nameShape)

func mapOf(rename func(string) string, value shape) shape {
	return func(v any, keep bool) (uint32, any, bool) {
		c, ok := v.(*nbt.Compound)
		if !ok {
			return 0, nil, false
		}
		var buf [8]hashedEntry
		entries, exact := buf[:0], (*nbt.Compound)(nil)
		if keep {
			exact = nbt.NewCompound()
		}
		for k, x := range c.All() {
			k = rename(k)
			h, data, ok := value(x, keep)
			if !ok {
				return 0, nil, false
			}
			if keep {
				exact.Put(k, plain(data))
			} else {
				entries = append(entries, hashedEntry{hashString(k), h})
			}
		}
		return entryHash(entries, keep), exact, true
	}
}

func same(s string) string { return s }

func entryHash(entries []hashedEntry, keep bool) uint32 {
	if keep {
		return 0
	}
	return hashEntries(entries)
}

type field struct {
	name     string
	hash     uint32
	shape    shape
	fallback uint32 // hash of the default
	exact    any    // the default
	omitted  bool   // left out when it equals the default
	required bool
	implied  bool // hashed as the default when it is missing
}

func required(name string, s shape) field { return field{name: name, shape: s, required: true} }
func optional(name string, s shape) field { return field{name: name, shape: s} }

// unless is a field that is saved unless it equals its default.
func unless(name string, s shape, fallback any) field {
	h, _, ok := s(fallback, false)
	_, exact, fits := s(fallback, true)
	if !ok || !fits {
		panic("item: default of " + name + " does not fit its shape")
	}
	return field{name: name, shape: s, fallback: h, exact: plain(exact), omitted: true}
}

// always is a field that is saved even when it was missing.
func always(name string, s shape, fallback any) field {
	f := unless(name, s, fallback)
	f.omitted, f.implied = false, true
	return f
}

// record is a compound with known fields. Unknown keys do not count for the hash and are kept.
func record(fields ...field) shape {
	for i := range fields {
		fields[i].hash = hashString(fields[i].name)
	}
	return func(v any, keep bool) (uint32, any, bool) {
		c, ok := v.(*nbt.Compound)
		if !ok {
			return 0, nil, false
		}
		var buf [16]hashedEntry
		entries, exact := buf[:0], (*nbt.Compound)(nil)
		if keep {
			exact = nbt.NewCompound()
			for k, x := range c.All() {
				if !slices.ContainsFunc(fields, func(f field) bool { return f.name == k }) {
					exact.Put(k, x)
				}
			}
		}
		for i := range fields {
			f := &fields[i]
			x, present := c.Get(f.name)
			if !present {
				if f.required {
					return 0, nil, false
				}
				if f.implied {
					entries = append(entries, hashedEntry{f.hash, f.fallback})
				}
				continue
			}
			h, data, ok := f.shape(x, keep)
			if !ok {
				return 0, nil, false
			}
			if data = plain(data); f.omitted && (keep && nbt.Equal(data, f.exact) || !keep && h == f.fallback) {
				continue
			}
			if keep {
				exact.Put(f.name, data)
			} else {
				entries = append(entries, hashedEntry{f.hash, h})
			}
		}
		return entryHash(entries, keep), exact, true
	}
}

// oneOf is a record whose fields depend on the name in its field "type".
func oneOf(kinds map[string][]field) shape {
	shapes := make(map[string]shape, len(kinds))
	for name, fields := range kinds {
		shapes[name] = record(append(fields, required("type", nameShape))...)
	}
	return func(v any, keep bool) (uint32, any, bool) {
		c, _ := v.(*nbt.Compound)
		kind, _ := c.String("type")
		s := shapes[Canonical(kind)]
		if s == nil {
			return 0, nil, false
		}
		return s(v, keep)
	}
}

// short takes a bare value as a record that has only the field name.
func short(name string, s shape) shape {
	return func(v any, keep bool) (uint32, any, bool) {
		if _, ok := v.(*nbt.Compound); !ok {
			if _, ok := nbt.KindOf(v); !ok {
				return 0, nil, false
			}
			v = nbt.NewCompound().Put(name, v)
		}
		return s(v, keep)
	}
}

func either(first, second shape) shape {
	return func(v any, keep bool) (uint32, any, bool) {
		if h, x, ok := first(v, keep); ok {
			return h, x, true
		}
		return second(v, keep)
	}
}

// typedNBT is free data that carries the name of its type.
func typedNBT(v any, keep bool) (uint32, any, bool) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		return 0, nil, false
	}
	id, _ := c.String("id")
	if name := Canonical(id); name != id {
		c = c.Clone().Put("id", name)
	}
	return nbtShape(c, keep)
}

// componentsShape is the map of components inside a saved item.
func (c *Catalog) componentsShape(v any, keep bool) (uint32, any, bool) {
	m, ok := v.(*nbt.Compound)
	if !ok {
		return 0, nil, false
	}
	var buf [8]hashedEntry
	entries, exact := buf[:0], (*nbt.Compound)(nil)
	if keep {
		exact = nbt.NewCompound()
	}
	for name, x := range m.All() {
		bare, removed := strings.CutPrefix(name, "!")
		id := c.ID(componentRegistry, key.Key(Canonical(bare)))
		if id < 0 || c.shapes[id] == nil {
			return 0, nil, false
		}
		name = Canonical(bare)
		s := c.shapes[id]
		if removed {
			name, s = "!"+name, func(any, bool) (uint32, any, bool) { return hashUnit(struct{}{}), Unit{}, true }
		}
		h, data, ok := s(x, keep)
		if !ok {
			return 0, nil, false
		}
		if keep {
			exact.Put(name, plain(data))
		} else {
			entries = append(entries, hashedEntry{hashString(name), h})
		}
	}
	return entryHash(entries, keep), exact, true
}
