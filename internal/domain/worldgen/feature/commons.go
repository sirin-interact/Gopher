package feature

import (
	"hash/maphash"
	"slices"
	"sync"
	"weak"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// commons has the sets and tables by state of all features. Each takes 4 to 60 kB, and hundreds of features have the same ones: without this an open overworld kept 30 MB of them.
type commons struct {
	mu     sync.Mutex
	seed   maphash.Seed
	sets   map[uint64][]*Set
	tables map[uint64][][]State
	turned map[string][]State // tables that are made of a name, by that
}

// one returns the set that has the same states and is there already, or keeps this one. Nobody may change it after that.
func (f *Facts) one(s *Set) *Set {
	c := &f.commons
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sets == nil {
		c.seed, c.sets, c.tables = maphash.MakeSeed(), map[uint64][]*Set{}, map[uint64][][]State{}
	}
	var h maphash.Hash
	h.SetSeed(c.seed)
	for i, w := range s.words {
		if w != 0 {
			maphash.WriteComparable(&h, [2]uint64{uint64(i), w})
		}
	}
	key := h.Sum64()
	for _, other := range c.sets[key] {
		if slices.Equal(other.words, s.words) {
			return other
		}
	}
	c.sets[key] = append(c.sets[key], s)
	return s
}

// oneTable does the same for a table by state.
func (f *Facts) oneTable(t []State) []State {
	f.one(&Set{}) // so that there are maps
	c := &f.commons
	c.mu.Lock()
	defer c.mu.Unlock()
	var h maphash.Hash
	h.SetSeed(c.seed)
	for i, s := range t {
		if s != 0 && (i == 0 || s != t[i-1]) { // enough to tell most of them apart
			maphash.WriteComparable(&h, [2]int{i, int(s)})
		}
	}
	key := h.Sum64()
	for _, other := range c.tables[key] {
		if slices.Equal(other, t) {
			return other
		}
	}
	c.tables[key] = append(c.tables[key], t)
	return t
}

// turnedTo says for each state what it is with another value of a property, or 0 for a block without that property.
func (f *Facts) turnedTo(property, value string) []State {
	return f.tableOf(property+"="+value, func(s State) State {
		if f.Value(s, property) == "" {
			return 0
		}
		return f.With(s, property, value)
	})
}

// tableOf makes a table once for each name.
func (f *Facts) tableOf(name string, of func(s State) State) []State {
	c := &f.commons
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.turned[name]
	if t == nil {
		t = make([]State, len(f.Data.States))
		for s := range t {
			t[s] = of(State(s))
		}
		if c.turned == nil {
			c.turned = map[string][]State{}
		}
		c.turned[name] = t
	}
	return t
}

// latest are the facts that were asked for last. All worlds of a server have the same data, so they can have the same facts too. They go when the last world goes.
var latest struct {
	sync.Mutex
	of    weak.Pointer[registry.Data]
	fresh *registry.Fresh
	facts weak.Pointer[Facts]
}

// FactsOf returns the facts about the blocks of a version, as its tags are now.
func FactsOf(d *registry.Data) (*Facts, error) {
	latest.Lock()
	defer latest.Unlock()
	if f := latest.facts.Value(); f != nil && latest.of == weak.Make(d) && latest.fresh == d.Renewed() {
		return f, nil
	}
	f, err := NewFacts(d)
	if err == nil {
		latest.of, latest.fresh, latest.facts = weak.Make(d), d.Renewed(), weak.Make(f)
	}
	return f, err
}
