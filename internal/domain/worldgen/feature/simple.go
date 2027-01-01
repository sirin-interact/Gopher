package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["simple_block"] = (*Book).simpleBlock }

// simpleBlock puts one block where it can stay. Plants of two blocks come whole, and pale moss climbs up beside it. What gives way to the
// upper part of a plant was read from 142000 blocks that the game put at random places of four worlds.
type simpleBlock struct {
	of    provider
	tick  bool
	upper []State // of plants of two blocks by their lower half, 0 for everything else
	moss  *mossCarpet
	gives *Set // what the upper half takes the place of
	wet   *Set // the same for seagrass, of which 1473 in the samples all had water above
	sea   *Set // the lower halves of seagrass
}

func (b *Book) simpleBlock(o *object) (Feature, error) {
	f := &simpleBlock{of: b.providerOf(o, "to_place"), tick: o.flag("schedule_tick", false)}
	if o.err == nil {
		f.upper, f.moss, f.gives, f.sea = b.uppers(), b.mossCarpet(), b.givesWay(), b.Classes("TallSeagrassBlock")
		var err error
		f.wet, err = b.Named("water")
		o.fail(err)
	}
	return f, o.end()
}

func (f *simpleBlock) Place(a *Area, r random.Source, x, y, z int32) bool {
	s, ok := f.of.at(a, r, x, y, z)
	if !ok || !a.survives(s, x, y, z) {
		return false
	}
	switch {
	case f.upper[s] != 0:
		gives := f.gives
		if f.sea.Has(s) {
			gives = f.wet
		}
		if !gives.Has(a.Get(x, y+1, z)) {
			return false
		}
		a.Set(x, y, z, s)
		a.Set(x, y+1, z, f.upper[s])
	case f.moss != nil && a.Block(s) == f.moss.block:
		f.moss.put(a, x, y, z)
	default:
		a.Set(x, y, z, s)
	}
	if f.tick {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
	return true
}

func (b *Book) uppers() []State {
	l := make([]State, len(b.Data.States))
	for s := range l {
		switch b.Data.Blocks[b.Block(State(s))].Class {
		case "DoublePlantBlock", "TallFlowerBlock", "SmallDripleafBlock", "TallSeagrassBlock":
			if b.Table.Get(registry.State(s), block.Half) == block.Lower {
				l[s] = b.With(State(s), "half", "upper")
			}
		}
	}
	return l
}

// givesWay are the blocks that others take the place of, without liquids.
func (b *Book) givesWay() *Set {
	liquid := b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Liquid != 0 })
	return b.merge(b.Tag("minecraft:replaceable"), liquid, func(p, q uint64) uint64 { return p &^ q })
}

// mossCarpet is pale moss, which climbs up at the sides that are solid, and sometimes as high as two blocks.
type mossCarpet struct {
	block        registry.ID
	lower, upper [3][3][3][3]State // by side, from the north on: 0 for none, 1 for low, 2 for tall
	gives        *Set
}

func (b *Book) mossCarpet() *mossCarpet {
	s, err := b.Parse("minecraft:pale_moss_carpet")
	if err != nil {
		return nil // versions without it
	}
	m := &mossCarpet{block: b.Block(s), gives: b.givesWay()}
	heights := [3]string{"none", "low", "tall"}
	for n := range 3 {
		for e := range 3 {
			for so := range 3 {
				for w := range 3 {
					s := b.With(b.With(b.With(b.With(s, "north", heights[n]), "east", heights[e]), "south", heights[so]), "west", heights[w])
					m.lower[n][e][so][w], m.upper[n][e][so][w] = b.With(s, "bottom", "true"), b.With(s, "bottom", "false")
				}
			}
		}
	}
	return m
}

// put lets moss climb at each side by a coin.
//
// not measured: whose coin it is. In the game it does not come from the numbers of the feature, and what stream it does come from is not
// known. Here the place alone decides, so that the land does not depend on the order of its chunks: about every second side that could be
// tall differs from the game.
func (m *mossCarpet) put(a *Area, x, y, z int32) {
	var low, up [4]int
	some := false
	above := m.gives.Has(a.Get(x, y+1, z))
	for i, side := range block.Sides {
		if !a.holds(x, y, z, side, block.Full) {
			continue
		}
		low[i] = 1
		if above && a.holds(x, y+1, z, side, block.Full) && mossCoin(x, y, z, uint32(i)) {
			low[i], up[i], some = 2, 1, true
		}
	}
	a.Set(x, y, z, m.lower[low[0]][low[1]][low[2]][low[3]])
	if some {
		a.Set(x, y+1, z, m.upper[up[0]][up[1]][up[2]][up[3]])
	}
}

func mossCoin(x, y, z int32, side uint32) bool {
	h := uint32(x)*0x9E3779B1 ^ uint32(y)*0x85EBCA77 ^ uint32(z)*0xC2B2AE3D ^ side*0x27D4EB2F
	h = (h ^ h>>15) * 0x2C1B3C6D
	return (h^h>>13)>>31 != 0
}

// fireStays says that fire needs solid ground or something beside it that burns.
func (f *Facts) fireStays(top *Set) need {
	burns := f.Where(func(s *registry.StateInfo) bool { return f.Data.Blocks[s.Block].IgniteOdds > 0 })
	return func(a *Area, _ State, x, y, z int32) bool {
		if top.Has(a.Get(x, y-1, z)) {
			return true
		}
		for side := geom.Down; side <= geom.East; side++ {
			if burns.Has(a.near(x, y, z, side)) {
				return true
			}
		}
		return false
	}
}
