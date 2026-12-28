package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Bed is a whole bed. Way leads from the foot to the head.
type Bed struct {
	Head, Foot geom.BlockPos
	Way        geom.Face
	Taken      bool
	Covered    bool // there is no room above it
}

// BedAt returns the bed that a block belongs to.
func (b *Blocks) BedAt(l *tick.Level, at geom.BlockPos) (Bed, bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(bed) || lvl.explosiveBeds {
		return Bed{}, false
	}
	other := block.Next(at, lvl.otherHalf(s))
	if !lvl.completes(s, lvl.get(other)) {
		return Bed{}, false
	}
	x := Bed{Head: at, Foot: other, Way: b.table.Facing(s), Taken: b.table.Is(s, block.Occupied)}
	if b.table.Get(s, block.Part) == block.Foot {
		x.Head, x.Foot = other, at
	}
	for _, half := range [...]pos{x.Head, x.Foot} {
		x.Covered = x.Covered || b.table.Any(lvl.get(block.Next(half, geom.Up)), registry.Suffocates)
	}
	return x, true
}

// AnchorAt returns the charges of a respawn anchor that works. ok is false when there is none.
func (b *Blocks) AnchorAt(l *tick.Level, at geom.BlockPos) (charges int, ok bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(anchor) || !lvl.anchorsWork {
		return 0, false
	}
	return b.table.Get(s, block.Charges), true
}

// SpendAnchor takes a charge out of a respawn anchor.
func (b *Blocks) SpendAnchor(l *tick.Level, at geom.BlockPos) {
	lvl := b.of(l)
	s := lvl.get(at)
	if n := b.table.Get(s, block.Charges); lvl.kind(s).is(anchor) && n > 0 {
		lvl.set(at, b.table.With(s, block.Charges, n-1), notify)
		lvl.sound(at, b.sounds.AnchorDeplete, 1, 1, 0)
	}
}
