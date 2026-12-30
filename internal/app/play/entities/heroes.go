package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	giftReach = 5.0 // blocks to a hero
	giftFirst = 620 // ticks near a hero until the first gift, and up to so many more
	giftSoon  = 16
	giftPause = 600 // ticks near a hero between two gifts, and up to so many more
	giftMore  = 6000

	heroGifts = "minecraft:gameplay/hero_of_the_village/"
)

// thanks is when a villager gives something to a hero.
type thanks struct {
	wait int32 // ticks near a hero until the next gift, 0 before it has met one
}

// thanking lets villagers throw gifts to the heroes of the village.
func thanking() villagerPart {
	hero := registry.None
	return villagerPart{
		learn:  func(s *Entities) { hero = s.data.ID(effectTypes, "minecraft:hero_of_the_village") },
		renews: func(x, was *Villager) { x.thanks = was.thanks },
		act: func(t *thought, x *Villager) {
			if x.mood(t.e) != NoAlarm {
				return
			}
			p := t.heroNear(hero)
			if p == nil {
				return
			}
			if x.thanks.wait == 0 {
				x.thanks.wait = giftFirst + t.m.mind.dice.below(giftSoon)
			} else if x.thanks.wait = max(x.thanks.wait-1, 1); x.thanks.wait == 1 {
				t.plan(deed{do: villagerGives, other: p.ID})
			}
		},
	}
}

// heroNear returns a hero of the village that a villager can throw something to, or nil.
func (t *thought) heroNear(hero registry.ID) *Player {
	if _, far := t.nearest(); far > giftReach*giftReach {
		return nil
	}
	for _, p := range t.w.room.players {
		if p.Effect(hero) > 0 && p.Mode != Spectator && !p.Dead() && between(p.Body.Pos, t.b.Pos) <= giftReach*giftReach && t.sees(p.Entity) {
			return p
		}
	}
	return nil
}

// villagerGives throws something of its profession to a hero.
func villagerGives(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, x := s.roomOf(e), m.Nature.(*Villager)
	p := r.ents.ByID(d.other)
	if !alive(p) || s.resting(r.Level) {
		return
	}
	x.thanks.wait = giftPause + s.rand.Int32N(giftMore+1)
	name := strings.TrimPrefix(string(s.data.Reg[professions].Key(x.Job)), "minecraft:")
	if m.Baby() {
		name = "baby"
	} else if s.jobless(x) {
		name = "unemployed"
	}
	for _, st := range s.roll(e, key.Key(heroGifts+name+"_gift"), Occasion{}) {
		s.tosses(e, p, st)
	}
}
