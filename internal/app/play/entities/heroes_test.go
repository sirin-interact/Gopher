package entities

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// villageGifts takes note of what is thrown.
type villageGifts struct {
	Quiet
	items []*entity.Entity
	what  item.Stack // the last one
}

func (x *villageGifts) Appearing(e *entity.Entity, st item.Stack) bool {
	x.items, x.what = append(x.items, e), st
	return true
}

const giftDue = giftPause + giftAfter + 2 // ticks from the first one with a hero to the first gift

// heroes is a meadow with a villager who does not walk and a hero for whom nothing else than gifts is thrown.
type heroes struct {
	*lab
	given    *villageGifts
	p        *Player
	hero     Effect
	villager *entity.Entity
	x        *Villager
}

func newHeroes(t *testing.T, b *lab, away float64) *heroes {
	h := &heroes{lab: b, given: &villageGifts{}, hero: Effect{ID: b.data.ID(effectTypes, "minecraft:hero_of_the_village"), Ticks: Endless}}
	b.env.Listener = h.given
	h.p, _ = b.join("Anna", 0.5+away, 64, 0.5)
	b.SetMode(h.p, Creative)
	b.place(0, 64, 0, 0, 64, 0, "air") // the bell
	h.villager, h.x = h.folk(0.5, 0.5)
	b.AddEffect(h.p.Entity, h.hero, ByUnknown, nil)
	return h
}

func (h *heroes) folk(x, z float64) (*entity.Entity, *Villager) {
	e, m, v := h.lab.villager(x, z)
	m.Modify(h.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
	return e, v
}

func (h *heroes) walks(x float64) {
	h.Move(h.p.Entity, Place{Level: h.level, Pos: geom.Vec3{X: x, Y: 64, Z: 0.5}})
}

// gift lets time pass until something is thrown, and returns how many ticks that took.
func (h *heroes) gift(most int) int {
	for n := 1; n <= most; n++ {
		if h.pass(1); len(h.given.items) > 0 {
			return n
		}
	}
	return 0
}

func TestHeroesGetGifts(t *testing.T) {
	gifts := map[string]string{
		"armorer": "chainmail", "butcher": "cooked", "cartographer": "map paper", "cleric": "redstone lapis", "farmer": "bread pumpkin_pie cookie", "fisherman": "cod salmon",
		"fletcher": "arrow", "leatherworker": "leather", "librarian": "book", "mason": "clay", "shepherd": "wool", "toolsmith": "stone_", "weaponsmith": "stone_axe golden_axe iron_axe",
		"none": "wheat_seeds", "nitwit": "wheat_seeds", "baby": "poppy",
	}
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		h := newHeroes(t, b, 3)
		b.exit(h.villager, entity.Discarded)
		for job, words := range gifts {
			e, x := h.folk(0.5, 0.5)
			m := e.Logic.(*Mob)
			if job == "baby" {
				m.Growth = -20000
			} else {
				b.SetJob(e, b.data.ID(professions, key.MC(job)), 1)
				x.Trader.XP = 1 // or it loses the job without a block
			}
			x.thanks.seen, x.thanks.sees = giftDue, h.p.ID
			b.pass(1)
			what := string(b.data.Reg[itemTypes].Key(h.given.what.Item))
			if len(h.given.items) == 0 {
				equal(t, "who may give nothing", job, "fletcher") // the table says so
			} else if h.given.items[0].Logic.(*Item).Thrower != e.UUID || !slices.ContainsFunc(strings.Fields(words), func(w string) bool { return strings.Contains(what, w) }) {
				t.Errorf("a %s throws %s", job, what)
			}
			if x.thanks.seen != 0 || x.thanks.more < 0 || x.thanks.more > giftMore {
				t.Errorf("the next gift: %+v", x.thanks)
			}
			for _, o := range h.given.items {
				b.exit(o, entity.Discarded)
			}
			h.given.items = nil
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWhenGiftsCome has what stops the time until a gift, and what does not.
func TestWhenGiftsCome(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		for _, c := range []struct {
			what  string
			away  float64
			first int // ticks until change
			do    func(*heroes)
			then  int // ticks until back
			back  func(*heroes)
			after int // ticks from there to the gift, 0 for none
		}{
			{what: "a hero close by", away: 3, after: giftDue},
			{what: "one who is no hero for a while", away: 3, first: 300, do: func(h *heroes) { h.RemoveEffect(h.p.Entity, h.hero.ID, ByUnknown) },
				then: 700, back: func(h *heroes) { h.AddEffect(h.p.Entity, h.hero, ByUnknown, nil) }, after: giftDue - 300},
			{what: "one who is gone for a while", away: 3, first: 300, do: func(h *heroes) { h.walks(30.5) }, then: 700, back: func(h *heroes) { h.walks(3.5) }, after: giftDue - 300},
			{what: "one who steps aside", away: 3, first: 300, do: func(h *heroes) { h.walks(10.5) }, then: 50, back: func(h *heroes) { h.walks(3.5) }, after: giftDue - 350},
			{what: "one behind a wall", away: 3, do: func(h *heroes) { h.place(2, 64, -3, 2, 67, 3, "stone") }, then: 700, back: func(h *heroes) { h.place(2, 64, -3, 2, 67, 3, "air") }, after: giftDue},
			{what: "one who comes late", away: 10, first: 690, do: func(h *heroes) { h.walks(3.5) }, after: 1},
			{what: "one who comes too late", away: 10, first: 730, do: func(h *heroes) { h.walks(3.5) }},
			{what: "one who is almost out of sight", away: 15.9, first: 690, do: func(h *heroes) { h.walks(3.5) }, after: 1},
			{what: "one out of sight", away: 16.1, first: 690, do: func(h *heroes) { h.walks(3.5) }, after: giftDue},
			{what: "a night", away: 3, first: 300, do: func(*heroes) { sky.day = 14000 }, then: 1000, back: func(*heroes) { sky.day = 24010 }, after: giftDue - 300},
			{what: "a fright", away: 3, first: 300, do: func(h *heroes) {
				_, m := h.put("husk", 0.5, 64, 6.5)
				m.Still = true
			}, then: 200, back: func(h *heroes) {
				for _, e := range h.of("husk") {
					h.exit(e, entity.Discarded)
				}
			}, after: giftDue - 300},
			{what: "a raid", away: 3, first: 300, do: func(h *heroes) { h.Alarm(h.villager, WaveFights, 200) }, then: 200, after: giftDue - 300},
			{what: "a spectator", away: 3, first: 300, do: func(h *heroes) { h.SetMode(h.p, Spectator) }, then: 200, back: func(h *heroes) { h.SetMode(h.p, Creative) }, after: giftDue - 300},
		} {
			sky.day = 2500
			h := newHeroes(t, b, c.away)
			if h.pass(c.first); c.do != nil {
				c.do(h)
			}
			if h.pass(c.then); c.back != nil {
				c.back(h)
			}
			equal(t, "a gift too soon for "+c.what, len(h.given.items), 0)
			most := giftPause - 100
			if c.after > 0 {
				most = c.after + 3*giftLook
			}
			if n := h.gift(most); c.after == 0 && n > 0 || c.after > 0 && (n < c.after-giftLook || n == 0) {
				t.Errorf("a gift for %s after %d ticks, not %d", c.what, n, c.after)
			}
			for _, e := range append(h.given.items, h.villager) {
				h.exit(e, entity.Discarded)
			}
			h.Leave(h.p)
		}
	})
}

// TestChildrenGiveNothingWhilePlaying knows that they play until they go to bed.
func TestChildrenGiveNothingWhilePlaying(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 3000
		h := newHeroes(t, b, 3)
		h.villager.Logic.(*Mob).Growth = -20000
		h.pass(dutyEvery) // until it knows the hour
		h.x.thanks.seen = 0
		for _, now := range []int64{3000, 10000, 11000, 12000, 24000} {
			sky.day = now
			equal(t, "a gift of a child", h.gift(giftDue+dutyEvery), 0)
		}
		sky.day = 24010
		if n := h.gift(giftDue + dutyEvery); n < giftDue {
			t.Errorf("a gift in the morning after %d ticks", n)
		}
	})
}

// TestHowFarGiftsAreThrown measures from block to block.
func TestHowFarGiftsAreThrown(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for _, c := range []struct {
			hero, x, z float64
			ok         bool
		}{{0, 4.4, 0, true}, {0, -4.6, 0, false}, {0, 3.4, 3.4, true}, {0, -3, 3.9, false}, {0, 4.3, -1.9, true}, {0, -4.4, -2.4, true}, {.4, 4.6, 0, false}, {.4, -4.4, 0, true}} {
			h := newHeroes(t, b, c.hero)
			h.exit(h.villager, entity.Discarded)
			e, x := h.folk(0.5+c.x, 0.5+c.z)
			x.thanks.seen, x.thanks.sees = giftDue, h.p.ID
			equal(t, "a gift from "+strconv.FormatFloat(c.x, 'f', 1, 64)+" "+strconv.FormatFloat(c.z, 'f', 1, 64), h.gift(1) > 0, c.ok)
			for _, e := range append(h.given.items, e) {
				h.exit(e, entity.Discarded)
			}
			h.Leave(h.p)
		}
	})
}

// TestVillagersBringGifts has a hero whom the villager has to walk to, straight and at its usual pace.
func TestVillagersBringGifts(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		h := newHeroes(t, b, 12)
		h.exit(h.villager, entity.Discarded)
		e, _, x := b.villager(0.5, 0.5)
		x.thanks.seen = giftPause
		n := h.gift(giftReady)
		if far := flat(e, h.p.Entity); n < giftAfter || far < 3 || far >= 6 {
			t.Errorf("a gift after %d ticks from %v blocks", n, far)
		}
		equal(t, "it still goes there", x.thanks.goes, 0)
	})
}
