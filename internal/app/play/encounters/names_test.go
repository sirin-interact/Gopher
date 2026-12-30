package encounters

import (
	"maps"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestNamesOfEveryVersion looks for everything that is only asked for while the server runs. New finds the rest.
func TestNamesOfEveryVersion(t *testing.T) {
	names := map[key.Key][]string{
		// The server answers 0 for a rule that it does not know.
		"minecraft:game_rule":   {"raids", "mob_griefing", "mob_drops", "mob_explosion_drop_decay", "global_sound_events"},
		"minecraft:custom_stat": {"raid_trigger", "raid_win"},
		"minecraft:sound_event": {
			"event.raid.horn", "entity.wither.ambient", "entity.wither.hurt", "entity.wither.death", "entity.ender_dragon.hurt",
			"entity.ender_dragon.growl", "event.mob_effect.bad_omen", "event.mob_effect.raid_omen", "event.mob_effect.trial_omen",
		},
		damageTypes: {
			"generic", "generic_kill", "out_of_world", "player_attack", "mob_attack", "magic", "wither_skull", "explosion", "player_explosion", "arrow",
		},
		itemTypes:                 {"crossbow", "iron_axe"},
		"minecraft:particle_type": {"dragon_breath"},
		effectTypes:               {"instant_damage"},
		entityTypes:               {"area_effect_cloud"},
	}
	eachVersion(t, func(b *lab) {
		for in, list := range names {
			for _, name := range list {
				if b.data.ID(in, key.MC(name)) == registry.None {
					b.t.Errorf("no %s in %s", name, in)
				}
			}
		}
		k := &b.s.known
		for name, x := range map[string]set{
			"arrows": k.arrows, "witherFriends": k.witherFriends, "witherBase": k.witherBase, "witherProof": k.witherProof,
			"dragonProof": k.dragonProof, "dragonPasses": k.dragonPasses, "homes": k.homes, "hurtsDragon": k.hurtsDragon, "sparesWither": k.sparesWither,
			"unstoppable": k.unstoppable, "blasts": k.blasts,
		} {
			n := 0
			for _, has := range x {
				if has {
					n++
				}
			}
			if n == 0 {
				b.t.Errorf("nothing in %s", name)
			}
		}
		if _, tagged := b.data.Tags[damageTypes]["minecraft:cannot_hurt_perching_ender_dragon"]; tagged != k.dives || tagged && !k.wholeHead {
			b.t.Errorf("a dragon dives: %t, its head takes all damage: %t", k.dives, k.wholeHead)
		}
		if !k.homes.has(b.data.ID(blockTypes, "minecraft:cyan_bed")) || !k.homes.has(b.data.ID(blockTypes, "minecraft:bell")) || k.homes.has(b.data.ID(blockTypes, "minecraft:stone")) {
			b.t.Error("the wrong blocks make a village")
		}
	})
}

func TestMissingNames(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			d := *loadPack(t, version)
			d.Reg, d.Tags, d.LevelEvents = maps.Clone(d.Reg), maps.Clone(d.Tags), maps.Clone(d.LevelEvents)
			effects := *d.Reg[effectTypes]
			effects.ByKey = maps.Clone(effects.ByKey)
			delete(effects.ByKey, "minecraft:raid_omen")
			d.Reg[effectTypes] = &effects
			d.Tags[damageTypes] = maps.Clone(d.Tags[damageTypes])
			delete(d.Tags[damageTypes], "minecraft:wither_immune_to")
			delete(d.LevelEvents, "SOUND_DRAGON_DEATH")
			_, err := New(Env{Data: &d})
			if err == nil {
				t.Fatal("everything is there")
			}
			for _, name := range []string{version, "raid_omen", "wither_immune_to", "SOUND_DRAGON_DEATH"} {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("no word of %s in %q", name, err)
				}
			}
		})
	}
}

func TestOtherTags(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			d := loadPack(t, version)
			fresh := func(names ...key.Key) *registry.Fresh { // with other blocks for the body of a wither
				tags, own := maps.Clone(d.Tags), maps.Clone(d.Tags[blockTypes])
				delete(own, "minecraft:wither_summon_base_blocks")
				for _, name := range names {
					own["minecraft:wither_summon_base_blocks"] = append(own["minecraft:wither_summon_base_blocks"], d.ID(blockTypes, name))
				}
				tags[blockTypes] = own
				return &registry.Fresh{Tags: tags, File: d.Files, List: d.Dir}
			}
			newLab(t, d.With(fresh("minecraft:stone")), overworld).run(func(b *lab) {
				last := pos(0, 90, 0)
				tries := func(when string, want map[string]int) {
					for base, n := range want {
						f := framesAt(last)[0]
						b.buildFrame(&f, base)
						b.land.placed = append(b.land.placed, last)
						if b.pass(1); len(b.all("wither")) != n {
							b.t.Errorf("%s: %d withers of %s", when, len(b.all("wither")), base)
						}
						for _, e := range b.all("wither") {
							b.ents.Erase(e, entities.Erased)
						}
					}
				}
				tries("at first", map[string]int{"stone": 1, "soul_sand": 0})
				b.data.Renew(fresh("minecraft:soul_sand"))
				b.s.Renew()
				tries("with other tags", map[string]int{"stone": 0, "soul_sand": 1})
				b.data.Renew(fresh())
				b.s.Renew()
				tries("without the tag", map[string]int{"stone": 0, "soul_sand": 1})
				if len(b.warnings) != 1 {
					b.t.Errorf("warnings: %q", b.warnings)
				}
				b.warnings = nil
			})
		})
	}
}
