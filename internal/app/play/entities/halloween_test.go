package entities

import (
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestPumpkinsAtHalloween(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		day := time.Date(2026, time.October, 31, 12, 0, 0, 0, time.Local)
		b.env.Today = func() time.Time { return day }
		b.rules.difficulty = easy // without armor
		heads := func(kind string, n int) map[key.Key]int {
			count := map[key.Key]int{}
			for range n {
				e := b.newMob(b.Types.ID(key.MC(kind)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				b.finish(e, b.level, Naturally)
				m := e.Logic.(*Mob)
				if m.Gear[Head].Count <= 0 {
					continue
				}
				count[b.data.Reg[itemTypes].Key(m.Gear[Head].Item)]++
				chances, _ := e.Extra.Compound("drop_chances")
				if odds, set := chances.Float64("head"); !set || odds != 0 {
					t.Errorf("a %s may drop its pumpkin", kind)
				}
			}
			return count
		}
		const births = 3000
		for _, kind := range []string{"zombie", "skeleton"} {
			got := heads(kind, births)
			farmShare(t, "pumpkins of a "+kind, got["minecraft:carved_pumpkin"], births, 0.225)
			farmShare(t, "lanterns of a "+kind, got["minecraft:jack_o_lantern"], births, 0.025)
		}
		for _, kind := range []string{"husk", "drowned", "zombie_villager", "zombified_piglin", "stray", "wither_skeleton"} {
			if got := heads(kind, 200); got["minecraft:carved_pumpkin"] == 0 {
				t.Errorf("no %s has a pumpkin", kind)
			}
		}
		equal(t, "pumpkins of creepers", len(heads("creeper", 200)), 0)
		for range 100 {
			e := b.newMob(b.Types.ID("minecraft:zombie"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			m, helmet := e.Logic.(*Mob), b.stack("iron_helmet", 1)
			m.Gear[Head] = helmet
			b.finish(e, b.level, Naturally)
			equal(t, "keeps its helmet", m.Gear[Head], helmet)
		}
		day = day.AddDate(0, 0, 1)
		equal(t, "pumpkins in November", len(heads("zombie", 200)), 0)
	})
}
