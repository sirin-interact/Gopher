package feature

// Measured with src/measure/thick.py of the oracle: about 1300 rows of pointed dripstone, sulfur spikes and icicles in chunks of the game.

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// pointed returns the states of the blocks that stand or hang in rows with a tip.
func (f *Facts) pointed() *Set {
	return f.Classes("PointedDripstoneBlock", "SulfurSpikeBlock", "IcicleBlock")
}

// fitSpike gives a spike the form that its place in its row asks for. The last one is the tip, or stays what it is when it touches a row
// that comes the other way, the one before it the frustum, the first one the base, and those between them are the middle.
func (a *Area) fitSpike(x, y, z int32) {
	s := a.Get(x, y, z)
	t, d := a.Table, int32(1)
	way := t.Get(registry.State(s), block.Vertical)
	if way != int(geom.Up) {
		d = -1
	}
	same := func(y int32) bool {
		o := a.Get(x, y, z)
		return a.Block(o) == a.Block(s) && t.Get(registry.State(o), block.Vertical) == way
	}
	form := block.SpikeBase
	switch {
	case !same(y + d):
		if form = t.Get(registry.State(s), block.Thickness); form != block.SpikeMerged {
			form = block.SpikeTip
		}
	case !same(y + 2*d):
		form = block.SpikeFrustum
	case same(y - d):
		form = block.SpikeMiddle
	}
	if to := State(t.With(registry.State(s), block.Thickness, form)); to != s {
		a.Set(x, y, z, to)
	}
}
