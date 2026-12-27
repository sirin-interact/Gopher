package versionpack

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func envDir(t testing.TB, name string) string {
	dir := os.Getenv(name)
	if dir == "" {
		t.Skip(name + " is not set")
	}
	return dir
}

// eachPack runs f for every extracted version in GOPHER_PACK_DIR.
func eachPack(t *testing.T, f func(t *testing.T, version string, d *registry.Data)) {
	paths, err := filepath.Glob(filepath.Join(envDir(t, "GOPHER_PACK_DIR"), "*.gvp"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no packs found: %v", err)
	}
	for _, path := range paths {
		version := strings.TrimSuffix(filepath.Base(path), ".gvp")
		t.Run(version, func(t *testing.T) {
			d, err := Load(Options{Pack: path, Bundle: path + "d"})
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "version", d.Version.Name, version)
			f(t, version, d)
		})
	}
}

func rawPack(t *testing.T, version string) *pack {
	b, err := os.ReadFile(filepath.Join(envDir(t, "GOPHER_PACK_DIR"), version+".gvp"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := parsePack(b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// readJSONFile skips the test when a version has no such reference file.
func readJSONFile(t *testing.T, out any, parts ...string) {
	t.Helper()
	path := filepath.Join(parts...)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("%s does not exist", path)
	}
	if err == nil {
		err = json.Unmarshal(b, out)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestStatesMatchReport(t *testing.T) {
	reports := envDir(t, "GOPHER_REPORTS")
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		var report map[key.Key]struct {
			Properties map[string][]string
			States     []struct {
				ID         registry.State
				Default    bool
				Properties map[string]string
			}
		}
		readJSONFile(t, &report, reports, version, "blocks.json")
		equal(t, "blocks", len(d.Blocks), len(report))
		states := 0
		for name, r := range report {
			b := &d.Blocks[d.ID("minecraft:block", name)]
			if int(b.Count()) != len(r.States) || len(b.Props) != len(r.Properties) {
				t.Fatalf("%s has %d states and %d properties", name, b.Count(), len(b.Props))
			}
			for i, p := range b.Props {
				if !slices.Equal(p.Values, r.Properties[p.Name]) || i > 0 && b.Props[i-1].Name >= p.Name {
					t.Fatalf("%s: property %s", name, p.Name)
				}
			}
			for _, s := range r.States {
				got := b.Default
				for property, value := range s.Properties {
					var ok bool
					if got, ok = b.With(got, property, value); !ok {
						t.Fatalf("%s has no %s=%s", name, property, value)
					}
					if v, _ := b.Value(s.ID, property); v != value {
						t.Fatalf("state %d: %s is %s, want %s", s.ID, property, v, value)
					}
				}
				if got != s.ID || s.Default != (s.ID == b.Default) || d.BlockOf(s.ID) != b {
					t.Fatalf("%s %v is state %d, want %d", name, s.Properties, got, s.ID)
				}
				states++
			}
		}
		equal(t, "states", len(d.States), states)
	})
}

func TestIDsMatchReport(t *testing.T) {
	reports := envDir(t, "GOPHER_REPORTS")
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		type entry struct {
			ID registry.ID `json:"protocol_id"`
		}
		var registries map[key.Key]struct{ Entries map[key.Key]entry }
		readJSONFile(t, &registries, reports, version, "registries.json")
		for name, r := range registries {
			if len(d.Reg[name].Keys) != len(r.Entries) {
				t.Errorf("%s has %d entries, want %d", name, len(d.Reg[name].Keys), len(r.Entries))
			}
			for k, e := range r.Entries {
				if id := d.ID(name, k); id != e.ID || d.Reg[name].Key(id) != k {
					t.Errorf("%s of %s is %d, want %d", k, name, id, e.ID)
				}
			}
		}
		var packets map[string]map[string]map[string]entry
		readJSONFile(t, &packets, reports, version, "packets.json")
		flows := 0
		for state, directions := range packets {
			for direction, names := range directions {
				list := d.Packets[state+"."+direction]
				equal(t, state+"."+direction, len(list), len(names))
				for name, e := range names {
					if got := "minecraft:" + list[e.ID]; got != name {
						t.Errorf("packet %d of %s.%s is %s, want %s", e.ID, state, direction, got, name)
					}
				}
				flows++
			}
		}
		equal(t, "flows", len(d.Packets), flows)
	})
}

func TestItemComponentsMatchReport(t *testing.T) {
	reports := envDir(t, "GOPHER_REPORTS")
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		type item struct{ Components map[key.Key]json.RawMessage }
		var all map[key.Key]item
		if _, err := os.Stat(filepath.Join(reports, version, "items.json")); err == nil {
			readJSONFile(t, &all, reports, version, "items.json")
		}
		types := d.Reg["minecraft:data_component_type"]
		for i := range d.Items {
			it := &d.Items[i]
			want, ok := all[it.Key]
			if !ok {
				readJSONFile(t, &want, reports, version, "minecraft", "components", "item", strings.TrimPrefix(string(it.Key), "minecraft:")+".json")
			}
			for _, c := range it.Components {
				if _, ok := want.Components[types.Key(c.Type)]; !ok {
					t.Errorf("%s has %s, the report does not", it.Key, types.Key(c.Type))
				}
			}
			if len(it.Components) != len(want.Components) {
				t.Errorf("%s has %d components, want %d", it.Key, len(it.Components), len(want.Components))
			}
		}
	})
}

// The extractor can write the same tables as JSON, which this test reads independently of the binary reader.
func TestBinaryEqualsJSON(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, _ *registry.Data) {
		var doc map[string]json.RawMessage
		readJSONFile(t, &doc, envDir(t, "GOPHER_PACK_DIR"), version+".json")
		p, values := rawPack(t, version), 0
		equalValue := func(c *column, i int, want any) bool {
			values++
			switch c.kind {
			case kindString:
				return p.strings[c.integer(i)] == want
			case kindF32, kindF64:
				if s, ok := want.(string); ok {
					want, _ = strconv.ParseFloat(s, 64)
				}
				f, ok := want.(float64)
				if c.kind == kindF32 {
					return ok && math.Float32frombits(binary.LittleEndian.Uint32(c.data[4*i:])) == float32(f)
				}
				return ok && math.Float64frombits(binary.LittleEndian.Uint64(c.data[8*i:])) == f
			default:
				return float64(c.integer(i)) == want
			}
		}
		for _, table := range p.tables {
			var columns map[string]any
			if err := json.Unmarshal(doc[table.name], &columns); err != nil {
				t.Fatal(table.name, err)
			}
			equal(t, table.name+" columns", len(table.columns), len(columns)-1)
			for name, c := range table.columns {
				rows, _ := columns[name].([]any)
				if len(rows) != table.rows {
					t.Fatalf("%s.%s has %d rows in JSON, want %d", table.name, name, len(rows), table.rows)
				}
				for i, row := range rows {
					list, from := []any{row}, i
					if c.list {
						list, from = row.([]any), int(c.starts[i])
						if int(c.starts[i+1])-from != len(list) {
							t.Fatalf("%s.%s: row %d has another length", table.name, name, i)
						}
					}
					for k, want := range list {
						if !equalValue(&c, from+k, want) {
							t.Fatalf("%s.%s: row %d differs from %v", table.name, name, i, want)
						}
					}
				}
			}
		}
		t.Logf("%d values", values)
	})
}

func TestVanillaFacts(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		block := func(name string) *registry.Block { return &d.Blocks[d.ID("minecraft:block", key.MC(name))] }
		state := func(name string) *registry.StateInfo { return &d.States[block(name).Default] }
		entity := func(name string) *registry.EntityType {
			return &d.Entities[d.ID("minecraft:entity_type", key.MC(name))]
		}
		equal(t, "stone", []float32{state("stone").Hardness, block("stone").Resistance}, []float32{1.5, 6})
		equal(t, "obsidian", []float32{state("obsidian").Hardness, block("obsidian").Resistance}, []float32{50, 1200})
		equal(t, "bedrock", state("bedrock").Hardness, float32(-1))
		equal(t, "light", []uint8{state("torch").Light, state("glowstone").Light, state("lava").Light}, []uint8{14, 15, 15})
		equal(t, "dampening", []uint8{state("water").Dampening, state("stone").Dampening, state("glass").Dampening}, []uint8{1, 15, 0})
		equal(t, "ice, soul sand, honey", []float32{block("ice").Friction, block("soul_sand").Speed, block("honey_block").Jump}, []float32{0.98, 0.4, 0.5})
		equal(t, "fence", d.Shapes[state("oak_fence").Collision], []geom.AABB{{Min: geom.Vec3{X: 0.375, Z: 0.375}, Max: geom.Vec3{X: 0.625, Y: 1.5, Z: 0.625}}})
		equal(t, "stairs", len(d.Shapes[state("oak_stairs").Collision]), 2)
		equal(t, "planks burn", []uint8{block("oak_planks").IgniteOdds, block("oak_planks").BurnOdds}, []uint8{5, 20})
		equal(t, "sturdy", []uint32{state("stone").Sturdy, state("torch").Sturdy}, []uint32{0x3ffff, 0})
		equal(t, "torch sound", d.Reg["minecraft:sound_event"].Key(d.Sounds[state("stone").Sound].Break), key.Key("minecraft:block.stone.break"))
		equal(t, "stone and bedrock spawns", []bool{len(d.Spawns[state("stone").SpawnRule]) > 100, len(d.Spawns[state("bedrock").SpawnRule]) > 100}, []bool{true, false})
		equal(t, "chest", d.Reg["minecraft:block_entity_type"].Key(block("chest").Entity), key.Key("minecraft:chest"))
		equal(t, "water", d.Fluids[state("water").Fluid], registry.FluidState{Fluid: d.ID("minecraft:fluid", "minecraft:water"), Amount: 8, Source: true, Height: float32(8) / 9, Block: block("water").Default})
		equal(t, "classes", []string{block("oak_door").Class, block("chest").Class, entity("zombie").Class}, []string{"DoorBlock", "ChestBlock", "Zombie"})
		equal(t, "items", []registry.ID{block("water").Item, d.Items[d.ID("minecraft:item", "minecraft:stick")].Block}, []registry.ID{registry.None, registry.None})
		equal(t, "bucket", d.Items[d.ID("minecraft:item", "minecraft:lava_bucket")].Remainder, d.ID("minecraft:item", "minecraft:bucket"))

		for flag, names := range map[registry.StateFlag][2]string{
			registry.Air: {"cave_air", "stone"}, registry.Replaceable: {"short_grass", "stone"}, registry.Solid: {"stone", "torch"}, registry.Occludes: {"stone", "glass"},
			registry.NeedsTool: {"stone", "dirt"}, registry.TicksRandomly: {"wheat", "stone"}, registry.Suffocates: {"stone", "glass"}, registry.Conducts: {"stone", "glass"},
			registry.OutlineOffset: {"dandelion", "stone"}, registry.CollisionOffset: {"bamboo", "dandelion"}, registry.ContextCollision: {"scaffolding", "stone"},
			registry.ShapesLight: {"oak_stairs", "stone"}, registry.PassesSkyLight: {"glass", "stone"}, registry.SolidRender: {"stone", "oak_stairs"}, registry.IgnitedByLava: {"oak_planks", "stone"},
			registry.Liquid: {"water", "stone"}, registry.SignalSource: {"redstone_block", "stone"}, registry.AnalogOutput: {"chest", "stone"}, registry.LargeCollision: {"oak_fence", "stone"},
			registry.FullCollision: {"stone", "oak_fence"}, registry.PathLand: {"torch", "stone"}, registry.PathWater: {"water", "stone"}, registry.PathAir: {"torch", "stone"},
			registry.RespawnInside: {"air", "stone"}, registry.ContextOutline: {"scaffolding", "stone"}, registry.FluidTicksRandomly: {"lava", "water"},
		} {
			if state(names[0]).Flags&flag == 0 || state(names[1]).Flags&flag != 0 {
				t.Errorf("flag %b is wrong for %v", flag, names)
			}
		}

		player := entity("player")
		equal(t, "player", []float32{player.Width, player.Height, player.Eye}, []float32{0.6, 1.8, 1.62})
		equal(t, "zombie", []float32{entity("zombie").Width, entity("zombie").Height, entity("zombie").Eye}, []float32{0.6, 1.95, 1.74})
		equal(t, "zombie category", d.Enums["MobCategory"][entity("zombie").Category], "monster")
		equal(t, "zombie health", entity("zombie").Attributes[d.ID("minecraft:attribute", "minecraft:max_health")], 20.0)
		equal(t, "first field", d.Enums["EntityDataSerializer"][player.Fields[0].Serializer], "byte")

		for name, xp := range map[string][2]int32{
			"coal_ore": {0, 2}, "redstone_ore": {1, 5}, "deepslate_redstone_ore": {1, 5}, "sculk_sensor": {5, 5}, "calibrated_sculk_sensor": {5, 5},
			"sculk_shrieker": {5, 5}, "creaking_heart": {20, 24}, "stone": {0, 0},
		} {
			equal(t, name+" experience", [2]int32{block(name).XPMin, block(name).XPMax}, xp)
		}
		villager, zombieVillager := entity("villager"), entity("zombie_villager")
		data := func(e *registry.EntityType) []byte {
			i := slices.IndexFunc(e.Fields, func(f registry.MetaField) bool { return f.Name == "DATA_VILLAGER_DATA" })
			return e.Fields[i].Default
		}
		equal(t, "zombie villager data", data(zombieVillager), data(villager))

		equal(t, "state bits", d.StateBits, map[bool]uint8{true: 16, false: 15}[len(d.States) > 1<<15])
		equal(t, "biome bits", d.BiomeBits, uint8(7))
		equal(t, "biome size", d.BiomeSize, map[bool]int{true: 4096, false: 64}[version == "26.4.1"])
	})
}

func TestHeightmapMasksMatchPack(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		types := []string{"WORLD_SURFACE_WG", "WORLD_SURFACE", "OCEAN_FLOOR_WG", "OCEAN_FLOOR", "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES"}
		equal(t, "types", d.Enums["Heightmap$Types"], types)
		p := rawPack(t, version)
		if _, ok := p.table("state").columns["heightmaps"]; !ok {
			t.Skip("the pack has no heightmap column")
		}
		want, wrong := integers[uint8](p.table("state"), "heightmaps"), 0
		for s, mask := range d.HeightmapMasks() {
			if mask != want[s] {
				if wrong++; wrong < 10 {
					t.Errorf("%s: %06b, want %06b", d.AppendState(nil, registry.State(s)), mask, want[s])
				}
			}
		}
	})
}

type goldenFile struct {
	Vectors []struct{ Name, Hex string }
}

func (g *goldenFile) packet(t *testing.T, i int) *cursor {
	b, err := hex.DecodeString(g.Vectors[i].Hex)
	if err != nil {
		t.Fatal(err)
	}
	c := &cursor{b: b}
	c.varint()
	return c
}

func (c *cursor) varint() int {
	v, n := binary.Uvarint(c.b)
	c.take(uint64(n))
	return int(v)
}

func (c *cursor) text() string { return string(c.take(uint64(c.varint()))) }

func TestSyncedRegistriesMatchGolden(t *testing.T) {
	golden := envDir(t, "GOPHER_GOLDEN")
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		var g goldenFile
		readJSONFile(t, &g, golden, version, "core", "registries_full.json")
		synced := 0
		for _, r := range d.Reg {
			if r.Synced {
				synced++
			}
		}
		equal(t, "synced registries", synced, len(g.Vectors))
		for i := range g.Vectors {
			c := g.packet(t, i)
			r := d.Reg[key.Key(c.text())]
			n := c.varint()
			equal(t, string(r.Name), len(r.Keys), n)
			for id := range n {
				if name := c.text(); string(r.Keys[id]) != name || c.u8() != 1 {
					t.Fatalf("%s: entry %d is %s, want %s", r.Name, id, r.Keys[id], name)
				}
				want, size, err := nbt.DecodeNetwork(c.b)
				got, _, _ := nbt.DecodeNetwork(r.Wire[id])
				if err != nil || !nbt.Equal(got, want) {
					t.Errorf("%s: data of %s differs (%v)\n%v\n%v", r.Name, r.Keys[id], err, nbt.Format(got), nbt.Format(want))
				}
				c.take(uint64(size))
			}
			if c.short || len(c.b) > 0 {
				t.Errorf("%s: %d bytes left", r.Name, len(c.b))
			}
		}
	})
}

func TestTagsMatchGolden(t *testing.T) {
	golden := envDir(t, "GOPHER_GOLDEN")
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		var g goldenFile
		readJSONFile(t, &g, golden, version, "core", "tags_full.json")
		c, total := g.packet(t, 0), 0
		for range c.varint() {
			name := key.Key(c.text())
			tags := c.varint()
			equal(t, "tags of "+string(name), len(d.Tags[name]), tags)
			for range tags {
				tag := key.Key(c.text())
				ids := make([]registry.ID, c.varint())
				for i := range ids {
					ids[i] = registry.ID(c.varint())
				}
				slices.Sort(ids)
				if !slices.Equal(d.Tags[name][tag], ids) {
					t.Errorf("tag %s of %s is %v, want %v", tag, name, d.Tags[name][tag], ids)
				}
				total++
			}
		}
		if c.short || len(c.b) > 0 {
			t.Error("golden packet was not read to its end")
		}
		t.Logf("%d tags", total)
	})
}

func TestEntityFieldsMatchGolden(t *testing.T) {
	golden := envDir(t, "GOPHER_GOLDEN")
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		var g struct {
			Serializers map[string]string
			Entities    map[key.Key]struct {
				ID   registry.ID
				Data []struct {
					Index             uint8
					Serializer        registry.ID
					Field, DefaultHex string
				}
			}
		}
		readJSONFile(t, &g, golden, version, "derived", "entity-meta.json")
		names := d.Enums["EntityDataSerializer"]
		equal(t, "serializers", len(names), len(g.Serializers))
		for id, name := range names {
			equal(t, "serializer", name, g.Serializers[strconv.Itoa(id)])
		}
		for name, want := range g.Entities {
			fields := d.Entities[want.ID].Fields
			if d.Entities[want.ID].Key != name || len(fields) != len(want.Data) {
				t.Errorf("%s has %d fields, want %d", name, len(fields), len(want.Data))
				continue
			}
			for i, w := range want.Data {
				f := fields[i]
				random := name == "minecraft:zombie_villager" && f.Name == "DATA_VILLAGER_DATA"
				if f.Index != w.Index || f.Serializer != w.Serializer || f.Name != w.Field || hex.EncodeToString(f.Default) != w.DefaultHex && !random {
					t.Errorf("%s: field %+v, want %+v", name, f, w)
				}
			}
		}
	})
}

func TestVanillaFilesConvertToNBT(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		n := 0
		for _, path := range d.Dir("data/") {
			if !strings.HasSuffix(path, ".json") {
				continue
			}
			doc, _ := d.Files(path)
			if _, err := nbtFromJSON(doc); err != nil {
				t.Errorf("%s: %v", path, err)
			}
			n++
		}
		if n < 5000 || len(d.Dir("data/minecraft/recipe/")) < 1000 {
			t.Errorf("only %d files", n)
		}
	})
}

// sameMeaning ignores number widths and lists that could be arrays, which the client's codecs do not tell apart.
func sameMeaning(vanilla, converted any) bool {
	if x, ok := nbt.AsFloat64(vanilla); ok {
		y, ok := nbt.AsFloat64(converted)
		return ok && float32(x) == float32(y)
	}
	switch v := vanilla.(type) {
	case *nbt.Compound:
		c, ok := converted.(*nbt.Compound)
		if !ok {
			return false
		}
		for k, x := range v.All() {
			if y, ok := c.Get(k); !ok || !sameMeaning(x, y) {
				return false
			}
		}
		return true
	case *nbt.List:
		l, ok := converted.(*nbt.List)
		return ok && slices.EqualFunc(v.Items, l.Items, sameMeaning)
	case []int32:
		l, ok := converted.(*nbt.List)
		return ok && slices.EqualFunc(v, l.Items, func(x int32, y any) bool { return x == y })
	}
	return nbt.Equal(vanilla, converted)
}

// Vanilla entries, read as if a datapack had brought them, must mean the same as what Mojang's codecs send.
func TestConvertedEntriesMatchNetworkData(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		for name, r := range d.Reg {
			for id := range r.Wire {
				path := strings.NewReplacer("minecraft:", "").Replace("data/minecraft/" + string(name) + "/" + string(r.Keys[id]) + ".json")
				doc, ok := d.Files(path)
				if !ok {
					t.Errorf("no file %s", path)
					continue
				}
				got, err := nbtFromJSON(doc)
				want, _, _ := nbt.DecodeNetwork(r.Wire[id])
				if err != nil || !sameMeaning(want, got) {
					t.Errorf("%s: %v\n%s\n%s", path, err, nbt.Format(got), nbt.Format(want))
				}
			}
		}
	})
}

func BenchmarkLoad(b *testing.B) {
	dir := envDir(b, "GOPHER_PACK_DIR")
	o := Options{Pack: filepath.Join(dir, "26.4.1.gvp"), Bundle: filepath.Join(dir, "26.4.1.gvpd")}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Load(o); err != nil {
			b.Fatal(err)
		}
	}
}
