package encounters

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	entityTypes key.Key = "minecraft:entity_type"
	damageTypes key.Key = "minecraft:damage_type"
	effectTypes key.Key = "minecraft:mob_effect"
	blockTypes  key.Key = "minecraft:block"
	itemTypes   key.Key = "minecraft:item"
)

// known holds what the loaded version calls the things that this package deals with.
type known struct {
	// Entity types.
	wither, skull, dragon, fireball, crystal     registry.ID
	pillager, vindicator, evoker, witch, ravager registry.ID
	villager, ghast                              registry.ID
	iceBall                                      registry.ID // or registry.None
	arrows                                       set         // also tridents and wind charges
	witherFriends                                set

	badOmen, raidOmen, hero registry.ID // effects
	glowing                 registry.ID // effect
	star, crossbow, ironAxe registry.ID // items
	roseItem                registry.ID
	quickCharge, sharpness  registry.ID // enchantments
	followRange, maxHealth  registry.ID // attributes
	flyingSpeed, walkSpeed  registry.ID

	followed                 [3]entity.Slot // by the heads of a wither
	charge, dangerous, phase entity.Slot
	beam, silent, weightless entity.Slot

	// Blocks.
	skullBlock, wallSkull, scaffolding    registry.ID
	bell, rose                            registry.ID
	bedrock, endStone, endPortal, gateway registry.State
	obsidian, bars, egg                   registry.State
	torches                               [6]registry.State // on a wall, by the way they face
	witherBase, witherProof               set
	dragonProof, dragonPasses             set
	homes                                 set // can be claimed by villagers

	// Damage types.
	hurtsDragon, sparesWither, unstoppable, blasts set
	sparesPerched                                  set // empty in versions without it

	wholeNeck bool // the neck of a dragon takes all damage, like its head
	dives     bool // a dragon gets down as fast as it flies, and its own fireballs leave it unhurt
	shares    bool // one crystal can stand on two sides of the podium
	stays     bool // a dragon that has been dead for too long never goes
	drifts    bool // hits push a dragon that hovers, too
	holdsOn   bool // the respawn goes on until the last of the crystals is gone
	loud      bool // a silent wither is heard when it breaks blocks
	measures  bool // withers give up a way, too, when they do not come far

	witherBreaks, witherSpawns, witherShoots registry.LevelEvent
	dragonShoots, dragonDies, dragonBreaks   registry.LevelEvent
	dragonAppears, fireballSplashes          registry.LevelEvent
	gatewayAppears, blockBreaks              registry.LevelEvent
}

// set is a set of ids of one registry.
type set []bool

func (x set) has(id registry.ID) bool { return id >= 0 && int(id) < len(x) && x[id] }

// jobBlocks are the places where villagers work.
var jobBlocks = [...]key.Key{
	"minecraft:barrel", "minecraft:blast_furnace", "minecraft:brewing_stand", "minecraft:cartography_table", "minecraft:cauldron", "minecraft:water_cauldron",
	"minecraft:lava_cauldron", "minecraft:powder_snow_cauldron", "minecraft:composter", "minecraft:fletching_table", "minecraft:grindstone", "minecraft:lectern",
	"minecraft:loom", "minecraft:smithing_table", "minecraft:smoker", "minecraft:stonecutter",
}

// findKnown fails when the version lacks something. A tag that a datapack took away is only missing, and nothing has it then.
func findKnown(d *registry.Data) (k known, missing []string, err error) {
	types, err := entity.NewTypes(d)
	if err != nil {
		return known{}, nil, err
	}
	f := &finder{d: d, types: types}
	k = known{
		wither: f.kind("wither"), skull: f.kind("wither_skull"), dragon: f.kind("ender_dragon"), fireball: f.kind("dragon_fireball"), crystal: f.kind("end_crystal"),
		pillager: f.kind("pillager"), vindicator: f.kind("vindicator"), evoker: f.kind("evoker"), witch: f.kind("witch"), ravager: f.kind("ravager"),
		villager: f.kind("villager"), ghast: f.kind("ghast"),
		iceBall:       types.ID("minecraft:ice_ball"),
		arrows:        f.set(entityTypes, "minecraft:arrow", "minecraft:spectral_arrow", "minecraft:trident", "minecraft:wind_charge"),
		witherFriends: f.tag(entityTypes, "wither_friends"),

		badOmen: f.id(effectTypes, "bad_omen"), raidOmen: f.id(effectTypes, "raid_omen"), hero: f.id(effectTypes, "hero_of_the_village"),
		glowing: f.id(effectTypes, "glowing"),
		star:    f.id(itemTypes, "nether_star"),
		// Without these withers leave no roses.
		roseItem: d.ID(itemTypes, "minecraft:wither_rose"), rose: d.ID(blockTypes, "minecraft:wither_rose"),
		// Without these raiders bring their usual weapons.
		crossbow: d.ID(itemTypes, "minecraft:crossbow"), ironAxe: d.ID(itemTypes, "minecraft:iron_axe"),
		quickCharge: d.ID(enchant.Registry, "minecraft:quick_charge"), sharpness: d.ID(enchant.Registry, "minecraft:sharpness"),
		followRange: f.id("minecraft:attribute", "follow_range"), maxHealth: f.id("minecraft:attribute", "max_health"),
		// Without these withers do not get on.
		flyingSpeed: d.ID("minecraft:attribute", "minecraft:flying_speed"), walkSpeed: d.ID("minecraft:attribute", "minecraft:movement_speed"),

		followed: [3]entity.Slot{f.slot("WitherBoss", "DATA_TARGET_A"), f.slot("WitherBoss", "DATA_TARGET_B"), f.slot("WitherBoss", "DATA_TARGET_C")},
		charge:   f.slot("WitherBoss", "DATA_ID_INV"), dangerous: f.slot("WitherSkull", "DATA_DANGEROUS"), phase: f.slot("EnderDragon", "DATA_PHASE"),
		beam: f.slot("EndCrystal", "DATA_BEAM_TARGET"), silent: f.slot("Entity", "DATA_SILENT"), weightless: f.slot("Entity", "DATA_NO_GRAVITY"),

		skullBlock: f.id(blockTypes, "wither_skeleton_skull"), wallSkull: f.id(blockTypes, "wither_skeleton_wall_skull"), scaffolding: f.id(blockTypes, "scaffolding"),
		bell:    f.id(blockTypes, "bell"),
		bedrock: f.state("bedrock"), endStone: f.state("end_stone"), endPortal: f.state("end_portal"), gateway: f.state("end_gateway"),
		obsidian: f.state("obsidian"), bars: f.state("iron_bars"), egg: f.state("dragon_egg"),
		torches: [6]registry.State{
			geom.North: f.state("wall_torch[facing=north]"), geom.South: f.state("wall_torch[facing=south]"),
			geom.West: f.state("wall_torch[facing=west]"), geom.East: f.state("wall_torch[facing=east]"),
		},
		witherBase: f.tag(blockTypes, "wither_summon_base_blocks"), witherProof: f.tag(blockTypes, "wither_immune"),
		dragonProof: f.tag(blockTypes, "dragon_immune"), dragonPasses: f.tag(blockTypes, "dragon_transparent"),
		homes: f.set(blockTypes, append(jobBlocks[:], "minecraft:bell")...),

		hurtsDragon: f.tag(damageTypes, "always_hurts_ender_dragons"), sparesWither: f.tag(damageTypes, "wither_immune_to"),
		unstoppable: f.tag(damageTypes, "bypasses_invulnerability"), blasts: f.tag(damageTypes, "is_explosion"),

		witherBreaks: f.event("SOUND_WITHER_BLOCK_BREAK"), witherSpawns: f.event("SOUND_WITHER_BOSS_SPAWN"), witherShoots: f.event("SOUND_WITHER_BOSS_SHOOT"),
		dragonShoots: f.event("SOUND_DRAGON_FIREBALL"), dragonDies: f.event("SOUND_DRAGON_DEATH"), dragonBreaks: f.event("PARTICLES_DRAGON_BLOCK_BREAK"),
		dragonAppears: f.event("ANIMATION_DRAGON_SUMMON_ROAR"), fireballSplashes: f.event("PARTICLES_DRAGON_FIREBALL_SPLASH"),
		gatewayAppears: f.event("ANIMATION_END_GATEWAY_SPAWN"), blockBreaks: f.event("PARTICLES_AND_SOUND_DESTROY_BLOCK"),
	}
	for id, bed := range f.tag(blockTypes, "beds") {
		k.homes[id] = k.homes[id] || bed
	}
	// Neither has a name of its own, but each came together with one.
	_, k.wholeNeck = d.LevelEvents["PARTICLES_DRAGON_EGG_TELEPORT"]
	old := types.Slot("AgeableMob", "AGE_LOCKED") == entity.NoSlot
	k.shares, k.stays, k.drifts, k.holdsOn = old, old, old, !old && types.ID("minecraft:sulfur_cube") == registry.None
	if _, k.dives = d.TagsOf(damageTypes)["minecraft:cannot_hurt_perching_ender_dragon"]; k.dives {
		k.sparesPerched = f.tag(damageTypes, "cannot_hurt_perching_ender_dragon")
	}
	k.loud = d.Version.Data <= version263
	k.measures = !k.loud
	return k, f.missing, errors.Join(f.problems...)
}

// finder looks things up and remembers what is missing.
type finder struct {
	d        *registry.Data
	types    *entity.Types
	problems []error
	missing  []string // tags
}

func (f *finder) miss(format string, args ...any) {
	f.problems = append(f.problems, fmt.Errorf(format, args...))
}

func (f *finder) id(in key.Key, name string) registry.ID {
	id := f.d.ID(in, key.MC(name))
	if id == registry.None {
		f.miss("no %s in %s", name, in)
	}
	return id
}

func (f *finder) kind(name string) registry.ID { return f.id(entityTypes, name) }

func (f *finder) slot(class, field string) entity.Slot {
	s := f.types.Slot(class, field)
	if s == entity.NoSlot {
		f.miss("no entity data %s.%s", class, field)
	}
	return s
}

func (f *finder) state(text string) registry.State {
	s, err := f.d.ParseState(text)
	if err != nil {
		f.miss("%w", err)
	}
	return s
}

func (f *finder) event(name string) registry.LevelEvent {
	e, err := f.d.LevelEvent(name)
	if err != nil {
		f.miss("%w", err)
	}
	return e
}

func (f *finder) tag(in key.Key, name string) set {
	ids, ok := f.d.TagsOf(in)[key.MC(name)]
	if !ok {
		f.missing = append(f.missing, name)
	}
	return f.fill(in, ids)
}

func (f *finder) set(in key.Key, names ...key.Key) set {
	var ids []registry.ID
	for _, name := range names {
		if id := f.d.ID(in, name); id != registry.None {
			ids = append(ids, id)
		} else {
			f.miss("no %s in %s", name, in)
		}
	}
	return f.fill(in, ids)
}

func (f *finder) fill(in key.Key, ids []registry.ID) set {
	r := f.d.Reg[in]
	if r == nil {
		return nil
	}
	x := make(set, len(r.Keys))
	for _, id := range ids {
		x[id] = true
	}
	return x
}
