package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Measured with src/measure/pale_coin1.py to pale_coin12.py of the oracle, 64,000 coins of ten seeds in the overworld and 6,912 in the nether and
// the end, all the same.

// shared is the name of the stream that a chunk has for itself besides those of its features. Only the hashes are known: they were computed from
// the coins that moss throws for its sides. All features and steps of the chunk draw from it one after the other, and so do desert pyramids.
// The stream belongs to the lowest corner of the chunk at the height 0. Not measured: what else draws from it.
var shared = random.Hidden{High: 0x801bc97bf768dab0, Low: 0x48c569aa46fb5065, Code: 1838972122}

// Shared returns the numbers that the chunk in the middle has besides those of its features.
func (a *Area) Shared() *random.Place {
	if !a.begun {
		a.shared, a.begun = shared.Place(a.Seed, a.Oldest, a.X*16, 0, a.Z*16), true
	}
	return &a.shared
}

// mossCarpet is pale moss, which climbs up at the sides that are solid, and sometimes as high as two blocks.
type mossCarpet struct {
	block        registry.ID
	lower, upper [3][3][3][3]State // by side, from the north on: 0 for none, 1 for low, 2 for tall
	first        State             // of its states
	forms        []carpetForm      // of its states, from the first on
	gives        *Set              // what the second block takes the place of, also water and lava
}

// carpetForm is how high moss climbs at each side.
type carpetForm struct {
	sides [4]uint8
	lower bool
}

func (f *Facts) learnCarpet() *mossCarpet {
	s, err := f.Parse("minecraft:pale_moss_carpet")
	if err != nil {
		return nil // versions without it
	}
	b := &f.Data.Blocks[f.Block(s)]
	m := &mossCarpet{block: f.Block(s), gives: f.Tag("minecraft:replaceable"), first: State(b.First), forms: make([]carpetForm, 2*3*3*3*3)}
	heights := [3]string{"none", "low", "tall"}
	for n := range 3 {
		for e := range 3 {
			for so := range 3 {
				for w := range 3 {
					s := f.With(f.With(f.With(f.With(s, "north", heights[n]), "east", heights[e]), "south", heights[so]), "west", heights[w])
					low, up := f.With(s, "bottom", "true"), f.With(s, "bottom", "false")
					m.lower[n][e][so][w], m.upper[n][e][so][w] = low, up
					sides := [4]uint8{uint8(n), uint8(e), uint8(so), uint8(w)}
					m.forms[low-m.first], m.forms[up-m.first] = carpetForm{sides, true}, carpetForm{sides, false}
				}
			}
		}
	}
	return m
}

// form returns how moss lies, or nil for other blocks.
func (m *mossCarpet) form(s State) *carpetForm {
	if i := int(s) - int(m.first); i >= 0 && i < len(m.forms) {
		return &m.forms[i]
	}
	return nil
}

// put lets moss climb at each side where something holds it, as it holds vines: 808 kinds of blocks beside it, also leaves, and above it (pale_side.py). Where it could be two blocks high, a coin decides. No number is drawn for the
// other sides, nor for any when something is above the moss.
func (m *mossCarpet) put(a *Area, x, y, z int32) {
	var low, up [4]int
	some := false
	above := m.gives.Has(a.Get(x, y+1, z))
	for i, side := range block.Sides {
		if !a.clings(x, y, z, side) {
			continue
		}
		low[i] = 1
		if above && a.clings(x, y+1, z, side) && a.Shared().Bool() {
			low[i], up[i], some = 2, 1, true
		}
	}
	a.Set(x, y, z, m.lower[low[0]][low[1]][low[2]][low[3]])
	if some {
		a.Set(x, y+1, z, m.upper[up[0]][up[1]][up[2]][up[3]])
	}
}

// fit lets moss look at all of its sides again once a tree has touched any of them: at solid ones it is low, and a tall one stays tall as long as
// the moss above holds on there. No coin is thrown. Moss that climbs up does not change (pale_fit1.py and pale_fit2.py: 12,900 carpets).
func (m *mossCarpet) fit(a *Area, s State, x, y, z int32) State {
	f := m.form(s)
	if f == nil || !f.lower {
		return s
	}
	up := m.form(a.Get(x, y+1, z))
	var l [4]uint8
	for i, side := range block.Sides {
		if !a.clings(x, y, z, side) {
			continue
		}
		l[i] = 1
		if f.sides[i] == 2 && up != nil && !up.lower && up.sides[i] > 0 {
			l[i] = 2
		}
	}
	return m.lower[l[0]][l[1]][l[2]][l[3]]
}
