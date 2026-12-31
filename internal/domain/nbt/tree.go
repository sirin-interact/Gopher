package nbt

import (
	"maps"
	"math"
	"slices"
)

const indexThreshold = 16

// Compound keeps insertion order so that unchanged data is written back in the order it was read.
type Compound struct {
	keys  []string
	vals  []any
	index map[string]int
}

func NewCompound() *Compound { return &Compound{} }

func (c *Compound) Len() int {
	if c == nil {
		return 0
	}
	return len(c.keys)
}

func (c *Compound) find(key string) int {
	if c == nil {
		return -1
	}
	if c.index != nil {
		if i, ok := c.index[key]; ok {
			return i
		}
		return -1
	}
	return slices.Index(c.keys, key)
}

func (c *Compound) Get(key string) (any, bool) {
	if i := c.find(key); i >= 0 {
		return c.vals[i], true
	}
	return nil, false
}

func (c *Compound) Has(key string) bool { return c.find(key) >= 0 }

// Index is the place of a key for At, or -1.
func (c *Compound) Index(key string) int { return c.find(key) }

func (c *Compound) At(i int) (string, any) { return c.keys[i], c.vals[i] }

// Put stores v and panics if its type is not an NBT value.
func (c *Compound) Put(key string, v any) *Compound {
	if _, ok := KindOf(v); !ok {
		panic("nbt: unsupported value type")
	}
	if i := c.find(key); i >= 0 {
		c.vals[i] = v
		return c
	}
	c.keys = append(c.keys, key)
	c.vals = append(c.vals, v)
	if c.index != nil {
		c.index[key] = len(c.keys) - 1
	} else if len(c.keys) > indexThreshold {
		c.index = make(map[string]int, 2*len(c.keys))
		for i, k := range c.keys {
			c.index[k] = i
		}
	}
	return c
}

func (c *Compound) PutBool(key string, v bool) *Compound {
	if v {
		return c.Put(key, int8(1))
	}
	return c.Put(key, int8(0))
}

func (c *Compound) Delete(key string) bool {
	i := c.find(key)
	if i < 0 {
		return false
	}
	c.keys = slices.Delete(c.keys, i, i+1)
	c.vals = slices.Delete(c.vals, i, i+1)
	if c.index != nil {
		delete(c.index, key)
		for _, k := range c.keys[i:] {
			c.index[k]--
		}
	}
	return true
}

func (c *Compound) All() func(yield func(string, any) bool) {
	return func(yield func(string, any) bool) {
		if c == nil {
			return
		}
		for i, k := range c.keys {
			if !yield(k, c.vals[i]) {
				return
			}
		}
	}
}

func (c *Compound) Int64(key string) (int64, bool) {
	v, _ := c.Get(key)
	return AsInt64(v)
}

func (c *Compound) Int32(key string) (int32, bool) {
	v, _ := c.Get(key)
	return AsInt32(v)
}

func (c *Compound) Float64(key string) (float64, bool) {
	v, _ := c.Get(key)
	return AsFloat64(v)
}

func (c *Compound) Bool(key string) (bool, bool) {
	v, ok := c.Int64(key)
	return v != 0, ok
}

func (c *Compound) String(key string) (string, bool) {
	v, _ := c.Get(key)
	s, ok := v.(string)
	return s, ok
}

func (c *Compound) Compound(key string) (*Compound, bool) {
	v, _ := c.Get(key)
	m, ok := v.(*Compound)
	return m, ok
}

func (c *Compound) List(key string) (*List, bool) {
	v, _ := c.Get(key)
	l, ok := v.(*List)
	return l, ok
}

// AsInt64 rounds fractions down. Too large ones become the closest number, and what is no number 0.
func AsInt64(v any) (int64, bool) {
	switch v := v.(type) {
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float32:
		return AsInt64(float64(v))
	case float64:
		switch v = math.Floor(v); {
		case math.IsNaN(v):
			return 0, true
		case v >= math.MaxInt64:
			return math.MaxInt64, true
		case v <= math.MinInt64:
			return math.MinInt64, true
		}
		return int64(v), true
	}
	return 0, false
}

// AsInt32 keeps the low bits of a longer whole number, and turns a fraction that is too large into the closest number.
func AsInt32(v any) (int32, bool) {
	n, ok := AsInt64(v)
	switch v.(type) {
	case float32, float64:
		n = min(max(n, math.MinInt32), math.MaxInt32)
	}
	return int32(n), ok
}

// Cut takes the fraction off a number, for AsInt32 and AsInt64 where they must not round down.
func Cut(v any) any {
	switch x := v.(type) {
	case float32:
		return math.Trunc(float64(x))
	case float64:
		return math.Trunc(x)
	}
	return v
}

func AsFloat64(v any) (float64, bool) {
	switch v := v.(type) {
	case float32:
		return float64(v), true
	case float64:
		return v, true
	}
	i, ok := AsInt64(v)
	return float64(i), ok
}

type List struct {
	Kind  Kind
	Items []any
}

func NewList(kind Kind, items ...any) *List { return &List{Kind: kind, Items: items} }

func (l *List) Len() int {
	if l == nil {
		return 0
	}
	return len(l.Items)
}

// Append adds v and panics if its kind differs from the list's kind.
func (l *List) Append(v any) {
	k, ok := KindOf(v)
	if !ok {
		panic("nbt: unsupported value type")
	}
	if len(l.Items) == 0 {
		l.Kind = k
	} else if l.Kind != k {
		panic("nbt: mixed list kinds")
	}
	l.Items = append(l.Items, v)
}

func Clone(v any) any {
	switch v := v.(type) {
	case []byte:
		return slices.Clone(v)
	case []int32:
		return slices.Clone(v)
	case []int64:
		return slices.Clone(v)
	case Raw:
		return Raw{v.Kind, slices.Clone(v.Data)}
	case *List:
		return v.Clone()
	case *Compound:
		return v.Clone()
	}
	return v
}

// Copy returns a compound with the same values, not with clones of them.
func (c *Compound) Copy() *Compound {
	if c == nil {
		return NewCompound()
	}
	return &Compound{slices.Clone(c.keys), slices.Clone(c.vals), maps.Clone(c.index)}
}

func (l *List) Clone() *List {
	if l == nil {
		return nil
	}
	out := &List{Kind: l.Kind, Items: make([]any, len(l.Items))}
	for i, v := range l.Items {
		out.Items[i] = Clone(v)
	}
	return out
}

func (c *Compound) Clone() *Compound {
	if c == nil {
		return nil
	}
	out := c.Copy()
	for i, v := range out.vals {
		out.vals[i] = Clone(v)
	}
	return out
}

// Equal compares two values. Compound key order is ignored.
func Equal(a, b any) bool {
	switch a := a.(type) {
	case []byte:
		b, ok := b.([]byte)
		return ok && slices.Equal(a, b)
	case []int32:
		b, ok := b.([]int32)
		return ok && slices.Equal(a, b)
	case []int64:
		b, ok := b.([]int64)
		return ok && slices.Equal(a, b)
	case Raw:
		b, ok := b.(Raw)
		return ok && a.Kind == b.Kind && slices.Equal(a.Data, b.Data)
	case *List:
		b, ok := b.(*List)
		return ok && slices.EqualFunc(a.Items, b.Items, Equal)
	case *Compound:
		b, ok := b.(*Compound)
		if !ok || a.Len() != b.Len() {
			return false
		}
		for k, v := range a.All() {
			w, ok := b.Get(k)
			if !ok || !Equal(v, w) {
				return false
			}
		}
		return true
	}
	switch b.(type) {
	case []byte, []int32, []int64, Raw:
		return false
	}
	return a == b
}

// Unwrap takes a value out of the compound that it has in a list with several kinds of values.
func Unwrap(v any) any {
	if c, ok := v.(*Compound); ok && c.Len() == 1 && c.Has("") {
		_, v = c.At(0)
	}
	return v
}
