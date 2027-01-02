package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Settles returns what becomes of a block that is put somewhere, air when it breaks at once, and whether it can be there.
func (b *Blocks) Settles(l *tick.Level, at geom.BlockPos, s registry.State) (registry.State, bool) {
	s = b.of(l).settle(at, s)
	return s, b.Stands(l, at, s)
}

// Stands reports whether a block can be somewhere, as it is.
func (b *Blocks) Stands(l *tick.Level, at geom.BlockPos, s registry.State) bool {
	lvl := b.of(l)
	k := lvl.kind(s)
	return k.stands == nil || k.stands(lvl, at, s)
}

// Powered reports whether redstone lights TNT at a place, or what is there gives power itself.
func (b *Blocks) Powered(l *tick.Level, at geom.BlockPos) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	if k := lvl.kind(s); k.power != nil {
		for side := geom.Down; side <= geom.East; side++ {
			if k.power(lvl, at, s, side) > 0 {
				return true
			}
		}
	}
	return lvl.powered(at)
}
