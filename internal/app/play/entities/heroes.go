package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	giftSight = 16.0 // blocks to a hero whom a villager takes notice of
	giftReach = 5    // from its block to that of the hero it has to be less
	giftLook  = 20   // ticks between two looks for players
	giftPause = 600  // ticks near a hero until the first gift and between two, but for the first one up to so many more
	giftMore  = 6000
	giftAfter = 20  // ticks from then on until it throws
	giftReady = 100 // ticks until it gives up
	giftPace  = 0.5

	heroGifts = "minecraft:gameplay/hero_of_the_village/"
)

// thanks is when a villager gives something to a hero.
type thanks struct {
	seen int32     // ticks with a hero in sight since the last gift
	more int32     // than giftPause until the next one
	sees entity.ID // the player it noticed at its last look, 0 for none
	goes entity.ID // the hero it walks to with a gift, 0 for none
}

// ready returns for how many ticks a villager has had a gift, below 0 before.
func (x *thanks) ready() int32 { return x.seen - giftPause - x.more - 1 }

func (x *thanks) again(more int32) { x.seen, x.more = 0, more }

// thanking lets villagers throw gifts to the heroes of the village.
func thanking() villagerPart {
	hero := registry.None
	return villagerPart{
		goals:  []goal{bringsGift(3, giftPace)},
		learn:  func(s *Entities) { hero = s.data.ID(effectTypes, "minecraft:hero_of_the_village") },
		renews: func(x, was *Villager) { x.thanks = was.thanks },
		act: func(t *thought, x *Villager) {
			g := &x.thanks
			if (t.e.Age+int32(t.e.ID))%giftLook == 0 {
				g.sees = t.guest(hero)
			}
			g.goes = 0
			p := t.player(g.sees)
			if p == nil || p.Effect(hero) <= 0 || x.day.now == Rest || x.day.now == Play || x.mood(t.e) != NoAlarm || t.panicking() {
				if g.ready() >= 0 {
					g.again(t.m.mind.dice.below(giftMore + 1))
				}
				return
			}
			g.seen++
			switch ready, near := g.ready(), between(middle(blockAt(p.Body.Pos)), middle(blockAt(t.b.Pos))) < giftReach*giftReach; {
			case ready >= giftReady:
				g.again(t.m.mind.dice.below(giftMore + 1))
			case ready > giftAfter && near:
				t.plan(deed{do: villagerGives, other: p.ID})
			case ready >= 0 && !near:
				g.goes = p.ID
			}
		},
	}
}

// bringsGift lets a villager walk to a hero until it can throw something to him.
func bringsGift(rank int8, pace float64) goal {
	hero := func(t *thought) *Player { return t.player(t.villager().thanks.goes) }
	goes := func(t *thought) bool { return hero(t) != nil }
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		t.m.mind.retry = 0
		return goes(t)
	}, stay: goes, run: func(t *thought) { t.chase(hero(t).Entity, pace, 1) }, end: halts}
}

// guest returns the closest player that a villager sees, a hero before all others, or 0.
func (t *thought) guest(hero registry.ID) (best entity.ID) {
	if _, far := t.nearest(); far > giftSight*giftSight {
		return 0
	}
	most, thanked := giftSight*giftSight, false
	for _, h := range t.w.humans(giftSight) {
		p, d := t.w.room.players[h.who], between(h.at, t.b.Pos)
		if is := p.Effect(hero) > 0; d <= giftSight*giftSight && (is && !thanked || is == thanked && d <= most) && t.sees(p.Entity) {
			best, most, thanked = p.ID, d, is
		}
	}
	return best
}

// villagerGives throws something of its profession to a hero.
func villagerGives(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	p, x := s.roomOf(e).ents.ByID(d.other), m.Nature.(*Villager)
	if !alive(p) {
		return
	}
	x.thanks.again(s.rand.Int32N(giftMore + 1))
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
