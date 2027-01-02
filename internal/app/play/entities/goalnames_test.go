package entities

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestGoalNames compares the names of goals with those that Paper 1.21.11 and 26.4.1 have for a kind of beings.
func TestGoalNames(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for kind, want := range map[string]string{
			"zombie":           "zombie_attack water_avoiding_random_stroll look_at_player nearest_attackable",
			"zombified_piglin": "zombie_attack",
			"drowned":          "drowned_attack drowned_trident_attack random_stroll",
			"frostbite":        "ranged_zombie_ranged_attack zombie_ranged_zombie_melee_attack random_stroll",
			"skeleton":         "skeleton_melee ranged_bow_attack restrict_sun flee_sun",
			"spider":           "spider_attack spider leap_at",
			"cat":              "cat_avoid_entity cat_tempt non_tame_random tamable_animal_panic",
			"ocelot":           "ocelot_avoid_entity ocelot_tempt nearest_attackable",
			"wolf":             "wolf_avoid_entity non_tame_random nearest_attackable tamable_animal_panic owner_hurt owner_hurt_by melee_attack",
			"fox":              "fox_float fox_panic fox_melee_attack fox_breed fox_follow_parent fox_look_at_player fox_stroll_through_village",
			"panda":            "panda_attack panda_avoid panda_hurt_by panda_look_at_player panda_panic",
			"rabbit":           "rabbit_panic rabbit_avoid_entity",
			"turtle":           "turtle_breed turtle_random_stroll",
			"llama":            "llama_hurt_by llama_attack_wolf panic",
			"trader_llama":     "llama_attack_wolf nearest_attackable panic",
			"dolphin":          "random_swimming follow_player_ridden_entity",
			"cod":              "fish_swim panic",
			"pufferfish":       "fish_swim pufferfish_puff",
			"vindicator":       "vindicator_break_door raider_open_door vindicator_johnny_attack raider_obtain_raid_leader_banner",
			"witch":            "raider_nearest_attackable_witch",
			"evoker":           "evoker_casting_spell evoker_summon_spell evoker_attack_spell evoker_wololo_spell",
			"illusioner":       "spellcaster_casting_spell illusioner_mirror_spell illusioner_blindness_spell",
			"shulker":          "shulker_nearest_attack shulker_defense_attack",
			"strider":          "panic random_stroll",
			"happy_ghast":      "happy_ghast_float",
			"iron_golem":       "move_towards iron_golem_defend_village nearest_attackable hurt_by",
			"pillager":         "random_stroll ranged_crossbow_attack",
			"polar_bear":       "polar_bear_hurt_by polar_bear_attack_players polar_bear_melee_attack nearest_attackable random_stroll",
			"pig":              "tempt",
			"ghast":            "random_float_around ghast_look ghast_shoot_fireball",
			"slime":            "cube_mob_float cube_mob_attack cube_mob_random_direction cube_mob_keep_on_jumping",
			"magma_cube":       "cube_mob_attack",
			"sulfur_cube":      "cube_mob_float sulfur_cube_tempt sulfur_cube_search_for_items",
			"phantom":          "phantom_attack_strategy phantom_sweep_attack phantom_circle_around_anchor",
			"squid":            "squid_random_movement squid_flee",
		} {
			if b.Types.ID(key.MC(kind)) == registry.None {
				continue
			}
			if b.data.Version.Data <= oldSlimes {
				want = strings.ReplaceAll(want, "cube_mob_", "slime_")
			}
			if b.data.Version.Data <= oldBoats {
				want = strings.ReplaceAll(want, "follow_player_ridden_entity", "follow_boat")
			}
			e, _ := b.put(kind, 0.5, 64, 0.5)
			var have []string
			for _, w := range b.Wishes(e) {
				have = append(have, w.Name)
			}
			for _, name := range strings.Fields(want) {
				if !slices.Contains(have, name) {
					t.Errorf("a %s has no %s, only %v", kind, name, have)
				} else if b.Take(e, name, false, true) == 0 {
					t.Errorf("nobody can take %s from a %s", name, kind)
				}
			}
			for _, w := range b.Wishes(e) {
				if w.Taken != slices.Contains(strings.Fields(want), w.Name) {
					t.Errorf("a %s: %+v", kind, w)
				}
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWolvesHaveTwoReasons: each of the two goals about the owner of a wolf works without the other one.
func TestWolvesHaveTwoReasons(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-32, 63, -32, 32, 63, 32, "stone")
	p, _ := b.join("Anna", 2, 64, 2)
	for _, c := range []struct {
		taken          string
		hurts, strikes bool
	}{{"", true, true}, {"owner_hurt", true, false}, {"owner_hurt_by", false, true}} {
		for _, strikes := range []bool{false, true} {
			e, m := b.put("wolf", 0.5, 64, 0.5)
			m.Nature.(*Wolf).Owner = p.UUID
			if c.taken != "" {
				b.Take(e, c.taken, true, true)
			}
			b.pass(2)
			cow, _ := b.put("cow", 3.5, 64, 3.5)
			p.attacker, p.struck = 0, 0
			want := c.hurts
			if strikes {
				p.struck, p.struckAt, want = cow.ID, p.Age, c.strikes
			} else {
				p.attacker, p.blamedAt = cow.ID, p.Age
			}
			b.pass(2)
			equal(t, fmt.Sprintf("without %q, owner strikes %v: hunts", c.taken, strikes), m.mind.target == cow.ID, want)
			b.exit(e, entity.Discarded)
			b.exit(cow, entity.Discarded)
			b.pass(1)
		}
	}
}

func TestGoalsKeepTheirCommonName(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, _ := b.put("zombie", 0.5, 64, 0.5)
	equal(t, "goals", b.Take(e, "melee_attack", false, true), 1)
	i := slices.IndexFunc(b.Wishes(e), func(w Wish) bool { return w.Name == "zombie_attack" })
	equal(t, "taken", b.Wishes(e)[i].Taken, true)
	equal(t, "goals that nobody knows", b.Take(e, "cat_tempt", false, true), 0)
}

// TestHabitsCanBeTaken: what some beings do by themselves ends with the goal that plugins know for it.
func TestHabitsCanBeTaken(t *testing.T) {
	type scene struct {
		kind, goal string
		does       func(b *lab, e *entity.Entity, m *Mob, p *Player) bool // within a tick
		low        bool                                                   // in the water
	}
	goes := func(_ *lab, e *entity.Entity, _ *Mob, _ *Player) bool { return flatSquare(e.Body.Vel) > 1e-4 }
	for _, c := range []scene{
		{kind: "ghast", goal: "random_float_around", does: goes},
		{kind: "ghast", goal: "ghast_shoot_fireball", does: func(b *lab, _ *entity.Entity, _ *Mob, _ *Player) bool { return len(b.of("fireball")) > 0 }},
		{kind: "ghast", goal: "ghast_look", does: func(_ *lab, e *entity.Entity, _ *Mob, _ *Player) bool { return e.Body.Rot.Yaw != 0 }},
		{kind: "slime", goal: "cube_mob_keep_on_jumping", does: func(_ *lab, e *entity.Entity, _ *Mob, _ *Player) bool { return e.Body.Vel.Y > 0 }},
		{kind: "slime", goal: "cube_mob_random_direction", does: func(_ *lab, _ *entity.Entity, m *Mob, _ *Player) bool { return m.Nature.(*Slime).turning > 0 }},
		{kind: "phantom", goal: "phantom_attack_strategy", does: func(_ *lab, _ *entity.Entity, m *Mob, _ *Player) bool { return m.Nature.(*Phantom).swoops }},
		{kind: "phantom", goal: "phantom_sweep_attack", does: func(_ *lab, _ *entity.Entity, m *Mob, _ *Player) bool { return m.Nature.(*Phantom).dives }},
		{kind: "phantom", goal: "phantom_circle_around_anchor", does: func(_ *lab, _ *entity.Entity, m *Mob, _ *Player) bool { return m.Nature.(*Phantom).circles }},
		{kind: "squid", goal: "squid_random_movement", low: true, does: func(_ *lab, _ *entity.Entity, m *Mob, _ *Player) bool { return m.Nature.(*Squid).way != geom.Vec3{} }},
		{kind: "pufferfish", goal: "pufferfish_puff", low: true, does: func(_ *lab, _ *entity.Entity, m *Mob, _ *Player) bool { return m.Nature.(*Pufferfish).Puff > 0 }},
		{kind: "wolf", goal: "owner_hurt", does: func(b *lab, e *entity.Entity, m *Mob, p *Player) bool {
			if x := m.Nature.(*Wolf); !x.owned() {
				x.Owner = p.UUID
				b.pass(1)
				cow, _ := b.put("cow", 3.5, 64, 3.5)
				p.struck, p.struckAt = cow.ID, p.Age
			}
			return m.mind.target != 0
		}},
	} {
		t.Run(c.kind+" "+c.goal, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{darkness: night})
			b.env.Blasts = &testBlasts{}
			b.place(-32, 63, -32, 32, 63, 32, "stone")
			y := 64.0
			if c.low {
				b.place(-32, 64, -32, 32, 73, 32, "water")
				y = 67
			}
			p, _ := b.join("Anna", 2, y, 2)
			switch c.kind {
			case "slime":
				b.SetMode(p, Creative) // or it has somewhere to go
			case "ghast":
				b.setPlace(p.Entity, geom.Vec3{X: 12.5, Y: y, Z: 0.5}, geom.Rot{})
				y += 2
			case "phantom":
				y += 28
			}
			for _, taken := range []bool{false, true} {
				e, m := b.put(c.kind, 0.5, y, 0.5)
				if taken {
					equal(t, "goals taken", b.Take(e, c.goal, false, true), 1)
				}
				does := false
				for n := 0; n < 300 && !does; n++ {
					b.SetHealth(p.Entity, 20)
					b.pass(1)
					does = c.does(b, e, m, p)
				}
				equal(t, "taken: does it", does, !taken)
				for _, o := range b.all() {
					if !isPlayer(o) {
						b.exit(o, entity.Discarded)
					}
				}
			}
		})
	}
}

// TestHabitsMakeWayForGoalsOfPlugins: whatever a plugin wants with a limb comes before what a being does with it by itself.
func TestHabitsMakeWayForGoalsOfPlugins(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.place(-32, 63, -32, 32, 63, 32, "stone")
	b.join("Anna", 12.5, 64, 0.5)
	e, m := b.put("ghast", 0.5, 70, 0.5)
	m.Stays = true
	equal(t, "ranks of its habits", b.Ranks(e), [parts]int8{Unruled, Unruled, Unruled, Unruled})
	b.Rule(e, [parts]int8{Unruled - 1, Unruled, Unruled, Unruled})
	at := e.Body.Pos
	b.pass(200)
	equal(t, "place while a plugin moves it", e.Body.Pos, at)
	b.Rule(e, [parts]int8{Unruled, Unruled, Unruled, Unruled})
	b.until("it drifts again", 400, func() bool { return e.Body.Pos != at })
}
