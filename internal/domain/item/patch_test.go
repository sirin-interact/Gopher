package item_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// slowly changes patches one component after the other, each time with a new patch.
type slowly struct{ *item.Catalog }

func (slowly) with(p *item.Patch, t registry.ID, data any, removed bool) *item.Patch {
	next := &item.Patch{}
	if p != nil {
		for _, v := range p.Set {
			if v.Type != t {
				next.Set = append(next.Set, v)
			}
		}
		for _, id := range p.Removed {
			if id != t {
				next.Removed = append(next.Removed, id)
			}
		}
	}
	if data != nil {
		at, _ := slices.BinarySearchFunc(next.Set, t, func(v item.Value, t registry.ID) int { return int(v.Type - t) })
		next.Set = slices.Insert(next.Set, at, item.Value{Type: t, Data: data})
	}
	if removed {
		at, _ := slices.BinarySearch(next.Removed, t)
		next.Removed = slices.Insert(next.Removed, at, t)
	}
	if len(next.Set)+len(next.Removed) == 0 {
		return nil
	}
	return next
}

func (c slowly) equal(a, b any) bool {
	if raw, ok := a.(item.Opaque); ok {
		other, ok := b.(item.Opaque)
		return ok && bytes.Equal(raw, other)
	}
	return nbt.Equal(a, b)
}

func (c slowly) set(s item.Stack, t registry.ID, data any) item.Stack {
	if s.Empty() || t == registry.None {
		return s
	}
	if v, ok := c.Default(s.Item, t); ok && c.equal(v, data) && !item.KeepsChoice(c.Data, t) {
		data = nil
	}
	s.Patch = c.with(s.Patch, t, data, false)
	return s
}

func (c slowly) unset(s item.Stack, t registry.ID) item.Stack {
	if s.Empty() || t == registry.None {
		return s
	}
	_, byDefault := c.Default(s.Item, t)
	s.Patch = c.with(s.Patch, t, nil, byDefault)
	return s
}

func (c slowly) overlay(s item.Stack, over *item.Patch) item.Stack {
	if over == nil {
		return s
	}
	for _, v := range over.Set {
		s = c.set(s, v.Type, v.Data)
	}
	for _, t := range over.Removed {
		s = c.unset(s, t)
	}
	return s
}

func (c slowly) decodePatch(components *nbt.Compound) (p *item.Patch) {
	for name, v := range components.All() {
		bare, removed := strings.CutPrefix(name, "!")
		if t := c.ID("minecraft:data_component_type", key.Full(bare)); removed {
			p = c.with(p, t, nil, true)
		} else {
			p = c.with(p, t, c.Exact(t, v), false)
		}
	}
	return p
}

func alike(a, b *item.Patch) bool {
	if a == nil || b == nil {
		return a == b
	}
	return len(a.Set)+len(a.Removed) > 0 && slices.Equal(a.Removed, b.Removed) && slices.EqualFunc(a.Set, b.Set, func(x, y item.Value) bool {
		return x.Type == y.Type && fmt.Sprintf("%T", x.Data) == fmt.Sprintf("%T", y.Data) && slowly{}.equal(x.Data, y.Data)
	})
}

func clone(p *item.Patch) *item.Patch {
	if p == nil {
		return nil
	}
	return &item.Patch{Set: slices.Clone(p.Set), Removed: slices.Clone(p.Removed)}
}

// values returns what the items of a version have by default for each component, and a few values more.
func values(c *item.Catalog) [][]any {
	list := make([][]any, len(c.Data.Reg["minecraft:data_component_type"].Keys))
	for id := range c.Data.Items {
		for t := range list {
			if v, ok := c.Default(registry.ID(id), registry.ID(t)); ok && len(list[t]) < 20 && !slices.ContainsFunc(list[t], func(x any) bool { return slowly{}.equal(x, v) }) {
				list[t] = append(list[t], v)
			}
		}
	}
	for t := range list {
		list[t] = append(list[t], int32(3), "minecraft:stone", nbt.NewCompound().Put("text", "a"), nbt.NewList(nbt.String, "a", "b"))
	}
	return list
}

func patches(t *testing.T, c *item.Catalog, rounds int) {
	r, old, pool := rand.New(rand.NewPCG(3, 4)), slowly{c}, values(c)
	keys := c.Data.Reg["minecraft:data_component_type"].Keys
	kinds := func() registry.ID { return registry.ID(r.IntN(len(keys))) }
	random := func() *item.Patch {
		var p *item.Patch
		for range r.IntN(8) {
			if k := kinds(); r.IntN(4) == 0 {
				p = old.with(p, k, nil, true)
			} else {
				p = old.with(p, k, pool[k][r.IntN(len(pool[k]))], false)
			}
		}
		if r.IntN(10) == 0 {
			p = old.with(p, registry.None, int32(1), false)
		}
		return p
	}
	saved := func() *nbt.Compound {
		all := nbt.NewCompound()
		for range r.IntN(10) {
			k := kinds()
			name, v := string(keys[k]), pool[k][r.IntN(len(pool[k]))]
			if r.IntN(3) == 0 {
				name = strings.TrimPrefix(name, "minecraft:") // which may name a component twice
			}
			switch x := v.(type) {
			case bool, item.Opaque:
				v = int8(1)
			case item.Unit:
				v = nbt.NewCompound()
			default:
				v = x
			}
			if r.IntN(4) == 0 {
				name, v = "!"+name, nbt.NewCompound()
			}
			all.Put(name, v)
		}
		return all
	}
	for id := range len(c.Data.Items) {
		for range rounds {
			s := item.Stack{Item: registry.ID(id), Count: int32(r.IntN(4)), Patch: random()}
			over, before := random(), clone(s.Patch)
			other := registry.ID(r.IntN(len(c.Data.Items)))
			check := func(what string, got, want item.Stack) {
				t.Helper()
				if got.Item != want.Item || got.Count != want.Count || !alike(got.Patch, want.Patch) {
					t.Fatalf("%s of %+v with %+v is %+v, want %+v", what, s, over, got.Patch, want.Patch)
				}
				if !alike(s.Patch, before) {
					t.Fatalf("%s has changed the patch %+v to %+v", what, before, s.Patch)
				}
			}
			check("overlay", c.Overlay(s, over), old.overlay(s, over))
			check("transmute", c.Transmute(s, other, 2), old.overlay(item.Stack{Item: other, Count: 2}, s.Patch))
			k := kinds()
			v := pool[k][r.IntN(len(pool[k]))]
			check("with", c.With(s, k, v), old.set(s, k, v))
			check("without", c.Without(s, k), old.unset(s, k))
			components := saved()
			want := old.decodePatch(components)
			if got, err := c.DecodePatch(components); err != nil || !alike(got, want) {
				t.Fatalf("%s is read as %+v (%v), want %+v", nbt.Format(components), got, err, want)
			}
			whole := nbt.NewCompound().Put("id", string(c.Name("minecraft:item", s.Item))).Put("count", int32(1)).Put("components", components)
			if got, err := c.Decode(whole); err != nil || got.Count > 0 && !alike(got.Patch, old.overlay(item.Stack{Item: s.Item, Count: 1}, want).Patch) {
				t.Fatalf("%s is read as %+v (%v)", nbt.Format(whole), got.Patch, err)
			}
		}
	}
}

func TestPatchesAreAsOneByOne(t *testing.T) { patches(t, testCatalog(t), 3000) }

func TestPackPatchesAreAsOneByOne(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) { patches(t, catalog(t, d), 20) })
}

func BenchmarkDecode(b *testing.B) {
	c := testCatalog(b)
	v, err := nbt.Parse(`{id:sword,components:{damage:3,custom_name:"Blade",lore:["a","b"],enchantments:{sharpness:5,mending:1},unbreakable:{},rarity:epic,"!repair_cost":{}}}`)
	if err != nil {
		b.Fatal(err)
	}
	saved := v.(*nbt.Compound)
	b.ReportAllocs()
	for b.Loop() {
		if s, err := c.Decode(saved); err != nil || len(s.Patch.Set) != 6 {
			b.Fatal(s, err)
		}
	}
}

func BenchmarkTransmute(b *testing.B) {
	c := testCatalog(b)
	s := stack(c, "stone", 1)
	for i, name := range []string{"custom_name", "lore", "rarity", "dyed_color", "item_name", "custom_data"} {
		s = c.With(s, component(c, name), nbt.NewCompound().Put("x", int32(i)))
	}
	b.ReportAllocs()
	for b.Loop() {
		c.Transmute(s, 2, 1)
	}
}
