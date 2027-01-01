package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestUniversalAnger has Bert hit beings while Anna is closer to them. With the rule those that get angry go for her, unless she is a mate, and nobody
// else strikes back.
func TestUniversalAnger(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		teams := map[entity.ID]string{}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		for _, c := range []struct {
			kind  string
			angry bool
		}{
			{"enderman", true}, {"polar_bear", true}, {"piglin", true}, {"zombified_piglin", true}, {"wolf", true}, {"iron_golem", true}, {"bee", true},
			{"llama", false}, {"panda", false}, {"dolphin", false},
		} {
			for _, pays := range []string{"who hits", "all", "all but a mate"} {
				all := pays != "who hits"
				b.rules.off["minecraft:universal_anger"] = !all
				anna, _ := b.join("Anna", 3.5, 64, 0.5)
				bert, _ := b.join("Bert", -7.5, 64, 0.5)
				for _, p := range []*Player{anna, bert} {
					p.Invulnerable = true
					p.Inventory.Set(inventorySlots[Feet], b.stack("golden_boots", 1))
				}
				e, m := b.put(c.kind, 0.5, 64, 0.5)
				m.SetBase(b.known.speed, 0)
				m.SetBase(b.known.maxHealth, 200)
				m.Health = 200
				if x, ok := m.Nature.(*Piglin); ok {
					x.Immune = true
				}
				if pays == "all but a mate" {
					teams[e.ID], teams[anna.ID] = "red", "red"
				}
				b.pass(20)
				equal(t, c.kind+" before", TargetOf(e), 0)
				b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: bert.Entity}, 1)
				var seen []entity.ID
				for range 90 {
					if b.pass(1); TargetOf(e) != 0 && (len(seen) == 0 || seen[len(seen)-1] != TargetOf(e)) {
						seen = append(seen, TargetOf(e))
					}
				}
				want := []entity.ID{bert.ID}
				if all && !c.angry {
					want = nil
				} else if pays == "all" {
					want = []entity.ID{anna.ID}
				}
				if len(seen) != len(want) || len(seen) > 0 && seen[0] != want[0] {
					t.Errorf("%s, pays: %s: it hunts %v, want %v", c.kind, pays, seen, want)
				}
				b.exit(e, entity.Discarded)
				b.Leave(anna)
				b.Leave(bert)
			}
		}
	})
}

// TestPetsSpareTheirOwnerInAnger has a wolf that is angry at everybody beside its owner.
func TestPetsSpareTheirOwnerInAnger(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.rules.off["minecraft:universal_anger"] = false
		anna, _ := b.join("Anna", 3.5, 64, 0.5)
		bert, _ := b.join("Bert", -4.5, 64, 0.5)
		bert.Invulnerable = true
		e, _, _ := b.own(anna, "wolf", 0.5, 0.5)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: bert.Entity}, 1)
		b.until("it hunts who has hit it", 90, func() bool {
			if TargetOf(e) == anna.ID {
				t.Fatal("it hunts its owner")
			}
			return TargetOf(e) == bert.ID
		})
	})
}
