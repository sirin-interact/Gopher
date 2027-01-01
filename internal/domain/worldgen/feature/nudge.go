package feature

// Measured with src/measure/tem_oce17.py, tem_oce20.py, tem_oce25.py, tem_oce26.py and tem_every2.py of the oracle: files with every block of the
// game, put into water, lava and rock.

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Restless are the blocks that are looked at again when they are put down or when something beside them is.
type Restless struct {
	falls   *Set // when nothing is below them
	leaves  *Set // they count how far a log is
	bubbles *Set // below water, which then rises or sinks
	below   bool // not the water above them waits but they do themselves, as in 1.21.11: 11 blocks of magma in the sea, where later versions have 11 of water
	stirs   *Set // all that may change or be looked at again. Nothing has to be asked about the others
}

// Restless finds them. Only for the time before the first chunk.
func (f *Facts) Restless() *Restless {
	r := &Restless{
		falls:   f.Classes("SandBlock", "ColoredFallingBlock", "ConcretePowderBlock", "AnvilBlock", "DragonEggBlock", "BrushableBlock"),
		leaves:  f.Tag("minecraft:leaves"),
		below:   f.Data.Version.Name == "1.21.11",
		bubbles: f.merge(f.group("enables_bubble_column_drag_down", "magma_block"), f.group("enables_bubble_column_push_up", "soul_sand"), func(a, b uint64) uint64 { return a | b }),
	}
	stirs := f.empty()
	for i := range f.Data.States {
		s := State(i)
		if f.needs[f.Block(s)] != nil || f.forms.some.Has(s) || f.steps.of[s] > 0 || f.Fluid(s).Amount > 0 || r.falls.Has(s) || r.leaves.Has(s) || r.below && r.bubbles.Has(s) {
			stirs.words[i>>6] |= 1 << (i & 63)
		}
	}
	r.stirs = f.one(stirs)
	return r
}

// Stirs reports whether a block may change with its neighbours or wants to be looked at again.
func (r *Restless) Stirs(s State) bool { return r.stirs.Has(s) }

// Nudge lets a block look at one of its sides, where something is new: it takes the form that fits, and is looked at again when it falls or
// runs.
func (a *Area) Nudge(x, y, z int32, side geom.Face, r *Restless) {
	a.refit(x, y, z, side)
	s := a.Get(x, y, z)
	if r.falls.Has(s) || (side == geom.Up) == r.below && side <= geom.Up && a.stirred(x, y, z, s, r) {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
}

// Wake has a block that was put down looked at as soon as the chunk is part of the world, if it is of a kind that wants that.
func (a *Area) Wake(x, y, z int32, r *Restless) {
	s := a.Get(x, y, z)
	if r.falls.Has(s) || r.leaves.Has(s) || a.stirred(x, y, z, s, r) {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
	if a.Fluid(s).Amount > 0 {
		a.wakeUp(x, y, z, s)
	}
}

// fed reports whether a source of the same fluid lies beside a block.
func (a *Area) fed(x, y, z int32, s State) bool {
	kind := a.Table.Liquid(registry.State(s))
	for side := geom.Down; side <= geom.East; side++ {
		n := a.near(x, y, z, side)
		if a.Fluid(n).Source && a.Table.Liquid(registry.State(n)) == kind {
			return true
		}
	}
	return false
}

// stirred reports whether a block is water that will bubble, because of what lies below it, or what lies below such water where that is what waits. Not measured: soul sand in 1.21.11.
func (a *Area) stirred(x, y, z int32, s State, r *Restless) bool {
	water := s
	if r.below {
		water = a.Get(x, y+1, z)
	} else {
		s = a.Get(x, y-1, z)
	}
	f := a.Fluid(water)
	return f.Source && State(f.Block) == water && a.Table.Liquid(f.Block) == block.Water && r.bubbles.Has(s)
}

// Clings reports whether the vines of old portals find a hold at a side of a place: only on a side that is full to bump into, which leaves have
// (673 vines) and mud has not (none of 28). Measured with src/measure/tem_at.py of the oracle.
func (a *Area) Clings(x, y, z int32, side geom.Face) bool {
	return block.Covers(block.Whole, block.Opposite(side), a.Table.Walls(registry.State(a.near(x, y, z, side))), nil)
}
