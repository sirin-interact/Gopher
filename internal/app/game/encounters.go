package game

import (
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// addEncounters makes raids, withers and dragons. The entities and blocks that they are made of come later.
func (g *Game) addEncounters() (err error) {
	var herald encounters.Herald
	if g.api != nil {
		herald = g.api.Raids()
	}
	g.encounters, err = encounters.New(encounters.Env{
		Raids: herald,
		Data:  g.data, Items: g.items, Rules: rules{g}, Audience: audience{g}, Feats: g.feats, Active: g.chunks.Active, Seed: g.rand.Uint64(), Warn: g.log.Warnf,
		Entities: func() *entities.Entities { return g.entities },
		Blocks:   func() *blocks.Blocks { return g.blocks },
		Settings: func(l *tick.Level) encounters.Settings { return g.landOf(l.Dim).settings.Bosses },
		Eggs:     func(l *tick.Level) bool { return g.landOf(l.Dim).settings.EveryDragonEgg },
		Watchers: func(e *entity.Entity, f func(entity.ID)) { g.publisher.Watchers(e, f) },
		Hold: func(l *tick.Level, at geom.ChunkPos, radius, active int) func() {
			return g.chunks.Ticket(l, at, radius, active).Release
		},
		Count: func(p *entities.Player, name key.Key) {
			if who := g.personOf(p.Entity); who != nil {
				who.count(custom, name, 1)
			}
		},
	})
	return err
}
