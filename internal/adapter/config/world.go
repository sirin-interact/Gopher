package config

import "math"

// World is what paper-world-defaults.yml and the paper-world.yml of one world say together.
type World struct {
	AntiXray AntiXray

	ViewDistance, SimulationDistance int
	AutoSaveInterval                 int // ticks, 0 for never

	MaxEntityCollisions int
	ItemMergeRadius     float64 // blocks
	ArrowDespawnTicks   int
	ItemDespawnTicks    int
	MaxTNTPerTick       int
	Tracking            Tracking

	Spawning Spawning
	Hunger   Hunger

	IceAndSnow, Thunder    bool
	NetherCeilingDamage    Int // height from which the nether ceiling hurts
	PortalCreateRadius     int
	PortalSearchRadius     int
	PortalSearchScaled     bool // divide the search radius by the scale of the dimension
	VoidDamage             float64
	VoidDamageOffset       float64 // from the lowest block
	SignsInSpawnProtection bool
}

type AntiXray struct {
	Enabled      bool
	Mode         int // 1 hides ores, 2 and 3 mix in false ones
	Hidden       []string
	Replacements []string
	NearLava     bool // hide blocks next to lava too
	MaxHeight    int
	UpdateRadius int
	Permission   bool // players with paper.antixray.bypass see everything
}

// Tracking is the distance in blocks from which a player sees entities.
type Tracking struct{ Animal, Display, Misc, Monster, Other, Player int }

// Hunger is the exhaustion that actions cost.
type Hunger struct {
	Combat, JumpSprint, JumpWalk, Regeneration float64
	Other, Sprint, Swim                        float64 // per block
}

// Spawning is keyed by mob category, such as "monster".
type Spawning struct {
	Limits    map[string]int // mobs per player, negative for no spawning
	Ticks     map[string]int // between attempts
	Despawn   map[string]DespawnRange
	PerPlayer bool
	Range     int // chunks around a player
	MaxLight  Int // block light in which monsters still spawn
}

// DespawnRange is a distance in blocks: from Soft on mobs may vanish, from Hard on they do.
type DespawnRange struct{ Soft, Hard Int }

func (s *settings) world(server Properties) World {
	w := World{
		AntiXray: AntiXray{
			Enabled: s.flag("anticheat.anti-xray.enabled", false),
			Mode:    s.number("anticheat.anti-xray.engine-mode", 1, 1, 3),
			Hidden: s.list("anticheat.anti-xray.hidden-blocks",
				"copper_ore", "deepslate_copper_ore", "raw_copper_block", "gold_ore", "deepslate_gold_ore", "iron_ore", "deepslate_iron_ore",
				"raw_iron_block", "coal_ore", "deepslate_coal_ore", "lapis_ore", "deepslate_lapis_ore", "mossy_cobblestone", "obsidian",
				"chest", "diamond_ore", "deepslate_diamond_ore", "redstone_ore", "deepslate_redstone_ore", "clay", "emerald_ore",
				"deepslate_emerald_ore", "ender_chest"),
			Replacements: s.list("anticheat.anti-xray.replacement-blocks", "stone", "oak_planks", "deepslate"),
			NearLava:     s.flag("anticheat.anti-xray.lava-obscures", false),
			MaxHeight:    s.number("anticheat.anti-xray.max-block-height", 64, math.MinInt32, math.MaxInt32),
			UpdateRadius: s.number("anticheat.anti-xray.update-radius", 2, 0, 2),
			Permission:   s.flag("anticheat.anti-xray.use-permission", false),
		},

		ViewDistance:       s.distance("chunks.view-distance", server.ViewDistance, 2),
		SimulationDistance: s.distance("chunks.simulation-distance", server.SimulationDistance, 0),
		AutoSaveInterval:   s.number("chunks.auto-save-interval", 6000, 0, math.MaxInt32),

		MaxEntityCollisions: s.number("collisions.max-entity-collisions", 8, 0, math.MaxInt32),
		ItemMergeRadius:     s.decimal("entities.behavior.merge-radius.item", 0.5),
		ArrowDespawnTicks:   s.number("entities.spawning.arrow-despawn-rate", 1200, 0, math.MaxInt32),
		ItemDespawnTicks:    s.number("entities.spawning.item-despawn-rate", 6000, 0, math.MaxInt32),
		MaxTNTPerTick:       s.number("fixes.max-tnt-per-tick", 100, -1, math.MaxInt32),
		Tracking: Tracking{
			Animal:  s.number("entities.tracking-range.animal", 96, 0, math.MaxInt32),
			Display: s.number("entities.tracking-range.display", 128, 0, math.MaxInt32),
			Misc:    s.number("entities.tracking-range.misc", 96, 0, math.MaxInt32),
			Monster: s.number("entities.tracking-range.monster", 96, 0, math.MaxInt32),
			Other:   s.number("entities.tracking-range.other", 64, 0, math.MaxInt32),
			Player:  s.number("entities.tracking-range.player", 128, 0, math.MaxInt32),
		},

		Spawning: s.spawning(),
		Hunger: Hunger{
			Combat:       s.decimal("hunger.combat-exhaustion", 0.1),
			JumpSprint:   s.decimal("hunger.jump-sprint-exhaustion", 0.2),
			JumpWalk:     s.decimal("hunger.jump-walk-exhaustion", 0.05),
			Other:        s.decimal("hunger.other-multiplier", 0),
			Regeneration: s.decimal("hunger.regen-exhaustion", 6),
			Sprint:       s.decimal("hunger.sprint-multiplier", 0.1),
			Swim:         s.decimal("hunger.swim-multiplier", 0.01),
		},

		IceAndSnow:             !s.flag("environment.disable-ice-and-snow", false),
		Thunder:                !s.flag("environment.disable-thunder", false),
		NetherCeilingDamage:    s.optional("environment.nether-ceiling-void-damage-height", disabled, math.MinInt32),
		PortalCreateRadius:     s.number("environment.portal-create-radius", 16, 0, math.MaxInt32),
		PortalSearchRadius:     s.number("environment.portal-search-radius", 128, 0, math.MaxInt32),
		PortalSearchScaled:     s.flag("environment.portal-search-vanilla-dimension-scaling", true),
		VoidDamage:             s.decimal("environment.void-damage-amount", 4),
		VoidDamageOffset:       s.decimal("environment.void-damage-min-build-height-offset", -64),
		SignsInSpawnProtection: s.flag("spawn.allow-using-signs-inside-spawn-protection", false),
	}
	return w
}

// distance reads a number of chunks that is normally left to server.properties.
func (s *settings) distance(key string, server, low int) int {
	if d := s.optional(key, byGame, low); d.Set {
		return min(d.Value, maxDistance)
	}
	return server
}

func (s *settings) spawning() Spawning {
	const prefix = "entities.spawning."
	sp := Spawning{
		Limits: map[string]int{}, Ticks: map[string]int{}, Despawn: map[string]DespawnRange{},
		PerPlayer: s.flag(prefix+"per-player-mob-spawns", true),
		Range:     s.number(prefix+"mob-spawn-range", 8, 0, math.MaxInt32),
		MaxLight:  s.optional(prefix+"monster-spawn-max-light-level", byGame, 0),
	}
	for _, c := range []struct {
		name         string
		limit, ticks int
	}{
		{"ambient", 15, 1}, {"axolotls", 5, 1}, {"creature", 10, 400}, {"monster", 70, 1},
		{"underground_water_creature", 5, 1}, {"water_ambient", 20, 1}, {"water_creature", 5, 1},
	} {
		sp.Limits[c.name] = s.number(prefix+"spawn-limits."+c.name, c.limit, 0, math.MaxInt32)
		sp.Ticks[c.name] = s.number(prefix+"ticks-per-spawn."+c.name, c.ticks, 0, math.MaxInt32)
	}
	for _, category := range []string{"ambient", "axolotls", "creature", "misc", "monster", "underground_water_creature", "water_ambient", "water_creature"} {
		sp.Despawn[category] = DespawnRange{
			Soft: s.optional(prefix+"despawn-ranges."+category+".soft", byGame, 0),
			Hard: s.optional(prefix+"despawn-ranges."+category+".hard", byGame, 0),
		}
	}
	return sp
}
