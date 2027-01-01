// Package block answers questions about block states: properties, shapes, directions and tags.
package block

import (
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	blocks = "minecraft:block"
	fluids = "minecraft:fluid"
)

// Air is the state of an empty place in every version.
const Air registry.State = 0

// Table knows the states of one version. It never changes after New.
type Table struct {
	Data *registry.Data

	entries []entry // by block
	owner   []uint16
	kinds   []Liquid  // by index into Data.Fluids
	faces   []uint16  // by index into Data.Shapes and face, see cover
	covers  []squares // that faces refers to
}

type entry struct {
	first  registry.State
	layout *layout
}

// Liquid tells what fills a place.
type Liquid uint8

const (
	Dry Liquid = iota
	Water
	Lava
)

func New(d *registry.Data) (*Table, error) {
	t := &Table{Data: d, entries: make([]entry, len(d.Blocks)), owner: make([]uint16, len(d.States)), kinds: make([]Liquid, len(d.Fluids))}
	if len(d.Blocks) > 1<<16 {
		return nil, fmt.Errorf("block: %d blocks are more than supported", len(d.Blocks))
	}
	if len(d.Fluids) == 0 || d.Fluids[0].Amount != 0 {
		return nil, fmt.Errorf("block: the first fluid state of version %s is not empty", d.Version.Name)
	}
	known := map[string]*layout{}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		if b.Count() > 1<<16 {
			return nil, fmt.Errorf("block: %s has more states than supported", b.Key)
		}
		var spec strings.Builder
		for _, p := range b.Props {
			fmt.Fprintf(&spec, "%s=%s/%d;", p.Name, strings.Join(p.Values, ","), p.Stride)
		}
		l := known[spec.String()]
		if l == nil {
			var ok bool
			if l, ok = newLayout(b); !ok {
				return nil, fmt.Errorf("block: a property of %s has more than %d values", b.Key, mostValues)
			}
			known[spec.String()] = l
		}
		t.entries[i] = entry{b.First, l}
	}
	for s := range d.States {
		t.owner[s] = uint16(d.States[s].Block)
	}
	for i, f := range d.Fluids {
		switch {
		case f.Amount == 0:
		case d.Tagged(fluids, "minecraft:water", f.Fluid):
			t.kinds[i] = Water
		case d.Tagged(fluids, "minecraft:lava", f.Fluid):
			t.kinds[i] = Lava
		}
	}
	t.cover()
	return t, nil
}

// Get returns what a state says about p, and 0 when its block has no such property.
func (t *Table) Get(s registry.State, p Property) int {
	e := &t.entries[t.owner[s]]
	f := &e.layout.fields[p]
	if f.size == 0 {
		return 0
	}
	return int(f.code.value[f.digit(uint32(s-e.first))])
}

// With returns s with p set to v. A block without the property or the value keeps its state.
func (t *Table) With(s registry.State, p Property, v int) registry.State {
	e := &t.entries[t.owner[s]]
	f := &e.layout.fields[p]
	if f.size == 0 || uint(v) >= mostValues || f.code.place[v] == unused {
		return s
	}
	return registry.State(uint32(s) + (uint32(f.code.place[v])-f.digit(uint32(s-e.first)))*f.stride)
}

// Is reports whether a property is set.
func (t *Table) Is(s registry.State, p Property) bool { return t.Get(s, p) != 0 }

// Put switches a property.
func (t *Table) Put(s registry.State, p Property, on bool) registry.State {
	if on {
		return t.With(s, p, 1)
	}
	return t.With(s, p, 0)
}

// Has reports whether the block of s has the property.
func (t *Table) Has(s registry.State, p Property) bool {
	return t.entries[t.owner[s]].layout.fields[p].size != 0
}

// Most returns the highest value of a property.
func (t *Table) Most(s registry.State, p Property) int {
	f := &t.entries[t.owner[s]].layout.fields[p]
	most := 0
	for i := range f.size {
		most = max(most, int(f.code.value[i]))
	}
	return most
}

// Facing returns the direction of a state, or Down when it has none.
func (t *Table) Facing(s registry.State) geom.Face { return geom.Face(t.Get(s, Facing)) }

// Turn points a state in a direction. A block that cannot face there keeps its state.
func (t *Table) Turn(s registry.State, f geom.Face) registry.State { return t.With(s, Facing, int(f)) }

// Copy gives to all properties of from that both blocks have.
func (t *Table) Copy(from, to registry.State) registry.State {
	a, b := &t.entries[t.owner[from]], &t.entries[t.owner[to]]
	if a.layout == b.layout && a.layout.complete {
		return b.first + (from - a.first)
	}
	for _, p := range a.layout.has {
		if b.layout.fields[p].size != 0 {
			to = t.With(to, p, t.Get(from, p))
		}
	}
	return to
}

// Block returns the block a state belongs to.
func (t *Table) Block(s registry.State) registry.ID { return registry.ID(t.owner[s]) }

func (t *Table) Info(s registry.State) *registry.StateInfo { return &t.Data.States[s] }

// Any reports whether a state has one of the flags.
func (t *Table) Any(s registry.State, f registry.StateFlag) bool {
	return t.Data.States[s].Flags&f != 0
}

func (t *Table) Default(b registry.ID) registry.State { return t.Data.Blocks[b].Default }

// Find returns the default state of a named block. It fails when the version lacks it.
func (t *Table) Find(name key.Key) (registry.State, bool) {
	id := t.Data.ID(blocks, name)
	if id == registry.None {
		return Air, false
	}
	return t.Default(id), true
}

// Hold is what a face has to offer to something attached to it.
type Hold uint8

const (
	Full   Hold = iota // the whole face
	Center             // the middle, enough for a torch on a fence
	Rigid              // everything but the middle, enough for a rail on a hopper
)

// Sturdy reports whether a face can hold something.
func (t *Table) Sturdy(s registry.State, f geom.Face, h Hold) bool {
	return t.Data.States[s].Sturdy>>(uint(f)*3+uint(h))&1 != 0
}

// Fluid returns the fluid in the place of s.
func (t *Table) Fluid(s registry.State) *registry.FluidState {
	return &t.Data.Fluids[t.Data.States[s].Fluid]
}

func (t *Table) Liquid(s registry.State) Liquid { return t.kinds[t.Data.States[s].Fluid] }

// Set is a set of blocks.
type Set []uint64

func (t *Table) NewSet() Set { return make(Set, (len(t.Data.Blocks)+63)/64) }

func (s Set) Add(b registry.ID) { s[b>>6] |= 1 << (b & 63) }

func (s Set) Drop(b registry.ID) { s[b>>6] &^= 1 << (b & 63) }

// In reports whether the block of a state belongs to a set.
func (t *Table) In(s registry.State, set Set) bool {
	b := t.owner[s]
	return set[b>>6]>>(b&63)&1 != 0
}

// Tag returns the blocks with a tag. It fails when the version lacks the tag.
func (t *Table) Tag(name key.Key) (Set, bool) {
	ids, ok := t.Data.TagsOf(blocks)[name]
	set := t.NewSet()
	for _, id := range ids {
		set.Add(id)
	}
	return set, ok
}

// Class returns the blocks whose behaviour has one of the names.
func (t *Table) Class(names ...string) Set {
	set := t.NewSet()
	for i := range t.Data.Blocks {
		for _, name := range names {
			if t.Data.Blocks[i].Class == name {
				set.Add(registry.ID(i))
			}
		}
	}
	return set
}
