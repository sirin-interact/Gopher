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
	wet   *Set // the same for seagrass: water and air (src/measure/old_drown.py of the oracle, 26.3 and 26.4.1). not measured: anything else, such as the air of caves
	sea   *Set // the lower halves of seagrass
}

func (b *Book) simpleBlock(o *object) (Feature, error) {
	f := &simpleBlock{of: b.providerOf(o, "to_place"), tick: o.flag("schedule_tick", false)}
	if o.err == nil {
		f.upper, f.moss, f.gives, f.sea = b.uppers(), b.carpet, b.givesWay(), b.Classes("TallSeagrassBlock")
		var err error
		f.wet, err = b.Named("water", "air")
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
func (f *Facts) givesWay() *Set {
	liquid := f.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Liquid != 0 })
	return f.merge(f.Tag("minecraft:replaceable"), liquid, func(p, q uint64) uint64 { return p &^ q })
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
