package feature

import (
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const blocks key.Key = "minecraft:block"

// Facts is what features have to know about blocks. It does not change once it is made.
type Facts struct {
	Data    *registry.Data
	Table   *block.Table
	Nothing State  // void_air, which is where no block can be
	Air     State  // the usual air
	CaveAir State  // that of caves
	Tall    []bool // by state, that the block may hold something

	commons commons

	maps  []uint8 // by state, the maps that count it
	tags  map[key.Key]*Set
	needs []need // by block, or nil for one that stands everywhere
	forms forms
	steps *leafSteps
	heart *Set // creaking hearts
	falls *Set // what falls when nothing is below it
	paths *Set // what becomes dirt under a block

	carpet *mossCarpet // nil in versions without it
}

// Set is a set of states.
type Set struct{ words []uint64 }

// Has reports whether a state is in the set.
func (s *Set) Has(b State) bool { return s.words[b>>6]>>(b&63)&1 != 0 }

// NewFacts reads them from the data of a version.
func NewFacts(d *registry.Data) (*Facts, error) {
	f := &Facts{Data: d, Tall: make([]bool, len(d.States)), maps: make([]uint8, len(d.States)), tags: map[key.Key]*Set{}}
	for i := range d.States {
		f.Tall[i] = d.Blocks[d.States[i].Block].Entity != registry.None
		f.maps[i] = d.States[i].Heightmaps
	}
	var err error
	if f.CaveAir, err = f.Parse("minecraft:cave_air"); err != nil {
		return nil, err
	}
	if f.Air, err = f.Parse("minecraft:air"); err != nil {
		return nil, err
	}
	if f.Nothing, err = f.Parse("minecraft:void_air"); err != nil {
		return nil, err
	}
	if f.Table, err = block.New(d); err != nil {
		return nil, err
	}
	f.learnNeeds()
	f.learnForms()
	f.steps = f.learnLeaves()
	f.heart = f.Classes("CreakingHeartBlock")
	f.falls = f.Classes("SandBlock", "ColoredFallingBlock", "BrushableBlock", "ConcretePowderBlock")
	f.paths = f.Classes("PathBlock", "FarmlandBlock")
	f.carpet = f.learnCarpet()
	return f, nil
}

// Parse returns the state with a name such as minecraft:oak_log[axis=y]. Properties that are left out have their usual value.
func (f *Facts) Parse(name string) (State, error) {
	s, err := f.Data.ParseState(name)
	return State(s), err
}

// Info returns what the registry knows about a state.
func (f *Facts) Info(s State) *registry.StateInfo { return &f.Data.States[s] }

// Block returns the number of the block of a state.
func (f *Facts) Block(s State) registry.ID { return f.Data.States[s].Block }

// Is reports whether a state has a flag.
func (f *Facts) Is(s State, flag registry.StateFlag) bool { return f.Data.States[s].Flags&flag != 0 }

// IsAir reports whether a state is one of the three kinds of air.
func (f *Facts) IsAir(s State) bool { return f.Is(s, registry.Air) }

// Fluid returns the fluid that a state holds.
func (f *Facts) Fluid(s State) *registry.FluidState { return &f.Data.Fluids[f.Data.States[s].Fluid] }

func (f *Facts) counts(s State) uint8 { return f.maps[s] }

// With returns a state with a property changed, or the state itself when its block does not have the property.
func (f *Facts) With(s State, property, value string) State {
	n, ok := f.Data.BlockOf(registry.State(s)).With(registry.State(s), property, value)
	if !ok {
		return s
	}
	return State(n)
}

// Value returns the value of a property, or nothing.
func (f *Facts) Value(s State, property string) string {
	v, _ := f.Data.BlockOf(registry.State(s)).Value(registry.State(s), property)
	return v
}

// Tag returns the states of all blocks with a tag, whose name may begin with #. An unknown tag is empty. Only for the time before the
// first chunk, as it may fill a map.
func (f *Facts) Tag(name key.Key) *Set {
	name = key.Key(strings.TrimPrefix(string(name), "#"))
	f.commons.mu.Lock()
	s := f.tags[name]
	f.commons.mu.Unlock()
	if s == nil {
		s = f.Blocks(f.Data.TagsOf(blocks)[name])
		f.commons.mu.Lock()
		f.tags[name] = s
		f.commons.mu.Unlock()
	}
	return s
}

// empty returns a set that nobody else has, to be filled and then given to one.
func (f *Facts) empty() *Set { return &Set{make([]uint64, len(f.Data.States)/64+1)} }

// Blocks returns the states of some blocks.
func (f *Facts) Blocks(ids []registry.ID) *Set {
	s := f.empty()
	for _, id := range ids {
		b := &f.Data.Blocks[id]
		for i := b.First; i < b.First+b.Count(); i++ {
			s.words[i>>6] |= 1 << (i & 63)
		}
	}
	return f.one(s)
}

// idsOf returns the blocks of a name, which may be that of a tag with # in front.
func (f *Facts) idsOf(name string) ([]registry.ID, error) {
	if strings.HasPrefix(name, "#") {
		return f.Data.TagsOf(blocks)[key.Key(name[1:])], nil
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	id := f.Data.ID(blocks, key.Key(name))
	if id == registry.None {
		return nil, fmt.Errorf("unknown block %q", name)
	}
	return []registry.ID{id}, nil
}

// Named returns the states of blocks by their names. A name with # is a tag.
func (f *Facts) Named(names ...string) (*Set, error) {
	var ids []registry.ID
	for _, n := range names {
		l, err := f.idsOf(n)
		if err != nil {
			return nil, err
		}
		ids = append(ids, l...)
	}
	return f.Blocks(ids), nil
}
