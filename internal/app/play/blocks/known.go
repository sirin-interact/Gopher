package blocks

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// known holds what the rules refer to by name. What a version lacks is air or None.
type known struct {
	water, lava, fire, soulFire, portal, endPortal, bubbles                                                        state
	stone, cobblestone, basalt, obsidian, netherrack                                                               state
	soulSoil, blueIce, dripstone, honey, slime                                                                     state
	ice, brittleIce, snow, wetSponge, sponge, flower, cake, carved, melon, tnt, bedrock, snowBlock, ironBlock, mud state
	mover, pistonHead                                                                                              state
	cauldron, waterCauldron, lavaCauldron, snowyPot                                                                state
	pistonEntity                                                                                                   registry.ID
	signText                                                                                                       registry.ID // component

	flint, fireCharge, boneMeal, eye, shears, potion, splash, lingering, glowstone, ink, glowInk registry.ID
	bucket, waterBucket, lavaBucket, snowBucket, bottle, honeyBottle, roots                      registry.ID
	magicBook                                                                                    registry.ID
	honeycomb, compass, chart                                                                    registry.ID

	falling, primed, omen, player, trident registry.ID
	monsters                               []bool      // by type, those that conduits fight
	hovers                                 entity.Slot // whether an entity knows no gravity
	fuse, fused                            entity.Slot // of lit TNT: the ticks left, and the block it looks like

	biomes []climate
}

// tame are the classes that count as monsters where they appear, but do no harm.
var tame = []string{"CamelHusk", "ZombieHorse", "ZombieNautilus", "SulfurCube"}

// settings are parts of the file of a dimension type. The registries hold only what clients know of them.
type settings struct {
	Infiniburn string `json:"infiniburn"`
}

func (b *Blocks) settings(folder string, name key.Key) (s settings, err error) {
	path := registry.PathOf(folder, name, ".json")
	doc, ok := b.data.File(path)
	if !ok {
		return s, fmt.Errorf("the version has no %s", path)
	}
	if err = json.Unmarshal(doc, &s); err != nil {
		err = fmt.Errorf("%s: %w", path, err)
	}
	return s, err
}

type climate struct {
	rain   bool
	warmth float32
}

func (k *known) climate(biome registry.ID) (rain bool, warmth float32) {
	if biome < 0 || int(biome) >= len(k.biomes) {
		return false, 1
	}
	return k.biomes[biome].rain, k.biomes[biome].warmth
}

func (b *Blocks) findKnown() error {
	k := &b.known
	for name, at := range map[key.Key]*state{
		"water": &k.water, "lava": &k.lava, "fire": &k.fire, "soul_fire": &k.soulFire, "nether_portal": &k.portal,
		"stone": &k.stone, "cobblestone": &k.cobblestone, "basalt": &k.basalt, "obsidian": &k.obsidian, "bedrock": &k.bedrock, "snow_block": &k.snowBlock, "iron_block": &k.ironBlock, "mud": &k.mud,
		"ice": &k.ice, "brittle_ice": &k.brittleIce, "snow": &k.snow, "wet_sponge": &k.wetSponge, "sponge": &k.sponge,
		"moving_piston": &k.mover, "piston_head": &k.pistonHead,
		"bubble_column": &k.bubbles, "netherrack": &k.netherrack, "cake": &k.cake, "tnt": &k.tnt, "melon": &k.melon, "carved_pumpkin": &k.carved, "end_portal": &k.endPortal, "dripstone_block": &k.dripstone, "cactus_flower": &k.flower,
		"soul_soil": &k.soulSoil, "blue_ice": &k.blueIce, "honey_block": &k.honey, "slime_block": &k.slime,
		"cauldron": &k.cauldron, "water_cauldron": &k.waterCauldron, "lava_cauldron": &k.lavaCauldron, "powder_snow_cauldron": &k.snowyPot,
	} {
		*at, _ = b.table.Find(key.MC(string(name)))
	}
	if k.water == block.Air || k.lava == block.Air {
		return errors.New("no water or no lava")
	}
	for name, at := range map[string]*registry.ID{
		"flint_and_steel": &k.flint, "ink_sac": &k.ink, "glow_ink_sac": &k.glowInk, "fire_charge": &k.fireCharge, "bone_meal": &k.boneMeal, "ender_eye": &k.eye, "bucket": &k.bucket,
		"water_bucket": &k.waterBucket, "lava_bucket": &k.lavaBucket, "powder_snow_bucket": &k.snowBucket, "glass_bottle": &k.bottle,
		"honey_bottle": &k.honeyBottle, "enchanted_book": &k.magicBook, "glowstone": &k.glowstone, "shears": &k.shears, "potion": &k.potion, "splash_potion": &k.splash, "lingering_potion": &k.lingering,
		"honeycomb": &k.honeycomb, "hanging_roots": &k.roots, "compass": &k.compass, "filled_map": &k.chart,
	} {
		*at = b.data.ID("minecraft:item", key.MC(name))
	}
	k.falling, k.primed, k.omen = b.entityNamed("minecraft:falling_block"), b.entityNamed("minecraft:tnt"), b.entityNamed("minecraft:ominous_item_spawner")
	k.player, k.trident = b.entityNamed("minecraft:player"), b.entityNamed("minecraft:trident")
	k.monsters = make([]bool, len(b.data.Entities))
	for i := range b.data.Entities {
		x := &b.data.Entities[i]
		k.monsters[i] = int(x.Category) < len(b.data.Categories) && !b.data.Categories[x.Category].Friendly && !slices.ContainsFunc(tame, x.Is)
	}
	k.hovers, k.fuse, k.fused = entity.NoSlot, entity.NoSlot, entity.NoSlot
	for _, f := range []struct {
		kind registry.ID
		name string
		to   *entity.Slot
	}{{k.falling, "DATA_NO_GRAVITY", &k.hovers}, {k.primed, "DATA_FUSE_ID", &k.fuse}, {k.primed, "DATA_BLOCK_STATE_ID", &k.fused}} {
		if f.kind != registry.None {
			for _, x := range b.data.Entities[f.kind].Fields {
				if x.Name == f.name {
					*f.to = entity.Slot(x.Index)
				}
			}
		}
	}
	for i, name := range driveBlocks {
		b.drives[i] = b.data.ID("minecraft:block", key.MC(string(name)))
	}
	k.pistonEntity = b.data.ID("minecraft:block_entity_type", "minecraft:piston")
	k.signText = b.data.ID("minecraft:data_component_type", "minecraft:sign_text_front")
	for _, name := range b.data.Enums["DyeColor"] {
		b.dyes = append(b.dyes, strings.ToLower(name))
	}
	if biomes := b.data.Reg["minecraft:worldgen/biome"]; biomes != nil {
		k.biomes = make([]climate, len(biomes.Values))
		for i, values := range biomes.Values {
			if values == nil {
				continue
			}
			k.biomes[i].rain, _ = values.Bool("has_precipitation")
			warmth, _ := values.Float64("temperature")
			k.biomes[i].warmth = float32(warmth)
		}
	}
	return nil
}

// tags are the groups of blocks that rules ask for.
type tags struct {
	Leaves, Flowers, WoodenFences, CampfireSmoke, KeepsFarmland, GrowsCrops, StopsLeafDecay, SoulBase, WallPost, FluidDams                       block.Set
	WarmsEggs, BeaconBase, ConduitFrame, MeltsIcicles, FeedsGeyser, StirsGeyser, Rods, Muffles, StopsNoise, Resonates, FeedsSculk                block.Set
	ShadyMushrooms, NoSnow, SnowAnyway, BubblesDown, BubblesUp, NoHopperBlock, StopsLavaFire, Sand, HoldsLily, PowerProviders, PowerTransmitters block.Set
	PortalFrame, Washes, HoldsSpawn, HoldsPropagule, BesideCane, NoKelp, NoSeagrass, HoldsMelt, CrowdsSculk, Soaks                               block.Set
}

// tagSources names the tag of every group, and what stands for it in versions without the tag: other tags with #, classes
// with @ and blocks, those with - not.
var tagSources = map[string][]string{
	"Leaves":        {"leaves"},
	"Flowers":       {"flowers"},
	"WoodenFences":  {"wooden_fences"},
	"CampfireSmoke": {"", "hay_block"},

	"KeepsFarmland":  {"maintains_farmland"},
	"GrowsCrops":     {"grows_crops", "@FarmlandBlock"},
	"StopsLeafDecay": {"prevents_nearby_leaf_decay", "#logs"},
	"SoulBase":       {"soul_fire_base_blocks"},
	"WallPost":       {"wall_post_override"},
	"FluidDams":      {"", "!solid", "-cobweb", "-bamboo_sapling", "@DoorBlock", "@WeatheringCopperDoorBlock", "#all_signs", "@LadderBlock", "@SugarCaneBlock", "@BubbleColumnBlock", "@NetherPortalBlock/EndPortalBlock/EndGatewayBlock", "structure_void"},
	"ShadyMushrooms": {"overrides_mushroom_light_requirement", "#mushroom_grow_block"},
	"NoSnow":         {"cannot_support_snow_layer", "#snow_layer_cannot_survive_on"},
	"SnowAnyway":     {"support_override_snow_layer", "#snow_layer_can_survive_on"},
	"BubblesDown":    {"enables_bubble_column_drag_down", "@MagmaBlock"},
	"BubblesUp":      {"enables_bubble_column_push_up", "@SoulSandBlock"},
	"NoHopperBlock":  {"does_not_block_hoppers"},
	"StopsLavaFire":  {"blocks_lava_fire_spread", "!solid"},
	"Sand":           {"sand"},
	"PowerProviders": {"enchantment_power_provider"}, "PowerTransmitters": {"enchantment_power_transmitter"},
	"HoldsLily": {"supports_lily_pad", "@IceBlock/FrostedIceBlock"},
	"WarmsEggs": {"sniffer_egg_hatch_boost"}, "BeaconBase": {"beacon_base_blocks"}, "ConduitFrame": {"conduit_effect_block", "prismarine", "prismarine_bricks", "dark_prismarine", "sea_lantern"},
	"MeltsIcicles": {"melts_icicle_above", "@MagmaBlock"}, "FeedsGeyser": {"causes_continuous_geyser_eruptions", "lava"}, "StirsGeyser": {"causes_periodic_geyser_eruptions", "@MagmaBlock"},
	"Rods": {"lightning_rods", "@LightningRodBlock"}, "Muffles": {"dampens_vibrations"}, "StopsNoise": {"occludes_vibration_signals"}, "Resonates": {"vibration_resonators"},
	"FeedsSculk": {"sculk_replaceable"}, "CrowdsSculk": {"sculk_growth_inhibitors", "@SculkSensorBlock/SculkShriekerBlock"},
	"PortalFrame": {"nether_portal_frame", "obsidian"}, "Washes": {"washed_away_by_fluids"}, "HoldsMelt": {"ice_melts_when_destroyed_above", "!solid", "-cobweb"},
	"HoldsSpawn": {"supports_frogspawn"}, "HoldsPropagule": {"supports_hanging_mangrove_propagule", "mangrove_leaves"}, "BesideCane": {"supports_sugar_cane_adjacently", "@FrostedIceBlock"},
	"NoKelp": {"cannot_support_kelp", "@MagmaBlock"}, "NoSeagrass": {"cannot_support_seagrass", "@MagmaBlock"}, "Soaks": {"convertible_to_mud", "#convertable_to_mud"},
}

func (b *Blocks) findTags() {
	groups := reflect.ValueOf(&b.tags).Elem()
	for i := range groups.NumField() {
		name := groups.Type().Field(i).Name
		groups.Field(i).Set(reflect.ValueOf(b.group(tagSources[name][0], tagSources[name][1:]...)))
	}
	if !b.data.Knows(blockTags, washed) {
		for i, dams := range b.tags.FluidDams {
			b.tags.Washes[i] = ^dams
		}
	}
	b.spawnFluids, b.caneFluids, b.bubbleFluids = b.fluids("supports_frogspawn"), b.fluids("supports_sugar_cane_adjacently"), b.fluids("bubble_column_can_occupy")
}

const (
	blockTags key.Key = "minecraft:block"
	fluidTags key.Key = "minecraft:fluid"
	washed    key.Key = "minecraft:washed_away_by_fluids"
)

// fluids returns by id which fluids have a tag: water in versions without it.
func (b *Blocks) fluids(tag string) []bool {
	name := key.MC(tag)
	if !b.data.Knows(fluidTags, name) {
		name = "minecraft:water"
	}
	list := make([]bool, len(b.data.Fluids))
	for i := range list {
		list[i] = b.data.Fluids[i].Amount > 0 && b.data.Tagged(fluidTags, name, b.data.Fluids[i].Fluid)
	}
	return list
}

// inFluid reports whether there is a fluid of a list at a place.
func (l *level) inFluid(s state, list []bool) bool { return list[l.b.table.Info(s).Fluid] }

// group returns the blocks with a tag, or those of the substitutes when the version lacks it.
func (b *Blocks) group(tag string, substitutes ...string) block.Set {
	if b.data.Knows(blockTags, key.MC(tag)) {
		set, _ := b.table.Tag(key.MC(tag))
		return set
	}
	set := b.table.NewSet()
	include := func(more block.Set) {
		for i := range set {
			set[i] |= more[i]
		}
	}
	for _, name := range substitutes {
		switch rest := name[1:]; name[0] {
		case '#':
			more, _ := b.table.Tag(key.MC(rest))
			include(more)
		case '@':
			include(b.table.Class(strings.Split(rest, "/")...))
		case '!':
			for i := range b.data.Blocks {
				if b.table.Any(b.data.Blocks[i].Default, registry.Solid) {
					set.Add(registry.ID(i))
				}
			}
		case '-':
			if s, ok := b.table.Find(key.MC(rest)); ok {
				set.Drop(b.table.Block(s))
			}
		default:
			if s, ok := b.table.Find(key.MC(name)); ok {
				set.Add(b.table.Block(s))
			}
		}
	}
	return set
}

// is reports whether a state belongs to the block of another state that may be missing in this version.
func (b *Blocks) is(s, other state) bool {
	return other != block.Air && b.table.Block(s) == b.table.Block(other)
}
