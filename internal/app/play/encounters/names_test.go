package encounters

import (
	"maps"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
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
			"entity.ender_dragon.growl", "event.mob_effect.bad_omen", "event.mob_effect.raid_omen", "event.mob_effect.trial_omen", "block.bell.resonate",
		},
		damageTypes: {
			"generic", "generic_kill", "out_of_world", "player_attack", "mob_attack", "magic", "wither_skull", "explosion", "player_explosion", "arrow",
		},
		itemTypes:                 {"crossbow", "iron_axe"},
		enchant.Registry:          {"quick_charge", "sharpness"},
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
		if _, tagged := b.data.Tags[damageTypes]["minecraft:cannot_hurt_perching_ender_dragon"]; tagged != k.dives || tagged && !k.wholeNeck {
			b.t.Errorf("a dragon dives: %t, its neck takes all damage: %t", k.dives, k.wholeNeck)
		}
		if name := b.data.Version.Name; k.shares != (name == "1.21.11") || k.stays != k.shares || k.drifts != k.shares || k.holdsOn != (name == "26.1.2") {
			b.t.Errorf("one crystal is enough for two sides: %t, the dead stay: %t, those that hover are pushed: %t, the respawn goes on without some crystals: %t", k.shares, k.stays, k.drifts, k.holdsOn)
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
			d.Reg, d.LevelEvents = maps.Clone(d.Reg), maps.Clone(d.LevelEvents)
			effects := *d.Reg[effectTypes]
			effects.ByKey = maps.Clone(effects.ByKey)
			delete(effects.ByKey, "minecraft:raid_omen")
			d.Reg[effectTypes] = &effects
			delete(d.LevelEvents, "SOUND_DRAGON_DEATH")
			_, err := New(Env{Data: &d})
			if err == nil {
				t.Fatal("everything is there")
			}
			for _, name := range []string{version, "raid_omen", "SOUND_DRAGON_DEATH"} {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("no word of %s in %q", name, err)
				}
			}
		})
	}
}

// TestNoTags starts with a datapack that has taken away all tags that only the fights need.
func TestNoTags(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			d := loadPack(t, version)
			tags := maps.Clone(d.Tags)
			for in, names := range map[key.Key][]key.Key{
				blockTypes:  {"minecraft:wither_summon_base_blocks", "minecraft:wither_immune", "minecraft:dragon_immune", "minecraft:dragon_transparent", "minecraft:beds"},
				entityTypes: {"minecraft:wither_friends"},
				damageTypes: {"minecraft:always_hurts_ender_dragons", "minecraft:wither_immune_to", "minecraft:bypasses_invulnerability", "minecraft:is_explosion"},
			} {
				tags[in] = maps.Clone(tags[in])
				for _, name := range names {
					delete(tags[in], name)
				}
			}
			for _, home := range []key.Key{overworld, theEnd} {
				newLab(t, d.With(&registry.Fresh{Tags: tags, File: d.Files, List: d.Dir}), home).run(func(b *lab) {
					if len(b.warnings) != 1 || !strings.Contains(b.warnings[0], "wither_immune_to") {
						t.Errorf("warnings: %q", b.warnings)
					}
					b.warnings = nil
					p := b.join("Anna", at(6.5, 64, 6.5))
					p.Abilities.Invulnerable = true
					b.village(0, 64, 0)
					b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
					b.summon("wither", at(30.5, 70, 0.5), "")
					b.pass(400)
					if home == theEnd && len(b.all("ender_dragon")) != 1 {
						t.Error("there is no dragon")
					}
				})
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
				tries("without the tag", map[string]int{"stone": 0, "soul_sand": 0})
				if len(b.warnings) != 1 || !strings.Contains(b.warnings[0], "wither_summon_base_blocks") {
					b.t.Errorf("warnings: %q", b.warnings)
				}
				b.warnings = nil
			})
		})
	}
}
