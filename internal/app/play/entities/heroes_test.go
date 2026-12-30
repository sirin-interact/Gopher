package entities

import (
	"slices"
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

func TestHeroesGetGifts(t *testing.T) {
	gifts := map[string]string{
		"armorer": "chainmail", "butcher": "cooked", "cartographer": "map paper", "cleric": "redstone lapis", "farmer": "bread pumpkin_pie cookie", "fisherman": "cod salmon",
		"fletcher": "arrow", "leatherworker": "leather", "librarian": "book", "mason": "clay", "shepherd": "wool", "toolsmith": "stone_", "weaponsmith": "stone_axe golden_axe iron_axe",
		"none": "wheat_seeds", "nitwit": "wheat_seeds", "baby": "poppy",
	}
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		given := &villageGifts{}
		b.env.Listener = given
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		b.SetMode(p, Creative)
		hero := Effect{ID: b.data.ID(effectTypes, "minecraft:hero_of_the_village"), Ticks: Endless}
		for job, words := range gifts {
			e, m, x := b.villager(0.5, 3.5)
			m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
			if job == "baby" {
				m.Growth = -20000
			} else {
				b.SetJob(e, b.data.ID(professions, key.MC(job)), 1)
				x.Trader.XP = 1 // or it loses the job without a block
			}
			b.pass(700)
			equal(t, "gifts for nobody", len(given.items), 0)
			b.AddEffect(p.Entity, hero, ByUnknown, nil)
			b.pass(giftFirst - 1)
			equal(t, "gifts too soon", len(given.items), 0)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64, Z: 0.5}})
			b.pass(100)
			equal(t, "gifts for a hero farther away", len(given.items), 0)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 3.5, Y: 64, Z: 0.5}})
			sky.day = 14000
			b.pass(100)
			equal(t, "gifts at night", len(given.items), 0)
			if sky.day = 2500; job == "none" {
				b.Alarm(e, WaveFights, 100)
				b.pass(100)
				equal(t, "gifts in a raid", len(given.items), 0)
			}
			b.until("a gift of a "+job, 5, func() bool { return x.thanks.wait > 1 })
			what := string(b.data.Reg[itemTypes].Key(given.what.Item))
			if len(given.items) == 0 {
				equal(t, "who may give nothing", job, "fletcher") // the table says so
			} else if given.items[0].Logic.(*Item).Thrower != e.UUID || !slices.ContainsFunc(strings.Fields(words), func(w string) bool { return strings.Contains(what, w) }) {
				t.Errorf("a %s throws %s", job, what)
			}
			if x.thanks.wait < giftPause-10 || x.thanks.wait > giftPause+giftMore {
				t.Errorf("the next gift after %d ticks", x.thanks.wait)
			}
			for _, o := range given.items {
				b.exit(o, entity.Discarded)
			}
			given.items = nil
			b.exit(e, entity.Discarded)
			b.RemoveEffect(p.Entity, hero.ID, ByUnknown)
		}
	})
}
