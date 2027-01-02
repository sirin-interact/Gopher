// Package blocktest builds a small version by hand, for tests of everything that has to do with blocks.
package blocktest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// catalog lists the blocks: name, class, form and options. Options are properties as name:values, or one of
//
//	hard=1.5  blast=6  push=2  light=14  burns=5/20  xp=1/5  item=other_name  entity  tool  random  signal  measured
//	firm  default=property:value/property:value
const catalog = `
air AirBlock air
stone Block cube hard=1.5 blast=6 tool
cobblestone Block cube hard=2 blast=6 tool
dirt Block cube hard=0.5
coarse_dirt Block cube hard=0.5
end_stone Block cube hard=3 blast=9 tool
soul_soil Block cube hard=0.5
obsidian Block cube hard=50 blast=1200 push=3 tool
bedrock Block cube hard=-1 blast=3600000
glowstone Block clear hard=0.3 light=15
oak_planks Block cube hard=2 blast=3 burns=5/20
white_wool Block cube hard=0.8 burns=30/60
blue_ice HalfTransparentBlock cube hard=2.8
glass TransparentBlock clear hard=0.3
barrier BarrierBlock clear hard=-1 waterlogged
grass_block GrassBlock cube hard=0.6 random snowy
mycelium MyceliumBlock cube hard=0.6 random snowy
dirt_path PathBlock low15 hard=0.65
farmland FarmlandBlock low15 hard=0.6 random moisture:0-7
netherrack NetherrackBlock cube hard=0.4
crimson_nylium NyliumBlock cube hard=0.4 random
sand SandBlock cube hard=0.5
gravel ColoredFallingBlock cube hard=0.6
white_concrete_powder ConcretePowderBlock cube hard=0.5 concrete=white_concrete
white_concrete Block cube hard=1.8
soul_sand SoulSandBlock low14 hard=0.5 firm
magma_block MagmaBlock cube hard=0.5
gold_ore DropExperienceBlock cube hard=3 tool xp=2/4
redstone_ore RedStoneOreBlock cube hard=3 random lit xp=1/5
oak_log RotatedPillarBlock cube hard=2 burns=5/5 axis:x/y/z default=axis:y
oak_leaves TintedParticleLeavesBlock leaves hard=0.2 random damp=1 push=2 burns=30/60 distance:1-7 persistent waterlogged default=distance:7
ice IceBlock clear hard=0.5 random damp=1
frosted_ice FrostedIceBlock clear hard=0.5 damp=1 age:0-3
snow_block Block cube hard=0.2
snow SnowLayerBlock snow hard=0.1 random push=2 replaceable layers:1-8
powder_snow PowderSnowBlock none hard=0.25
sponge SpongeBlock cube hard=0.6
wet_sponge WetSpongeBlock cube hard=0.6
water LiquidBlock none hard=100 blast=100 damp=1 push=2 replaceable fluid level:0-15
lava LiquidBlock none hard=100 blast=100 damp=1 push=2 replaceable fluid light=15 level:0-15
bubble_column BubbleColumnBlock none push=2 replaceable water drag default=drag:true
fire FireBlock none push=2 replaceable light=15 age:0-15 east north south up west
soul_fire SoulFireBlock none push=2 replaceable light=10
nether_portal NetherPortalBlock none hard=-1 light=11 axis:x/z
end_portal EndPortalBlock none hard=-1 light=15 entity=end_portal
end_portal_frame EndPortalFrameBlock low13 hard=-1 measured eye facing:n4
short_grass TallGrassBlock none push=2 replaceable burns=60/100
tall_grass DoublePlantBlock none push=2 replaceable burns=60/100 half:upper/lower default=half:lower
dandelion FlowerBlock none push=2 burns=60/100
poppy FlowerBlock none push=2 burns=60/100
dead_bush DryVegetationBlock none push=2 replaceable
brown_mushroom MushroomBlock none push=2 random
oak_sapling SaplingBlock none push=2 random stage:0-1
spruce_sapling SaplingBlock none push=2 random stage:0-1
dark_oak_sapling SaplingBlock none push=2 random stage:0-1
wheat CropBlock none push=2 random item=wheat_seeds age:0-7
beetroots BeetrootBlock none push=2 random item=beetroot_seeds age:0-3
nether_wart NetherWartBlock none push=2 random age:0-3
melon Block cube hard=1 push=2
melon_stem StemBlock none push=2 random item=melon_seeds age:0-7
attached_melon_stem AttachedStemBlock none push=2 facing:n4
cocoa CocoaBlock small hard=0.2 push=2 random item=cocoa_beans age:0-2 facing:n4
sweet_berry_bush SweetBerryBushBlock none push=2 random item=sweet_berries age:0-3
sugar_cane SugarCaneBlock none push=2 random age:0-15
cactus CactusBlock thin hard=0.4 push=2 random age:0-15
cactus_flower CactusFlowerBlock none push=2
bamboo BambooStalkBlock pole hard=1 push=2 random age:0-1 leaves:none/small/large stage:0-1
bamboo_sapling BambooSaplingBlock none hard=1 push=2 random
kelp KelpBlock none push=2 random water age:0-25
kelp_plant KelpPlantBlock none push=2 water
seagrass SeagrassBlock none push=2 replaceable water
vine VineBlock none hard=0.2 push=2 random replaceable burns=15/100 east north south up west
glow_lichen GlowLichenBlock none hard=0.2 push=2 replaceable down east north south up west waterlogged
lily_pad LilyPadBlock pad push=2
tube_coral CoralPlantBlock none push=2 waterlogged default=waterlogged:true
dead_tube_coral BaseCoralPlantBlock none push=2 waterlogged default=waterlogged:true
chorus_plant ChorusPlantBlock pole hard=0.4 push=2 down east north south up west
chorus_flower ChorusFlowerBlock cube hard=0.4 push=2 random age:0-5
turtle_egg TurtleEggBlock small hard=0.5 push=2 random eggs:1-4 hatch:0-2
budding_amethyst BuddingAmethystBlock cube hard=1.5 push=2 random
small_amethyst_bud AmethystClusterBlock small hard=1.5 push=2 facing:n6 waterlogged default=facing:up
medium_amethyst_bud AmethystClusterBlock small hard=1.5 push=2 facing:n6 waterlogged default=facing:up
large_amethyst_bud AmethystClusterBlock small hard=1.5 push=2 facing:n6 waterlogged default=facing:up
amethyst_cluster AmethystClusterBlock small hard=1.5 push=2 facing:n6 waterlogged default=facing:up
dripstone_block Block cube hard=1.5
pointed_dripstone PointedDripstoneBlock pole hard=1.5 push=2 random thickness:tip_merge/tip/frustum/middle/base vertical_direction:up/down waterlogged default=thickness:tip/vertical_direction:up
open_eyeblossom EyeblossomBlock none push=2 random
closed_eyeblossom EyeblossomBlock none push=2 random
wither_rose WitherRoseBlock none push=2
frogspawn FrogspawnBlock none push=2
sniffer_egg SnifferEggBlock small hard=0.5 hatch:0-2
dried_ghast DriedGhastBlock small random facing:n4 hydration:0-3 waterlogged
firefly_bush FireflyBushBlock none push=2
short_dry_grass ShortDryGrassBlock none push=2 replaceable
tall_dry_grass TallDryGrassBlock none push=2 replaceable
small_dripleaf SmallDripleafBlock none push=2 facing:n4 half:upper/lower waterlogged default=half:lower
big_dripleaf BigDripleafBlock none push=2 facing:n4 tilt:none/unstable/partial/full waterlogged
big_dripleaf_stem BigDripleafStemBlock none push=2 item=big_dripleaf facing:n4 waterlogged
carved_pumpkin CarvedPumpkinBlock cube hard=1 push=2 facing:n4
iron_block Block cube hard=5 tool
beacon BeaconBlock clear hard=3 light=15 entity=beacon
prismarine Block cube hard=1.5 tool
conduit ConduitBlock small hard=3 light=15 entity=conduit waterlogged default=waterlogged:true
chiseled_bookshelf ChiseledBookShelfBlock cube hard=1.5 entity=chiseled_bookshelf measured facing:n4 slot_0_occupied slot_1_occupied slot_2_occupied slot_3_occupied slot_4_occupied slot_5_occupied
decorated_pot DecoratedPotBlock pole push=2 entity=decorated_pot measured cracked facing:n4 waterlogged
oak_shelf ShelfBlock cube hard=2 entity=shelf measured facing:n4 powered side_chain:unconnected/right/center/left waterlogged
trial_spawner TrialSpawnerBlock clear hard=50 blast=50 entity=trial_spawner ominous trial_spawner_state:inactive/waiting_for_players/active/waiting_for_reward_ejection/ejecting_reward/cooldown
vault VaultBlock clear hard=50 blast=50 entity=vault facing:n4 ominous vault_state:inactive/active/unlocking/ejecting
spawner SpawnerBlock clear hard=5 blast=5 tool entity=mob_spawner
packed_ice Block cube hard=0.5
icicle IcicleBlock pole hard=0.5 push=2 random attached thickness:tip_merge/tip/frustum/middle/base vertical_direction:up/down waterlogged default=thickness:tip/vertical_direction:up
ice_crystal IceCrystalBlock small hard=1.5 push=2 light=4 facing:n6 waterlogged default=facing:up
brittle_ice BrittleIceBlock clear hard=0.5 push=2 damp=1 age:0-3
sulfur Block cube hard=1.5
sulfur_spike SulfurSpikeBlock pole hard=1.5 push=2 random thickness:tip_merge/tip/frustum/middle/base vertical_direction:up/down waterlogged default=thickness:tip/vertical_direction:up
potent_sulfur PotentSulfurBlock cube hard=1.5 entity=potent_sulfur potent_sulfur_state:dry/wet/dormant/erupting/continuous
shelf_mushroom ShelfMushroomBlock small push=2 age:0-1 facing:n4
copper_block WeatheringCopperFullBlock cube hard=3 random
exposed_copper WeatheringCopperFullBlock cube hard=3 random
weathered_copper WeatheringCopperFullBlock cube hard=3 random
oxidized_copper WeatheringCopperFullBlock cube hard=3
flower_pot FlowerPotBlock small potted=air
potted_poppy FlowerPotBlock small item=none potted=poppy
oak_slab SlabBlock slab hard=2 burns=5/20 type:top/bottom/double waterlogged default=type:bottom
oak_stairs StairBlock stairs hard=2 burns=5/20 facing:n4 half:top/bottom shape:straight/inner_left/inner_right/outer_left/outer_right waterlogged default=half:bottom
oak_fence FenceBlock pole hard=2 burns=5/20 east north south waterlogged west
nether_brick_fence FenceBlock pole hard=2 east north south waterlogged west
oak_fence_gate FenceGateBlock gate hard=2 burns=5/20 facing:n4 in_wall open powered
cobblestone_wall WallBlock pole hard=2 blast=6 east:none/low/tall north:none/low/tall south:none/low/tall up waterlogged west:none/low/tall default=up:true
iron_bars IronBarsBlock pole hard=5 blast=6 tool east north south waterlogged west
glass_pane IronBarsBlock pole hard=0.3 east north south waterlogged west
ladder LadderBlock small hard=0.4 push=2 facing:n4 waterlogged
scaffolding ScaffoldingBlock scaffold push=2 bottom distance:0-7 waterlogged default=distance:7
oak_door DoorBlock door hard=3 push=2 facing:n4 half:upper/lower hinge:left/right open powered default=half:lower
iron_door DoorBlock door hard=5 push=2 tool facing:n4 half:upper/lower hinge:left/right open powered default=half:lower
copper_door WeatheringCopperDoorBlock door hard=3 push=2 random facing:n4 half:upper/lower hinge:left/right open powered default=half:lower
exposed_copper_door WeatheringCopperDoorBlock door hard=3 push=2 random facing:n4 half:upper/lower hinge:left/right open powered default=half:lower
oak_trapdoor TrapDoorBlock trapdoor hard=3 facing:n4 half:top/bottom open powered waterlogged default=half:bottom
white_bed BedBlock bed hard=0.2 push=2 entity=bed facing:n4 occupied part:head/foot default=part:foot
torch TorchBlock none push=2 light=14
wall_torch WallTorchBlock none push=2 light=14 item=torch facing:n4
lantern LanternBlock small hard=3.5 push=2 light=15 hanging waterlogged
white_carpet WoolCarpetBlock pad hard=0.1 burns=60/20
oak_sign StandingSignBlock none hard=1 entity=sign rotation:0-15 waterlogged
oak_wall_sign WallSignBlock none hard=1 entity=sign item=oak_sign facing:n4 waterlogged
chest ChestBlock chest hard=2.5 entity=chest measured facing:n4 type:single/left/right waterlogged
trapped_chest TrappedChestBlock chest hard=2.5 entity=trapped_chest signal measured facing:n4 type:single/left/right waterlogged
barrel BarrelBlock cube hard=2.5 entity=barrel measured facing:n6 open
shulker_box ShulkerBoxBlock cube hard=2 push=2 entity=shulker_box measured facing:n6 default=facing:up
furnace FurnaceBlock cube hard=3.5 tool entity=furnace measured facing:n4 lit
hopper HopperBlock hopper hard=3 tool entity=hopper measured enabled facing:down/north/south/west/east default=enabled:true/facing:down
dispenser DispenserBlock cube hard=3.5 tool entity=dispenser measured facing:n6 triggered
dropper DropperBlock cube hard=3.5 tool entity=dropper measured facing:n6 triggered
crafting_table CraftingTableBlock cube hard=2.5
cartography_table CartographyTableBlock cube hard=2.5
cauldron CauldronBlock pot hard=2 tool
water_cauldron LayeredCauldronBlock pot hard=2 tool measured item=cauldron level:1-3
lava_cauldron LavaCauldronBlock pot hard=2 tool measured item=cauldron light=15
powder_snow_cauldron LayeredCauldronBlock pot hard=2 tool measured item=cauldron level:1-3
composter ComposterBlock pot hard=0.6 measured level:0-8
cake CakeBlock small hard=0.5 push=2 measured bites:0-6
candle CandleBlock none hard=0.1 push=2 candles:1-4 lit waterlogged
candle_cake CandleCakeBlock small hard=0.5 push=2 measured item=none candle=candle lit
campfire CampfireBlock small hard=2 entity=campfire facing:n4 lit signal_fire waterlogged default=lit:true
respawn_anchor RespawnAnchorBlock cube hard=50 blast=1200 push=3 measured charges:0-4
anvil AnvilBlock small hard=5 blast=1200 push=3 facing:n4
chipped_anvil AnvilBlock small hard=5 blast=1200 push=3 facing:n4
damaged_anvil AnvilBlock small hard=5 blast=1200 push=3 facing:n4
redstone_wire RedstoneWireBlock none push=2 signal item=redstone east:wire north:wire power:0-15 south:wire west:wire
redstone_block PoweredBlock clear hard=5 blast=6 signal
redstone_torch RedstoneTorchBlock none push=2 signal light=7 lit default=lit:true
redstone_wall_torch RedstoneWallTorchBlock none push=2 signal light=7 item=redstone_torch facing:n4 lit default=lit:true
redstone_lamp RedstoneLampBlock cube hard=0.3 lit
repeater RepeaterBlock pad push=2 signal delay:1-4 facing:n4 locked powered
comparator ComparatorBlock pad push=2 signal entity=comparator facing:n4 mode:compare/subtract powered
daylight_detector DaylightDetectorBlock pad hard=0.2 signal entity=daylight_detector inverted power:0-15
lever LeverBlock none hard=0.5 push=2 signal face:floor/wall/ceiling facing:n4 powered default=face:wall
stone_button ButtonBlock none hard=0.5 push=2 signal ticks=20 face:floor/wall/ceiling facing:n4 powered default=face:wall
oak_button ButtonBlock none hard=0.5 push=2 signal ticks=30 face:floor/wall/ceiling facing:n4 powered default=face:wall
stone_pressure_plate PressurePlateBlock none hard=0.5 push=2 signal powered
light_weighted_pressure_plate WeightedPressurePlateBlock none hard=0.5 push=2 signal weight=15 power:0-15
observer ObserverBlock cube hard=3 tool signal facing:n6 powered default=facing:south
target TargetBlock cube hard=0.5 signal power:0-15
note_block NoteBlock cube hard=0.8 instrument:harp/basedrum/snare/hat/bass note:0-24 powered
tripwire TripWireBlock none push=2 item=string attached disarmed east north powered south west
tripwire_hook TripWireHookBlock none push=2 signal attached facing:n4 powered
rail RailBlock none hard=0.7 shape:bent waterlogged
powered_rail PoweredRailBlock none hard=0.7 powered shape:rail waterlogged
detector_rail DetectorRailBlock none hard=0.7 signal powered shape:rail waterlogged
piston PistonBaseBlock piston hard=1.5 extended facing:n6
sticky_piston PistonBaseBlock piston hard=1.5 sticky extended facing:n6
piston_head PistonHeadBlock head hard=1.5 push=3 item=none facing:n6 short type:normal/sticky
moving_piston MovingPistonBlock none hard=-1 push=3 item=none entity=piston facing:n6 type:normal/sticky
slime_block SlimeBlock clear
honey_block HoneyBlock thin
bee_nest BeehiveBlock cube hard=0.3 entity=beehive facing:n4 honey_level:0-5
tnt TntBlock cube burns=15/100 unstable
copper_bulb CopperBulbBlock cube hard=3 measured lit powered
crafter CrafterBlock cube hard=1.5 blast=3.5 entity=crafter measured crafting orientation:cross triggered default=orientation:north_up
jukebox JukeboxBlock cube hard=2 blast=6 entity=jukebox signal measured has_record playlist_mode
lectern LecternBlock small hard=2.5 entity=lectern signal measured facing:n4 has_book powered
bell BellBlock small hard=5 push=2 entity=bell attachment:floor/ceiling/single_wall/double_wall facing:n4 powered
suspicious_sand BrushableBlock cube hard=0.25 blast=0.25 push=2 entity=brushable_block dusted:0-3
dragon_head SkullBlock small hard=1 push=2 entity=skull powered rotation:0-15
dragon_wall_head WallSkullBlock small hard=1 push=2 entity=skull item=dragon_head facing:n4 powered
hanging_roots HangingRootsBlock none push=2 replaceable waterlogged
strange_block StrangeBlock cube hard=1
`

var valueLists = map[string]string{
	"n4": "north/south/west/east", "n6": "north/east/south/west/up/down", "wire": "up/side/none",
	"cross": "down_east/down_north/down_south/down_west/up_east/up_north/up_south/up_west/west_up/east_up/north_up/south_up",
	"rail":  "north_south/east_west/ascending_east/ascending_west/ascending_north/ascending_south",
	"bent":  "north_south/east_west/ascending_east/ascending_west/ascending_north/ascending_south/south_east/south_west/north_west/north_east",
}

func box(x0, y0, z0, x1, y1, z1 float64) geom.AABB {
	return geom.AABB{Min: geom.Vec3{X: x0 / 16, Y: y0 / 16, Z: z0 / 16}, Max: geom.Vec3{X: x1 / 16, Y: y1 / 16, Z: z1 / 16}}
}

type words map[string]string

const solid = registry.Solid

// form returns the walls of a block and what light and redstone see in it.
func form(name string, v words) ([]geom.AABB, registry.StateFlag) {
	whole := box(0, 0, 0, 16, 16, 16)
	toward := func(side string, depth float64) geom.AABB {
		return map[string]geom.AABB{
			"north": box(0, 0, 16-depth, 16, 16, 16), "south": box(0, 0, 0, 16, 16, depth), "west": box(16-depth, 0, 0, 16, 16, 16), "east": box(0, 0, 0, depth, 16, 16),
			"up": box(0, 0, 0, 16, 16-depth, 16), "down": box(0, depth, 0, 16, 16, 16),
		}[side]
	}
	along := func(side string, from, to, rim float64) geom.AABB {
		return map[string]geom.AABB{
			"north": box(rim, rim, 16-to, 16-rim, 16-rim, 16-from), "south": box(rim, rim, from, 16-rim, 16-rim, to),
			"west": box(16-to, rim, rim, 16-from, 16-rim, 16-rim), "east": box(from, rim, rim, to, 16-rim, 16-rim),
			"up": box(rim, from, rim, 16-rim, to, 16-rim), "down": box(rim, 16-to, rim, 16-rim, 16-from, 16-rim),
		}[side]
	}
	switch name {
	case "air":
		return nil, registry.Air | registry.Replaceable
	case "none":
		return nil, 0
	case "cube":
		return []geom.AABB{whole}, solid | registry.Occludes | registry.SolidRender | registry.Suffocates | registry.Conducts | registry.FullCollision
	case "clear", "leaves":
		return []geom.AABB{whole}, solid | registry.FullCollision
	case "low13", "low14", "low15":
		h, _ := strconv.ParseFloat(name[3:], 64)
		return []geom.AABB{box(0, 0, 0, 16, h, 16)}, solid
	case "snow":
		n, _ := strconv.Atoi(v["layers"])
		if n == 1 {
			return nil, 0
		}
		return []geom.AABB{box(0, 0, 0, 16, float64(2*n-2), 16)}, 0
	case "pad":
		return []geom.AABB{box(0, 0, 0, 16, 1, 16)}, 0
	case "small":
		return []geom.AABB{box(5, 0, 5, 11, 6, 11)}, 0
	case "thin":
		return []geom.AABB{box(1, 0, 1, 15, 15, 15)}, 0
	case "pole":
		return []geom.AABB{box(6, 0, 6, 10, 16, 10)}, 0
	case "gate":
		if v["open"] == "true" {
			return nil, solid
		}
		return []geom.AABB{box(0, 0, 6, 16, 24, 10)}, solid
	case "slab":
		switch v["type"] {
		case "top":
			return []geom.AABB{box(0, 8, 0, 16, 16, 16)}, solid
		case "bottom":
			return []geom.AABB{box(0, 0, 0, 16, 8, 16)}, solid
		}
		return []geom.AABB{whole}, solid | registry.Occludes | registry.SolidRender | registry.FullCollision | registry.Conducts
	case "stairs":
		low, high := box(0, 0, 0, 16, 8, 16), map[string]geom.AABB{
			"north": box(0, 8, 0, 16, 16, 8), "south": box(0, 8, 8, 16, 16, 16), "west": box(0, 8, 0, 8, 16, 16), "east": box(8, 8, 0, 16, 16, 16),
		}[v["facing"]]
		if v["half"] == "top" {
			low, high = box(0, 8, 0, 16, 16, 16), block.Shift(high, 0, -0.5, 0)
		}
		return []geom.AABB{low, high}, solid
	case "scaffold":
		return []geom.AABB{box(0, 14, 0, 16, 16, 16)}, 0
	case "door":
		return []geom.AABB{toward(v["facing"], 3)}, solid
	case "trapdoor":
		if v["open"] == "true" {
			return []geom.AABB{toward(v["facing"], 3)}, solid
		}
		if v["half"] == "top" {
			return []geom.AABB{box(0, 13, 0, 16, 16, 16)}, solid
		}
		return []geom.AABB{box(0, 0, 0, 16, 3, 16)}, solid
	case "bed":
		return []geom.AABB{box(0, 3, 0, 16, 9, 16)}, solid
	case "chest":
		return []geom.AABB{box(1, 0, 1, 15, 14, 15)}, solid
	case "hopper", "pot":
		rim := []geom.AABB{box(0, 10, 0, 16, 16, 2), box(0, 10, 14, 16, 16, 16), box(0, 10, 0, 2, 16, 16), box(14, 10, 0, 16, 16, 16)}
		if name == "pot" {
			rim = append(rim, box(0, 3, 0, 16, 4, 16))
		}
		return rim, solid
	case "piston":
		if v["extended"] == "true" {
			return []geom.AABB{along(v["facing"], 0, 12, 0)}, solid
		}
		return []geom.AABB{whole}, solid | registry.FullCollision
	case "head":
		arm := along(v["facing"], -4, 12, 6)
		if v["short"] == "true" {
			arm = along(v["facing"], 0, 12, 6)
		}
		return []geom.AABB{along(v["facing"], 12, 16, 0), arm}, solid
	}
	panic("blocktest: no form " + name)
}

// Bits of registry.StateInfo.Heightmaps.
const (
	onSurface        = 1 << 1
	onOceanFloor     = 1 << 3
	notThroughLeaves = 1 << 5
	stopsMotion      = 1<<4 | notThroughLeaves
)

func sturdy(shape []geom.AABB) (bits uint32) {
	rim := []block.Rect{{A0: 0, B0: 0, A1: 1, B1: 2. / 16}, {A0: 0, B0: 14. / 16, A1: 1, B1: 1}, {A0: 0, B0: 0, A1: 2. / 16, B1: 1}, {A0: 14. / 16, B0: 0, A1: 1, B1: 1}}
	for side := geom.Down; side <= geom.East; side++ {
		covers := func(r block.Rect) bool { return block.Covers(r, side, shape, nil) }
		if covers(block.Whole) {
			bits |= 1 << (uint(side) * 3)
		}
		middle := block.Rect{A0: 7. / 16, B0: 0, A1: 9. / 16, B1: 10. / 16}
		if side <= geom.Up {
			middle.B0, middle.B1 = 7./16, 9./16
		}
		if covers(middle) {
			bits |= 2 << (uint(side) * 3)
		}
		if !slices.ContainsFunc(rim, func(r block.Rect) bool { return !covers(r) }) {
			bits |= 4 << (uint(side) * 3)
		}
	}
	return bits
}

// New builds the version. Names and rules are those of the real blocks, numbers of blocks and states are not.
func New() *registry.Data {
	d := &registry.Data{
		Version: registry.Version{Name: "test", Protocol: 779, Data: 5141},
		Reg:     map[key.Key]*registry.Registry{}, Tags: map[key.Key]map[key.Key][]registry.ID{}, Enums: map[string][]string{},
		LevelEvents: map[string]registry.LevelEvent{}, Shapes: [][]geom.AABB{nil}, StateBits: 15, BiomeBits: 1, BiomeSize: 4096,
	}
	Register(d, "fluid", "empty", "water", "lava")
	addFluids(d)
	addBlocks(d)
	addTags(d)
	addWorlds(d)
	addRest(d)
	return d
}

// Register adds a registry with entries of the default namespace.
func Register(d *registry.Data, name string, entries ...string) *registry.Registry {
	r := &registry.Registry{Name: key.MC(name), ByKey: map[key.Key]registry.ID{}}
	for i, e := range entries {
		r.Keys = append(r.Keys, key.MC(e))
		r.ByKey[r.Keys[i]] = registry.ID(i)
	}
	d.Reg[r.Name] = r
	return r
}

func addFluids(d *registry.Data) {
	d.Fluids = []registry.FluidState{{}}
	for id := registry.ID(1); id <= 2; id++ {
		d.Fluids = append(d.Fluids, registry.FluidState{Fluid: id, Amount: 8, Source: true, Height: 8. / 9})
		for amount := uint8(7); amount > 0; amount-- {
			d.Fluids = append(d.Fluids, registry.FluidState{Fluid: id, Amount: amount, Height: float32(amount) / 9})
		}
		d.Fluids = append(d.Fluids, registry.FluidState{Fluid: id, Amount: 8, Falling: true, Height: 8. / 9})
	}
}

const statesOfFluid = 9 // source, seven levels, falling

func property(spec string) registry.Property {
	name, values, listed := strings.Cut(spec, ":")
	p := registry.Property{Name: name, Values: []string{"true", "false"}}
	if !listed {
		return p
	}
	if list, ok := valueLists[values]; ok {
		values = list
	}
	low, high, span := strings.Cut(values, "-")
	if !span || strings.Contains(values, "/") {
		p.Values = strings.Split(values, "/")
		return p
	}
	p.Values = nil
	from, _ := strconv.Atoi(low)
	to, _ := strconv.Atoi(high)
	for i := from; i <= to; i++ {
		p.Values = append(p.Values, strconv.Itoa(i))
	}
	return p
}

// usual is the value a property has by default.
func usual(p *registry.Property) string {
	for _, v := range []string{"false", "north", "none", "normal", "single", "left"} {
		if slices.Contains(p.Values, v) {
			return v
		}
	}
	return p.Values[0]
}

func addBlocks(d *registry.Data) {
	var names, items, entities []string
	items = append(items, "air")
	type spec struct {
		info  registry.Block
		state registry.StateInfo
		form  string
		water bool
		firm  bool // every face holds things, whatever the shape
		fluid bool
	}
	var specs []spec
	itemOf := map[string]string{}
	for line := range strings.Lines(strings.TrimSpace(catalog)) {
		f := strings.Fields(line)
		s := spec{form: f[2]}
		names = append(names, f[0])
		itemOf[f[0]] = f[0]
		b := &s.info
		b.Key, b.Class, b.Friction, b.Speed, b.Jump, b.Entity = key.MC(f[0]), f[1], 0.6, 1, 1, registry.None
		b.Extra = map[string]any{}
		b.Loot = "minecraft:blocks/" + key.Key(f[0])
		standard := words{}
		for _, o := range f[3:] {
			name, value, has := strings.Cut(o, "=")
			n, _ := strconv.ParseFloat(value, 32)
			first, second, _ := strings.Cut(value, "/")
			low, _ := strconv.Atoi(first)
			high, _ := strconv.Atoi(second)
			switch {
			case name == "hard":
				s.state.Hardness = float32(n)
				b.Resistance = max(b.Resistance, float32(n))
			case name == "blast":
				b.Resistance = float32(n)
			case name == "push":
				s.state.Push = uint8(n)
			case name == "light":
				s.state.Light = uint8(n)
			case name == "damp":
				s.state.Dampening = uint8(n)
			case name == "burns":
				b.IgniteOdds, b.BurnOdds = uint8(low), uint8(high)
				s.state.Flags |= registry.IgnitedByLava
			case name == "xp":
				b.XPMin, b.XPMax = int32(low), int32(high)
			case name == "item":
				itemOf[f[0]] = value
			case name == "entity":
				if !slices.Contains(entities, value) {
					entities = append(entities, value)
				}
				b.Entity = registry.ID(slices.Index(entities, value))
			case name == "tool":
				s.state.Flags |= registry.NeedsTool
			case name == "random":
				s.state.Flags |= registry.TicksRandomly
			case name == "replaceable":
				s.state.Flags |= registry.Replaceable
			case name == "signal":
				s.state.Flags |= registry.SignalSource
			case name == "measured":
				s.state.Flags |= registry.AnalogOutput
			case name == "water":
				s.water = true
			case name == "fluid":
				s.fluid = true
				s.state.Flags |= registry.Liquid
			case name == "firm":
				s.firm = true
			case name == "sticky":
				b.Extra["isSticky"] = true
			case name == "ticks":
				b.Extra["ticksToStayPressed"] = n
			case name == "weight":
				b.Extra["maxWeight"] = n
			case name == "concrete", name == "potted":
				b.Extra[name] = "minecraft:" + value
			case name == "candle":
				b.Extra["candleBlock"] = "minecraft:" + value
			case name == "default":
				for _, part := range strings.Split(value, "/") {
					p, v, _ := strings.Cut(part, ":")
					standard[p] = v
				}
			case !has:
				b.Props = append(b.Props, property(o))
			default:
				panic("blocktest: no option " + o)
			}
		}
		b.Extra["type"] = map[string]any{"canOpenByHand": f[0] != "iron_door", "canButtonBeActivatedByArrows": f[0] == "oak_button", "pressurePlateSensitivity": "mobs"}
		slices.SortFunc(b.Props, func(x, y registry.Property) int { return strings.Compare(x.Name, y.Name) })
		stride := int32(1)
		for i := len(b.Props) - 1; i >= 0; i-- {
			b.Props[i].Stride = stride
			stride *= int32(len(b.Props[i].Values))
		}
		b.First = registry.State(len(d.States))
		b.Default = b.First
		for i := range b.Props {
			v := usual(&b.Props[i])
			if standard[b.Props[i].Name] != "" {
				v = standard[b.Props[i].Name]
			}
			b.Default, _ = b.With(b.Default, b.Props[i].Name, v)
		}
		for n := range registry.State(stride) {
			info := s.state
			info.Block = registry.ID(len(specs))
			v := words{}
			for i := range b.Props {
				v[b.Props[i].Name] = b.Props[i].Values[b.Index(b.First+n, i)]
			}
			shape, flags := form(s.form, v)
			info.Flags |= flags
			info.Collision = uint16(len(d.Shapes))
			info.Outline = info.Collision
			if flags&registry.SolidRender != 0 {
				info.View = info.Collision
			}
			if slices.Contains([]string{"slab", "stairs", "low15", "snow"}, s.form) {
				info.Flags |= registry.ShapesLight
				info.Occlusion = info.Collision
			}
			info.Sturdy = sturdy(shape)
			if s.firm {
				info.Sturdy = 1<<18 - 1
			}
			if s.form == "leaves" {
				info.Sturdy = 0
			}
			d.Shapes = append(d.Shapes, shape)
			if s.form == "none" && f[0] != "water" && f[0] != "lava" {
				info.Outline = uint16(len(d.Shapes))
				d.Shapes = append(d.Shapes, []geom.AABB{box(2, 0, 2, 14, 2, 14)})
			}
			if flags&registry.SolidRender != 0 {
				info.Dampening = 15
			}
			if s.fluid {
				level, _ := strconv.Atoi(v["level"])
				base := 1
				if f[0] == "lava" {
					base += statesOfFluid
					info.Flags |= registry.FluidTicksRandomly
				}
				info.Fluid = uint16(base + min(level, 8))
				d.Fluids[info.Fluid].Block = b.First + registry.State(slices.Index(b.Props[0].Values, strconv.Itoa(min(level, 8))))
			}
			if s.water || v["waterlogged"] == "true" {
				info.Fluid = 1
			}
			if info.Flags&registry.Air == 0 {
				info.Heightmaps = onSurface
			}
			if info.Flags&solid != 0 {
				info.Heightmaps |= onOceanFloor
			}
			if info.Flags&solid != 0 || info.Fluid != 0 {
				info.Heightmaps |= stopsMotion
			}
			if s.form == "leaves" {
				info.Heightmaps &^= notThroughLeaves
			}
			if v["lit"] == "false" {
				info.Light = 0
			}
			d.States = append(d.States, info)
		}
		specs = append(specs, s)
	}
	for _, n := range names {
		if it := itemOf[n]; it != "none" && !slices.Contains(items, it) {
			items = append(items, it)
		}
	}
	items = append(items, "bucket", "water_bucket", "lava_bucket", "powder_snow_bucket", "flint_and_steel", "fire_charge", "bone_meal", "shears", "glass_bottle",
		"honey_bottle", "potion", "ender_eye", "ink_sac", "glow_ink_sac", "red_dye", "honeycomb", "diamond_pickaxe", "iron_axe", "iron_shovel", "apple", "book", "trial_key",
		"written_book", "music_disc_13", "emerald_block", "emerald", "hay_block", "wheat", "map", "filled_map", "shield", "splash_potion")
	Register(d, "block", names...)
	r := Register(d, "item", items...)
	Register(d, "block_entity_type", entities...)
	d.Items = make([]registry.Item, len(items))
	for i := range d.Items {
		d.Items[i] = registry.Item{Key: r.Keys[i], Block: registry.None, Remainder: registry.None, Entity: registry.None, Dye: registry.None}
	}
	for i := range specs {
		b := specs[i].info
		b.Item = r.ID(key.MC(itemOf[names[i]]))
		if b.Item == registry.None {
			b.Item = 0
		} else if it := &d.Items[b.Item]; it.Block == registry.None {
			it.Block = registry.ID(i)
		}
		d.Blocks = append(d.Blocks, b)
	}
	d.Items[0].Block = 0
	extra(d, "melon_stem", "fruit", "melon")
	extra(d, "melon_stem", "attachedStem", "attached_melon_stem")
	extra(d, "attached_melon_stem", "stem", "melon_stem")
	extra(d, "attached_melon_stem", "fruit", "melon")
	extra(d, "chorus_flower", "plant", "chorus_plant")
	extra(d, "tube_coral", "deadBlock", "dead_tube_coral")
	for spike, rock := range map[string]key.Key{"pointed_dripstone": "minecraft:dripstone_block", "icicle": "minecraft:packed_ice", "sulfur_spike": "minecraft:sulfur"} {
		d.Blocks[d.ID("minecraft:block", key.MC(spike))].Extra["blockToGrowOn"] = float64(d.Blocks[d.ID("minecraft:block", rock)].Default)
	}
	for _, name := range []string{"grass_block", "mycelium", "dirt_path", "farmland"} {
		extra(d, name, "baseBlock", "dirt")
	}
	d.Blocks[d.ID("minecraft:block", "minecraft:kelp")].Extra["growPerTickProbability"] = 0.14
	d.Items[d.ID("minecraft:item", "minecraft:iron_axe")].Transformer = "axe"
	d.Items[d.ID("minecraft:item", "minecraft:honeycomb")].Transformer = "honeycomb"
	d.Enums["DyeColor"] = []string{"WHITE", "RED"}
	d.Items[d.ID("minecraft:item", "minecraft:red_dye")].Dye = 1
	var changes []registry.BlockChange
	for i, name := range []key.Key{"minecraft:exposed_copper", "minecraft:weathered_copper", "minecraft:oxidized_copper", "minecraft:exposed_copper_door"} {
		young := []key.Key{"minecraft:copper_block", "minecraft:exposed_copper", "minecraft:weathered_copper", "minecraft:copper_door"}[i]
		changes = append(changes, registry.BlockChange{From: d.ID("minecraft:block", name), To: d.Blocks[d.ID("minecraft:block", young)].Default, KeepProperties: true})
	}
	slices.SortFunc(changes, func(a, b registry.BlockChange) int { return int(a.From - b.From) })
	d.LevelEvents["PARTICLES_SCRAPE"] = registry.LevelEvent{Number: 3005}
	d.Transforms = []registry.Transform{{Tool: "axe", Changes: changes, LevelEvent: registry.LevelEvent{Number: 3005}, Sound: registry.None, ConsumesItem: true, Damage: 1}}
	d.Dispense = make([]registry.Dispense, len(d.Items))
	for i := range d.Dispense {
		kinds := []string{"drop_item"}
		switch d.Items[i].Key {
		case "minecraft:water_bucket", "minecraft:lava_bucket":
			kinds = []string{"empty_bucket", "drop_item"}
		case "minecraft:bucket":
			kinds = []string{"fill_bucket", "drop_item"}
		case "minecraft:flint_and_steel":
			kinds = []string{"ignite"}
		case "minecraft:bone_meal":
			kinds = []string{"grow_plant"}
		case "minecraft:tnt":
			kinds = []string{"spawn_tnt"}
		case "minecraft:shears":
			kinds = []string{"shear"}
		case "minecraft:fire_charge":
			kinds = []string{"shoot_projectile"}
		}
		d.Dispense[i].Kinds = kinds
	}
	d.Composts = []registry.Compost{{Item: d.ID("minecraft:item", "minecraft:wheat_seeds"), Chance: 0.3}}
}

func extra(d *registry.Data, name, field, value string) {
	d.Blocks[d.ID("minecraft:block", key.MC(name))].Extra[field] = "minecraft:" + value
}

const tagList = `
air: air
dirt: dirt coarse_dirt grass_block mycelium
sand: sand
supports_vegetation: #dirt farmland
supports_crops: farmland
supports_stem_crops: farmland
supports_cactus: #sand
supports_sugar_cane: #dirt #sand
supports_bamboo: #sand #dirt bamboo bamboo_sapling gravel
supports_nether_wart: soul_sand
supports_dry_vegetation: #sand #dirt
supports_chorus_flower: end_stone
supports_chorus_plant: end_stone
supports_cocoa: oak_log
supports_big_dripleaf: #dirt
supports_small_dripleaf: soul_soil
supports_wither_rose: #dirt
support_override_cactus_flower: cactus farmland
grows_crops: farmland
maintains_farmland: wheat beetroots melon_stem attached_melon_stem moving_piston oak_fence_gate
logs: oak_log
leaves: oak_leaves
flowers: dandelion poppy
prevents_nearby_leaf_decay: #logs
walls: cobblestone_wall
fences: oak_fence nether_brick_fence
wooden_fences: oak_fence
fence_gates: oak_fence_gate
unstable_bottom_center: #fence_gates
wall_post_override: torch redstone_torch tripwire oak_sign stone_pressure_plate
soul_fire_base_blocks: soul_sand soul_soil
infiniburn_overworld: netherrack magma_block
infiniburn_nether: netherrack magma_block
enables_bubble_column_drag_down: magma_block
enables_bubble_column_push_up: soul_sand
cannot_support_snow_layer: ice barrier
support_override_snow_layer: honey_block soul_sand
overrides_mushroom_light_requirement: mycelium crimson_nylium
snow: snow snow_block powder_snow
ice: ice frosted_ice blue_ice
beacon_base_blocks: iron_block
rails: rail powered_rail detector_rail
beds: white_bed
jukebox_containers: chest trapped_chest
`

func addTags(d *registry.Data) {
	tags := map[key.Key][]registry.ID{}
	for line := range strings.Lines(strings.TrimSpace(tagList)) {
		name, list, _ := strings.Cut(line, ":")
		var ids []registry.ID
		for _, entry := range strings.Fields(list) {
			if other, ok := strings.CutPrefix(entry, "#"); ok {
				ids = append(ids, tags[key.MC(other)]...)
				continue
			}
			id := d.ID("minecraft:block", key.MC(entry))
			if id == registry.None {
				panic(fmt.Sprintf("blocktest: tag %s has no block %s", name, entry))
			}
			ids = append(ids, id)
		}
		slices.Sort(ids)
		tags[key.MC(name)] = slices.Compact(ids)
	}
	d.Tags["minecraft:block"] = tags
	d.Tags["minecraft:item"] = map[key.Key][]registry.ID{
		"minecraft:bookshelf_books": {d.ID("minecraft:item", "minecraft:book")}, "minecraft:breaks_decorated_pots": {d.ID("minecraft:item", "minecraft:iron_axe")},
		"minecraft:noteblock_top_instruments": {d.ID("minecraft:item", "minecraft:dragon_head")},
		"minecraft:axes":                      {d.ID("minecraft:item", "minecraft:iron_axe")}, "minecraft:shovels": {d.ID("minecraft:item", "minecraft:iron_shovel")},
		"minecraft:douses_campfires": {d.ID("minecraft:item", "minecraft:iron_shovel")},
	}
	d.Tags["minecraft:fluid"] = map[key.Key][]registry.ID{"minecraft:water": {1}, "minecraft:lava": {2}}
}

func addWorlds(d *registry.Data) {
	Register(d, "dimension_type", "overworld", "the_nether")
	biomes := Register(d, "worldgen/biome", "plains", "snowy_plains", "desert")
	climate := func(rain bool, warmth float32) *nbt.Compound {
		return nbt.NewCompound().PutBool("has_precipitation", rain).Put("temperature", warmth).Put("attributes", nbt.NewCompound())
	}
	biomes.Values = []*nbt.Compound{climate(true, 0.8), climate(true, 0), climate(false, 2)}
}

// documents are files of the version, with the attributes that no registry holds.
var documents = map[string]string{
	"data/minecraft/dimension_type/overworld.json": `{"infiniburn": "#minecraft:infiniburn_overworld", "timelines": ["minecraft:day"], "attributes": {
		"minecraft:gameplay/bed_rule": {"can_sleep": "when_dark"}, "minecraft:gameplay/respawn_anchor_works": false}}`,
	"data/minecraft/dimension_type/the_nether.json": `{"infiniburn": "#minecraft:infiniburn_nether", "attributes": {
		"minecraft:gameplay/bed_rule": {"can_sleep": "never", "destroy_on_use": true}, "minecraft:gameplay/fast_lava": true,
		"minecraft:gameplay/respawn_anchor_works": true, "minecraft:gameplay/water_evaporates": {"modifier": "or", "argument": true}}}`,
	"data/minecraft/timeline/day.json": `{"period_ticks": 24000, "tracks": {
		"minecraft:gameplay/bees_stay_in_hive": {"modifier": "or", "keyframes": [{"ticks": 12542, "value": true}, {"ticks": 23460, "value": false}]},
		"minecraft:gameplay/creaking_active": {"modifier": "or", "keyframes": [{"ticks": 12600, "value": true}, {"ticks": 23401, "value": false}]},
		"minecraft:gameplay/eyeblossom_open": {"keyframes": [{"ticks": 12600, "value": true}, {"ticks": 23401, "value": false}]},
		"minecraft:gameplay/turtle_egg_hatch_chance": {"ease": "constant", "modifier": "maximum", "keyframes": [{"ticks": 21062, "value": 1}, {"ticks": 21905, "value": 0.002}]}}}`,
}

func addRest(d *registry.Data) {
	kinds := Register(d, "entity_type", "falling_block", "tnt", "item", "player", "cow", "arrow", "minecart", "oak_boat", "trident", "stray", "snow_golem", "iron_golem", "fishing_bobber", "ominous_item_spawner")
	classes := []string{"FallingBlockEntity", "PrimedTnt", "ItemEntity", "Player", "Cow", "Arrow", "Minecart", "Boat", "ThrownTrident", "Stray", "SnowGolem", "IronGolem", "FishingHook", "OminousItemSpawner"}
	d.Categories = []registry.Category{{Name: "misc", Friendly: true}, {Name: "monster"}}
	for i, k := range kinds.Keys {
		d.Entities = append(d.Entities, registry.EntityType{Key: k, Class: classes[i], Width: 0.98, Height: 0.98, Eye: 0.5})
	}
	d.Entities[kinds.ID("minecraft:stray")].Category = 1
	d.Tags["minecraft:entity_type"] = map[key.Key][]registry.ID{"minecraft:arrows": {kinds.ID("minecraft:arrow")}, "minecraft:boat": {kinds.ID("minecraft:oak_boat")}, "minecraft:does_not_break_brittle_ice": {kinds.ID("minecraft:stray")}, "minecraft:impact_projectiles": {kinds.ID("minecraft:arrow")}}
	Register(d, "sound_event", "block.lever.click", "block.piston.extend", "block.piston.contract", "entity.generic.explode", "item.book.put", "ui.cartography_table.take_result", "block.note_block.harp", "block.dried_ghast.place", "block.dried_ghast.place_in_water", "block.conduit.attack.target")
	Register(d, "particle_type", "explosion", "explosion_emitter", "note")
	for i, name := range []string{"PARTICLES_AND_SOUND_DESTROY_BLOCK", "LAVA_FIZZ", "REDSTONE_TORCH_BURNOUT", "PARTICLES_AND_SOUND_PLANT_GROWTH", "COMPOSTER_FILL", "SOUND_EXTINGUISH_FIRE",
		"SOUND_DISPENSER_DISPENSE", "SOUND_DISPENSER_FAIL", "SOUND_DISPENSER_PROJECTILE_LAUNCH", "PARTICLES_SHOOT_SMOKE", "PARTICLES_DESTROY_PROGRESS",
		"PARTICLES_AND_SOUND_DESTROY_PROGRESS"} {
		d.LevelEvents[name] = registry.LevelEvent{Number: int32(1500 + i)}
	}
	d.Files = func(path string) ([]byte, bool) {
		doc, ok := documents[path]
		return []byte(doc), ok
	}
	d.Dir = func(string) []string { return nil }
}
