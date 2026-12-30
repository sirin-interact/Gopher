// Package mini is a very small server for tests: real login, codec and chunks around a flat world of a few blocks.
package mini

import (
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// Block states of the small version.
const (
	Air registry.State = iota
	Stone
	Dirt
	Chest
	Bedrock
	Water
)

// Items of the small version.
const (
	StoneItem registry.ID = 1 + iota
	DirtItem
	ChestItem
	SwordItem
)

const (
	bottom   = -64
	sections = 24
	// Ground is the lowest free layer of the world.
	Ground = 1
)

// Newest is the protocol of the latest version that Data knows.
const Newest = 779

// versions are what Data can return, by protocol.
var versions = map[int32]registry.Version{
	774: {Name: "1.21.11", Protocol: 774, Data: 4671}, 775: {Name: "26.1.2", Protocol: 775, Data: 4790}, 776: {Name: "26.2", Protocol: 776, Data: 4903},
	777: {Name: "26.3", Protocol: 777, Data: 5023}, Newest: {Name: "26.4.1", Protocol: Newest, Data: 5141},
}

// builtIn and synced list the registries that packets refer to, with a few entries each.
const builtIn = `
block air stone dirt chest bedrock water
item air stone dirt chest diamond_sword
entity_type player pig item
block_entity_type chest
data_component_type custom_name max_stack_size damage enchantments
data_component_predicate_type damage
consume_effect_type apply_effects
mob_effect speed
sound_event block.stone.break
stat_type mined
custom_stat jump
particle_type dust poof block
slot_display empty item_stack
recipe_display stonecutter
recipe_book_category stonecutter
command_argument_type word integer entity
command_suggestion_type ask_server literal
attribute movement_speed
potion water
villager_type plains
villager_profession none
context_key_set empty
map_decoration_type player
menu generic_9x3
fluid empty water
`

const synced = `
worldgen/biome plains desert
dimension_type overworld the_nether
damage_type fall
chat_type chat
world_clock overworld
timeline day
enchantment sharpness
banner_pattern creeper
jukebox_song cat
trim_pattern coast
trim_material gold
painting_variant kebab
block_transformer axe
instrument ponder_goat_horn
wolf_variant pale
wolf_sound_variant classic
pig_variant cold temperate
pig_sound_variant classic
cow_variant cold
cow_sound_variant classic
chicken_variant cold
chicken_sound_variant classic
zombie_nautilus_variant warm
frog_variant cold
cat_variant tabby
cat_sound_variant classic
decorated_pot_pattern angler
dialog server_links
`

// olderArguments take the place of the argument types before 26.4.
const olderArguments = "command_argument_type brigadier:string brigadier:integer entity resource"

// olderConstants are the enums that had another order before a protocol, the oldest first.
var olderConstants = []struct {
	before     int32
	name, list string
}{
	{777, "ServerboundPlayerActionPacket$Action", "START_DESTROY_BLOCK ABORT_DESTROY_BLOCK STOP_DESTROY_BLOCK DROP_ALL_ITEMS DROP_ITEM RELEASE_USE_ITEM" +
		" SWAP_ITEM_WITH_OFFHAND STAB"},
	{779, "ServerboundPlayerActionPacket$Action", "START_DESTROY_BLOCK CHANGE_DESTROY_DIRECTION ABORT_DESTROY_BLOCK STOP_DESTROY_BLOCK DROP_ALL_ITEMS" +
		" DROP_ITEM RELEASE_USE_ITEM SWAP_ITEM_WITH_OFFHAND STAB"},
	{775, "ServerboundClientCommandPacket$Action", "PERFORM_RESPAWN REQUEST_STATS"},
}

// olderAnimations are the numbers before 26.3, which have a gap.
var olderAnimations = []string{"SWING_MAIN_HAND", "", "WAKE_UP", "SWING_OFF_HAND", "CRITICAL_HIT", "MAGIC_CRITICAL_HIT"}

// constants are the enums that packets send by number, in the order of 26.4.1.
var constants = map[string]string{
	"ServerboundPlayerActionPacket$Action": "START_DESTROY_BLOCK CHANGE_DESTROY_DIRECTION ABORT_DESTROY_BLOCK STOP_DESTROY_BLOCK DROP_ALL_ITEMS" +
		" DROP_ITEM RELEASE_USE_ITEM CANCEL_USE_ITEM SWAP_ITEM_WITH_OFFHAND STAB",
	"ServerboundPlayerCommandPacket$Action": "STOP_SLEEPING START_SPRINTING STOP_SPRINTING START_RIDING_JUMP STOP_RIDING_JUMP OPEN_INVENTORY START_FALL_FLYING",
	"ServerboundClientCommandPacket$Action": "PERFORM_RESPAWN REQUEST_STATS REQUEST_GAMERULE_VALUES",
	"ServerboundResourcePackPacket$Action":  "SUCCESSFULLY_LOADED DECLINED FAILED_DOWNLOAD ACCEPTED DOWNLOADED INVALID_URL FAILED_RELOAD DISCARDED",
	"ClientboundPlayerInfoUpdatePacket$Action": "ADD_PLAYER INITIALIZE_CHAT UPDATE_GAME_MODE UPDATE_LISTED UPDATE_LATENCY UPDATE_DISPLAY_NAME" +
		" UPDATE_LIST_ORDER UPDATE_HAT",
	"ClientboundBossEventPacket$OperationType": "ADD REMOVE UPDATE_PROGRESS UPDATE_NAME UPDATE_STYLE UPDATE_PROPERTIES",
	"ClientboundAnimatePacket":                 "WAKE_UP CRITICAL_HIT MAGIC_CRITICAL_HIT",
	"SoundSource":                              "MASTER MUSIC RECORDS WEATHER BLOCKS HOSTILE NEUTRAL PLAYERS AMBIENT VOICE UI",
	"EquipmentSlot":                            "MAINHAND OFFHAND FEET LEGS CHEST HEAD BODY SADDLE",
	"BossEvent$BossBarColor":                   "PINK BLUE RED GREEN YELLOW PURPLE WHITE",
	"BossEvent$BossBarOverlay":                 "PROGRESS NOTCHED_6 NOTCHED_10 NOTCHED_12 NOTCHED_20",
	"ObjectiveCriteria$RenderType":             "INTEGER HEARTS",
	"EntityDataSerializer":                     "byte int optional_component boolean pig_variant item_stack",
}

// Data returns the version with a protocol, but only a handful of its blocks, items and entities.
func Data(protocol int32) *registry.Data {
	d := &registry.Data{
		Version: versions[protocol],
		Reg:     map[key.Key]*registry.Registry{}, Enums: map[string][]string{}, Packets: layout.PacketNames(protocol),
		StateBits: 3, BiomeBits: 1, BiomeSize: 4096,
		LevelEvents:  map[string]registry.LevelEvent{"PARTICLES_AND_SOUND_DESTROY_BLOCK": {Number: 2001}},
		EntityEvents: map[string]registry.EntityEvent{"DEATH": {Number: 3}},
	}
	addRegistries(d, builtIn, false)
	addRegistries(d, synced, true)
	for name, list := range constants {
		d.Enums[name] = strings.Fields(list)
	}
	if protocol < Newest {
		d.BiomeSize = 64
		addRegistries(d, olderArguments, false)
	}
	maps.DeleteFunc(d.Reg, func(name key.Key, _ *registry.Registry) bool { return !layout.HasRegistry(protocol, name) })
	for _, c := range slices.Backward(olderConstants) {
		if protocol < c.before {
			d.Enums[c.name] = strings.Fields(c.list)
		}
	}
	if protocol < 777 {
		d.Enums["ClientboundAnimatePacket"] = olderAnimations
	}
	for i, height := range []int32{sections * 16, 256} {
		d.Reg["minecraft:dimension_type"].Values[i] = nbt.NewCompound().Put("min_y", int32(i-1)*-bottom).Put("height", height)
	}
	d.Tags = map[key.Key]map[key.Key][]registry.ID{
		"minecraft:block":    {"minecraft:mineable/pickaxe": {1, 4}, "minecraft:mineable/shovel": {2}},
		"minecraft:timeline": {"minecraft:in_overworld": {0}},
	}
	addBlocks(d)
	addItems(d)
	d.Entities = []registry.EntityType{
		{Key: "minecraft:player", Class: "Player", Width: 0.6, Height: 1.8, Fields: entityFields},
		{Key: "minecraft:pig", Class: "Pig", Width: 0.9, Height: 0.9, Fields: append(entityFields[:len(entityFields):len(entityFields)],
			registry.MetaField{Class: "Pig", Name: "DATA_VARIANT_ID", Index: 19, Serializer: 4, Default: []byte{1}})},
		{Key: "minecraft:item", Class: "ItemEntity", Width: 0.25, Height: 0.25, Fields: append(entityFields[:len(entityFields):len(entityFields)],
			registry.MetaField{Class: "ItemEntity", Name: "DATA_ITEM", Index: 8, Serializer: 5, Default: []byte{0}})},
	}
	return d
}

var entityFields = []registry.MetaField{
	{Class: "Entity", Name: "DATA_SHARED_FLAGS_ID", Index: 0, Serializer: 0, Default: []byte{0}},
	{Class: "Entity", Name: "DATA_AIR_SUPPLY_ID", Index: 1, Serializer: 1, Default: []byte{0xAC, 2}},
	{Class: "Entity", Name: "DATA_CUSTOM_NAME", Index: 2, Serializer: 2, Default: []byte{0}},
}

func addRegistries(d *registry.Data, lines string, synced bool) {
	for line := range strings.Lines(strings.TrimSpace(lines)) {
		names := strings.Fields(line)
		r := &registry.Registry{Name: key.MC(names[0]), ByKey: map[key.Key]registry.ID{}, Synced: synced}
		for i, name := range names[1:] {
			k := key.Key(name)
			if !strings.Contains(name, ":") {
				k = key.MC(name)
			}
			r.Keys = append(r.Keys, k)
			r.ByKey[k] = registry.ID(i)
			if synced {
				r.Values = append(r.Values, nbt.NewCompound())
			}
		}
		d.Reg[r.Name] = r
	}
}

func addBlocks(d *registry.Data) {
	const heights = 1<<1 | 1<<3 | 1<<4 | 1<<5
	d.Shapes = [][]geom.AABB{nil, {{Max: geom.Vec3{X: 1, Y: 1, Z: 1}}}}
	d.Fluids = []registry.FluidState{{}, {Fluid: 1, Amount: 8, Source: true, Height: 0.9, Block: Water}}
	solid := registry.StateInfo{Flags: registry.Solid | registry.Occludes, Dampening: 15, Heightmaps: heights, Collision: 1, Outline: 1, Occlusion: 1}
	of := func(hardness float32, flags registry.StateFlag) registry.StateInfo {
		s := solid
		s.Hardness, s.Flags = hardness, s.Flags|flags
		return s
	}
	d.States = []registry.StateInfo{
		{Flags: registry.Air | registry.Replaceable}, of(1.5, registry.NeedsTool), of(0.5, 0), of(2.5, 0), of(-1, 0),
		{Flags: registry.Replaceable, Hardness: 100, Fluid: 1, Heightmaps: 1<<1 | 1<<4 | 1<<5, Dampening: 1},
	}
	for i, k := range d.Reg["minecraft:block"].Keys {
		d.States[i].Block = registry.ID(i)
		d.Blocks = append(d.Blocks, registry.Block{Key: k, First: registry.State(i), Default: registry.State(i), Item: registry.None, Entity: registry.None})
	}
	d.Blocks[Chest].Entity = 0
}

func addItems(d *registry.Data) {
	const stackSize = 1
	for i, k := range d.Reg["minecraft:item"].Keys {
		item := registry.Item{Key: k, Block: d.ID("minecraft:block", k), Remainder: registry.None}
		limit := byte(64)
		if registry.ID(i) == SwordItem {
			limit = 1
		}
		item.Components = []registry.Component{{Type: stackSize, Wire: []byte{limit}}}
		d.Items = append(d.Items, item)
	}
}
