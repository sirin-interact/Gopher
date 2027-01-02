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
	Straw      bool
	Rule       BedRule
}

// BedTime says when a bed is good for something.
type BedTime uint8

const (
	InTheDark BedTime = iota
	Always
	Never
)

// Now reports whether a bed is good for something while it is dark or not.
func (t BedTime) Now(dark bool) bool { return t == Always || t == InTheDark && dark }

// BedRule is what the beds of a kind are good for in a dimension.
type BedRule struct {
	Sleep, Home BedTime
	Vanishes    bool   // when somebody gets up
	Refusal     string // JSON of the message that nobody can sleep now, empty for none

	bursts bool // when somebody wants to use one
}

const strawBed = "StrawBedBlock"

// bedRule returns what a bed is good for that has its head at a place.
func (l *level) bedRule(s state, head pos) BedRule {
	a, x := l.b.says.beds, l.scene(head)
	if l.b.data.BlockOf(s).Class == strawBed {
		a = l.b.says.straws
	}
	return readBedRule(a.Value(&x))
}

// Collapse takes a bed away that is only good for one night.
func (b *Blocks) Collapse(l *tick.Level, x Bed) {
	lvl := b.of(l)
	if s := lvl.get(x.Head); !lvl.kind(s).is(bed) {
		return
	}
	lvl.remove(x.Foot, rigid)
	lvl.remove(x.Head, notify)
	lvl.sound(x.Head, b.soundNamed("minecraft:block.straw_bed.break_leave"), 1, 1, 0)
}

// BedAt returns the bed that a block belongs to, but none that bursts when somebody wants to use it.
func (b *Blocks) BedAt(l *tick.Level, at geom.BlockPos) (Bed, bool) {
	if x, ok := b.AnyBedAt(l, at); ok && !x.Rule.bursts {
		return x, true
	}
	return Bed{}, false
}

// AnyBedAt also returns a bed that bursts when somebody wants to use it.
func (b *Blocks) AnyBedAt(l *tick.Level, at geom.BlockPos) (Bed, bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(bed) {
		return Bed{}, false
	}
	other := block.Next(at, lvl.otherHalf(s))
	if !lvl.completes(s, lvl.get(other)) {
		return Bed{}, false
	}
	x := Bed{Head: at, Foot: other, Way: b.table.Facing(s), Taken: b.table.Is(s, block.Occupied)}
	x.Straw = b.data.BlockOf(s).Class == strawBed
	if b.table.Get(s, block.Part) == block.Foot {
		x.Head, x.Foot = other, at
	}
	x.Rule = lvl.bedRule(s, x.Head)
	for _, half := range [...]pos{x.Head, x.Foot} {
		x.Covered = x.Covered || b.chokes(lvl.get(block.Next(half, geom.Up)))
	}
	return x, true
}

// chokes reports whether one suffocates in a block, so that nobody lies down below it.
func (b *Blocks) chokes(s state) bool {
	const tag = "minecraft:causes_suffocation"
	return b.table.Any(s, registry.Suffocates) && (!b.data.Knows(blockTags, tag) || b.data.Tagged(blockTags, tag, b.table.Block(s)))
}

// AnchorAt returns the charges of a respawn anchor that works. ok is false when there is none.
func (b *Blocks) AnchorAt(l *tick.Level, at geom.BlockPos) (charges int, ok bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(anchor) || !lvl.grants(b.says.anchors, at) {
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
