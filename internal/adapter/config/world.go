package config

import (
	"math"
	"time"
)

// World is what paper-world-defaults.yml and the paper-world.yml of one world say together.
type World struct {
	AntiXray      AntiXray
	AntiSeedCrack bool // other slime chunks and another seed for clients than those of the game

	ViewDistance, SimulationDistance int
	AutoSaveInterval                 int // ticks, 0 for never
	UnloadDelay                      time.Duration
	RestsAlone                       bool // nothing runs while no player is there
	TicksChunks, TicksBlockEntities  bool

	MaxEntityCollisions int
	CrampedPlayers      bool    // too many beings in one place hurt players too
	CrampedClimbers     bool    // and those on a ladder
	VehiclesCollide     bool    // also where only players do
	ItemMergeRadius     float64 // blocks
	OrbMergeRadius      float64 // blocks, not more than 0 to leave that to the orbs
	ArrowDespawnTicks   int
	Arrows              Arrows
	ItemDespawnTicks    int
	OwnDespawnTicks     OwnTimes       // of some items
	Lives               map[string]int // ticks after which entities of a type vanish
	FlyingArrows        int            // ticks after which an arrow ages without being stuck
	MaxTNTPerTick       int
	Tracking            Tracking
	BlockTicks          int // scheduled ones in one tick
	FluidTicks          int

	SpawnerTicks  int // between two looks of a spawner, less than 1 for never
	TNTHeight     Int // above which lit TNT vanishes
	FallingHeight Int // above which falling blocks break
	TNTSwims      bool
	Knockback     bool // of explosions, for beings
	TreasureMaps  bool
	Frost         struct {
		Ends        bool
		Least, Most int // ticks between its steps
	}
	OverLava         int // ticks that water takes for each block above lava
	Wires            Wires
	Twins            Twins
	TeamsOfAll       bool    // not only players can be in a team
	FixedCages       bool    // eggs do not change what spawners make
	Hatch, WarmHatch Int     // ticks of the egg of a sniffer
	WholeLoot        bool    // loot is not split into usual stacks
	KeepsLoot        bool    // shulker boxes that something else than a player breaks
	WindowPause      int     // ticks between two looks for changes
	PortalHeard      float64 // blocks around a new portal to the end, 0 for the usual ones
	DragonHeard      float64 // blocks around the death of a dragon, 0 for the usual ones
	WitherHeard      float64
	RemoteRespawn    bool // crystals anywhere in the End look for others that call the dragon back
	NoStrayDragons   bool // a dragon without a podium goes
	WideSearch       bool // structures are also found outside of the world border
	FlatBedrock      bool
	TreeSnow         bool // on all layers of leaves in new chunks
	BelowZero        bool // chunks from before 1.18 get land below the height at which they ended
	LooseGuard       bool // crystals that are moved while a dragon comes back stay safe
	TeamNames        bool // names in chat look as the team of the player says
	TrackingHeights  TrackingHeights
	ToldSigns        bool // players read why the command of a sign failed
	EndCredits       bool
	EveryDragonEgg   bool // not only the first dragon leaves one
	OldTreasures     bool // maps also lead to where somebody has been
	OldWares         bool // and those that villagers sell
	Refills          Refills
	Seeds            Seeds
	Lived            int                        // ticks that players spent near any chunk, below 0 to count them
	FramedMaps       struct{ Marks, Every int } // in item frames

	Orders Orders

	Growth      map[string]int // percent, by the names of the file
	Heights     Heights
	Hopper      Hopper
	GrassSpread int // every how many random ticks, 0 for never
	DryFarmland int
	WetFarmland int
	FireTicks   int

	Spawning   Spawning
	Activation Activation
	Behavior   Behavior
	Hunger     Hunger

	ThunderChance          int // ticks of a chunk between two flashes, 0 for never
	Thunder, IceAndSnow    bool
	NetherCeilingDamage    Int // height from which the nether ceiling hurts
	PortalCreateRadius     int
	PortalSearchRadius     int
	PortalSearchScaled     bool // divide the search radius by the scale of the dimension
	VoidDamage             float64
	VoidDamageOffset       float64 // from the lowest block
	SignsInSpawnProtection bool
}

// Orders is what the commands in blocks and minecarts may do.
type Orders struct {
	Level  int
	Strict bool   // the level counts even where a permission would be enough
	Time   string // the pattern of the time before what they say, "default" for the usual one
}

// Arrows are the times after which special ones vanish, where they are not those of all arrows.
// Twins says what happens to an entity whose UUID another one has: it gets a new one unless they are Within blocks.
type Twins struct {
	Drop, Quiet bool
	Within      int
}

// Wires says how redstone wires tell others about a new power.
type Wires struct{ Quick, Inward, Vertical bool }

type Arrows struct{ Creative, OfMobs, Trident Int }

type OwnTimes struct {
	Enabled bool
	Ticks   map[string]int // by the name of the item
}

// Heights are how high plants grow in blocks.
type Heights struct{ Cactus, Cane, Bamboo, BambooLeast int }

type Hopper struct {
	Transfer, Check int // ticks
	Amount          int
	Silent          bool // without events
	Eager           bool // looks as often as Check says whether there is room again where there was none
	Blind           bool // to vehicles inside of full blocks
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

// TrackingHeights are the same distances up and down. What is not set has no limit.
type TrackingHeights struct {
	Enabled                                       bool
	Animal, Display, Misc, Monster, Other, Player Int
}

// Hunger is the exhaustion that actions cost.
type Hunger struct {
	Combat, JumpSprint, JumpWalk, Regeneration float64
	Other, Sprint, Swim                        float64 // per block
}

// Spawning is keyed by mob category, such as "monster".
type Spawning struct {
	Limits    map[string]int // mobs per player
	Ticks     map[string]int // between attempts, 0 for never
	Despawn   map[string]DespawnRange
	Cylinder  bool // the height counts on its own in Despawn
	PerPlayer bool
	Range     int  // chunks around a player
	CountAll  bool // also mobs from spawners and plugins fill the limits
	MaxLight  Int  // block light in which monsters still spawn
}

// Activation says when entities rest because no player is near.
type Activation struct {
	Herds             map[string]Herd // by the names of the file, such as "animals"
	IgnoreSpectators  bool
	WorkingVillagers  bool // also while they rest
	FrightenVillagers bool // those that rest wake up to flee
}

// Seeds are those of the owner's choice for parts of the land. Everything else depends on the seed of the world alone.
type Seeds struct {
	Structures, Features       map[string]int64 // by the names of structure sets and features
	AllStructures, AllFeatures bool             // those that have none get one by chance
}

// Refills says whether chests with loot get new one.
type Refills struct {
	Enabled       bool
	Most          int           // for one chest, below 0 for no limit
	Least, Latest time.Duration // between two of them
	NewSeed       bool
	OncePerPlayer bool
	Forgets       time.Duration // after which a player counts as a new one, 0 for never
}

// Behavior is what single kinds of entities do.
type Behavior struct {
	NerfSpawnerMobs, NerfedMobsSwim bool
	ArmorStandsTick, PlayerCrits    bool
	AttacksEndSprint                bool
	ZombiesHuntVillagers            bool
	OnlyPlayersCollide              bool
	SpidersClimbBorder              bool    // the one of the world
	ShotsKeepSpeed                  bool    // projectiles get the speed of whoever shoots them
	PearlsStay                      bool    // in the world when their player leaves, and load no land
	LeashLength                     float64 // blocks at which one breaks
	BabyZombieSpeed                 float64
	TrapHorseChance                 float64 // for each point of difficulty
	ItemsMergeFlat                  bool
	ItemsMergeWalled                bool           // never through blocks
	StrayPearls                     bool           // in unloaded chunks forget who threw them
	Banned                          []string       // NBT paths that spawn eggs and the like keep to themselves
	MostExperience                  int            // in one orb, less than 1 for no limit
	HangingCheck                    int            // ticks
	FishingLeast, FishingMost       int            // ticks until something bites
	SaveLimits                      map[string]int // entities of a type that are saved with one chunk
	Slimes                          Slimes
	DoorBreakers                    map[string][]string // the difficulties in which some mobs break doors, others do so as in the game
	ZombiesTakeAll                  bool                // every one of them picks up what lies around, and skeletons do
	SkeletonsTakeAll                bool
	EggsAreTrampled                 bool // those of turtles, by zombies
	PiglinsGuardChests              bool
	Patrols                         bool
	Infection                       float64 // percent of the villagers killed by zombies, below 0 for the usual share
	WithersImmune                   bool    // to the wither effect
	WitherSkeletonsImmune           bool
	SpidersImmune                   bool // to poison
	GolemsInAir                     bool
	WaterLow, WaterHigh             Int  // heights at which water animals appear
	CreeperClouds                   bool // of the effects that they have
	ParrotsHoldOn                   bool // to the shoulders of players who move
	CatsShutChests                  bool
	BeesWait                        bool // before they try again to leave a hive
	PatrolTimes                     PatrolTimes
	PhantomsSpareCreative           bool // they do not come to players in creative mode
	Phantoms                        PhantomTimes
	Traders                         TraderTimes
	PortalPiglins                   bool // zombified ones come out of portals by themselves
	NerfPortalPiglins               bool
}

// PatrolTimes says when patrols of pillagers come.
type PatrolTimes struct {
	Every     int     // ticks
	Odds      float64 // of each try, up to 1
	Day       int
	PerPlayer bool // each one waits for its own
	DayPlayed bool // the days are those that a player was there
}

// PhantomTimes says when phantoms come.
type PhantomTimes struct {
	Shortest, Longest int  // seconds between two tries
	Insomnia          int  // ticks without sleep, below 0 for never
	SpareRested       bool // they do not hunt those who have slept
}

// TraderTimes says when wandering traders come.
type TraderTimes struct {
	DayLength, MinuteLength     int // ticks
	ChanceMin, ChanceMax, Bonus int // percent
}

type Slimes struct {
	Everywhere                         bool
	Salt                               int // of the chunks that have them
	ChunkHigh, SurfaceLow, SurfaceHigh float64
}

type Herd struct {
	Range              int // blocks to each side of a player, not more than 0 for everywhere
	WakeEvery, WakeFor int // ticks
	MostAwakened       int // in one tick
}

// DespawnRange is a distance in blocks: from Soft on mobs may vanish, from Hard on they do. The others are for the height.
type DespawnRange struct{ Soft, Hard, SoftUp, HardUp Int }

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
		AntiSeedCrack: s.flag("anticheat.anti-seed-crack.enabled", false),

		ViewDistance:       s.distance("chunks.view-distance", server.ViewDistance, 2),
		SimulationDistance: s.distance("chunks.simulation-distance", server.SimulationDistance, 0),
		AutoSaveInterval:   s.number("chunks.auto-save-interval", 6000, 0, math.MaxInt32),
		RestsAlone:         s.flag("unsupported-settings.disable-world-ticking-when-empty", false),
		TicksChunks:        s.flag("unsupported-settings.ticking.chunks", true),
		TicksBlockEntities: s.flag("unsupported-settings.ticking.block-entities", true),
		UnloadDelay:        s.duration("chunks.delay-chunk-unloads-by", "10s"),

		MaxEntityCollisions: s.number("collisions.max-entity-collisions", 8, 0, math.MaxInt32),
		CrampedPlayers:      s.flag("collisions.allow-player-cramming-damage", false),
		CrampedClimbers:     s.flag("collisions.fix-climbing-bypassing-cramming-rule", false),
		VehiclesCollide:     s.flag("collisions.allow-vehicle-collisions", true),
		Lives:               s.times("entities.spawning.despawn-time", "llama_spit", "snowball"),
		FlyingArrows:        s.numberOff("entities.spawning.max-arrow-despawn-invulnerability", 200, -1),
		OverLava:            s.number("environment.water-over-lava-flow-speed", 5, 1, math.MaxInt32),
		Hatch:               s.optional("entities.sniffer.hatch-time", byGame, 0),
		WarmHatch:           s.optional("entities.sniffer.boosted-hatch-time", byGame, 0),
		WholeLoot:           !s.flag("fixes.split-overstacked-loot", true),
		KeepsLoot:           s.flag("lootables.retain-unlooted-shulker-box-loot-table-on-non-player-break", true),
		PortalHeard:         s.decimal("misc.sound-radius.end-portal", 0),
		DragonHeard:         s.decimal("misc.sound-radius.dragon-death", 0),
		WitherHeard:         s.decimal("misc.sound-radius.wither-spawn", 0),
		RemoteRespawn:       s.flag("misc.allow-remote-ender-dragon-respawning", false),
		NoStrayDragons:      s.flag("entities.behavior.should-remove-dragon", false),
		WideSearch:          s.flag("environment.locate-structures-outside-world-border", false),
		FlatBedrock:         s.flag("environment.generate-flat-bedrock", false),
		TreeSnow:            s.flag("environment.fix-missing-tree-snow", false),
		BelowZero:           s.flagElsewhere(belowZero, true),
		LooseGuard:          !s.flag("unsupported-settings.fix-invulnerable-end-crystal-exploit", true),
		TeamNames:           s.flag("scoreboards.use-vanilla-world-scoreboard-name-coloring", false),
		ToldSigns:           s.flag("misc.show-sign-click-command-failure-msgs-to-player", false),
		WindowPause:         s.number("tick-rates.container-update", 1, 1, math.MaxInt32),
		ItemMergeRadius:     min(s.decimal("entities.behavior.merge-radius.item", 0.5), widestSearch),
		OrbMergeRadius:      min(s.decimal("entities.behavior.merge-radius.experience", -1), widestSearch),
		Arrows: Arrows{
			Creative: s.optional("entities.spawning.creative-arrow-despawn-rate", byGame, 0),
			OfMobs:   s.optional("entities.spawning.non-player-arrow-despawn-rate", byGame, 0),
			Trident:  s.optional("entities.spawning.trident-despawn-rate", byGame, 0),
		},
		OwnDespawnTicks: OwnTimes{
			Enabled: s.flag("entities.spawning.alt-item-despawn-rate.enabled", false),
			Ticks:   s.numbers("entities.spawning.alt-item-despawn-rate.items", map[string]int{"cobblestone": 300}),
		},
		BlockTicks: s.number("environment.max-block-ticks", 65536, 1, math.MaxInt32),
		FluidTicks: s.number("environment.max-fluid-ticks", 65536, 1, math.MaxInt32),
		Growth:     map[string]int{},
		Heights: Heights{
			Cactus:      s.number("max-growth-height.cactus", 3, 1, tallest),
			Cane:        s.number("max-growth-height.reeds", 3, 1, tallest),
			Bamboo:      s.number("max-growth-height.bamboo.max", 16, 1, tallest),
			BambooLeast: s.number("max-growth-height.bamboo.min", 11, 1, tallest),
		},
		Hopper: Hopper{
			Transfer: s.number("tick-rates.hopper-transfer", 8, 1, math.MaxInt32),
			Check:    s.number("tick-rates.hopper-check", 1, 1, math.MaxInt32),
			Amount:   s.number("hopper.amount", 1, 1, 64),
			Silent:   s.flag("hopper.disable-move-event", false),
			Eager:    !s.flag("hopper.cooldown-when-full", true),
			Blind:    s.flag("hopper.ignore-occluding-blocks", false),
		},
		Orders: Orders{
			Level:  s.number("command-blocks.permissions-level", 2, 0, 4),
			Strict: s.flag("command-blocks.force-follow-perm-level", true),
			Time:   s.text("command-blocks.time-format-pattern", byGame),
		},
		SpawnerTicks:   s.number("tick-rates.mob-spawner", 1, -1, math.MaxInt32),
		TNTHeight:      s.optional("fixes.tnt-entity-height-nerf", disabled, math.MinInt32),
		FallingHeight:  s.optional("fixes.falling-block-height-nerf", disabled, math.MinInt32),
		TNTSwims:       !s.flag("fixes.prevent-tnt-from-moving-in-water", false),
		Knockback:      !s.flag("environment.disable-explosion-knockback", false),
		TreasureMaps:   s.flag("environment.treasure-maps.enabled", true),
		EndCredits:     !s.flag("misc.disable-end-credits", false),
		EveryDragonEgg: s.flag("entities.behavior.ender-dragons-death-always-places-dragon-egg", false),
		OldTreasures:   s.choice("environment.treasure-maps.find-already-discovered.loot-tables", 0, byGame, "true", "false") == 1,
		OldWares:       s.flag("environment.treasure-maps.find-already-discovered.villager-trade", false),
		Refills: Refills{
			Enabled:       s.flag("lootables.auto-replenish", false),
			Most:          s.number("lootables.max-refills", -1, -1, math.MaxInt32),
			Least:         s.duration("lootables.refresh-min", "12h"),
			Latest:        s.duration("lootables.refresh-max", "2d"),
			NewSeed:       s.flag("lootables.reset-seed-on-fill", true),
			OncePerPlayer: s.flag("lootables.restrict-player-reloot", true),
			Forgets:       s.duration("lootables.restrict-player-reloot-time", disabled),
		},
		Lived: s.number("chunks.fixed-chunk-inhabited-time", -1, -1, math.MaxInt32),
		Seeds: Seeds{
			Structures: s.seeds(structureSeeds, structureSets...), AllStructures: s.flag("structure-seeds.generate-random-seeds-for-all", false),
			Features: s.seeds(featureSeeds), AllFeatures: s.flag("feature-seeds.generate-random-seeds-for-all", false),
		},
		GrassSpread:       s.number("tick-rates.grass-spread", 1, 0, math.MaxInt32),
		DryFarmland:       s.number("tick-rates.dry-farmland", 1, -1, math.MaxInt32),
		WetFarmland:       s.number("tick-rates.wet-farmland", 1, -1, math.MaxInt32),
		FireTicks:         s.number("environment.fire-tick-delay", 30, 1, math.MaxInt32),
		ArrowDespawnTicks: s.number("entities.spawning.arrow-despawn-rate", 1200, 0, math.MaxInt32),
		ItemDespawnTicks:  s.number("entities.spawning.item-despawn-rate", 6000, 0, math.MaxInt32),
		MaxTNTPerTick:     s.number("fixes.max-tnt-per-tick", 100, -1, math.MaxInt32),
		Tracking: Tracking{
			Animal:  s.number("entities.tracking-range.animal", 96, 0, math.MaxInt32),
			Display: s.number("entities.tracking-range.display", 128, 0, math.MaxInt32),
			Misc:    s.number("entities.tracking-range.misc", 96, 0, math.MaxInt32),
			Monster: s.number("entities.tracking-range.monster", 96, 0, math.MaxInt32),
			Other:   s.number("entities.tracking-range.other", 64, 0, math.MaxInt32),
			Player:  s.number("entities.tracking-range.player", 128, 0, math.MaxInt32),
		},
		TrackingHeights: TrackingHeights{
			Enabled: s.flag("entities.tracking-range-y.enabled", false),
			Animal:  s.optional("entities.tracking-range-y.animal", byGame, 0),
			Display: s.optional("entities.tracking-range-y.display", byGame, 0),
			Misc:    s.optional("entities.tracking-range-y.misc", byGame, 0),
			Monster: s.optional("entities.tracking-range-y.monster", byGame, 0),
			Other:   s.optional("entities.tracking-range-y.other", byGame, 0),
			Player:  s.optional("entities.tracking-range-y.player", byGame, 0),
		},

		Spawning:   s.spawning(),
		Activation: s.activation(),
		Behavior:   s.behavior(),
		Hunger: Hunger{
			Combat:       s.decimal("hunger.combat-exhaustion", 0.1),
			JumpSprint:   s.decimal("hunger.jump-sprint-exhaustion", 0.2),
			JumpWalk:     s.decimal("hunger.jump-walk-exhaustion", 0.05),
			Other:        s.decimal("hunger.other-multiplier", 0),
			Regeneration: s.decimal("hunger.regen-exhaustion", 6),
			Sprint:       s.decimal("hunger.sprint-multiplier", 0.1),
			Swim:         s.decimal("hunger.swim-multiplier", 0.01),
		},

		ThunderChance:          s.number("environment.thunder-chance", 100000, 0, math.MaxInt32),
		Thunder:                !s.flag("environment.disable-thunder", false),
		IceAndSnow:             !s.flag("environment.disable-ice-and-snow", false),
		NetherCeilingDamage:    s.optional("environment.nether-ceiling-void-damage-height", disabled, math.MinInt32),
		PortalCreateRadius:     s.number("environment.portal-create-radius", 16, 0, widestSearch),
		PortalSearchRadius:     s.number("environment.portal-search-radius", 128, 0, math.MaxInt32),
		PortalSearchScaled:     s.flag("environment.portal-search-vanilla-dimension-scaling", true),
		VoidDamage:             max(0, s.decimalOff("environment.void-damage-amount", 4, 0)),
		VoidDamageOffset:       s.decimal("environment.void-damage-min-build-height-offset", -64),
		SignsInSpawnProtection: s.flag("spawn.allow-using-signs-inside-spawn-protection", false),
	}
	order := s.choice("misc.alternate-current-update-order", 0, "HORIZONTAL_FIRST_OUTWARD", "HORIZONTAL_FIRST_INWARD", "VERTICAL_FIRST_OUTWARD", "VERTICAL_FIRST_INWARD")
	w.Wires = Wires{Quick: s.choice("misc.redstone-implementation", 0, "VANILLA", "EIGENCRAFT", "ALTERNATE_CURRENT") > 0, Inward: order%2 == 1, Vertical: order > 1}
	switch s.choice("entities.spawning.duplicate-uuid.mode", 0, "SAFE_REGEN", "DELETE", "NOTHING", "WARN") {
	case 1, 2:
		w.Twins = Twins{Drop: true, Quiet: true}
	case 3:
		w.Twins = Twins{Drop: true}
	}
	w.Twins.Within = s.number("entities.spawning.duplicate-uuid.safe-regen-delete-range", 32, 0, math.MaxInt32)
	w.TeamsOfAll = s.flag("scoreboards.allow-non-player-entities-on-scoreboards", true)
	w.FixedCages = s.flag("entities.spawning.disable-mob-spawner-spawn-egg-transformation", false)
	w.Frost.Ends = s.flag("environment.frosted-ice.enabled", true)
	w.Frost.Least = s.number("environment.frosted-ice.delay.min", 20, 1, longestWait)
	w.Frost.Most = s.number("environment.frosted-ice.delay.max", 40, 1, longestWait)
	w.FramedMaps.Marks = s.number("maps.item-frame-cursor-limit", 128, 0, math.MaxInt32)
	w.FramedMaps.Every = s.number("maps.item-frame-map-update-interval", 10, 1, math.MaxInt32)
	for _, plant := range plants {
		w.Growth[plant] = s.number("growth-modifiers."+plant, 100, 0, math.MaxInt32)
	}
	return w
}

const (
	belowZero = "misc.below-zero-generation-in-existing-chunks"

	usualSlimes  = 987234911
	tallest      = 4064 // that a world can be
	longestWait  = 1 << 30
	ticksASecond = 20
	widestSearch = 128 // blocks to each side, more would hold up the server
)

var plants = []string{
	"bamboo", "beetroot", "cactus", "cane", "carrot", "cave-vines", "cocoa", "glow-berry", "kelp", "melon", "mushroom", "nether-wart",
	"pitcher-plant", "potato", "pumpkin", "sapling", "sweet-berry", "torch-flower", "twisting-vines", "vine", "weeping-vines", "wheat",
}

// distance reads a number of chunks that is normally left to server.properties.
func (s *settings) distance(key string, server, low int) int {
	if d := s.optional(key, byGame, low); d.Set {
		return min(d.Value, maxDistance)
	}
	return server
}

func (s *settings) behavior() Behavior {
	const acts, spawns = "entities.behavior.", "entities.spawning."
	return Behavior{
		NerfSpawnerMobs:      s.flag(spawns+"spawner-mobs.nerf", false),
		NerfedMobsSwim:       s.flag(spawns+"spawner-mobs.nerfed-should-jump", false),
		PortalPiglins:        s.flag(spawns+"portal-zombified-piglins.enabled", true),
		NerfPortalPiglins:    s.flag(spawns+"portal-zombified-piglins.nerf", false),
		ArmorStandsTick:      s.flag("entities.armor-stands.tick", true),
		PlayerCrits:          !s.flag(acts+"disable-player-crits", false),
		AttacksEndSprint:     !s.flag("misc.disable-sprint-interruption-on-attack", false),
		ZombiesHuntVillagers: s.flag(acts+"zombie-aggressive-towards-villager", true),
		OnlyPlayersCollide:   s.flag("collisions.only-players-collide", false),
		SpidersClimbBorder:   s.flag(acts+"allow-spider-world-border-climbing", true),
		ShotsKeepSpeed:       !s.flag("misc.disable-relative-projectile-velocity", false),
		PearlsStay:           s.flag("misc.legacy-ender-pearl-behavior", false),
		LeashLength:          s.decimalOr("misc.max-leash-distance", byGame, 12),
		BabyZombieSpeed:      s.decimal(acts+"baby-zombie-movement-modifier", 0.5),
		TrapHorseChance:      s.decimalOr(spawns+"skeleton-horse-thunder-spawn-chance", byGame, 0.01),
		ItemsMergeWalled:     s.flag("fixes.fix-items-merging-through-walls", false),
		StrayPearls:          s.flag("fixes.disable-unloaded-chunk-enderpearl-exploit", false),
		Banned:               s.list(spawns+"filtered-entity-tag-nbt-paths", "Pos", "Motion", "sleeping_pos"),
		ItemsMergeFlat:       s.flag(acts+"only-merge-items-horizontally", false),
		MostExperience:       s.number(acts+"experience-merge-max-value", -1, math.MinInt32, math.MaxInt32),
		HangingCheck:         s.number("tick-rates.hanging-entity-check", 100, 1, math.MaxInt32),
		FishingLeast:         s.number("fishing-time-range.minimum", 100, 0, longestWait),
		FishingMost:          s.number("fishing-time-range.maximum", 600, 0, longestWait),
		SaveLimits:           s.numbers("chunks.entity-per-chunk-save-limit", map[string]int{}),
		Slimes: Slimes{
			Everywhere:  s.flag(spawns+"all-chunks-are-slime-chunks", false),
			Salt:        int(s.decimalOr(spawns+"slime-chunk-seed", byGame, usualSlimes)),
			ChunkHigh:   s.decimal(spawns+"slime-spawn-height.slime-chunk.maximum", 40),
			SurfaceLow:  s.decimal(spawns+"slime-spawn-height.surface-biome.minimum", 50),
			SurfaceHigh: s.decimal(spawns+"slime-spawn-height.surface-biome.maximum", 70),
		},
		DoorBreakers: map[string][]string{
			"husk":             s.words(acts+"door-breaking-difficulty.husk", difficulties, "HARD"),
			"vindicator":       s.words(acts+"door-breaking-difficulty.vindicator", difficulties, "NORMAL", "HARD"),
			"zombie":           s.words(acts+"door-breaking-difficulty.zombie", difficulties, "HARD"),
			"zombie_villager":  s.words(acts+"door-breaking-difficulty.zombie_villager", difficulties, "HARD"),
			"zombified_piglin": s.words(acts+"door-breaking-difficulty.zombified_piglin", difficulties, "HARD"),
		},
		ZombiesTakeAll:        s.flag(acts+"mobs-can-always-pick-up-loot.zombies", false),
		SkeletonsTakeAll:      s.flag(acts+"mobs-can-always-pick-up-loot.skeletons", false),
		EggsAreTrampled:       s.flag(acts+"zombies-target-turtle-eggs", true),
		PiglinsGuardChests:    s.flag(acts+"piglins-guard-chests", true),
		Patrols:               !s.flag(acts+"pillager-patrols.disable", false),
		PhantomsSpareCreative: s.flag(acts+"phantoms-do-not-spawn-on-creative-players", true),
		Infection:             s.decimalOr(acts+"zombie-villager-infection-chance", byGame, -1),
		WithersImmune:         s.flag("entities.mob-effects.immune-to-wither-effect.wither", true),
		WitherSkeletonsImmune: s.flag("entities.mob-effects.immune-to-wither-effect.wither-skeleton", true),
		SpidersImmune:         s.flag("entities.mob-effects.spiders-immune-to-poison-effect", true),
		GolemsInAir:           s.flag(spawns+"iron-golems-can-spawn-in-air", false),
		WaterLow:              s.optional(spawns+"wateranimal-spawn-height.minimum", byGame, math.MinInt32),
		WaterHigh:             s.optional(spawns+"wateranimal-spawn-height.maximum", byGame, math.MinInt32),
		CreeperClouds:         !s.flag(acts+"disable-creeper-lingering-effect", false),
		ParrotsHoldOn:         s.flag(acts+"parrots-are-unaffected-by-player-movement", false),
		CatsShutChests:        !s.flag(acts+"disable-chest-cat-detection", false),
		BeesWait:              s.flag(acts+"cooldown-failed-beehive-releases", true),
		PatrolTimes: PatrolTimes{
			Every:     s.number(acts+"pillager-patrols.spawn-delay.ticks", 12000, 0, longestWait),
			Odds:      s.decimal(acts+"pillager-patrols.spawn-chance", 0.2),
			Day:       s.number(acts+"pillager-patrols.start.day", 5, 0, math.MaxInt32),
			PerPlayer: s.flag(acts+"pillager-patrols.spawn-delay.per-player", false),
			DayPlayed: s.flag(acts+"pillager-patrols.start.per-player", false),
		},
		Phantoms: PhantomTimes{
			Shortest:    s.number(acts+"phantoms-spawn-attempt-min-seconds", 60, 0, longestWait/ticksASecond),
			Longest:     s.number(acts+"phantoms-spawn-attempt-max-seconds", 119, 0, longestWait/ticksASecond),
			Insomnia:    s.number(acts+"player-insomnia-start-ticks", 72000, math.MinInt32, math.MaxInt32),
			SpareRested: s.flag(acts+"phantoms-only-attack-insomniacs", true),
		},
		Traders: TraderTimes{
			DayLength:    s.number(spawns+"wandering-trader.spawn-day-length", 24000, 1, longestWait),
			MinuteLength: s.number(spawns+"wandering-trader.spawn-minute-length", 1200, 1, longestWait),
			ChanceMin:    s.number(spawns+"wandering-trader.spawn-chance-min", 25, 0, 100),
			ChanceMax:    s.number(spawns+"wandering-trader.spawn-chance-max", 75, 0, 100),
			Bonus:        s.number(spawns+"wandering-trader.spawn-chance-failure-increment", 25, 0, 100),
		},
	}
}

var difficulties = []string{"PEACEFUL", "EASY", "NORMAL", "HARD"}

func (s *settings) activation() Activation {
	const prefix = "entities.activation-range."
	after := s.number(prefix+"villagers-work-immunity-after", 100, math.MinInt32, math.MaxInt32)
	during := s.number(prefix+"villagers-work-immunity-for", 20, math.MinInt32, math.MaxInt32)
	a := Activation{
		Herds:             map[string]Herd{},
		IgnoreSpectators:  s.flag(prefix+"ignore-spectators", false),
		WorkingVillagers:  s.flag(prefix+"tick-inactive-villagers", true) || after > 0 && during > 0,
		FrightenVillagers: s.flag(prefix+"villagers-active-for-panic", true),
	}
	for _, h := range []struct {
		name         string
		reach        int
		every, awake int // 0 when nothing wakes them up in between
		most         int
	}{
		{"animals", 32, 1200, 100, 4}, {"flying-monsters", 32, 200, 100, 8}, {"misc", 16, 0, 0, 0}, {"monsters", 32, 400, 100, 8},
		{"raiders", 64, 0, 0, 0}, {"villagers", 32, 600, 100, 4}, {"water", 16, 0, 0, 0},
	} {
		x := Herd{Range: s.number(prefix+h.name, h.reach, math.MinInt32, math.MaxInt32)}
		if h.every > 0 {
			wake := prefix + "wake-up-inactive." + h.name
			x.WakeEvery = s.number(wake+"-every", h.every, 0, math.MaxInt32)
			x.WakeFor = s.number(wake+"-for", h.awake, 0, math.MaxInt32)
			x.MostAwakened = s.number(wake+"-max-per-tick", h.most, 0, math.MaxInt32)
		}
		a.Herds[h.name] = x
	}
	return a
}

func (s *settings) spawning() Spawning {
	const prefix = "entities.spawning."
	sp := Spawning{
		Limits: map[string]int{}, Ticks: map[string]int{}, Despawn: map[string]DespawnRange{},
		Cylinder:  s.choice(prefix+"despawn-range-shape", 0, "ELLIPSOID", "CYLINDER") == 1,
		PerPlayer: s.flag(prefix+"per-player-mob-spawns", true),
		Range:     s.number(prefix+"mob-spawn-range", 8, 0, math.MaxInt32),
		CountAll:  s.flag(prefix+"count-all-mobs-for-spawning", false),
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
		r := DespawnRange{}
		r.Soft, r.SoftUp = s.reach(prefix + "despawn-ranges." + category + ".soft")
		r.Hard, r.HardUp = s.reach(prefix + "despawn-ranges." + category + ".hard")
		sp.Despawn[category] = r
	}
	return sp
}
