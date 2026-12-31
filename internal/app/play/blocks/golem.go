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
	was := make([]state, len(whole))
	for i, p := range whole {
		was[i] = l.get(p)
	}
	if !l.b.env.Beings.Build(l.Level, g.kind, g.at, g.why, append(whole, g.free...)) {
		return
	}
	parts := whole[:1+len(g.parts)]
	for i, p := range parts { // which a listener may have replaced
		if l.swap(p, was[i], block.Air, rigid) {
			l.b.showBreak(l, p, was[i], 0)
		}
	}
	for _, p := range parts {
		l.around(p, registry.None, noFace)
	}
	if g.box != block.Air {
		l.swap(g.chest, was[len(whole)-1], l.joinedChest(g.chest, l.b.table.Turn(g.box, l.b.table.Facing(s))), notify)
		l.sound(p, l.b.sounds.GolemRises, 1, 1, 0)
	}
}
