package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// placedHead looks for the body of a golem beside a carved pumpkin.
func placedHead(l *level, p pos, s, old state, _ bool) {
	if l.b.table.Block(old) == l.b.table.Block(s) {
		return
	}
	g, ok := l.torsoAt(p)
	if !ok || l.b.entityNamed(g.kind) == registry.None {
		return
	}
	whole := append([]pos{p}, g.parts...)
	if g.box != block.Air {
		whole = append(whole, g.chest)
	}
	if !l.b.env.Beings.Build(l.Level, g.kind, g.at, g.why, append(whole, g.free...)) {
		return
	}
	l.takeApart(append([]pos{p}, g.parts...)...)
	if g.box != block.Air {
		l.set(g.chest, l.joinedChest(g.chest, l.b.table.Turn(g.box, l.b.table.Facing(s))), notify)
		l.sound(p, l.b.sounds.GolemRises, 1, 1, 0)
	}
}

func (l *level) takeApart(places ...pos) {
	for _, p := range places {
		s := l.get(p)
		l.set(p, block.Air, rigid)
		l.b.showBreak(l, p, s, 0)
	}
	for _, p := range places {
		l.around(p, registry.None, noFace)
	}
}
