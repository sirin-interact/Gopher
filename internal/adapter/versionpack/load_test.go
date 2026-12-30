package versionpack

import (
	"encoding/binary"
	"hash/crc32"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func wantError(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Errorf("no error, want one that names %q", parts)
		return
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not name %q", err, part)
		}
	}
}

func TestLoadSmallPack(t *testing.T) {
	d, err := loadSmall(t, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "version", d.Version, registry.Version{Name: "26.4.1", Protocol: 779, Data: 5141, Packs: "129.1"})
	equal(t, "bits", []uint8{d.StateBits, d.BiomeBits}, []uint8{4, 2})
	equal(t, "biome size", d.BiomeSize, 4096)

	log := d.Blocks[1]
	equal(t, "class", log.Class, "RotatedPillarBlock")
	equal(t, "extra", log.Extra, map[string]any{"color": "brown", "flammable": true})
	equal(t, "loot", log.Loot, key.Key("minecraft:blocks/oak_log"))
	equal(t, "item of log and chest", []registry.ID{log.Item, d.Blocks[2].Item}, []registry.ID{1, registry.None})
	equal(t, "block entities", []registry.ID{log.Entity, d.Blocks[2].Entity}, []registry.ID{registry.None, 0})
	equal(t, "chest properties", d.Blocks[2].Props, []registry.Property{{Name: "axis", Values: []string{"x", "y", "z"}, Stride: 2}, {Name: "waterlogged", Values: []string{"true", "false"}, Stride: 1}})
	equal(t, "state name", string(d.AppendState(nil, 7)), "minecraft:chest[axis=y,waterlogged=false]")

	s := d.States[9]
	equal(t, "block of state", s.Block, registry.ID(2))
	equal(t, "flags", s.Flags, registry.Occludes|registry.Solid)
	equal(t, "shape", d.Shapes[s.View], []geom.AABB{{Max: geom.Vec3{X: 1, Y: 0.5, Z: 1}}, {Min: geom.Vec3{Y: 0.5}, Max: geom.Vec3{X: 1, Y: 1, Z: 0.5}}})
	equal(t, "sound", d.Sounds[s.Sound], registry.BlockSound{Volume: 1, Pitch: 0.5, Break: 0, Step: 0, Place: 0, Hit: 1, Fall: registry.None})
	equal(t, "spawns", d.Spawns[s.SpawnRule], []registry.ID{0, 1})
	equal(t, "water", d.Fluids[1], registry.FluidState{Fluid: 1, Amount: 8, Source: true, Height: 0.875})

	equal(t, "items", d.Items, []registry.Item{
		{Key: "minecraft:air", Block: registry.None, Remainder: registry.None, Entity: registry.None, Dye: registry.None, Components: []registry.Component{{Wire: []byte{64}}}},
		{Key: "minecraft:oak_log", Block: 1, Remainder: 0, Entity: 0, Dye: 1, Transformer: "axe", Components: []registry.Component{{Wire: []byte{16}}}},
	})
	equal(t, "cow", d.Entities[0], registry.EntityType{
		Key: "minecraft:cow", Class: "Cow", Width: 0.9, Height: 1.4, Eye: 1.3, TrackRange: 10, Interval: 3, Summon: true,
		Fields: []registry.MetaField{{Class: "Entity", Name: "FLAGS", Default: []byte{0}}}, Attributes: map[registry.ID]float64{0: 10}, Immune: []registry.ID{},
		Poses:   []registry.Pose{{ID: 0, Baby: true, Width: 0.45, Height: 0.7, Eye: 0.665}, {ID: 1, Width: 0.2, Height: 0.2, Eye: 0.2}},
		Classes: []string{"Cow"}, Loot: "minecraft:entities/cow", Seats: []geom.Vec3{{Y: 1.4}}, Placement: "on_ground", Leaves: true, SpawnsFar: true, Peaceful: true,
	})
	equal(t, "grip", d.Entities[1].Grip, geom.Vec3{Y: 0.6, Z: 0.1})
	equal(t, "categories", d.Categories, []registry.Category{
		{Name: "creature", Cap: 10, Friendly: true, Persistent: true, Vanish: 128, Stay: 32}, {Name: "misc", Cap: -1, Friendly: true, Persistent: true, Vanish: 64, Stay: 32},
	})
	equal(t, "attributes", d.Attributes, []registry.Attribute{{Default: 20, Min: 1, Max: 1024, Synced: true}})
	equal(t, "game rules", d.GameRules, []registry.GameRule{{Switch: true, Default: 1, Max: 1}, {Hidden: true, Default: 8, Min: 1, Max: 1000}})
	equal(t, "immune", d.Entities[1].Immune, []registry.ID{1, 3})
	equal(t, "fall damage", d.Blocks[2].FallDamage, float32(0.2))
	equal(t, "heightmaps", s.Heightmaps, uint8(0b111111))
	equal(t, "villager fields", []uint8{d.Entities[1].Fields[0].Index, d.Entities[1].Fields[1].Index}, []uint8{0, 1})

	equal(t, "packets", d.Packets, map[string][]string{"play.clientbound": {"bundle_delimiter", "add_entity"}, "login.serverbound": {"hello"}})
	equal(t, "enums", d.Enums, map[string][]string{
		"Pose": {"STANDING", "SLEEPING"}, "DyeColor": {"WHITE", "BROWN"}, "MobCategory": {"creature", "misc"}, "EntityDataSerializer": {"byte", "villager_data"},
		"Direction": {"DOWN"}, "SupportType": {"FULL"}, "Heightmap$Types": {"WORLD_SURFACE_WG"},
		"ClientboundAnimatePacket": {"WAKE_UP", "", "MAGIC_CRITICAL_HIT"},
	})
	equal(t, "level events", d.LevelEvents, map[string]registry.LevelEvent{"PARTICLES_AND_SOUND_DESTROY_BLOCK": {Number: 2001}, "PARTICLES_DESTROY_BLOCK": {Number: 2014}})
	equal(t, "entity events", d.EntityEvents, map[string]registry.EntityEvent{"EAT_GRASS": {Number: 10}, "TNT_PRIME": {Number: 70}})

	biomes := d.Reg["minecraft:worldgen/biome"]
	v, _ := biomes.Values[1].Float64("temperature")
	equal(t, "plains temperature", float32(v), float32(0.8))
	equal(t, "synced", []bool{biomes.Synced, d.Reg["minecraft:block"].Synced}, []bool{true, false})
	if d.Reg["minecraft:block"].Values != nil || biomes.Custom != nil {
		t.Error("block registry has values, or vanilla biomes are marked as custom")
	}
	transformers := d.Reg["minecraft:block_transformer"]
	if transformers.Values[0] != nil || len(transformers.Wire[0]) == 0 {
		t.Error("a value that is a list must be kept as bytes only")
	}

	equal(t, "block tags", d.Tags["minecraft:block"], map[key.Key][]registry.ID{"minecraft:logs": {1, 2}, "minecraft:mineable/axe": {1, 2, 3}})
	equal(t, "biome tag", d.Tags["minecraft:worldgen/biome"]["minecraft:is_warm"], []registry.ID{0, 2})

	doc, ok := d.Files("data/minecraft/worldgen/biome/plains.json")
	equal(t, "file", []any{string(doc), ok}, []any{`{"temperature":0.8}`, true})
	if _, ok := d.Files("data/minecraft/nothing.json"); ok {
		t.Error("found a file that does not exist")
	}
	equal(t, "recipes", d.Dir("data/minecraft/recipe/"), []string{"data/minecraft/recipe/chest.json", "data/minecraft/recipe/stick.json"})
	equal(t, "all files", len(d.Dir("")), len(smallBundle()))
	equal(t, "no files", len(d.Dir("data/zzz/")), 0)
}

func TestRules(t *testing.T) {
	d, err := loadSmall(t, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	const none = registry.None
	equal(t, "fuels", d.Fuels, []registry.Fuel{{Item: 1, Ticks: 300, FastTicks: 150, Speed: 1, FastSpeed: 2}})
	equal(t, "game events", d.GameEvents, []registry.GameEvent{{Radius: 16, Frequency: 1}, {Radius: 32}})
	equal(t, "composts", d.Composts, []registry.Compost{{Item: 1, Chance: 0.3}})
	equal(t, "brewing fuels", d.BrewingFuels, []registry.BrewingFuel{{Item: 1, Uses: 20, Speed: 1}})
	equal(t, "effects", d.Effects, []registry.EffectType{
		{Color: 3402751, Rhythms: []int32{0, 0}, Boosts: []registry.EffectBoost{{Key: "minecraft:effect.speed", Amount: 0.2, Op: 2}}, Sound: none},
		{Harmful: true, Color: 8889187, Rhythms: []int32{25, 12}},
	})
	equal(t, "potions", d.Potions, [][]registry.PotionEffect{nil, {{Effect: 1, Level: 1, Ticks: 432, Visible: true, Icon: true}}})
	equal(t, "brewing", d.Brewing, []registry.Brewing{{Container: 0, Potion: 0, Reagent: 1, Result: 0, ResultPotion: 1}, {Container: 1, Potion: none, Reagent: 1, Result: 0, ResultPotion: none}})
	equal(t, "dispense", d.Dispense, []registry.Dispense{
		{Kinds: []string{"drop_item"}, Sound: none},
		{Kinds: []string{"shoot_projectile", "drop_item"}, Power: 1.1, Uncertainty: 6, Scale: 0.7, OffsetY: 0.1, Sound: 1},
	})
	equal(t, "transforms", d.Transforms, []registry.Transform{
		{
			Tool: "axe", Changes: []registry.BlockChange{{From: 1, To: 0, KeepProperties: true}, {From: 3, To: 2, NeedsAirAbove: true}}, ForbiddenFaces: 1,
			Loot: "minecraft:till/rooted_dirt", Drop: "clicked_face", ConsumesItem: true, Damage: 1,
		},
		{Tool: "axe", Changes: []registry.BlockChange{{From: 2, To: 10, KeepProperties: true}}, BothHalves: true, UpdateNeighbors: true, Sound: none, LevelEvent: registry.LevelEvent{Number: 3005}, ConsumesItem: true, Damage: 1},
	})
}

func TestKnownGapsAreFilled(t *testing.T) {
	d, err := loadSmall(t, func(p tables) {
		p["block"]["classes"] = [][]string{{"AirBlock"}, {"DropExperienceBlock"}, {"ChestBlock"}, {"CreakingHeartBlock"}}
		p["block"]["xp_max"] = []uint8{0, 2, 0, 0}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var xp [][2]int32
	for _, b := range d.Blocks {
		xp = append(xp, [2]int32{b.XPMin, b.XPMax})
	}
	equal(t, "experience", xp, [][2]int32{{}, {0, 2}, {}, {20, 24}})
	equal(t, "random villager data", d.Entities[2].Fields[1].Default, []byte{2, 0, 1})

	_, err = loadSmall(t, func(p tables) {
		p["entity_data"]["wire"] = [][]byte{{0}, {}, {0}, {0}, {}}
		p["entity_data"]["random"] = []uint8{0, 1, 0, 0, 1}
	}, nil)
	wantError(t, err, "minecraft:villager has no default for Villager.DATA", "minecraft:zombie_villager has no default")
}

func TestOldEventsGetTheirNewNames(t *testing.T) {
	d, err := loadSmall(t, func(p tables) {
		p["constant"] = map[string]any{
			"class": []string{"LevelEvent", "EntityEvent", "ClientboundAnimatePacket"},
			"name":  []string{"PARTICLES_DESTROY_BLOCK", "EAT_GRASS", "WAKE_UP"},
			"value": []uint16{2001, 10, 2},
		}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "level events", d.LevelEvents, map[string]registry.LevelEvent{"PARTICLES_AND_SOUND_DESTROY_BLOCK": {Number: 2001}})
	equal(t, "entity events", d.EntityEvents, map[string]registry.EntityEvent{"EAT_GRASS": {Number: 10}, "TNT_PRIME": {Number: 10}})
}

func TestUnknownTablesAndColumnsAreIgnored(t *testing.T) {
	_, err := loadSmall(t, func(p tables) {
		p["from_the_future"] = map[string]any{"a": []uint8{1}, "b": [][]string{{"x"}}}
		p["block"]["shininess"] = []float32{1, 2, 3, 4}
	}, nil)
	if err != nil {
		t.Error(err)
	}
}

func TestEnumsWithoutConstantNames(t *testing.T) {
	d, err := loadSmall(t, func(p tables) { delete(p["enum"], "constants") }, nil)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "poses", d.Enums["Pose"], []string{"STANDING", "SLEEPING"})
}

func TestIntegerWidthsMayChange(t *testing.T) {
	d, err := loadSmall(t, func(p tables) {
		p["block"]["default_state"] = []uint32{0, 2, 7, 10}
		p["state"]["light"] = repeat(11, int64(7))
		p["block"]["properties"] = [][]uint16{{}, {0}, {0, 1}, {}}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "light", d.States[3].Light, uint8(7))
	equal(t, "default", d.Blocks[2].Default, registry.State(7))
}

func TestStateColumnsCheckWiderValues(t *testing.T) {
	for _, tc := range []struct {
		column string
		value  int64
	}{
		{"light", 256}, {"heightmaps", -1}, {"collision", -1}, {"collision", 65536},
	} {
		p := smallPack()
		p["state"][tc.column] = repeat(11, tc.value)
		_, err := parseStatic(p.encode(), nil)
		wantError(t, err, "state."+tc.column)
	}
}

func TestReplacingABundlePath(t *testing.T) {
	files, err := parseBundle(encodeBundle(map[string]string{"a": "one", "b": "two"}))
	if err != nil {
		t.Fatal(err)
	}
	files.remove("a")
	files.files["c"] = []byte("three")
	files.seal()
	equal(t, "paths", files.list(""), []string{"b", "c"})
}

func TestTagNames(t *testing.T) {
	tag, err := parseTag([]byte(`{"values":["stone","#base","x:stone","\u0073tone",{"id":"#optional","required":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "tag entries", tag.Values, []tagEntry{
		{id: "minecraft:stone"}, {id: "minecraft:base", tag: true}, {id: "x:stone"},
		{id: "minecraft:stone"}, {id: "minecraft:optional", tag: true, optional: true},
	})
	for _, doc := range []string{`{"values":[""]}`, `{"values":["#"]}`, `{"values":["broken\q"]}`, `{"values":[7]}`} {
		if _, err := parseTag([]byte(doc)); err == nil {
			t.Errorf("accepted %s", doc)
		}
	}
}

func TestMissingPartsAreNamed(t *testing.T) {
	parse := func(change func(tables)) error {
		p := smallPack()
		change(p)
		_, err := parseStatic(p.encode(), nil)
		return err
	}
	for table, columns := range smallPack() {
		wantError(t, parse(func(p tables) { delete(p, table) }), "missing table "+table)
		for column := range columns {
			if table == "enum" && column == "constants" {
				continue
			}
			wantError(t, parse(func(p tables) { delete(p[table], column) }), "missing column "+table+"."+column)
		}
	}
	err := parse(func(p tables) {
		delete(p["state"], "light")
		delete(p["item"], "components")
		delete(p, "accessor")
	})
	wantError(t, err, "state.light", "item.components", "table accessor")
}

func TestDocumentsFillTheBundle(t *testing.T) {
	d, err := loadSmall(t, func(p tables) {
		p["document"] = map[string]any{
			"path": []string{"data/minecraft/villager_trade/a.json", "data/minecraft/tags/item/new.json", "data/minecraft/recipe/stick.json"},
			"json": []string{`{"gives":1}`, `{"values":["minecraft:oak_log"]}`, `{"type":"changed"}`},
		}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := d.Files("data/minecraft/villager_trade/a.json")
	equal(t, "document", string(doc), `{"gives":1}`)
	doc, _ = d.Files("data/minecraft/recipe/stick.json")
	equal(t, "file of the jar", string(doc), `{"type":"minecraft:crafting_shaped"}`)
	equal(t, "tag", d.Tags["minecraft:item"]["minecraft:new"], []registry.ID{1})
}

// Trades are code in the oldest version. Everything else must not see a difference.
func TestDocumentsBecomeRegistries(t *testing.T) {
	old := func(p tables) {
		names := p["registry"]["name"].([]string)
		p["registry"]["name"] = append(slices.Clone(names[:13]), "worldgen/carver", "worldgen/feature", "game_rule", "mob_effect", "game_event")
		p["registry"]["entries"].([][]string)[13], p["registry"]["entries"].([][]string)[14] = nil, nil
	}
	_, err := loadSmall(t, old, nil)
	wantError(t, err, "missing table document")
	_, err = loadSmall(t, func(p tables) {
		old(p)
		p["document"] = map[string]any{"path": []string{"data/minecraft/trade_set/a.json"}, "json": []string{"{}"}}
	}, nil)
	wantError(t, err, "document has no villager_trade")

	d, err := loadSmall(t, func(p tables) {
		old(p)
		p["document"] = map[string]any{
			"path": []string{"data/minecraft/villager_trade/farmer/1/wheat.json", "data/minecraft/villager_trade/b.json", "data/minecraft/trade_set/farmer/level_1.json", "data/minecraft/tags/villager_trade/farmer/level_1.json"},
			"json": []string{"{}", "{}", "{}", `{"values":["minecraft:farmer/1/wheat"]}`},
		}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	trades := d.Reg["minecraft:villager_trade"]
	equal(t, "trades", trades.Keys, []key.Key{"minecraft:b", "minecraft:farmer/1/wheat"})
	equal(t, "sets", d.Reg["minecraft:trade_set"].Keys, []key.Key{"minecraft:farmer/level_1"})
	equal(t, "tag", d.Tags["minecraft:villager_trade"]["minecraft:farmer/level_1"], []registry.ID{1})
	if trades.Values == nil || trades.Synced {
		t.Error("trades look like something that clients know")
	}
}

func TestBrokenPacksAreRefused(t *testing.T) {
	cases := map[string]struct {
		change func(tables)
		names  []string
	}{
		"warning":             {func(p tables) { p["warning"]["text"] = []string{"blocks failed: x"} }, []string{"extractor warning: blocks failed: x"}},
		"version":             {func(p tables) { p["meta"]["value"] = []string{"", "x", "5141", "y"} }, []string{"id is empty", `protocol is "x"`, `"y"`}},
		"too many states":     {func(p tables) { p["state"] = map[string]any{"light": make([]uint8, maxStates+1)} }, []string{"65537 rows"}},
		"column type":         {func(p tables) { p["state"]["light"] = repeat(11, "x") }, []string{"state.light"}},
		"value too large":     {func(p tables) { p["state"]["light"] = repeat(11, uint16(300)) }, []string{"state.light", "300"}},
		"shape reference":     {func(p tables) { p["state"]["outline"] = repeat(11, uint8(3)) }, []string{"state.outline", "3 of 3"}},
		"negative reference":  {func(p tables) { p["state"]["outline"] = repeat(11, int32(-1)) }, []string{"state.outline"}},
		"odd shape":           {func(p tables) { p["shape"]["boxes"] = [][]float64{{1}, {1, 2, 3, 4, 5}, {}} }, []string{"shape.boxes"}},
		"flag missing":        {func(p tables) { p["state_flag"]["name"].([]string)[0] = "?" }, []string{"state_flag has no air"}},
		"block without class": {func(p tables) { p["block"]["classes"].([][]string)[2] = nil }, []string{"minecraft:chest has no class"}},
		"gap in states":       {func(p tables) { p["block"]["first_state"] = []uint8{0, 1, 5, 10} }, []string{"minecraft:chest"}},
		"state count":         {func(p tables) { p["block"]["properties"] = [][]uint8{{}, {1}, {0, 1}, {}} }, []string{"minecraft:oak_log", "3 states"}},
		"states left over":    {func(p tables) { p["block"]["state_count"].([]uint8)[3] = 200 }, []string{"minecraft:creaking_heart"}},
		"default outside":     {func(p tables) { p["block"]["default_state"].([]uint8)[1] = 4 }, []string{"minecraft:oak_log"}},
		"empty property":      {func(p tables) { p["property"]["values"].([][]string)[0] = nil }, []string{"property axis"}},
		"extra":               {func(p tables) { p["block"]["extra"].([]string)[1] = "{" }, []string{"block.extra of minecraft:oak_log"}},
		"order of rows":       {func(p tables) { p["item"]["name"] = []string{"oak_log", "air"} }, []string{"table item", "row 0"}},
		"row count":           {func(p tables) { p["registry"]["entries"].([][]string)[1] = []string{"air"} }, []string{"table item has 2 rows"}},
		"missing registry":    {func(p tables) { p["registry"]["name"].([]string)[8] = "biome" }, []string{"minecraft:worldgen/biome"}},
		"duplicate entry":     {func(p tables) { p["registry"]["entries"].([][]string)[10] = []string{"a", "a"} }, []string{"minecraft:worldgen/noise"}},
		"foreign value":       {func(p tables) { p["registry_data"]["entry"].([]string)[0] = "x" }, []string{"x of worldgen/biome", "no data for minecraft:desert"}},
		"broken value":        {func(p tables) { p["registry_data"]["nbt"].([][]byte)[3] = []byte{10, 1} }, []string{"fall of damage_type"}},
		"packet twice":        {func(p tables) { p["packet"]["id"] = []uint8{0, 0, 0} }, []string{"add_entity", "bundle_delimiter"}},
		"packet gap":          {func(p tables) { p["packet"]["id"] = []uint8{0, 2, 0} }, []string{"packet 1 of play.clientbound"}},
		"packet number":       {func(p tables) { p["packet"]["id"] = []uint8{1, 0, 1} }, []string{"packet 1 of login.serverbound"}},
		"unsorted brewing":    {func(p tables) { p["brewing"]["container"] = []uint8{1, 0} }, []string{"brewing: row 1"}},
		"unsorted list":       {func(p tables) { p["spawn_rule"]["entity_types"] = [][]uint8{{}, {1, 0}} }, []string{"spawn_rule.entity_types: row 1"}},
		"entity class":        {func(p tables) { p["entity_type"]["classes"].([][]string)[0] = nil }, []string{"minecraft:cow has no class"}},
		"flat rows":           {func(p tables) { p["brewing_fuel"]["item"] = []uint8{2} }, []string{"brewing_fuel.item"}},
		"unsorted rows":       {func(p tables) { p["dispense"]["item"] = []uint8{1, 0} }, []string{"dispense.item"}},
		"dispense rows": {func(p tables) {
			for name, column := range p["dispense"] {
				p["dispense"][name] = reflect.ValueOf(column).Slice(0, 1).Interface()
			}
		}, []string{"dispense has 1 rows", "2 items"}},
		"transform type":  {func(p tables) { p["block_transform_entry"]["type"] = []string{"default", "lever"} }, []string{"axe", "lever"}},
		"transform order": {func(p tables) { p["block_transform_entry"]["entry"] = []uint8{0, 2} }, []string{"entry 2 of axe"}},
		"transform entry": {func(p tables) { p["block_transform"]["entry"] = []uint8{0, 1, 7} }, []string{"entry 7 of axe"}},
		"transform block": {func(p tables) { p["block_transform"]["from"] = []uint8{3, 2, 1} }, []string{"block_transform", "row 2 of axe"}},
		"transformer":     {func(p tables) { p["item"]["transformer"] = []string{"", "spoon"} }, []string{"minecraft:oak_log", "spoon"}},
		"animation twice": {func(p tables) { p["constant"]["value"].([]int32)[4] = 0 }, []string{"0 of ClientboundAnimatePacket", "MAGIC_CRITICAL_HIT", "WAKE_UP"}},
		"event number":    {func(p tables) { p["constant"]["value"].([]int32)[3] = 128 }, []string{"EntityEvent.TNT_PRIME is 128"}},
		"negative number": {func(p tables) { p["constant"]["value"].([]int32)[5] = -1 }, []string{"ClientboundAnimatePacket.WAKE_UP is -1"}},
		"no level events": {func(p tables) { p["constant"]["class"] = slices.Repeat([]string{"EntityEvent"}, 7) }, []string{"no numbers of LevelEvent", "no numbers of ClientboundAnimatePacket"}},
		"metadata index":  {func(p tables) { p["accessor"]["id"] = []uint8{1, 1, 2} }, []string{"minecraft:villager", "index 1"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := loadSmall(t, c.change, nil)
			wantError(t, err, c.names...)
		})
	}
}

func TestDamagedFilesAreRefused(t *testing.T) {
	pack, bundle := smallPack().encode(), encodeBundle(smallBundle())
	change := func(b []byte, f func([]byte) []byte) []byte { return f(slices.Clone(b)) }
	flip := func(at int) func([]byte) []byte { return func(b []byte) []byte { b[at] ^= 1; return b } }

	tags := smallBundle()
	tags["data/minecraft/tags/block/x.json"] = `{"values":["minecraft:nope"]}`
	tags["data/minecraft/tags/block/y.json"] = `{"values":["#x"]}`
	tags["data/minecraft/tags/block/z.json"] = `{"values":["#z"]}`

	cases := map[string]struct {
		pack, bundle []byte
		names        []string
	}{
		"checksum":      {change(pack, flip(packHeaderSize+40)), bundle, []string{"v.gvp", "checksum"}},
		"truncated":     {pack[:len(pack)-9], bundle, []string{"v.gvp", "truncated"}},
		"header only":   {pack[:30], bundle, []string{"truncated header"}},
		"magic":         {change(pack, flip(0)), bundle, []string{"not a version pack"}},
		"format":        {change(pack, flip(5)), bundle, []string{"format version"}},
		"empty":         {nil, nil, []string{"not a version pack", "not a data bundle"}},
		"bundle format": {pack, change(bundle, flip(4)), []string{"v.gvpd", "format version"}},
		"bundle cut":    {pack, bundle[:len(bundle)-1], []string{"v.gvpd", "truncated"}},
		"bundle index":  {pack, bundle[:20], []string{"v.gvpd", "truncated index"}},
		"bundle order":  {pack, change(bundle, flip(23)), []string{"v.gvpd", "index"}},
		"broken tag":    {pack, encodeBundle(map[string]string{"data/minecraft/tags/block/x.json": `{"values":[{"required":true}]}`}), []string{"tags/block/x.json"}},
		"tag entry":     {pack, encodeBundle(tags), []string{"minecraft:x of minecraft:block", "minecraft:nope", "missing entry #minecraft:x", "missing entry #minecraft:z"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeOptions(t, c.pack, c.bundle))
			wantError(t, err, c.names...)
		})
	}
	_, err := Load(Options{Pack: "no.gvp", Bundle: "no.gvpd"})
	wantError(t, err, "no.gvp", "no.gvpd")
}

func TestLayouts(t *testing.T) {
	withLayouts := func(p tables) {
		p["layout"] = map[string]any{"kind": []string{"packet", "component"}, "name": []string{"play/clientbound/add_entity", "damage"}, "hash": []string{"a1", "b2"}}
	}
	check := func(want map[string]string) error {
		_, err := loadSmall(t, withLayouts, func(o *Options) {
			o.Layouts = func(protocol int32) map[string]string {
				if protocol != 779 {
					t.Errorf("asked for protocol %d", protocol)
				}
				return want
			}
		})
		return err
	}
	if err := check(map[string]string{"packet/play/clientbound/add_entity": "a1", "component/damage": "b2"}); err != nil {
		t.Error(err)
	}
	if _, err := loadSmall(t, withLayouts, nil); err != nil {
		t.Error(err)
	}
	wantError(t, check(map[string]string{"component/damage": "b2"}), "unknown layout: packet/play/clientbound/add_entity (a1)")
	wantError(t, check(map[string]string{"component/damage": "b3", "particle/dust": "c3"}), "layout of component/damage is b2, the codec was written for b3", "missing layout: particle/dust")

	_, err := loadSmall(t, nil, func(o *Options) { o.Layouts = func(int32) map[string]string { return nil } })
	wantError(t, err, "missing table layout")
}

func FuzzParseStatic(f *testing.F) {
	small := smallPack().encode()
	f.Add(uint32(packHeaderSize), uint32(0), uint8(0))
	f.Add(uint32(len(small)-20), uint32(0xffffffff), uint8(4))
	f.Fuzz(func(t *testing.T, at, value uint32, width uint8) {
		b := slices.Clone(small)
		at = at%uint32(len(b)-packHeaderSize-4) + packHeaderSize
		switch width % 3 {
		case 0:
			b[at] = byte(value)
		case 1:
			binary.LittleEndian.PutUint16(b[at:], uint16(value))
		default:
			binary.LittleEndian.PutUint32(b[at:], value)
		}
		binary.LittleEndian.PutUint32(b[20:], crc32.ChecksumIEEE(b[packHeaderSize:]))
		if s, err := parseStatic(b, nil); err == nil {
			for i := range s.data.States {
				s.data.AppendState(nil, registry.State(i))
			}
		}
	})
}

func FuzzParseBundle(f *testing.F) {
	f.Add(encodeBundle(smallBundle()))
	f.Fuzz(func(t *testing.T, b []byte) {
		if files, err := parseBundle(b); err == nil {
			files.seal()
			files.list("data/")
		}
	})
}

// Whoever sends tags must be able to tell a registry that every client has from one that stays on the server.
func TestServerOnlyRegistriesHaveValues(t *testing.T) {
	d, err := loadSmall(t, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	noise := d.Reg["minecraft:worldgen/noise"]
	if noise.Values == nil || noise.Wire != nil || noise.Synced {
		t.Errorf("worldgen/noise looks like a built-in registry: %+v", noise)
	}
}

func TestBundleOfAnotherVersionIsRefused(t *testing.T) {
	bundle := smallBundle()
	delete(bundle, "data/minecraft/worldgen/biome/plains.json")
	_, err := Load(writeOptions(t, smallPack().encode(), encodeBundle(bundle)))
	wantError(t, err, "v.gvpd", "data/minecraft/worldgen/biome/plains.json")

	_, err = Load(writeOptions(t, smallPack().encode(), encodeBundle(nil)))
	wantError(t, err, "v.gvpd", "data/minecraft/")
}

func TestOnlyRandomDefaultsAreFilled(t *testing.T) {
	_, err := loadSmall(t, func(p tables) { p["entity_data"]["wire"].([][]byte)[2] = nil }, nil)
	wantError(t, err, "minecraft:villager has no default for Entity.FLAGS")
}

func TestPushReactionsKeepTheirMeaning(t *testing.T) {
	d, err := loadSmall(t, func(p tables) {
		p["state"]["push"] = []uint8{0, 1, 2, 3, 4, 0, 0, 0, 0, 0, 0}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if names, ok := d.Enums["PushReaction"]; ok {
		t.Errorf("PushReaction is %v, which is not the order of StateInfo.Push", names)
	}
	_, err = loadSmall(t, func(p tables) { p["enum"]["values"].([][]string)[3] = []string{"full", "rigid", "center"} }, nil)
	wantError(t, err, "SupportType")
}
