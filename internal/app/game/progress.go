package game

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// feats passes on what players do.
func (g *Game) feats(by *entity.Entity, f feat.Feat) {
	if p, ok := by.Logic.(*entities.Player); ok && g.progress.Wants(p, f.Kind) {
		g.progress.Happened(p, f.Kind, progress.Happening{Item: f.Item, Items: f.Items, Entity: f.Entity, Partner: f.Partner, Victims: f.Victims,
			At: f.At, State: f.State, Name: f.Name, Number: f.Number, Durability: f.Durability})
	}
}

// counts adds to the statistics of players.
func (g *Game) counts(by *entity.Entity, kind, name key.Key, n int64) {
	if p := g.personOf(by); p != nil {
		p.credit(kind, name, uint64(n))
	}
}

// newProgress runs before the entities and blocks exist, because they tell it what happens.
func (g *Game) newProgress() *progress.Service {
	o := &g.opt.Advancements
	var listener progress.Listener
	if g.api != nil {
		listener = g.api.Feats()
	}
	return progress.New(progress.Env{
		Listener: listener,
		Items:    g.items, Recipes: g.book, Loot: g.goods.Loot, Rule: rules{g}.Rule, Rand: g.rand,
		Disabled: o.Disabled, Strict: o.Strict, Unsaved: o.Unsaved,
		Run: func(p *entities.Player, function key.Key) {
			if who := g.personOf(p.Entity); who != nil {
				g.commands.RunFunction(cmds.PlayerSource(player{who}, g.entities.Level(p.Entity)), function)
			}
		},
		Entities: func() *entities.Entities { return g.entities },
		Say:      func(t text.Text) { g.sessions.Broadcast(t) },
		Give:     func(p *entities.Player, x item.Stack) { g.personOf(p.Entity).screen.Give(x) },
		Warn:     func(err error) { g.log.Warnf("%v", err) },
		About:    func(e *entity.Entity) loot.Entity { return g.entities.About(e) },
		Weather:  func(l *tick.Level) (rain, thunder bool) { h := heavens{g}; return h.Raining(l), h.Thundering(l) },
		Ailing:   func(p *entities.Player) bool { return p.Ailing() },
		Effect: func(p *entities.Player, id registry.ID) (progress.Effect, bool) {
			if p.Effect(id) == 0 {
				return progress.Effect{}, false
			}
			list := p.Effects()
			x := list[slices.IndexFunc(list, func(x entities.Effect) bool { return x.ID == id })]
			return progress.Effect{Amplifier: x.Level, Ticks: x.Ticks, Ambient: x.Flags&entities.Ambient != 0, Visible: x.Flags&entities.Visible != 0}, true
		},
	})
}
