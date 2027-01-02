package config

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Paper 26.4 moved bukkit.yml and spigot.yml into its own files. These tables lead from the new names to the old ones.
var (
	bukkitGlobal = map[string]string{
		"messages.kick.shutdown":   "settings.shutdown-message",
		"misc.auto-save-interval":  "ticks-per.autosave",
		"misc.connection-throttle": "settings.connection-throttle",
		"misc.deprecated-verbose":  "settings.deprecated-verbose",
		"misc.enable-end":          "settings.allow-end",
		"misc.minimum-api":         "settings.minimum-api",
		"misc.permissions-file":    "settings.permissions-file",
		"misc.query-plugins":       "settings.query-plugins",
		"misc.update-folder":       "settings.update-folder",
		overloadWarning:            overloadWarning,
		"misc.world-container":     "settings.world-container",
	}
	bukkitWorld = map[string]string{
		"chunks.auto-save-interval":                                    "ticks-per.autosave",
		"entities.spawning.spawn-limits.ambient":                       "spawn-limits.ambient",
		"entities.spawning.spawn-limits.axolotls":                      "spawn-limits.axolotls",
		"entities.spawning.spawn-limits.creature":                      "spawn-limits.animals",
		"entities.spawning.spawn-limits.monster":                       "spawn-limits.monsters",
		"entities.spawning.spawn-limits.underground_water_creature":    "spawn-limits.water-underground-creature",
		"entities.spawning.spawn-limits.water_ambient":                 "spawn-limits.water-ambient",
		"entities.spawning.spawn-limits.water_creature":                "spawn-limits.water-animals",
		"entities.spawning.ticks-per-spawn.ambient":                    "ticks-per.ambient-spawns",
		"entities.spawning.ticks-per-spawn.axolotls":                   "ticks-per.axolotl-spawns",
		"entities.spawning.ticks-per-spawn.creature":                   "ticks-per.animal-spawns",
		"entities.spawning.ticks-per-spawn.monster":                    "ticks-per.monster-spawns",
		"entities.spawning.ticks-per-spawn.underground_water_creature": "ticks-per.water-underground-creature-spawns",
		"entities.spawning.ticks-per-spawn.water_ambient":              "ticks-per.water-ambient-spawns",
		"entities.spawning.ticks-per-spawn.water_creature":             "ticks-per.water-spawns",
	}
	spigotGlobal = map[string]string{
		belowZero:                                           "world-settings.default.below-zero-generation-in-existing-chunks",
		"advancements.disable-saving":                       "advancements.disable-saving",
		"advancements.disabled":                             "advancements.disabled",
		"anticheat.moved-too-quickly-multiplier":            "settings.moved-too-quickly-multiplier",
		"anticheat.moved-wrongly-threshold":                 "settings.moved-wrongly-threshold",
		"commands.send-namespaced-commands":                 "commands.send-namespaced",
		"spam-limiter.commands.enabled":                     "commands.enable-spam-exclusions",
		"spam-limiter.commands.exclusions":                  "commands.spam-exclusions",
		"watchdog.restart-script":                           "settings.restart-script",
		"watchdog.restart-on-crash":                         "settings.restart-on-crash",
		"watchdog.timeout-seconds":                          "settings.timeout-time",
		"attributes.overrides.minecraft:attack_damage.max":  "settings.attribute.attackDamage.max",
		"attributes.overrides.minecraft:max_absorption.max": "settings.attribute.maxAbsorption.max",
		"attributes.overrides.minecraft:max_health.max":     "settings.attribute.maxHealth.max",
		"attributes.overrides.minecraft:movement_speed.max": "settings.attribute.movementSpeed.max",
		"commands.silent-command-block-console":             "commands.silent-commandblock-console",
		"commands.tab-completion":                           "commands.tab-complete",
		"logging.command-execution":                         "commands.log",
		"logging.named-living-entity-deaths":                "settings.log-named-deaths",
		"logging.villager-deaths":                           "settings.log-villager-deaths",
		"messages.kick.outdated-client":                     "messages.outdated-client",
		"messages.kick.outdated-server":                     "messages.outdated-server",
		"messages.kick.restart":                             "messages.restart",
		"messages.kick.server-full":                         "messages.server-full",
		unknownCommand:                                      "messages.unknown-command",
		"messages.kick.whitelist":                           "messages.whitelist",
		"players.disable-saving":                            "players.disable-saving",
		"players.sample-count":                              "settings.sample-count",
		"players.user-cache-size":                           "settings.user-cache-size",
		"proxies.bungee-cord.enabled":                       "settings.bungeecord",
		"stats.disable-saving":                              "stats.disable-saving",
		"stats.forced-custom-stat-values":                   "stats.forced-stats",
	}
	spigotWorlds = map[string]string{
		"chunks.simulation-distance":                                              "simulation-distance",
		"chunks.view-distance":                                                    "view-distance",
		"misc.sound-radius.end-portal":                                            "end-portal-sound-radius",
		belowZero:                                                                 "below-zero-generation-in-existing-chunks",
		"misc.sound-radius.dragon-death":                                          "dragon-death-sound-radius",
		"misc.sound-radius.wither-spawn":                                          "wither-spawn-sound-radius",
		"entities.activation-range.animals":                                       "entity-activation-range.animals",
		"entities.activation-range.flying-monsters":                               "entity-activation-range.flying-monsters",
		"entities.activation-range.misc":                                          "entity-activation-range.misc",
		"entities.activation-range.monsters":                                      "entity-activation-range.monsters",
		"entities.activation-range.raiders":                                       "entity-activation-range.raiders",
		"entities.activation-range.villagers":                                     "entity-activation-range.villagers",
		"entities.activation-range.water":                                         "entity-activation-range.water",
		"entities.activation-range.ignore-spectators":                             "entity-activation-range.ignore-spectators",
		"entities.activation-range.tick-inactive-villagers":                       "entity-activation-range.tick-inactive-villagers",
		"entities.activation-range.villagers-active-for-panic":                    "entity-activation-range.villagers-active-for-panic",
		"entities.activation-range.villagers-work-immunity-after":                 "entity-activation-range.villagers-work-immunity-after",
		"entities.activation-range.villagers-work-immunity-for":                   "entity-activation-range.villagers-work-immunity-for",
		"entities.activation-range.wake-up-inactive.animals-every":                "entity-activation-range.wake-up-inactive.animals-every",
		"entities.activation-range.wake-up-inactive.animals-for":                  "entity-activation-range.wake-up-inactive.animals-for",
		"entities.activation-range.wake-up-inactive.animals-max-per-tick":         "entity-activation-range.wake-up-inactive.animals-max-per-tick",
		"entities.activation-range.wake-up-inactive.flying-monsters-every":        "entity-activation-range.wake-up-inactive.flying-monsters-every",
		"entities.activation-range.wake-up-inactive.flying-monsters-for":          "entity-activation-range.wake-up-inactive.flying-monsters-for",
		"entities.activation-range.wake-up-inactive.flying-monsters-max-per-tick": "entity-activation-range.wake-up-inactive.flying-monsters-max-per-tick",
		"entities.activation-range.wake-up-inactive.monsters-every":               "entity-activation-range.wake-up-inactive.monsters-every",
		"entities.activation-range.wake-up-inactive.monsters-for":                 "entity-activation-range.wake-up-inactive.monsters-for",
		"entities.activation-range.wake-up-inactive.monsters-max-per-tick":        "entity-activation-range.wake-up-inactive.monsters-max-per-tick",
		"entities.activation-range.wake-up-inactive.villagers-every":              "entity-activation-range.wake-up-inactive.villagers-every",
		"entities.activation-range.wake-up-inactive.villagers-for":                "entity-activation-range.wake-up-inactive.villagers-for",
		"entities.activation-range.wake-up-inactive.villagers-max-per-tick":       "entity-activation-range.wake-up-inactive.villagers-max-per-tick",
		"entities.behavior.merge-radius.experience":                               "merge-radius.exp",
		"entities.behavior.zombie-aggressive-towards-villager":                    "zombie-aggressive-towards-villager",
		"entities.spawning.portal-zombified-piglins.enabled":                      "enable-zombie-pigmen-portal-spawns",
		"entities.spawning.spawner-mobs.nerf":                                     "nerf-spawner-mobs",
		"entities.spawning.slime-chunk-seed":                                      "seed-slime",
		"tick-rates.hanging-entity-check":                                         "hanging-tick-frequency",
		"entities.behavior.merge-radius.item":                                     "merge-radius.item",
		"entities.spawning.trident-despawn-rate":                                  "trident-despawn-rate",
		"hopper.amount":                                                           "hopper-amount",
		"tick-rates.hopper-check":                                                 "ticks-per.hopper-check",
		"tick-rates.hopper-transfer":                                              "ticks-per.hopper-transfer",
		"growth-modifiers.bamboo":                                                 "growth.bamboo-modifier",
		"growth-modifiers.beetroot":                                               "growth.beetroot-modifier",
		"growth-modifiers.cactus":                                                 "growth.cactus-modifier",
		"growth-modifiers.cane":                                                   "growth.cane-modifier",
		"growth-modifiers.carrot":                                                 "growth.carrot-modifier",
		"growth-modifiers.cave-vines":                                             "growth.cavevines-modifier",
		"growth-modifiers.cocoa":                                                  "growth.cocoa-modifier",
		"growth-modifiers.glow-berry":                                             "growth.glowberry-modifier",
		"growth-modifiers.kelp":                                                   "growth.kelp-modifier",
		"growth-modifiers.melon":                                                  "growth.melon-modifier",
		"growth-modifiers.mushroom":                                               "growth.mushroom-modifier",
		"growth-modifiers.nether-wart":                                            "growth.netherwart-modifier",
		"growth-modifiers.pitcher-plant":                                          "growth.pitcherplant-modifier",
		"growth-modifiers.potato":                                                 "growth.potato-modifier",
		"growth-modifiers.pumpkin":                                                "growth.pumpkin-modifier",
		"growth-modifiers.sapling":                                                "growth.sapling-modifier",
		"growth-modifiers.sweet-berry":                                            "growth.sweetberry-modifier",
		"growth-modifiers.torch-flower":                                           "growth.torchflower-modifier",
		"growth-modifiers.twisting-vines":                                         "growth.twistingvines-modifier",
		"growth-modifiers.vine":                                                   "growth.vine-modifier",
		"growth-modifiers.weeping-vines":                                          "growth.weepingvines-modifier",
		"growth-modifiers.wheat":                                                  "growth.wheat-modifier",
		"entities.spawning.arrow-despawn-rate":                                    "arrow-despawn-rate",
		"entities.spawning.item-despawn-rate":                                     "item-despawn-rate",
		"entities.spawning.mob-spawn-range":                                       "mob-spawn-range",
		"entities.tracking-range.animal":                                          "entity-tracking-range.animals",
		"environment.thunder-chance":                                              "thunder-chance",
		"entities.tracking-range.display":                                         "entity-tracking-range.display",
		"entities.tracking-range.misc":                                            "entity-tracking-range.misc",
		"entities.tracking-range.monster":                                         "entity-tracking-range.monsters",
		"entities.tracking-range.other":                                           "entity-tracking-range.other",
		"entities.tracking-range.player":                                          "entity-tracking-range.players",
		"fixes.max-tnt-per-tick":                                                  "max-tnt-per-tick",
		"hunger.combat-exhaustion":                                                "hunger.combat-exhaustion",
		"hunger.jump-sprint-exhaustion":                                           "hunger.jump-sprint-exhaustion",
		"hunger.jump-walk-exhaustion":                                             "hunger.jump-walk-exhaustion",
		"hunger.other-multiplier":                                                 "hunger.other-multiplier",
		"hunger.regen-exhaustion":                                                 "hunger.regen-exhaustion",
		"hunger.sprint-multiplier":                                                "hunger.sprint-multiplier",
		"hunger.swim-multiplier":                                                  "hunger.swim-multiplier",
		"structure-seeds.structure-sets.minecraft:abandoned_camp":                 "seed-abandonedcamp",
		"structure-seeds.structure-sets.minecraft:ancient_cities":                 "seed-ancientcity",
		"structure-seeds.structure-sets.minecraft:buried_treasures":               "seed-buriedtreasure",
		"structure-seeds.structure-sets.minecraft:desert_pyramids":                "seed-desert",
		"structure-seeds.structure-sets.minecraft:end_cities":                     "seed-endcity",
		"structure-seeds.structure-sets.minecraft:igloos":                         "seed-igloo",
		"structure-seeds.structure-sets.minecraft:jungle_temples":                 "seed-jungle",
		"structure-seeds.structure-sets.minecraft:mineshafts":                     "seed-mineshaft",
		"structure-seeds.structure-sets.minecraft:nether_complexes":               "seed-nether",
		"structure-seeds.structure-sets.minecraft:nether_fossils":                 "seed-fossil",
		"structure-seeds.structure-sets.minecraft:ocean_monuments":                "seed-monument",
		"structure-seeds.structure-sets.minecraft:ocean_ruins":                    "seed-ocean",
		"structure-seeds.structure-sets.minecraft:pillager_outposts":              "seed-outpost",
		"structure-seeds.structure-sets.minecraft:ruined_portals":                 "seed-portal",
		"structure-seeds.structure-sets.minecraft:shipwrecks":                     "seed-shipwreck",
		"structure-seeds.structure-sets.minecraft:strongholds":                    "seed-stronghold",
		"structure-seeds.structure-sets.minecraft:swamp_huts":                     "seed-swamp",
		"structure-seeds.structure-sets.minecraft:trail_ruins":                    "seed-trailruins",
		"structure-seeds.structure-sets.minecraft:trial_chambers":                 "seed-trialchambers",
		"structure-seeds.structure-sets.minecraft:villages":                       "seed-village",
		"structure-seeds.structure-sets.minecraft:woodland_mansions":              "seed-mansion",
	}
)

// Names that settings of Paper's own files had before those files took over spigot.yml, with the current ones.
var (
	formerGlobal = map[string]string{
		"commands.time-command-affects-all-worlds": "time.affects-all-worlds",
		"misc.strict-advancement-dimension-check":  "advancements.strict-dimension-check",
		"player-auto-save.max-per-tick":            "players.auto-save.max-per-tick",
		"player-auto-save.rate":                    "players.auto-save.rate",
	}
	formerWorld = map[string]string{
		"entities.behavior.nerf-pigmen-from-nether-portals": "entities.spawning.portal-zombified-piglins.nerf",
		"entities.behavior.spawner-nerfed-mobs-should-jump": "entities.spawning.spawner-mobs.nerfed-should-jump",
		"maps.item-frame-cursor-update-interval":            "maps.item-frame-map-update-interval",
	}
)

// former finds a setting under the name that it had before.
func former(root *yaml.Node, names map[string]string, key string) (n *yaml.Node, was string) {
	for old, now := range names {
		if now == key {
			return at(root, old), old
		}
	}
	return nil, ""
}

// structureSets are those for which spigot.yml has a seed.
var structureSets = func() (names []string) {
	for name := range spigotWorlds {
		if set, ok := strings.CutPrefix(name, structureSeeds+"."); ok {
			names = append(names, set)
		}
	}
	return names
}()

// unknownCommand is only in spigot.yml. The files of Paper 26.4 have no place for it.
const unknownCommand = "messages.unknown-command"

// overloadWarning is only in bukkit.yml, for the same reason.
const overloadWarning = "settings.warn-on-overload"

// oldMessages are former defaults. Nobody chose them, so the game's own translated messages take their place.
var oldMessages = map[string]string{
	"messages.outdated-client":  "Outdated client! Please use {0}",
	"messages.outdated-server":  "Outdated server! I'm still on {0}",
	"messages.server-full":      "The server is full!",
	unknownCommand:              `Unknown command. Type "/help" for help.`,
	"messages.whitelist":        "You are not whitelisted on this server!",
	"settings.shutdown-message": "Server closed",
}

func adaptOld(key, value string) (string, bool) {
	if key == "commands.tab-complete" { // how many letters a player must type, negative for never
		n, err := strconv.Atoi(value)
		return strconv.FormatBool(n >= 0), err == nil
	}
	usual, known := oldMessages[key]
	return value, !known || value != usual
}

// intervals skips negative times between spawns, which stand for the usual ones.
func intervals(key, value string) (string, bool) {
	return value, !strings.HasSuffix(key, "-spawns") || !strings.HasPrefix(value, "-")
}

func spigotWorld(file string, worlds *yaml.Node, name string) layer {
	return layer{file: file, root: child(worlds, name), keys: spigotWorlds, prefix: "world-settings." + name + "."}
}

// paperWorld skips the values with which older versions of the file referred to bukkit.yml.
func paperWorld(file string, root *yaml.Node) layer {
	old := versionOf(root) < worldVersion
	return layer{file: file, root: root, former: formerWorld, adapt: func(key, value string) (string, bool) {
		negative := strings.HasPrefix(value, "-")
		switch {
		case strings.HasPrefix(key, "entities.spawning.ticks-per-spawn."):
			return value, value != byGame && !negative
		case key == "chunks.auto-save-interval", strings.HasPrefix(key, "entities.spawning.spawn-limits."):
			return value, value != byGame && !(negative && old)
		}
		return value, true
	}}
}

// Generator names the plugins that generate a world, in the form "plugin" or "plugin:settings".
type Generator struct{ Generator, BiomeProvider string }

func generators(files ...*yaml.Node) map[string]Generator {
	out := map[string]Generator{}
	for _, file := range files {
		entries(file, func(world string, n *yaml.Node) {
			g := out[world]
			if v := child(n, "generator"); v != nil {
				g.Generator = v.Value
			}
			if v := child(n, "biome-provider"); v != nil {
				g.BiomeProvider = v.Value
			}
			if g != (Generator{}) {
				out[world] = g
			}
		})
	}
	return out
}
