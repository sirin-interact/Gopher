package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// placedHead looks for the body of a golem beside a carved pumpkin.
func placedHead(l *level, p pos, s, old state, _ bool) {
	if l.b.table.Block(old) == l.b.table.Block(s) {
		return
	}
	g, ok := l.torsoAt(p)
	if !ok || !l.assemble(g.kind, g.at, g.why) {
		return
	}
	l.takeApart(append([]pos{p}, g.parts...)...)
	if g.box != block.Air {
		l.set(g.chest, l.joinedChest(g.chest, l.b.table.Turn(g.box, l.b.table.Facing(s))), notify)
		l.sound(p, l.b.sounds.GolemRises, 1, 1, 0)
	}
}

// assemble lets a golem appear, in versions that have it.
func (l *level) assemble(kind key.Key, at geom.Vec3, why string) bool {
	return l.b.entityNamed(kind) != registry.None && l.b.env.Beings.Hatch(l.Level, kind, at, why)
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
