package codec

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// known holds the few vanilla ids that the inlined vectors use. Everything between them gets a made-up name.
var known = map[string]struct {
	size    int
	entries map[int]string
}{
	"item":                          {1686, map[int]string{0: "air", 1: "stone", 67: "dirt", 1032: "arrow", 1035: "diamond", 1073: "diamond_sword", 1166: "brick"}},
	"block":                         {1311, map[int]string{0: "air", 1: "stone", 245: "chest"}},
	"entity_type":                   {163, map[int]string{11: "bee", 52: "falling_block", 103: "pig", 120: "skeleton"}},
	"block_entity_type":             {49, map[int]string{1: "chest", 7: "sign"}},
	"mob_effect":                    {41, map[int]string{0: "speed", 18: "poison"}},
	"attribute":                     {40, map[int]string{2: "attack_damage", 0: "armor", 26: "movement_speed"}},
	"sound_event":                   {2049, map[int]string{500: "entity.generic.eat", 653: "entity.item.break"}},
	"menu":                          {26, map[int]string{2: "generic_9x3"}},
	"damage_type":                   {51, map[int]string{0: "arrow"}},
	"dimension_type":                {4, map[int]string{0: "overworld"}},
	"chat_type":                     {7, map[int]string{0: "chat"}},
	"world_clock":                   {2, map[int]string{0: "overworld"}},
	"worldgen/biome":                {68, nil},
	"enchantment":                   {43, map[int]string{23: "mending", 33: "sharpness"}},
	"trim_material":                 {12, map[int]string{4: "gold"}},
	"trim_pattern":                  {19, map[int]string{1: "coast"}},
	"banner_pattern":                {43, map[int]string{4: "creeper"}},
	"instrument":                    {9, map[int]string{4: "ponder_goat_horn"}},
	"potion":                        {48, map[int]string{13: "swiftness"}},
	"villager_type":                 {7, nil},
	"villager_profession":           {15, nil},
	"pig_variant":                   {3, nil},
	"pig_sound_variant":             {3, nil},
	"painting_variant":              {51, nil},
	"cat_variant":                   {11, nil},
	"map_decoration_type":           {35, nil},
	"consume_effect_type":           {5, map[int]string{0: "apply_effects", 1: "remove_effects", 2: "clear_all_effects", 3: "teleport_randomly", 4: "play_sound"}},
	"slot_display":                  {11, map[int]string{5: "item_stack"}},
	"position_source_type":          {2, map[int]string{0: "block", 1: "entity"}},
	"command_suggestion_type":       {5, map[int]string{0: "ask_server", 4: "literal"}},
	"context_key_set":               {32, map[int]string{0: "empty"}},
	"command_argument_type":         {63, map[int]string{11: "double", 12: "entity", 15: "float", 24: "integer", 29: "long", 30: "loot_modifier", 41: "pattern", 43: "resource", 48: "score_holder", 60: "vec2", 62: "word"}},
	"data_component_predicate_type": {15, map[int]string{0: "damage"}},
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

// smallData is enough of 26.4.1 to run without the version pack.
func smallData() (*registry.Data, map[string][]string) {
	d := &registry.Data{
		Version:   registry.Version{Name: "26.4.1", Protocol: 779, Data: 5141},
		Reg:       map[key.Key]*registry.Registry{},
		Enums:     map[string][]string{},
		StateBits: 16, BiomeBits: 7, BiomeSize: 4096,
	}
	for name, r := range known {
		names := make([]string, r.size)
		for i := range names {
			names[i] = fmt.Sprintf("test:%d", i)
		}
		for i, n := range r.entries {
			names[i] = n
		}
		d.Reg[key.MC(name)] = newRegistry(name, names)
	}
	packets, kinds := map[string][]string{}, map[string][]string{}
	for line := range strings.Lines(layouts) {
		f := strings.Fields(line)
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
	d.Enums[animations] = neutral[animations][out.WakeUp:]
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

func small(tb testing.TB) *Codec {
	d, packets := smallData()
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

func versionVectors(tb testing.TB, version, name string) []vector {
	tb.Helper()
	var f struct{ Cases, Vectors []vector }
	readGolden(tb, version+"/"+name, &f)
	return append(f.Cases, f.Vectors...)
}

func vectors(tb testing.TB, name string) []vector {
	tb.Helper()
	return versionVectors(tb, "26.4.1", name)
}

// full uses the registries, packets and entity metadata of the real version.
func full(tb testing.TB) *Codec {
	tb.Helper()
	var ids struct {
		Packets         map[string][]string
		Static, Dynamic map[string][]string
		Serializers     []string `json:"entity_data_serializers"`
	}
	readGolden(tb, "26.4.1/derived/ids.json", &ids)
	d, _ := smallData()
	for _, group := range []map[string][]string{ids.Static, ids.Dynamic} {
		for name, names := range group {
			d.Reg[key.MC(name)] = newRegistry(name, names)
		}
	}
	d.Enums["EntityDataSerializer"] = ids.Serializers
	d.Tags = goldenTags(tb)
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
	readGolden(tb, "26.4.1/derived/entity-meta.json", &meta)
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
func goldenTags(tb testing.TB) map[key.Key]map[key.Key][]registry.ID {
	tb.Helper()
	r := wire.NewReader(unhex(tb, vectors(tb, "core/tags_full.json")[0].Hex))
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
