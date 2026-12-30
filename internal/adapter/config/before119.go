package config

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// Up to Minecraft 1.18 Paper had all of its settings in paper.yml. These tables lead from the new names to the old ones.
var (
	oldGlobal = map[string]string{
		"collisions.enable-player-collisions":              "settings.enable-player-collisions",
		"console.has-all-permissions":                      "settings.console-has-all-permissions",
		"item-validation.book-size.page-max":               "settings.book-size.page-max",
		"item-validation.book-size.total-multiplier":       "settings.book-size.total-multiplier",
		"messages.kick.authentication-servers-down":        "messages.kick.authentication-servers-down",
		"messages.kick.connection-throttle":                "messages.kick.connection-throttle",
		"messages.kick.flying-player":                      "messages.kick.flying-player",
		"messages.no-permission":                           "messages.no-permission",
		"misc.load-permissions-yml-before-plugins":         "settings.load-permissions-yml-before-plugins",
		"misc.max-joins-per-tick":                          "settings.max-joins-per-tick",
		"packet-limiter.all-packets.interval":              "settings.packet-limiter.limits.all.interval",
		"packet-limiter.all-packets.max-packet-rate":       "settings.packet-limiter.limits.all.max-packet-rate",
		"packet-limiter.kick-message":                      "settings.packet-limiter.kick-message",
		"proxies.bungee-cord.online-mode":                  "settings.bungee-online-mode",
		"proxies.proxy-protocol":                           "settings.proxy-protocol",
		"proxies.velocity.enabled":                         "settings.velocity-support.enabled",
		"proxies.velocity.online-mode":                     "settings.velocity-support.online-mode",
		"proxies.velocity.secret":                          "settings.velocity-support.secret",
		"unsupported-settings.perform-username-validation": "settings.unsupported-settings.perform-username-validation",

		"unsupported-settings.allow-permanent-block-break-exploits": "settings.unsupported-settings.allow-permanent-block-break-exploits",
		"unsupported-settings.allow-piston-duplication":             "settings.unsupported-settings.allow-piston-duplication",
	}
	oldWorlds = func() map[string]string {
		names := map[string]string{
			"chunks.auto-save-interval":                                     "auto-save-interval",
			"chunks.entity-per-chunk-save-limit":                            "entity-per-chunk-save-limit",
			"chunks.fixed-chunk-inhabited-time":                             "fixed-chunk-inhabited-time",
			"collisions.max-entity-collisions":                              "max-entity-collisions",
			"collisions.only-players-collide":                               "only-players-collide",
			"entities.armor-stands.tick":                                    "armor-stands-tick",
			"entities.behavior.baby-zombie-movement-modifier":               "baby-zombie-movement-modifier",
			"entities.behavior.disable-player-crits":                        "game-mechanics.disable-player-crits",
			"entities.behavior.cooldown-failed-beehive-releases":            "cooldown-failed-beehive-releases",
			"entities.behavior.disable-chest-cat-detection":                 "game-mechanics.disable-chest-cat-detection",
			"entities.behavior.disable-creeper-lingering-effect":            "disable-creeper-lingering-effect",
			"entities.behavior.parrots-are-unaffected-by-player-movement":   "parrots-are-unaffected-by-player-movement",
			"entities.behavior.zombie-villager-infection-chance":            "zombie-villager-infection-chance",
			"entities.mob-effects.immune-to-wither-effect.wither":           "mob-effects.immune-to-wither-effect.wither",
			"entities.mob-effects.immune-to-wither-effect.wither-skeleton":  "mob-effects.immune-to-wither-effect.wither-skeleton",
			"entities.mob-effects.spiders-immune-to-poison-effect":          "mob-effects.spiders-immune-to-poison-effect",
			"entities.spawning.iron-golems-can-spawn-in-air":                "iron-golems-can-spawn-in-air",
			"entities.spawning.wateranimal-spawn-height.maximum":            "wateranimal-spawn-height.maximum",
			"entities.spawning.wateranimal-spawn-height.minimum":            "wateranimal-spawn-height.minimum",
			"entities.behavior.phantoms-do-not-spawn-on-creative-players":   "phantoms-do-not-attack-creative-players",
			"entities.behavior.phantoms-only-attack-insomniacs":             "phantoms-only-attack-insomniacs",
			"entities.behavior.pillager-patrols.disable":                    "game-mechanics.pillager-patrols.disable",
			"entities.behavior.pillager-patrols.spawn-chance":               "game-mechanics.pillager-patrols.spawn-chance",
			"entities.behavior.pillager-patrols.spawn-delay.per-player":     "game-mechanics.pillager-patrols.spawn-delay.per-player",
			"entities.behavior.pillager-patrols.spawn-delay.ticks":          "game-mechanics.pillager-patrols.spawn-delay.ticks",
			"entities.behavior.pillager-patrols.start.day":                  "game-mechanics.pillager-patrols.start.day",
			"entities.behavior.pillager-patrols.start.per-player":           "game-mechanics.pillager-patrols.start.per-player",
			"entities.behavior.experience-merge-max-value":                  "experience-merge-max-value",
			"entities.spawning.all-chunks-are-slime-chunks":                 "all-chunks-are-slime-chunks",
			"entities.spawning.alt-item-despawn-rate.enabled":               "alt-item-despawn-rate.enabled",
			"entities.spawning.alt-item-despawn-rate.items":                 "alt-item-despawn-rate.items",
			"entities.spawning.count-all-mobs-for-spawning":                 "count-all-mobs-for-spawning",
			"entities.spawning.creative-arrow-despawn-rate":                 "creative-arrow-despawn-rate",
			"entities.spawning.non-player-arrow-despawn-rate":               "non-player-arrow-despawn-rate",
			"entities.spawning.per-player-mob-spawns":                       "per-player-mob-spawns",
			"entities.spawning.slime-spawn-height.slime-chunk.maximum":      "slime-spawn-height.slime-chunk.maximum",
			"entities.spawning.slime-spawn-height.surface-biome.maximum":    "slime-spawn-height.swamp-biome.maximum",
			"entities.spawning.slime-spawn-height.surface-biome.minimum":    "slime-spawn-height.swamp-biome.minimum",
			"entities.spawning.spawner-mobs.nerfed-should-jump":             "spawner-nerfed-mobs-should-jump",
			"environment.disable-explosion-knockback":                       "disable-explosion-knockback",
			"environment.disable-ice-and-snow":                              "disable-ice-and-snow",
			"environment.disable-thunder":                                   "disable-thunder",
			"environment.nether-ceiling-void-damage-height":                 "nether-ceiling-void-damage-height",
			"environment.portal-create-radius":                              "portal-create-radius",
			"environment.portal-search-radius":                              "portal-search-radius",
			"environment.portal-search-vanilla-dimension-scaling":           "portal-search-vanilla-dimension-scaling",
			"environment.treasure-maps.enabled":                             "enable-treasure-maps",
			"environment.treasure-maps.find-already-discovered.loot-tables": "treasure-maps-return-already-discovered",
			"fishing-time-range.maximum":                                    "fishing-time-range.MaximumTicks",
			"fishing-time-range.minimum":                                    "fishing-time-range.MinimumTicks",
			"fixes.falling-block-height-nerf":                               "falling-block-height-nerf",
			"fixes.prevent-tnt-from-moving-in-water":                        "prevent-tnt-from-moving-in-water",
			"fixes.tnt-entity-height-nerf":                                  "tnt-entity-height-nerf",
			"chunks.delay-chunk-unloads-by":                                 "delay-chunk-unloads-by",
			"hopper.cooldown-when-full":                                     "hopper.cooldown-when-full",
			"hopper.disable-move-event":                                     "hopper.disable-move-event",
			"hopper.ignore-occluding-blocks":                                "hopper.ignore-occluding-blocks",
			"maps.item-frame-cursor-limit":                                  "map-item-frame-cursor-limit",
			"misc.disable-relative-projectile-velocity":                     "game-mechanics.disable-relative-projectile-velocity",
			"misc.disable-sprint-interruption-on-attack":                    "game-mechanics.disable-sprint-interruption-on-attack",
			"misc.max-leash-distance":                                       "max-leash-distance",
			"spawn.allow-using-signs-inside-spawn-protection":               "allow-using-signs-inside-spawn-protection",
			"tick-rates.grass-spread":                                       "grass-spread-tick-rate",
			"tick-rates.mob-spawner":                                        "mob-spawner-tick-rate",
		}
		for group, settings := range map[string][]string{
			"max-growth-height": {"cactus", "reeds", "bamboo.max", "bamboo.min"},
			"lootables":         {"auto-replenish", "max-refills", "refresh-min", "refresh-max", "reset-seed-on-fill", "restrict-player-reloot"},
		} {
			for _, name := range settings {
				names[group+"."+name] = group + "." + name
			}
		}
		for _, name := range []string{
			"enabled", "engine-mode", "hidden-blocks", "replacement-blocks", "lava-obscures", "max-block-height", "update-radius", "use-permission",
		} {
			names["anticheat.anti-xray."+name] = "anti-xray." + name
		}
		for _, name := range []string{"spawn-minute-length", "spawn-day-length", "spawn-chance-failure-increment", "spawn-chance-min", "spawn-chance-max"} {
			names["entities.spawning.wandering-trader."+name] = "wandering-trader." + name
		}
		for _, kind := range []string{"ambient", "axolotls", "creature", "misc", "monster", "underground_water_creature", "water_ambient", "water_creature"} {
			names["entities.spawning.spawn-limits."+kind] = "spawn-limits." + kind
			names["entities.spawning.despawn-ranges."+kind+".soft"] = "despawn-ranges." + kind + ".soft"
			names["entities.spawning.despawn-ranges."+kind+".hard"] = "despawn-ranges." + kind + ".hard"
		}
		return names
	}()
)

// oldPaperMessages are former defaults, which nobody chose.
var oldPaperMessages = map[string]string{
	"messages.kick.flying-player": "Flying is not enabled on this server",
	"messages.no-permission": "&cI'm sorry, but you do not have permission to perform this command. " +
		"Please contact the server administrators if you believe that this is in error.",
	"settings.packet-limiter.kick-message": "&cSent too many packets",
}

// adaptPaper skips what stood for the usual value.
func adaptPaper(key, value string) (string, bool) {
	switch key {
	case "falling-block-height-nerf", "nether-ceiling-void-damage-height", "tnt-entity-height-nerf":
		if value == "0" || value == "false" {
			return disabled, true
		}
	case "creative-arrow-despawn-rate", "non-player-arrow-despawn-rate":
		return value, !strings.HasPrefix(value, "-")
	case "auto-save-interval":
		return value, value != byGame && !strings.HasPrefix(value, "-")
	case "messages.no-permission":
		return tagged(value), value != oldPaperMessages[key]
	}
	if strings.HasPrefix(key, "spawn-limits.") {
		return value, !strings.HasPrefix(value, "-")
	}
	usual, known := oldPaperMessages[key]
	return value, !known || value != usual
}

// beforePaper119 returns the content of paper.yml while the files that have replaced it do not exist.
func (c *Config) beforePaper119(global, worlds *yaml.Node) (*yaml.Node, error) {
	if global != nil || worlds != nil {
		return nil, nil
	}
	paper, err := c.yaml(c.opt.PaperFile)
	if paper != nil {
		c.warnf("%s is from Minecraft 1.18 or older. Its settings count as far as Gopher has them. "+
			"Paper itself reads only %s and %s since 1.19, so write them there", c.opt.PaperFile, c.paperFile("paper-global.yml"), c.paperFile("paper-world-defaults.yml"))
	}
	return paper, err
}

func (c *Config) oldWorld(name string) layer {
	return layer{file: c.opt.PaperFile, root: child(c.oldPerWorld, name), keys: oldWorlds, adapt: adaptPaper, prefix: "world-settings." + name + "."}
}

// tagged turns the colour codes of a message into the tags that newer files have.
func tagged(message string) string {
	var b strings.Builder
	for i := 0; i < len(message); i++ {
		c := message[i]
		if c == '<' {
			b.WriteByte('\\')
		}
		if c != '&' || i+1 == len(message) {
			b.WriteByte(c)
			continue
		}
		code := message[i+1] | 0x20
		switch colour := strings.IndexByte("0123456789abcdef", code); {
		case colour >= 0:
			b.WriteString("<reset><" + colours[colour] + ">")
		case code == 'r':
			b.WriteString("<reset>")
		case decorationKeys[code] != "":
			b.WriteString("<" + decorationKeys[code] + ">")
		default:
			b.WriteByte(c)
			continue
		}
		i++
	}
	return strings.TrimPrefix(b.String(), "<reset>")
}
