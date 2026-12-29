package versionpack

import (
	"encoding/binary"
	"hash/crc32"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// tables describes a pack: table name, column name, slice with one value per row. A slice of slices is a list column.
type tables map[string]map[string]any

func compound(k string, v any) []byte { return nbt.EncodeNetwork(nil, nbt.NewCompound().Put(k, v)) }

// smallPack is the smallest pack that has every table and column the loader needs.
func smallPack() tables {
	flags := slices.Sorted(maps.Keys(stateFlags))
	return tables{
		"meta": {
			"key":   []string{"id", "protocol", "data_version", "data_pack_format"},
			"value": []string{"26.4.1", "779", "5141", "129.1"},
		},
		"warning": {},
		"registry": {
			"name": []string{"block", "item", "entity_type", "fluid", "sound_event", "attribute", "block_entity_type", "data_component_type", "worldgen/biome", "damage_type", "worldgen/noise", "block_transformer", "potion", "trade_set", "villager_trade", "game_rule", "mob_effect", "game_event"},
			"entries": [][]string{
				{"air", "oak_log", "chest", "creaking_heart"}, {"air", "oak_log"}, {"cow", "villager", "zombie_villager"}, {"empty", "water"},
				{"step", "hit"}, {"max_health"}, {"chest"}, {"max_stack_size"}, {"desert", "plains", "swamp"}, {"fall"}, {"cave"}, {"axe"}, {"water", "awkward"}, {"farmer/level_1"}, {"farmer/1/wheat"}, {"pvp", "max_minecart_speed"}, {"speed", "poison"}, {"step", "shriek"},
			},
			"builtin":    []uint8{1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1},
			"sync_order": []uint8{0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 0, 3, 0, 0, 0, 0, 0, 0},
		},
		"registry_data": {
			"registry": []string{"worldgen/biome", "worldgen/biome", "worldgen/biome", "damage_type", "block_transformer"},
			"entry":    []string{"desert", "plains", "swamp", "fall", "axe"},
			"nbt": [][]byte{
				compound("temperature", float32(2)), compound("temperature", float32(0.8)), compound("temperature", float32(0.8)),
				compound("exhaustion", float32(0)), nbt.EncodeNetwork(nil, nbt.NewList(nbt.String, "strip")),
			},
		},
		"enum": {
			"name": []string{"Pose", "DyeColor", "Direction", "SupportType", "PushReaction", "Heightmap$Types"},
			"values": [][]string{
				{"standing", "sleeping"}, {"white", "brown"}, fixedOrders["Direction"], fixedOrders["SupportType"], fixedOrders["PushReaction"], fixedOrders["Heightmap$Types"],
			},
			"constants": [][]string{{"STANDING", "SLEEPING"}, {"WHITE", "BROWN"}, {"DOWN"}, {"FULL"}, {"NORMAL", "DESTROY"}, {"WORLD_SURFACE_WG"}},
		},
		"constant": {
			"class": []string{"LevelEvent", "LevelEvent", "EntityEvent", "EntityEvent", "ClientboundAnimatePacket", "ClientboundAnimatePacket", "Unrelated"},
			"name":  []string{"PARTICLES_AND_SOUND_DESTROY_BLOCK", "PARTICLES_DESTROY_BLOCK", "EAT_GRASS", "TNT_PRIME", "MAGIC_CRITICAL_HIT", "WAKE_UP", "LARGE"},
			"value": []int32{2001, 2014, 10, 70, 2, 0, -1},
		},
		"mob_category": {
			"name": []string{"creature", "misc"}, "max_per_chunk": []int32{10, -1}, "friendly": []uint8{1, 1}, "persistent": []uint8{1, 1},
			"despawn_distance": []uint8{128, 64}, "no_despawn_distance": []uint8{32, 32},
		},
		"data_serializer": {"name": []string{"byte", "villager_data"}},
		"packet": {
			"state": []string{"play", "play", "login"}, "direction": []string{"clientbound", "clientbound", "serverbound"},
			"name": []string{"add_entity", "bundle_delimiter", "hello"}, "id": []uint8{1, 0, 0},
		},
		"block_sound": {
			"volume": []float32{0, 1}, "pitch": []float32{0, 0.5}, "break": []uint8{0, 1}, "step": []uint8{0, 1}, "place": []uint8{0, 1}, "hit": []uint8{0, 2}, "fall": []uint8{0, 0},
		},
		"spawn_rule": {"entity_types": [][]uint8{{}, {0, 1}}},
		"shape":      {"boxes": [][]float64{{}, {0, 0, 0, 1, 1, 1}, {0, 0, 0, 1, 0.5, 1, 0, 0.5, 0, 1, 1, 0.5}}},
		"property":   {"name": []string{"axis", "waterlogged"}, "values": [][]string{{"x", "y", "z"}, {"true", "false"}}},
		"block": {
			"name": []string{"air", "oak_log", "chest", "creaking_heart"}, "classes": [][]string{{"AirBlock", "Block"}, {"RotatedPillarBlock", "Block"}, {"ChestBlock"}, {"CreakingHeartBlock"}},
			"first_state": []uint8{0, 1, 4, 10}, "state_count": []uint8{1, 3, 6, 1}, "default_state": []uint8{0, 2, 7, 10}, "properties": [][]uint8{{}, {0}, {0, 1}, {}},
			"extra": []string{"", `{"color":"brown","flammable":true}`, "", ""}, "loot_table": []string{"", "blocks/oak_log", "blocks/chest", ""}, "item": []uint8{0, 1, 0, 0}, "block_entity": []uint8{0, 0, 1, 0},
			"explosion_resistance": []float32{0, 2, 2.5, 1}, "friction": []float32{0.6, 0.6, 0.6, 0.6}, "speed_factor": []float32{1, 1, 1, 1}, "jump_factor": []float32{1, 1, 1, 1},
			"bounce_restitution": []float32{0, 0, 0, 0}, "fall_distance_reduction": []float32{0, 0, 0, 0}, "fall_damage_multiplier": []float32{1, 1, 0.2, 1}, "xp_min": []uint8{0, 0, 0, 0}, "xp_max": []uint8{0, 0, 0, 0},
			"offset": []uint8{0, 0, 0, 0}, "max_offset_xz": []float32{0, 0, 0, 0}, "max_offset_y": []float32{0, 0, 0, 0}, "ignite_odds": []uint8{0, 5, 0, 0}, "burn_odds": []uint8{0, 5, 0, 0}, "dynamic_shape": []uint8{0, 0, 0, 0},
		},
		"state_flag": {"name": flags},
		"state": {
			"flags": repeat(11, uint32(1)<<slices.Index(flags, "can_occlude")|1<<slices.Index(flags, "solid")), "destroy_speed": repeat(11, float32(2)), "sturdy": repeat(11, uint32(0x3ffff)),
			"light": repeat(11, uint8(0)), "dampening": repeat(11, uint8(15)), "push": repeat(11, uint8(0)), "map_color": repeat(11, uint8(13)), "instrument": repeat(11, uint8(4)),
			"collision": repeat(11, uint8(1)), "outline": repeat(11, uint8(1)), "occlusion": repeat(11, uint8(1)), "support": repeat(11, uint8(1)), "interaction": repeat(11, uint8(0)), "visual": repeat(11, uint8(2)),
			"heightmaps": repeat(11, uint8(0b111111)),
			"fluid":      repeat(11, uint8(0)), "sound": repeat(11, uint8(1)), "spawn_rule": repeat(11, uint8(1)),
			"rotate_cw90": []uint8{0, 3, 2, 1, 4, 5, 6, 7, 8, 9, 10}, "mirror_lr": []uint8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "mirror_fb": []uint8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		},
		"fluid_state": {
			"fluid": []uint8{0, 1}, "amount": []uint8{0, 8}, "source": []uint8{0, 1}, "falling": []uint8{0, 0}, "height": []float32{0, 0.875}, "block_state": []uint8{0, 0},
		},
		"component_value": {"type": []uint8{0, 0}, "wire": [][]byte{{64}, {16}}},
		"item":            {"name": []string{"air", "oak_log"}, "block": []uint8{0, 2}, "craft_remainder": []uint8{0, 1}, "components": [][]uint8{{0}, {1}}, "entity": []uint8{0, 1}, "dye": []uint8{0, 2}, "transformer": []string{"", "axe"}},
		"entity_type": {
			"name": []string{"cow", "villager", "zombie_villager"}, "classes": [][]string{{"Cow"}, {"Villager"}, {"ZombieVillager"}}, "category": []uint8{0, 1, 0},
			"width": []float32{0.9, 0.6, 0.6}, "height": []float32{1.4, 1.95, 1.95}, "eye_height": []float32{1.3, 1.62, 1.74},
			"tracking_range": []uint8{10, 10, 8}, "update_interval": []uint32{3, 3, math.MaxInt32}, "fire_immune": []uint8{0, 0, 0}, "summonable": []uint8{1, 1, 1}, "immune_blocks": [][]uint8{{}, {1, 3}, {}},
			"loot_table": []string{"entities/cow", "", ""}, "spawn_placement": []string{"on_ground", "", ""}, "spawn_heightmap": []string{"MOTION_BLOCKING", "", ""},
			"spawn_far": []uint8{1, 1, 0}, "peaceful": []uint8{1, 1, 0},
		},
		"entity_attachment": {
			"entity_type": []uint8{0, 0, 1}, "attachment": []string{"passenger", "name_tag", "vehicle"}, "x": []float64{0, 0, 0}, "y": []float64{1.4, 1.5, 0.6}, "z": []float64{0, 0, 0.1},
		},
		"accessor": {
			"owner": []string{"Entity", "Villager", "ZombieVillager"}, "name": []string{"FLAGS", "DATA", "DATA"}, "id": []uint8{0, 1, 1}, "serializer": []uint8{0, 1, 1},
		},
		"entity_data": {
			"entity_type": []uint8{0, 1, 1, 2, 2}, "accessor": []uint8{0, 1, 0, 0, 2}, "wire": [][]byte{{0}, {2, 0, 1}, {0}, {0}, {}}, "random": []uint8{0, 0, 0, 0, 1},
		},
		"entity_attribute": {"entity_type": []uint8{0}, "attribute": []uint8{0}, "base": []float64{10}},
		"attribute":        {"name": []string{"max_health"}, "default": []float64{20}, "min": []float64{1}, "max": []float64{1024}, "synced": []uint8{1}},
		"entity_pose": {
			"entity_type": []uint8{0, 0}, "pose": []uint8{0, 1}, "baby": []uint8{1, 0}, "width": []float32{0.45, 0.2}, "height": []float32{0.7, 0.2}, "eye_height": []float32{0.665, 0.2},
		},

		"game_rule": {
			"name": []string{"pvp", "max_minecart_speed"}, "type": []string{"boolean", "integer"}, "default": []uint8{1, 8}, "min": []uint8{0, 1}, "max": []uint16{1, 1000},
			"features": [][]string{{}, {"minecart_improvements"}},
		},
		"game_event": {"name": []string{"step", "shriek"}, "radius": []uint8{16, 32}, "vibration_frequency": []uint8{1, 0}},
		"mob_effect": {
			"name": []string{"speed", "poison"}, "category": []string{"beneficial", "harmful"}, "instant": []uint8{0, 0}, "color": []uint32{3402751, 8889187},
			"tick_period": [][]uint8{{0, 0}, {25, 12}}, "sound_on_added": []uint8{0, 1},
		},
		"mob_effect_modifier": {"effect": []uint8{0}, "attribute": []uint8{0}, "id": []string{"effect.speed"}, "amount": []float64{0.2}, "operation": []uint8{2}},
		"potion":              {"name": []string{"water", "awkward"}},
		"potion_effect": {
			"potion": []uint8{1}, "effect": []uint8{1}, "amplifier": []uint8{1}, "duration": []uint16{432}, "ambient": []uint8{0}, "visible": []uint8{1}, "icon": []uint8{1},
		},
		"fuel":         {"item": []uint8{1}, "ticks": []uint16{300}, "ticks_fast": []uint8{150}, "speed": []float32{1}, "speed_fast": []float32{2}},
		"compostable":  {"item": []uint8{1}, "chance": []float32{0.3}},
		"brewing_fuel": {"item": []uint8{1}, "uses": []uint8{20}, "speed": []float32{1}},
		"brewing":      {"container": []uint8{0, 1}, "potion": []uint8{1, 0}, "reagent": []uint8{1, 1}, "result_container": []uint8{0, 0}, "result_potion": []uint8{2, 0}},
		"dispense": {
			"item": []uint8{0, 1}, "kinds": [][]string{{"drop_item"}, {"shoot_projectile", "drop_item"}}, "power": []float32{0, 1.1}, "uncertainty": []float32{0, 6},
			"scale": []float32{0, 0.7}, "offset_y": []float32{0, 0.1}, "sound": []uint8{0, 2},
		},
		"block_transform_entry": {
			"tool": []string{"axe", "axe"}, "entry": []uint8{0, 1}, "type": []string{"default", "copper_chest"}, "sound": []uint8{1, 0}, "level_event": []uint16{0, 3005}, "disallowed_faces": []uint8{1, 0},
			"loot_table": []string{"till/rooted_dirt", ""}, "drop_strategy": []string{"clicked_face", ""}, "update_from_neighbors": []uint8{0, 1}, "consume_item": []uint8{1, 1}, "item_damage": []uint8{1, 1},
		},
		"block_transform": {
			"tool": []string{"axe", "axe", "axe"}, "entry": []uint8{0, 1, 0}, "from": []uint8{1, 2, 3}, "to_state": []uint8{0, 10, 2}, "copy_properties": []uint8{1, 1, 0}, "needs_air_above": []uint8{0, 0, 1},
		},
	}
}

func repeat[T any](n int, v T) []T { return slices.Repeat([]T{v}, n) }

type packWriter struct {
	out     []byte
	strings []string
}

func (w *packWriter) align() int {
	for len(w.out)%8 != 0 {
		w.out = append(w.out, 0)
	}
	return len(w.out)
}

func (w *packWriter) intern(s string) uint32 {
	i := slices.Index(w.strings, s)
	if i < 0 {
		i = len(w.strings)
		w.strings = append(w.strings, s)
	}
	return uint32(i)
}

func (w *packWriter) value(v reflect.Value) kind {
	le := binary.LittleEndian
	switch x := v.Interface().(type) {
	case uint8:
		w.out = append(w.out, x)
		return kindU8
	case uint16:
		w.out = le.AppendUint16(w.out, x)
		return kindU16
	case uint32:
		w.out = le.AppendUint32(w.out, x)
		return kindU32
	case int32:
		w.out = le.AppendUint32(w.out, uint32(x))
		return kindI32
	case int64:
		w.out = le.AppendUint64(w.out, uint64(x))
		return kindI64
	case float32:
		w.out = le.AppendUint32(w.out, math.Float32bits(x))
		return kindF32
	case float64:
		w.out = le.AppendUint64(w.out, math.Float64bits(x))
		return kindF64
	default:
		w.out = le.AppendUint32(w.out, w.intern(v.String()))
		return kindString
	}
}

func (p tables) encode() []byte {
	le := binary.LittleEndian
	w := &packWriter{out: make([]byte, packHeaderSize), strings: []string{""}}
	name := func(b []byte, s string) []byte { return append(append(b, byte(len(s))), s...) }
	dir := le.AppendUint32(nil, uint32(len(p)))
	for _, tn := range slices.Sorted(maps.Keys(p)) {
		rows := 0
		for _, values := range p[tn] {
			rows = reflect.ValueOf(values).Len()
		}
		dir = le.AppendUint32(name(dir, tn), uint32(rows))
		dir = le.AppendUint32(dir, uint32(len(p[tn])))
		for _, cn := range slices.Sorted(maps.Keys(p[tn])) {
			v := reflect.ValueOf(p[tn][cn])
			elem := v.Type().Elem()
			start, starts, tag := w.align(), []uint32{0}, kind(0)
			if elem.Kind() == reflect.Slice {
				n := 0
				tag = (&packWriter{}).value(reflect.New(elem.Elem()).Elem())
				for i := range v.Len() {
					for k := range v.Index(i).Len() {
						w.value(v.Index(i).Index(k))
						n++
					}
					starts = append(starts, uint32(n))
				}
				startsAt := w.align()
				for _, s := range starts {
					w.out = le.AppendUint32(w.out, s)
				}
				dir = append(name(dir, cn), byte(tag)|listFlag)
				dir = le.AppendUint64(dir, uint64(startsAt))
				dir = le.AppendUint32(le.AppendUint64(dir, uint64(start)), uint32(n))
				continue
			}
			tag = (&packWriter{}).value(reflect.New(elem).Elem())
			for i := range v.Len() {
				w.value(v.Index(i))
			}
			dir = append(name(dir, cn), byte(tag))
			dir = le.AppendUint64(dir, 0)
			dir = le.AppendUint32(le.AppendUint64(dir, uint64(start)), uint32(v.Len()))
		}
	}
	stringsAt := w.align()
	w.out = le.AppendUint32(w.out, uint32(len(w.strings)))
	end := uint32(0)
	w.out = le.AppendUint32(w.out, 0)
	for _, s := range w.strings {
		end += uint32(len(s))
		w.out = le.AppendUint32(w.out, end)
	}
	for _, s := range w.strings {
		w.out = append(w.out, s...)
	}
	dirAt := w.align()
	return seal(append(w.out, dir...), stringsAt, dirAt)
}

func seal(b []byte, stringsAt, dirAt int) []byte {
	le := binary.LittleEndian
	copy(b, "GVPK")
	le.PutUint32(b[4:], packVersion)
	le.PutUint32(b[8:], uint32(stringsAt))
	le.PutUint32(b[12:], uint32(dirAt))
	le.PutUint32(b[16:], uint32(len(b)))
	le.PutUint32(b[20:], crc32.ChecksumIEEE(b[packHeaderSize:]))
	return b
}

func encodeBundle(files map[string]string) []byte {
	le := binary.LittleEndian
	out := le.AppendUint32(le.AppendUint32([]byte("GVPD"), bundleVersion), uint32(len(files)))
	var names, bodies []byte
	paths := slices.Sorted(maps.Keys(files))
	for _, path := range paths {
		out = le.AppendUint32(le.AppendUint32(out, uint32(len(names))), uint32(len(bodies)))
		names, bodies = append(names, path...), append(bodies, files[path]...)
	}
	out = le.AppendUint32(le.AppendUint32(out, uint32(len(names))), uint32(len(bodies)))
	return append(append(out, names...), bodies...)
}

func smallBundle() map[string]string {
	return map[string]string{
		"data/minecraft/tags/block/logs.json":               `{"values":["oak_log","minecraft:chest",{"id":"minecraft:gone","required":false}]}`,
		"data/minecraft/tags/block/mineable/axe.json":       `{"values":["#logs","minecraft:oak_log","minecraft:creaking_heart"]}`,
		"data/minecraft/tags/worldgen/biome/is_warm.json":   `{"values":["minecraft:swamp","minecraft:desert"]}`,
		"data/minecraft/tags/function/tick.json":            `{"values":["minecraft:nothing"]}`,
		"data/minecraft/tags/villager_trade/farmer.json":    `{"values":["minecraft:farmer/1/wheat"]}`,
		"data/minecraft/worldgen/biome/desert.json":         `{"temperature":2}`,
		"data/minecraft/worldgen/biome/plains.json":         `{"temperature":0.8}`,
		"data/minecraft/worldgen/biome/swamp.json":          `{"temperature":0.8}`,
		"data/minecraft/damage_type/fall.json":              `{"exhaustion":0}`,
		"data/minecraft/worldgen/noise/cave.json":           `{"firstOctave":-8}`,
		"data/minecraft/block_transformer/axe.json":         `["strip"]`,
		"data/minecraft/trade_set/farmer/level_1.json":      `{"trades":"#minecraft:farmer"}`,
		"data/minecraft/villager_trade/farmer/1/wheat.json": `{"gives":1}`,
		"data/minecraft/recipe/stick.json":                  `{"type":"minecraft:crafting_shaped"}`,
		"data/minecraft/recipe/chest.json":                  `{"type":"minecraft:crafting_shaped"}`,
		"data/minecraft/recipes_are_elsewhere/ignored.txt":  `x`,
	}
}

func writeOptions(t testing.TB, pack []byte, bundle []byte) Options {
	t.Helper()
	dir := t.TempDir()
	o := Options{Pack: filepath.Join(dir, "v.gvp"), Bundle: filepath.Join(dir, "v.gvpd")}
	for path, b := range map[string][]byte{o.Pack: pack, o.Bundle: bundle} {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return o
}

func loadSmall(t *testing.T, change func(tables), options func(*Options)) (*registry.Data, error) {
	t.Helper()
	p := smallPack()
	if change != nil {
		change(p)
	}
	o := writeOptions(t, p.encode(), encodeBundle(smallBundle()))
	if options != nil {
		options(&o)
	}
	return Load(o)
}
