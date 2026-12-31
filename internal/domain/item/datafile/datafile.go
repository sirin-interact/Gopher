// Package datafile reads the JSON files of a datapack.
package datafile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	maxDepth = 128
	noNull   = "null has no meaning here"
)

type file struct {
	err     error
	ignored []string
	size    int
}

// Node is a value of a file, or a missing value. The first problem anywhere in a file is kept with its place.
type Node struct {
	f    *file
	path string
	v    any
}

func Parse(doc []byte) (Node, error) {
	d := json.NewDecoder(bytes.NewReader(doc))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return Node{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return Node{}, errors.New("unexpected data after the document")
	}
	return Node{f: &file{size: len(doc)}, v: v}, nil
}

// Of makes a file of an NBT value that a command wrote out. Its numbers and arrays keep their types.
func Of(v any) Node { return Node{f: &file{size: len(nbt.Format(v))}, v: opened(v)} }

// opened takes compounds and lists apart, also the compounds around the values of a list that has several kinds of them.
func opened(v any) any {
	switch v := v.(type) {
	case *nbt.Compound:
		m := make(map[string]any, v.Len())
		for name, x := range v.All() {
			m[name] = opened(x)
		}
		return m
	case *nbt.List:
		l := make([]any, v.Len())
		for i, x := range v.Items {
			if c, ok := x.(*nbt.Compound); ok && c.Len() == 1 && c.Has("") {
				_, x = c.At(0)
			}
			l[i] = opened(x)
		}
		return l
	}
	return v
}

// Err returns the first problem found in the file.
func (n Node) Err() error { return n.f.err }

// Apart returns the same value with problems of its own.
func (n Node) Apart() Node { return Node{f: &file{}, path: n.path, v: n.v} }

// Instead returns the same place with another value, such as a name that a tag there stands for.
func (n Node) Instead(v any) Node { return Node{n.f, n.path, v} }

func (n Node) Failf(format string, args ...any) {
	if n.f.err == nil {
		path := n.path
		if path == "" {
			path = "document"
		}
		n.f.err = fmt.Errorf("%s: %s", strings.TrimPrefix(path, "."), fmt.Sprintf(format, args...))
	}
}

// Ignore notes a field that nobody knows. The game says nothing about it, and does without.
func (n Node) Ignore() { n.f.ignored = append(n.f.ignored, strings.TrimPrefix(n.path, ".")) }

// Ignored returns the places of such fields.
func (n Node) Ignored() []string { return n.f.ignored }

// Size is how many bytes the whole file has.
func (n Node) Size() int { return n.f.size }

func (n Node) Present() bool { return n.v != nil }

// Field returns the first of the named fields that is there.
func (n Node) Field(names ...string) Node {
	m, _ := n.v.(map[string]any)
	for _, name := range names {
		if v, ok := m[name]; ok {
			return Node{n.f, n.path + "." + name, v}
		}
	}
	return Node{n.f, n.path + "." + names[0], nil}
}

func (n Node) IsText() bool   { _, ok := n.v.(string); return ok }
func (n Node) IsObject() bool { _, ok := n.v.(map[string]any); return ok }
func (n Node) IsList() bool   { _, ok := elements(n.v); return ok }

func (n Node) IsNumber() bool {
	_, written := n.v.(json.Number)
	_, typed := nbt.AsFloat64(n.v)
	return written || typed
}

func (n Node) Text() string {
	s, ok := n.v.(string)
	if !ok {
		n.Failf("want text")
	}
	return s
}

// Name is text with the default namespace added.
func (n Node) Name() string {
	s := n.Text()
	if tag, ok := strings.CutPrefix(s, "#"); ok {
		return "#" + item.Canonical(tag)
	}
	return item.Canonical(s)
}

func (n Node) Key() key.Key { return key.Key(n.Name()) }

func (n Node) Float() float64 {
	f, ok := nbt.AsFloat64(n.v)
	if x, written := n.v.(json.Number); written {
		var err error
		f, err = x.Float64()
		ok = err == nil
	}
	if !ok {
		n.Failf("want a number")
	}
	return f
}

// Int is a whole number. A line may say one with a fraction, which is cut, a file may not.
func (n Node) Int() int32 {
	if _, written := n.v.(json.Number); !written {
		if i, ok := nbt.AsInt32(n.v); ok {
			return i
		}
	}
	f := n.Float()
	if f != float64(int32(f)) {
		n.Failf("want a whole number")
	}
	return int32(f)
}

// FloatOr and the functions like it return the fallback for a missing value.
func (n Node) FloatOr(fallback float64) float64 {
	if !n.Present() {
		return fallback
	}
	return n.Float()
}

func (n Node) IntOr(fallback int32) int32 {
	if !n.Present() {
		return fallback
	}
	return n.Int()
}

func (n Node) BoolOr(fallback bool) bool {
	switch b := n.v.(type) {
	case bool:
		return b
	case json.Number:
	case nil:
		return fallback
	default:
		if f, ok := nbt.AsFloat64(b); ok { // NBT has no other way to say it
			return f != 0
		}
	}
	n.Failf("want true or false")
	return fallback
}

func elements(v any) ([]any, bool) {
	switch v := v.(type) {
	case []any:
		return v, true
	case []byte:
		return boxed(v, func(x byte) any { return int8(x) }), true
	case []int32:
		return boxed(v, func(x int32) any { return x }), true
	case []int64:
		return boxed(v, func(x int64) any { return x }), true
	}
	return nil, false
}

func boxed[T any](v []T, box func(T) any) []any {
	l := make([]any, len(v))
	for i, x := range v {
		l[i] = box(x)
	}
	return l
}

// List returns the elements of a list. A single value counts as a list of one, a missing value as an empty one.
func (n Node) List() []Node {
	l, ok := elements(n.v)
	if !ok {
		if !n.Present() {
			return nil
		}
		return []Node{n}
	}
	out := make([]Node, len(l))
	for i, v := range l {
		out[i] = Node{n.f, n.path + "[" + strconv.Itoa(i) + "]", v}
		if v == nil {
			out[i].Failf(noNull)
		}
	}
	return out
}

// Fields returns the fields of an object, sorted by name.
func (n Node) Fields() (names []string, values []Node) {
	m, ok := n.v.(map[string]any)
	if !ok {
		if n.Present() {
			n.Failf("want an object")
		}
		return nil, nil
	}
	for name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		values = append(values, Node{n.f, n.path + "." + name, m[name]})
	}
	return names, values
}

// NBT converts the value to its closest NBT form. A number of a JSON file gets the smallest type that holds it, until a component
// gives it another one.
func (n Node) NBT() any { return n.convert(n.v, 0) }

// Compound is NBT for objects. A missing value gives an empty compound.
func (n Node) Compound() *nbt.Compound {
	if !n.Present() {
		return nbt.NewCompound()
	}
	c, ok := n.NBT().(*nbt.Compound)
	if !ok {
		n.Failf("want an object")
		return nbt.NewCompound()
	}
	return c
}

func (n Node) convert(v any, depth int) any {
	if depth > maxDepth {
		n.Failf("nested too deep")
		return nbt.NewCompound()
	}
	switch v := v.(type) {
	case string:
		return v
	case bool:
		if v {
			return int8(1)
		}
		return int8(0)
	case json.Number:
		if i, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return smallest(i)
		}
		f, err := v.Float64()
		if err != nil {
			n.Failf("number %s: %v", v, err)
		}
		switch {
		case f == math.Trunc(f) && math.Abs(f) < 1<<63:
			return smallest(int64(f))
		case float64(float32(f)) == f:
			return float32(f)
		}
		return f
	case map[string]any:
		c := nbt.NewCompound()
		names := make([]string, 0, len(v))
		for name := range v {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			if v[name] != nil {
				c.Put(name, n.convert(v[name], depth+1))
			}
		}
		return c
	case []any:
		items := make([]any, 0, len(v))
		mixed := false
		for _, x := range v {
			x = n.convert(x, depth+1)
			items = append(items, x)
			mixed = mixed || kind(x) != kind(items[0])
		}
		l := &nbt.List{}
		for _, x := range items {
			if _, ok := x.(*nbt.Compound); mixed && !ok {
				x = nbt.NewCompound().Put("", x)
			}
			l.Append(x)
		}
		return l
	}
	if v != nil {
		return nbt.Clone(v)
	}
	n.Failf(noNull)
	return nbt.NewCompound()
}

func smallest(i int64) any {
	switch {
	case int64(int8(i)) == i:
		return int8(i)
	case int64(int16(i)) == i:
		return int16(i)
	case int64(int32(i)) == i:
		return int32(i)
	}
	return i
}

func kind(v any) nbt.Kind {
	k, _ := nbt.KindOf(v)
	return k
}

// Stack reads an item in its saved form, or a bare item name.
func (n Node) Stack(c *item.Catalog) item.Stack {
	s := n.Item(c)
	if count := n.Field("count").IntOr(1); count < 1 {
		n.Failf("count %d", count)
	} else {
		s.Count = count
	}
	return s
}

// Item is Stack without the count.
func (n Node) Item(c *item.Catalog) item.Stack {
	id := n.Field("id")
	if n.IsText() {
		id = n
	}
	s := item.Stack{Item: c.Item(id.Key()), Count: 1}
	if s.Item < 0 {
		id.Failf("unknown item")
		return item.Stack{}
	}
	return c.Overlay(s, n.Field("components").Patch(c))
}

// Patch reads a map of components.
func (n Node) Patch(c *item.Catalog) *item.Patch {
	p, err := c.DecodePatch(n.Compound())
	if err != nil {
		n.Failf("%v", err)
	}
	return p
}

// Set reads a name, a "#tag" or a list of names from a registry.
func (n Node) Set(c *item.Catalog, reg key.Key) []registry.ID {
	ids, err := c.Set(reg, n.NBT())
	if err != nil {
		n.Failf("%v", err)
	}
	return ids
}
