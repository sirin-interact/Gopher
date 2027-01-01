package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// deed is what somebody does to a block right now, so that sculk can tell who it was.
type deed struct {
	by     being
	at     pos
	hushed bool // the change of the block makes no noise, because what is done has one of its own
}

// acting remembers who does something to a block until the returned function is called.
func (b *Blocks) acting(by *entity.Entity, at pos) (done func()) {
	was := b.deed
	b.deed = deed{by: by, at: at}
	return func() { b.deed = was }
}

// hush keeps the changes of the block that somebody works on from being heard until the returned function is called.
func (b *Blocks) hush() (done func()) {
	was := b.deed
	b.deed.hushed = true
	return func() { b.deed = was }
}

// switches are the classes of blocks that give power when something works them and sculk feels it, unlike a page of a lectern.
var switches = map[string]bool{
	"LeverBlock": true, "ButtonBlock": true, "PressurePlateBlock": true, "WeightedPressurePlateBlock": true, "TripWireHookBlock": true,
}

// unheard are the classes of blocks that hands change without a noise that sculk feels.
var unheard = map[string]bool{
	"RepeaterBlock": true, "ComparatorBlock": true, "RedstoneWireBlock": true, "RedStoneOreBlock": true, "EndPortalFrameBlock": true, "NoteBlock": true,
}

// tellChange makes the noise of a block that has changed.
func (l *level) tellChange(p pos, old, s state, before, after *kind) {
	t, by := l.b.table, l.b.deed.by
	touched := by != nil && l.b.deed.at == p && !l.b.deed.hushed
	if before != after {
		if touched && !t.Any(old, registry.Air) && !t.Any(s, registry.Air) {
			l.noiseAt(noise.BlockChange, p, by, s)
		}
		return
	}
	switch {
	case t.Is(old, block.Open) != t.Is(s, block.Open):
		if !after.is(door | trapdoor | gate) {
			return // the lid of a container is heard on its own
		}
		if t.Is(s, block.Open) {
			l.noiseAt(noise.BlockOpen, p, by, s)
		} else {
			l.noiseAt(noise.BlockClose, p, by, s)
		}
	case after.switches && (t.Is(old, block.Powered) != t.Is(s, block.Powered) || t.Is(old, block.Power) != t.Is(s, block.Power)):
		what := noise.BlockDeactivate
		if t.Is(s, block.Powered) || t.Is(s, block.Power) {
			what = noise.BlockActivate
		}
		l.noiseAt(what, p, by, s)
	case touched && !after.unheard && t.Is(old, block.Powered) == t.Is(s, block.Powered), t.Is(old, block.Lit) && !t.Is(s, block.Lit) && after.is(burnable):
		l.noiseAt(noise.BlockChange, p, by, s)
	}
}
