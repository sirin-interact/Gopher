package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestMatesAreNoPrey has beings beside somebody whom they hunt, unless both are in the same team. Whoever joins it later is hunted all the same.
func TestMatesAreNoPrey(t *testing.T) {
	inEveryPack(t, testSky{day: 18000, darkness: night}, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		teams := map[entity.ID]string{}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		for _, c := range []struct {
			kind, prey string
			struck     bool // the prey hits it
			always     bool // it hunts its mates, too
		}{
			{"zombie", "villager", false, false}, {"zombie", "player", false, false}, {"drowned", "villager", false, false}, {"skeleton", "iron_golem", false, false},
			{"spider", "iron_golem", false, false}, {"iron_golem", "zombie", false, false}, {"wolf", "skeleton", false, false}, {"enderman", "endermite", false, false},
			{"zoglin", "pig", false, false}, {"hoglin", "player", false, false}, {"pillager", "villager", false, false}, {"witch", "player", false, false},
			{"blaze", "player", false, false}, {"fox", "chicken", false, false}, {"ocelot", "chicken", false, false},
			{"piglin_brute", "wither_skeleton", false, true}, {"piglin", "wither_skeleton", false, true}, {"piglin_brute", "player", false, false},
			{"wolf", "player", true, false}, {"bee", "player", true, false}, {"polar_bear", "player", true, false}, {"zombified_piglin", "player", true, false},
			{"enderman", "player", true, false}, {"iron_golem", "player", true, false}, {"piglin", "player", true, false}, {"llama", "cow", true, false},
			{"hoglin", "cow", true, false}, {"panda", "player", true, false}, {"dolphin", "player", true, false},
		} {
			for _, side := range []string{"", "red"} {
				e, m := b.put(c.kind, 0.5, 64, 0.5)
				m.SetBase(b.known.speed, 0)
				m.SetBase(b.known.maxHealth, 200)
				m.Health, m.Gear[Head], m.Growth = 200, b.stack("iron_helmet", 1), 0
				switch x := m.Nature.(type) {
				case *Piglin:
					x.Immune = true
				case *Brute:
					x.Immune = true
				case *Hoglin:
					x.Immune = true
				}
				var o *entity.Entity
				if c.prey == "player" {
					p, _ := b.join("Anna", 4.5, 64, 0.5)
					if p.Invulnerable = true; c.struck {
						p.Inventory.Set(inventorySlots[Feet], b.stack("golden_boots", 1))
					}
					o = p.Entity
				} else {
					var l *Mob
					o, l = b.put(c.prey, 4.5, 64, 0.5)
					l.Still, l.Health = true, 10
				}
				teams[e.ID], teams[o.ID] = side, side
				seen := false
				if b.pass(2); c.struck {
					b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: o}, 1)
				}
				for i := 0; i < 400 && !seen; i++ {
					b.SetHealth(o, 10)
					b.pass(1)
					seen = TargetOf(e) == o.ID
				}
				equal(t, c.kind+" hunts a "+c.prey+" in team "+side, seen, side == "" || c.always)
				if seen && c.kind != "llama" { // which forgets everybody after it has spat
					teams[e.ID], teams[o.ID] = "red", "red"
					for range 50 {
						b.SetHealth(o, 10)
						b.pass(1)
					}
					equal(t, c.kind+" goes on hunting a "+c.prey+" who has joined its team", TargetOf(e), o.ID)
				}
				b.exit(e, entity.Discarded)
				if p, ok := o.Logic.(*Player); ok {
					b.Leave(p)
				} else {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

// TestShulkersGuardTheirTeam has shulkers beside others, whom they shoot at only when they are in a team themselves.
func TestShulkersGuardTheirTeam(t *testing.T) {
	inEveryPack(t, testSky{day: 18000, darkness: night}, func(t *testing.T, b *lab) {
		teams := map[entity.ID]string{}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		b.join("Anna", 40.5, 64, 0.5)
		for _, c := range []struct {
			own, kind, other string
			want             bool
		}{
			{"", "zombie", "", false}, {"", "zombie", "blue", false}, {"red", "zombie", "", true}, {"red", "zombie", "blue", true}, {"red", "zombie", "red", false},
			{"red", "creeper", "blue", true}, {"red", "slime", "", true}, {"red", "shulker", "blue", true}, {"red", "phantom", "blue", true}, {"red", "hoglin", "blue", true},
			{"red", "cow", "blue", false}, {"red", "wolf", "blue", false}, {"red", "iron_golem", "blue", false}, {"red", "ghast", "blue", false},
		} {
			e, _ := b.put("shulker", 0.5, 64, 0.5)
			o, l := b.put(c.kind, 5.5, 64, 0.5)
			l.Still = true
			teams[e.ID], teams[o.ID] = c.own, c.other
			seen := false
			for i := 0; i < 200 && !seen; i++ {
				b.pass(1)
				seen = TargetOf(e) == o.ID
			}
			equal(t, "a shulker of team "+c.own+" shoots at a "+c.kind+" of "+c.other, seen, c.want)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// TestMatesAreNotCalled has beings hit by a cow while others of their kind are around, who help unless they are in the team of the cow.
func TestMatesAreNotCalled(t *testing.T) {
	inEveryPack(t, testSky{day: 18000, darkness: night}, func(t *testing.T, b *lab) {
		teams := map[entity.ID]string{}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		p.Abilities.Invulnerable = true // or they would be after her
		for _, kind := range []string{"zombie", "wolf", "blaze", "zombified_piglin", "dolphin", "piglin", "pillager", "silverfish", "endermite", "hoglin"} {
			for _, side := range []string{"", "red"} {
				var all []*entity.Entity
				for i, k := range []string{kind, kind, "cow"} {
					e, m := b.put(k, 0.5+2*float64(i), 64, 0.5)
					m.SetBase(b.known.speed, 0)
					m.SetBase(b.known.maxHealth, 200)
					m.Health, m.Still = 200, k == "cow"
					switch x := m.Nature.(type) {
					case *Piglin:
						x.Immune = true
					case *Hoglin:
						x.Immune = true
					}
					all = append(all, e)
				}
				struck, friend, cow := all[0], all[1], all[2]
				teams[friend.ID], teams[cow.ID] = side, side
				b.pass(30)
				helps := false
				for i := 0; i < 5 && !helps; i++ {
					b.Hurt(struck, Source{Type: b.Damage(mobAttack).Type, By: cow}, 1)
					for range 20 {
						b.pass(1)
						helps = helps || TargetOf(friend) == cow.ID
					}
				}
				equal(t, "a "+kind+" of team "+side+" helps against a cow of the same", helps, side == "" || kind == "hoglin")
				for _, e := range all {
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}
