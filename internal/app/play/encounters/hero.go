package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	heroTicks = 48000
	heroNote  = "Gopher.Hero"           // in an offer: how much cheaper it is for now
	heroFixed = "Paper.IgnoreDiscounts" // in an offer, by plugins
)

// honor makes a hero of the village of a player who won against a raid of a level.
func (s *Service) honor(p *entities.Player, level int32) {
	s.env.Entities().AddEffect(p.Entity, entities.Effect{ID: s.known.hero, Level: level - 1, Ticks: heroTicks, Flags: entities.Icon}, entities.ByUnknown, nil)
	s.env.Count(p, "minecraft:raid_win")
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:hero_of_the_village"})
}

// Haggle lowers the prices for a hero of the village until undo is called.
func (s *Service) Haggle(p *entities.Player, t *container.Trader) (undo func()) {
	for i := range t.Offers {
		heroPays(&t.Offers[i], t.Offers[i].Extra) // a server that crashed never came to undo
	}
	level := p.Effect(s.known.hero)
	if !t.Villager || level == 0 {
		return func() {}
	}
	var lowered []item.Offer
	for i := range t.Offers {
		o := &t.Offers[i]
		if fixed, _ := o.Extra.Bool(heroFixed); fixed {
			continue
		}
		less := max(o.First.Count*(19+5*level)/80, 1) // 30 % and 6.25 % more for each further level
		o.Discount -= less
		c := o.Extra.Clone()
		if c == nil {
			c = nbt.NewCompound()
		}
		o.Extra = c.Put(heroNote, less)
		lowered = append(lowered, *o)
	}
	return func() {
		for i := range t.Offers {
			o := &t.Offers[i]
			_, noted := o.Extra.Int32(heroNote) // perhaps for the next hero
			was := slices.IndexFunc(lowered, func(x item.Offer) bool {
				// A plugin that changes an offer keeps the price, but not the note.
				return x.Extra == o.Extra || !noted && x.Discount == o.Discount && x.First.Item == o.First.Item && x.First.Count == o.First.Count
			})
			if was >= 0 {
				heroPays(o, lowered[was].Extra)
			}
		}
	}
}

// heroPays takes back what a note says that an offer was made cheaper.
func heroPays(o *item.Offer, note *nbt.Compound) {
	if less, ok := note.Int32(heroNote); ok {
		o.Discount += less
		o.Extra = o.Extra.Clone() // offers may share it
		o.Extra.Delete(heroNote)
	}
}
