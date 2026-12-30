package encounters

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// leaveRose is called when nobody objected to a death. Whom a wither has killed leaves a rose, whatever the rules say about drops.
func (s *Service) leaveRose(l *land, e *entity.Entity) {
	ents := s.env.Entities()
	by := ents.Culprit(e)
	if by == nil || by.Type != s.known.wither || s.known.rose == registry.None || s.known.roseItem == registry.None {
		return
	}
	at, rose, b := under(e), s.table.Default(s.known.rose), s.env.Blocks()
	if s.rule(l, "minecraft:mob_griefing") && s.air(l, at) && b.Fit(l.Level, at, rose) == rose && b.Form(l.Level, at, rose, by, "") {
		return
	}
	aside := func() float64 { return s.rand.Float64()*0.2 - 0.1 }
	ents.DropItem(l.Level, e.Body.Pos, geom.Vec3{X: aside(), Y: 0.2, Z: aside()}, item.Stack{Item: s.known.roseItem, Count: 1}, 0)
}
