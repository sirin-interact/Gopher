package codec

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// release is a version, with the numbers that its chunks depend on.
type release struct {
	name       string
	protocol   int32
	stateBits  uint8
	biomeCells int
}

var releases = [...]release{{"1.21.11", 774, 15, 64}, {"26.1.2", 775, 15, 64}, {"26.2", 776, 15, 64}, {"26.3", 777, 16, 64}, {"26.4.1", 779, 16, 4096}}

var latest = releases[len(releases)-1]

func releaseOf(protocol int32) int {
	return slices.IndexFunc(releases[:], func(r release) bool { return r.protocol == protocol })
}

// ids holds the id of one entry in every release, -1 where it is missing.
type ids [len(releases)]int

func always(id int) ids { return ids{id, id, id, id, id} }

// known holds the few vanilla ids that the inlined vectors use. Everything between them gets a made-up name.
var known = map[string]struct {
	size    int
	entries map[string]ids
}{
	"item": {1686, map[string]ids{"air": always(0), "stone": always(1), "dirt": {28, 28, 55, 55, 67}, "arrow": {895, 896, 923, 1009, 1032},
		"diamond": {898, 899, 926, 1012, 1035}, "diamond_sword": {936, 937, 964, 1050, 1073}, "brick": {1025, 1026, 1054, 1142, 1166},
		"angler_pottery_sherd": {1445, 1446, 1477, 1598, 1626}, "crafting_table": {332, 333, 360, 405, 417}, "furnace": {334, 335, 362, 407, 419},
		"blast_furnace": {1356, 1357, 1387, 1508, 1534}, "smoker": {1355, 1356, 1386, 1507, 1533}, "campfire": {1375, 1376, 1406, 1527, 1553},
		"stonecutter": {1361, 1362, 1392, 1513, 1539}, "smithing_table": {1360, 1361, 1391, 1512, 1538}}},
	"block": {1311, map[string]ids{"air": always(0), "stone": always(1), "chest": {200, 201, 201, 245, 245}}},
	"entity_type": {163, map[string]ids{"bee": always(11), "falling_block": {51, 51, 51, 52, 52}, "pig": {100, 100, 100, 101, 103},
		"skeleton": {115, 115, 115, 118, 120}}},
	"block_entity_type": {49, map[string]ids{"chest": always(1), "sign": always(7)}},
	"mob_effect":        {41, map[string]ids{"speed": always(0), "poison": always(18)}},
	"attribute":         {40, map[string]ids{"armor": {0, 0, 1, 1, 1}, "attack_damage": {2, 2, 3, 3, 3}, "movement_speed": {22, 22, 26, 26, 26}}},
	"sound_event": {2049, map[string]ids{"entity.generic.eat": {667, 696, 698, 702, 500}, "entity.generic.explode": {668, 697, 699, 703, 501},
		"entity.item.break": {869, 908, 910, 914, 653}, "item.armor.equip_generic": {70, 70, 70, 70, 50}, "item.shears.snip": {1382, 1439, 1443, 1447, 999}}},
	"menu":                          {26, map[string]ids{"generic_9x3": always(2)}},
	"game_rule":                     {59, map[string]ids{"advance_time": always(0)}},
	"damage_type":                   {51, map[string]ids{"arrow": always(0)}},
	"dimension_type":                {4, map[string]ids{"overworld": always(0)}},
	"chat_type":                     {7, map[string]ids{"chat": always(0)}},
	"world_clock":                   {2, map[string]ids{"overworld": {-1, 0, 0, 0, 0}}},
	"worldgen/biome":                {68, nil},
	"enchantment":                   {43, map[string]ids{"mending": always(23), "sharpness": always(33)}},
	"trim_material":                 {12, map[string]ids{"gold": always(4)}},
	"trim_pattern":                  {19, map[string]ids{"coast": always(1)}},
	"banner_pattern":                {43, map[string]ids{"creeper": always(4)}},
	"instrument":                    {9, map[string]ids{"ponder_goat_horn": always(4)}},
	"jukebox_song":                  {23, map[string]ids{"cat": {4, 4, 5, 5, 5}}},
	"potion":                        {48, map[string]ids{"swiftness": always(13)}},
	"villager_type":                 {7, nil},
	"villager_profession":           {15, nil},
	"pig_variant":                   {3, nil},
	"pig_sound_variant":             {3, nil},
	"chicken_variant":               {3, map[string]ids{"cold": always(0), "temperate": always(1), "warm": always(2)}},
	"zombie_nautilus_variant":       {2, map[string]ids{"temperate": always(0), "warm": always(1)}},
	"painting_variant":              {51, nil},
	"cat_variant":                   {11, nil},
	"map_decoration_type":           {35, nil},
	"number_format_type":            {3, map[string]ids{"blank": always(0), "styled": always(1), "fixed": always(2)}},
	"dialog":                        {3, nil},
	"stat_type":                     {9, nil},
	"custom_stat":                   {75, nil},
	"consume_effect_type":           {5, map[string]ids{"apply_effects": always(0), "remove_effects": always(1), "clear_all_effects": always(2), "teleport_randomly": always(3), "play_sound": always(4)}},
	"slot_display":                  {11, map[string]ids{"empty": always(0), "any_fuel": always(1), "item": {2, 4, 4, 4, 4}, "item_stack": {3, 5, 5, 5, 5}, "composite": {7, 10, 10, 10, 10}}},
	"recipe_display":                {5, map[string]ids{"crafting_shapeless": always(0), "crafting_shaped": always(1), "furnace": always(2), "stonecutter": always(3), "smithing": always(4)}},
	"recipe_book_category":          {13, map[string]ids{"crafting_equipment": always(2), "smoker_food": always(9), "stonecutter": always(10), "smithing": always(11)}},
	"position_source_type":          {2, map[string]ids{"block": always(0), "entity": always(1)}},
	"command_suggestion_type":       {5, map[string]ids{"ask_server": {-1, -1, -1, -1, 0}, "literal": {-1, -1, -1, -1, 4}}},
	"context_key_set":               {32, map[string]ids{"empty": {-1, -1, -1, 0, 0}}},
	"data_component_predicate_type": {15, map[string]ids{"damage": always(0)}},
	"command_argument_type": {63, map[string]ids{
		"brigadier:bool": {0, 0, 0, 0, -1}, "brigadier:float": {1, 1, 1, 1, -1}, "brigadier:double": {2, 2, 2, 2, -1},
		"brigadier:integer": {3, 3, 3, 3, -1}, "brigadier:long": {4, 4, 4, 4, -1}, "brigadier:string": {5, 5, 5, 5, -1},
		"bool": {-1, -1, -1, -1, 4}, "double": {-1, -1, -1, -1, 11}, "entity": {6, 6, 6, 6, 12}, "float": {-1, -1, -1, -1, 15},
		"integer": {-1, -1, -1, -1, 24}, "long": {-1, -1, -1, -1, 29}, "loot_modifier": {54, 54, 54, 54, 30}, "pattern": {-1, -1, -1, -1, 41},
		"resource": {46, 46, 46, 46, 43}, "resource_key": {47, 47, 47, 47, -1}, "score_holder": {31, 31, 31, 31, 48}, "color": {16, 16, -1, -1, -1}, "team_color": {-1, -1, 16, 16, 55},
		"time": {43, 43, 43, 43, 58}, "vec2": {11, 11, 11, 11, 60}, "word": {-1, -1, -1, -1, 62}}},
}

// olderEnums are the orders that differ from the neutral ones, each since a protocol.
var olderEnums = map[string]map[int32][]string{
	digActions: {
		774: {"START_DESTROY_BLOCK", "ABORT_DESTROY_BLOCK", "STOP_DESTROY_BLOCK", "DROP_ALL_ITEMS", "DROP_ITEM", "RELEASE_USE_ITEM", "SWAP_ITEM_WITH_OFFHAND", "STAB"},
		777: {"START_DESTROY_BLOCK", "CHANGE_DESTROY_DIRECTION", "ABORT_DESTROY_BLOCK", "STOP_DESTROY_BLOCK", "DROP_ALL_ITEMS", "DROP_ITEM", "RELEASE_USE_ITEM",
			"SWAP_ITEM_WITH_OFFHAND", "STAB"},
		779: neutral[digActions],
	},
	animations: {
		774: {"SWING_MAIN_HAND", "", "WAKE_UP", "SWING_OFF_HAND", "CRITICAL_HIT", "MAGIC_CRITICAL_HIT"},
		777: neutral[animations][out.WakeUp:],
	},
	clientCommands: {
		774: neutral[clientCommands][:2],
		775: neutral[clientCommands],
	},
}

func newRegistry(name string, names []string) *registry.Registry {
	r := &registry.Registry{Name: key.MC(name), ByKey: map[key.Key]registry.ID{}}
	for i, n := range names {
		k := key.Key(n)
		if !strings.Contains(n, ":") {
			k = key.MC(n)
		}
		r.Keys = append(r.Keys, k)
		r.ByKey[k] = registry.ID(i)
	}
	return r
}

// smallData is enough of the newest version to run without the version pack.
func smallData() (*registry.Data, map[string][]string) { return smallDataOf(latest) }

// smallDataOf has the true ids of all packets, components, particles and serializers.
func smallDataOf(r release) (*registry.Data, map[string][]string) {
	d := &registry.Data{
		Version:   registry.Version{Name: r.name, Protocol: r.protocol},
		Reg:       map[key.Key]*registry.Registry{},
		Enums:     map[string][]string{},
		StateBits: r.stateBits, BiomeBits: 7, BiomeSize: r.biomeCells,
	}
	for name, reg := range known {
		names := make([]string, reg.size)
		for i := range names {
			names[i] = fmt.Sprintf("test:%d", i)
		}
		for entry, ids := range reg.entries {
			if id := ids[releaseOf(r.protocol)]; id >= 0 {
				names[id] = entry
			}
		}
		d.Reg[key.MC(name)] = newRegistry(name, names)
	}
	if r.protocol < 775 {
		delete(d.Reg, worldClocks)
	}
	packets, kinds, listed := map[string][]string{}, map[string][]string{}, Layouts(r.protocol)
	for line := range strings.Lines(layouts) {
		f := strings.Fields(line)
		if _, ok := listed[f[0]+"/"+f[1]]; !ok {
			continue
		}
		delete(listed, f[0]+"/"+f[1])
		if f[0] == "packet" {
			parts := strings.SplitN(f[1], "/", 3)
			packets[parts[0]+"."+parts[1]] = append(packets[parts[0]+"."+parts[1]], parts[2])
		} else {
			kinds[f[0]] = append(kinds[f[0]], f[1])
		}
	}
	for name, constants := range neutral {
		d.Enums[name] = constants
	}
	for name, orders := range olderEnums {
		newest := int32(0)
		for since, order := range orders {
			if since <= r.protocol && since > newest {
				newest, d.Enums[name] = since, order
			}
		}
	}
	d.Tags = map[key.Key]map[key.Key][]registry.ID{
		items: {"minecraft:logs": nil}, blocks: {"minecraft:logs": nil}, damageTypes: {"minecraft:bypasses_shield": nil},
	}
	d.Reg[componentTypes] = newRegistry("data_component_type", kinds["component"])
	d.Reg[particleTypes] = newRegistry("particle_type", kinds["particle"])
	d.Enums["EntityDataSerializer"] = kinds["serializer"]
	d.Blocks = []registry.Block{
		{Key: "minecraft:air"},
		{Key: "minecraft:lamp", First: 1, Default: 2, Props: []registry.Property{
			{Name: "axis", Values: []string{"x", "y"}, Stride: 2}, {Name: "lit", Values: []string{"true", "false"}, Stride: 1}}},
	}
	d.States = []registry.StateInfo{{}, {Block: 1}, {Block: 1}, {Block: 1}, {Block: 1}}
	d.Reg[blocks].ByKey["minecraft:lamp"] = 1
	d.Entities = make([]registry.EntityType, 163)
	for i := range d.Entities {
		d.Entities[i].Key = d.Reg[entityTypes].Keys[i]
	}
	d.Entities[103].Fields = []registry.MetaField{
		{Class: "Entity", Name: "DATA_SHARED_FLAGS_ID", Index: 0, Serializer: 0, Default: []byte{0}},
		{Class: "Entity", Name: "DATA_AIR_SUPPLY_ID", Index: 1, Serializer: 1, Default: []byte{0xAC, 2}},
		{Class: "Entity", Name: "DATA_CUSTOM_NAME", Index: 2, Serializer: 6, Default: []byte{0}},
		{Class: "Entity", Name: "DATA_CUSTOM_NAME_VISIBLE", Index: 3, Serializer: 8, Default: []byte{0}},
		{Class: "Pig", Name: "DATA_VARIANT_ID", Index: 19, Serializer: 28, Default: []byte{1}},
		{Class: "Pig", Name: "RANDOM", Index: 20, Serializer: 1},
	}
	return d, packets
}

func newCodec(tb testing.TB, d *registry.Data, packets map[string][]string, views Views) *Codec {
	tb.Helper()
	c, err := New(Config{Table: NewTable(), Data: d, Packets: packets, Views: views, Warn: func(err error) { tb.Errorf("warning: %v", err) }})
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

func small(tb testing.TB) *Codec { return smallOf(tb, latest) }

func smallOf(tb testing.TB, r release) *Codec {
	tb.Helper()
	d, packets := smallDataOf(r)
	return newCodec(tb, d, packets, Views{})
}

func goldenPath(tb testing.TB, name string) string {
	tb.Helper()
	dir := os.Getenv("GOPHER_GOLDEN")
	if dir == "" {
		tb.Skip("GOPHER_GOLDEN is not set")
	}
	return filepath.Join(dir, filepath.FromSlash(name))
}

func readGolden(tb testing.TB, name string, v any) {
	tb.Helper()
	b, err := os.ReadFile(goldenPath(tb, name))
	if err != nil {
		tb.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		tb.Fatal(err)
	}
}

type vector struct {
	Name, Packet, Hex string
	ID                *int32
	Persistent        any
	CRC               any `json:"crc32c"`
}

func vectors(tb testing.TB, r release, name string) []vector {
	tb.Helper()
	var f struct{ Cases, Vectors []vector }
	readGolden(tb, r.name+"/"+name, &f)
	return append(f.Cases, f.Vectors...)
}

// golden maps the names of the vectors to their bytes.
func golden(tb testing.TB, r release, name string) map[string]string {
	tb.Helper()
	m := map[string]string{}
	for _, v := range vectors(tb, r, name) {
		m[v.Name] = v.Hex
	}
	return m
}

// eachRelease runs a test with the registries, packets, enums and entity metadata of every real version.
func eachRelease(t *testing.T, test func(*testing.T, release, *Codec)) {
	goldenPath(t, "")
	for _, r := range releases {
		t.Run(r.name, func(t *testing.T) { test(t, r, full(t, r)) })
	}
}

func full(tb testing.TB, r release) *Codec {
	tb.Helper()
	var ids struct {
		Packets         map[string][]string
		Static, Dynamic map[string][]string
		Serializers     []string `json:"entity_data_serializers"`
	}
	readGolden(tb, r.name+"/derived/ids.json", &ids)
	d, _ := smallDataOf(r)
	clear(d.Reg)
	for _, group := range []map[string][]string{ids.Static, ids.Dynamic} {
		for name, names := range group {
			d.Reg[key.MC(name)] = newRegistry(name, names)
		}
	}
	d.Enums["EntityDataSerializer"] = ids.Serializers
	d.Tags = goldenTags(tb, r)
	d.Blocks = make([]registry.Block, len(d.Reg[blocks].Keys))
	for i, k := range d.Reg[blocks].Keys {
		d.Blocks[i].Key = k
	}
	var meta struct {
		Entities map[string]struct {
			ID   int
			Data []struct {
				Index                    uint8
				Serializer               registry.ID
				Owner, Field, DefaultHex string
			}
		}
	}
	readGolden(tb, r.name+"/derived/entity-meta.json", &meta)
	d.Entities = make([]registry.EntityType, len(meta.Entities))
	for name, e := range meta.Entities {
		t := registry.EntityType{Key: key.Key(name)}
		for _, f := range e.Data {
			t.Fields = append(t.Fields, registry.MetaField{Class: f.Owner, Name: f.Field, Index: f.Index, Serializer: f.Serializer, Default: unhex(tb, f.DefaultHex)})
		}
		d.Entities[e.ID] = t
	}
	return newCodec(tb, d, map[string][]string{"play.clientbound": ids.Packets["play.cb"], "play.serverbound": ids.Packets["play.sb"]}, Views{})
}

// goldenTags reads the tags that the official server sends.
func goldenTags(tb testing.TB, release release) map[key.Key]map[key.Key][]registry.ID {
	tb.Helper()
	r := wire.NewReader(unhex(tb, vectors(tb, release, "core/tags_full.json")[0].Hex))
	r.VarInt()
	tags := map[key.Key]map[key.Key][]registry.ID{}
	for range r.VarInt() {
		of := map[key.Key][]registry.ID{}
		tags[key.Key(r.Identifier())] = of
		for range r.VarInt() {
			tag := key.Key(r.Identifier())
			of[tag] = nil
			for range r.VarInt() {
				of[tag] = append(of[tag], registry.ID(r.VarInt()))
			}
		}
	}
	if err := r.Close(); err != nil {
		tb.Fatal(err)
	}
	return tags
}

func unhex(tb testing.TB, s string) []byte {
	tb.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func decoder(c *Codec, b []byte) *Decoder {
	d := &Decoder{codec: c}
	d.Reset(b)
	return d
}

func encoded(c *Codec, write func(*Encoder)) ([]byte, error) {
	e := &Encoder{codec: c}
	write(e)
	return e.B, e.err
}

func wireVarInt(v int32) []byte { return wire.AppendVarInt(nil, v) }

func expectNoAllocs(t *testing.T, name string, f func()) {
	t.Helper()
	if raceEnabled {
		t.Skip("pools drop items at random under the race detector")
	}
	if n := testing.AllocsPerRun(200, f); n != 0 {
		t.Errorf("%s: %v allocations", name, n)
	}
}

func goldenRows(tb testing.TB, name string) (rows [][]string) {
	tb.Helper()
	b, err := os.ReadFile(goldenPath(tb, name))
	if err != nil {
		tb.Fatal(err)
	}
	for line := range strings.Lines(string(b)) {
		rows = append(rows, strings.Split(strings.TrimRight(line, "\r\n"), "\t"))
	}
	return rows
}
