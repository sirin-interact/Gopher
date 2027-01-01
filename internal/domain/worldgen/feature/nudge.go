package feature

// Measured with src/measure/tem_oce17.py, tem_oce20.py, tem_oce25.py, tem_oce26.py and tem_every2.py of the oracle: files with every block of the
// game, put into water, lava and rock.

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Restless are the blocks that are looked at again when they are put down or when something beside them is.
type Restless struct {
	falls   *Set // when nothing is below them
	leaves  *Set // they count how far a log is
	bubbles *Set // below water, which then rises or sinks
}

// Restless finds them. Only for the time before the first chunk.
func (f *Facts) Restless() *Restless {
	return &Restless{
		falls:   f.Classes("SandBlock", "ColoredFallingBlock", "ConcretePowderBlock", "AnvilBlock", "DragonEggBlock", "BrushableBlock"),
		leaves:  f.Tag("minecraft:leaves"),
		bubbles: f.merge(f.group("enables_bubble_column_drag_down", "magma_block"), f.group("enables_bubble_column_push_up", "soul_sand"), func(a, b uint64) uint64 { return a | b }),
	}
}

// Nudge lets a block look at one of its sides, where something is new: it takes the form that fits, and is looked at again when it falls or
// runs.
func (a *Area) Nudge(x, y, z int32, side geom.Face, r *Restless) {
	a.refit(x, y, z, side)
	s := a.Get(x, y, z)
	if r.falls.Has(s) || side == geom.Down && a.stirred(x, y, z, s, r) {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
}

// Wake has a block that was put down looked at as soon as the chunk is part of the world, if it is of a kind that wants that.
func (a *Area) Wake(x, y, z int32, r *Restless) {
	s := a.Get(x, y, z)
	if r.falls.Has(s) || r.leaves.Has(s) || a.stirred(x, y, z, s, r) {
		a.Later(x, y, z, false, a.Block(s), 0)
	}
	if f := a.Fluid(s); f.Amount > 0 {
		a.Later(x, y, z, true, f.Fluid, 0)
	}
}

// stirred reports whether a block is water that will bubble, because of what lies below it.
func (a *Area) stirred(x, y, z int32, s State, r *Restless) bool {
	f := a.Fluid(s)
	return f.Source && State(f.Block) == s && a.Table.Liquid(f.Block) == block.Water && r.bubbles.Has(a.Get(x, y-1, z))
}
