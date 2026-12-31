package versionpack

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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
		equal(t, "zombie", []bool{entity("zombie").Is("Monster"), entity("zombie").Is("Animal"), entity("zombie").SpawnsFar, entity("zombie").Peaceful, entity("cow").Peaceful}, []bool{true, false, false, false, true})
		equal(t, "zombie spawns", []string{entity("zombie").Placement, entity("squid").Placement, entity("allay").Placement, string(entity("zombie").Loot)}, []string{"on_ground", "in_water", "", "minecraft:entities/zombie"})
		equal(t, "monsters", d.Categories[entity("zombie").Category], registry.Category{Name: "monster", Cap: 70, Vanish: 128, Stay: 32})
		equal(t, "boat seats", len(entity("oak_boat").Seats), 1)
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
		crouching := uint8(slices.Index(d.Enums["Pose"], "CROUCHING"))
		if !slices.Contains(player.Poses, registry.Pose{ID: crouching, Width: 0.6, Height: 1.5, Eye: 1.27}) {
			t.Errorf("crouching player is missing in %v", player.Poses)
		}
		equal(t, "armor", d.Attributes[d.ID("minecraft:attribute", "minecraft:armor")], registry.Attribute{Max: 30, Synced: true})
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

func TestVanillaEvents(t *testing.T) {
	const none = 0
	levels := map[string][5]int32{
		"PARTICLES_AND_SOUND_DESTROY_BLOCK": {2001, 2001, 2001, 2001, 2001},
		"PARTICLES_DESTROY_BLOCK":           {none, none, none, 2014, 2014},
		"PARTICLES_AND_SOUND_WAX_ON":        {3003, 3003, 3003, none, none},
		"PARTICLES_WAX_ON":                  {none, none, none, 3003, 3003},
		"SOUND_FIREWORK_SHOOT":              {1004, 1004, 1004, 1004, none},
		"SOUND_ICICLE_LAND":                 {none, none, none, none, 1055},
		"LAVA_FIZZ":                         {1501, 1501, 1501, 1501, 1501},
	}
	entities := map[string][5]int8{
		"DEATH":     {3, 3, 3, 3, 3},
		"EAT_GRASS": {10, 10, 10, 10, 10},
		"TNT_PRIME": {10, 10, 70, 70, 70},
		"BOAT_SINK": {none, none, none, 71, 71},
	}
	animations := map[string][]string{
		"1.21.11": {"SWING_MAIN_HAND", "", "WAKE_UP", "SWING_OFF_HAND", "CRITICAL_HIT", "MAGIC_CRITICAL_HIT"},
		"26.4.1":  {"WAKE_UP", "CRITICAL_HIT", "MAGIC_CRITICAL_HIT"},
	}
	animations["26.1.2"], animations["26.2"], animations["26.3"] = animations["1.21.11"], animations["1.21.11"], animations["26.4.1"]
	versions := []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		column := slices.Index(versions, version)
		for name, want := range levels {
			event, err := d.LevelEvent(name)
			equal(t, name, []any{event.Number, err == nil}, []any{want[column], want[column] != none})
		}
		for name, want := range entities {
			event, err := d.EntityEvent(name)
			equal(t, name, []any{event.Number, err == nil}, []any{want[column], want[column] != none})
		}
		equal(t, "animations", d.Enums["ClientboundAnimatePacket"], animations[version])
		known := map[registry.LevelEvent]bool{{}: true}
		for _, event := range d.LevelEvents {
			known[event] = true
		}
		for _, transform := range d.Transforms {
			if !known[transform.LevelEvent] {
				t.Errorf("%s has the unknown level event %d", transform.Tool, transform.LevelEvent.Number)
			}
		}
	})
}

func TestVanillaRules(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		item := func(name string) registry.ID {
			id := d.ID("minecraft:item", key.MC(name))
			if name != "" && id == registry.None {
				t.Fatalf("no item %s", name)
			}
			return id
		}
		potion := func(name string) registry.ID { return d.ID("minecraft:potion", key.MC(name)) }
		state := func(text string) registry.State {
			s, err := d.ParseState(text)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}

		coal, _ := d.Fuel(item("coal"))
		// Recipes for blast furnaces and smokers take 100 ticks up to 26.2 and 200 from then on.
		fast := float32(1)
		if d.Version.Protocol >= 777 {
			fast = 2
		}
		equal(t, "coal", coal, registry.Fuel{Item: item("coal"), Ticks: 1600, FastTicks: 800, Speed: 1, FastSpeed: fast})
		lava, _ := d.Fuel(item("lava_bucket"))
		equal(t, "lava", lava.Ticks, int32(20000))
		_, burns := d.Fuel(item("stone"))
		equal(t, "stone burns", burns, false)
		seeds, _ := d.Compost(item("wheat_seeds"))
		cake, _ := d.Compost(item("cake"))
		equal(t, "compost", []float32{seeds.Chance, cake.Chance}, []float32{0.3, 1})
		powder, _ := d.BrewingFuel(item("blaze_powder"))
		equal(t, "blaze powder", powder, registry.BrewingFuel{Item: item("blaze_powder"), Uses: 20, Speed: 1})

		brew := func(container, in, reagent string) (string, string) {
			for _, b := range d.Brewing {
				if b.Container == item(container) && (b.Potion == registry.None || b.Potion == potion(in)) && b.Reagent == item(reagent) {
					out := in
					if b.ResultPotion != registry.None {
						out = strings.TrimPrefix(string(d.Reg["minecraft:potion"].Key(b.ResultPotion)), "minecraft:")
					}
					return strings.TrimPrefix(string(d.Items[b.Result].Key), "minecraft:"), out
				}
			}
			return "", ""
		}
		for _, c := range [][5]string{
			{"potion", "water", "nether_wart", "potion", "awkward"}, {"splash_potion", "awkward", "sugar", "splash_potion", "swiftness"},
			{"potion", "swiftness", "gunpowder", "splash_potion", "swiftness"}, {"splash_potion", "healing", "dragon_breath", "lingering_potion", "healing"},
			{"potion", "water", "dirt", "", ""},
		} {
			out, contents := brew(c[0], c[1], c[2])
			equal(t, "brewing "+strings.Join(c[:3], " "), []string{out, contents}, c[3:])
		}

		transform := func(tool, from string) (*registry.Transform, registry.BlockChange) {
			for i := range d.Transforms {
				if c, ok := d.Transforms[i].Change(d.ID("minecraft:block", key.MC(from))); ok && d.Transforms[i].Tool == d.Items[item(tool)].Transformer {
					return &d.Transforms[i], c
				}
			}
			t.Fatalf("%s does nothing to %s", tool, from)
			return nil, registry.BlockChange{}
		}
		sounds := d.Reg["minecraft:sound_event"]
		for _, c := range []struct {
			tool, from, to string
			keep, air      bool
			event          int32
			sound          key.Key
		}{
			{"iron_axe", "oak_log", "stripped_oak_log", true, false, 0, "minecraft:item.axe.strip"},
			{"iron_axe", "exposed_copper", "copper_block", false, false, 3005, "minecraft:item.axe.scrape"},
			{"iron_axe", "waxed_copper_chest", "copper_chest", true, false, 3004, "minecraft:item.axe.wax_off"},
			{"iron_shovel", "grass_block", "dirt_path", false, true, 0, "minecraft:item.shovel.flatten"},
			{"iron_hoe", "dirt", "farmland", false, true, 0, "minecraft:item.hoe.till"},
			{"iron_hoe", "rooted_dirt", "dirt", false, false, 0, "minecraft:item.hoe.till"},
		} {
			entry, change := transform(c.tool, c.from)
			got := []any{change.To, change.KeepProperties, change.NeedsAirAbove, entry.LevelEvent.Number, sounds.Key(entry.Sound), entry.BothHalves}
			equal(t, c.tool+" on "+c.from, got, []any{state(c.to), c.keep, c.air, c.event, c.sound, strings.HasSuffix(c.from, "chest")})
		}
		path, _ := transform("iron_shovel", "grass_block")
		roots, _ := transform("iron_hoe", "rooted_dirt")
		equal(t, "faces, loot", []any{path.ForbiddenFaces, roots.ForbiddenFaces, roots.Loot, roots.Drop}, []any{uint8(1), uint8(0), key.Key("minecraft:till/rooted_dirt"), "clicked_face"})
		if _, change := transform("honeycomb", "copper_block"); change.To != state("waxed_copper_block") {
			t.Error("honeycomb does not wax copper")
		}

		arrow, dirt := d.Dispense[item("arrow")], d.Dispense[item("dirt")]
		equal(t, "arrow", []any{arrow.Kinds, arrow.Power, arrow.Uncertainty}, []any{[]string{"shoot_projectile"}, float32(1.1), float32(6)})
		equal(t, "dirt", []any{dirt.Kinds[len(dirt.Kinds)-1], dirt.Power}, []any{"drop_item", float32(0)})
		equal(t, "fire charge", sounds.Key(d.Dispense[item("fire_charge")].Sound), key.Key("minecraft:entity.blaze.shoot"))

		entities := d.Reg["minecraft:entity_type"]
		egg, stick, dye := d.Items[item("zombie_spawn_egg")], d.Items[item("stick")], d.Items[item("red_dye")]
		equal(t, "placed entities", []key.Key{entities.Key(egg.Entity), entities.Key(d.Items[item("oak_boat")].Entity), entities.Key(stick.Entity)}, []key.Key{"minecraft:zombie", "minecraft:oak_boat", ""})
		if stick.Dye != registry.None || d.Enums["DyeColor"][dye.Dye] != "RED" {
			t.Errorf("dye of stick is %d, of red dye %d", stick.Dye, dye.Dye)
		}

		fall := func(name string) float32 { return d.Blocks[d.ID("minecraft:block", key.MC(name))].FallDamage }
		equal(t, "fall damage", []float32{fall("stone"), fall("hay_block"), fall("slime_block")}, []float32{1, 0.2, 0})
		fox := d.Entities[d.ID("minecraft:entity_type", "minecraft:fox")]
		equal(t, "fox", fox.Immune, []registry.ID{d.ID("minecraft:block", "minecraft:sweet_berry_bush")})

		push := func(text string) uint8 { return d.States[state(text)].Push }
		equal(t, "push", []uint8{push("stone"), push("white_glazed_terracotta"), push("torch"), push("obsidian")}, []uint8{registry.PushPull, registry.PushOnly, registry.PushBreaks, registry.PushBlocked})

		// From 26.3 on water in leaves counts for the height without leaves.
		wet := uint8(0b011111)
		if d.Version.Protocol >= 777 {
			wet = 0b111111
		}
		heights := func(text string) uint8 { return d.States[state(text)].Heightmaps }
		equal(t, "heightmaps", []uint8{heights("air"), heights("torch"), heights("water"), heights("oak_leaves"), heights("oak_leaves[waterlogged=true]"), heights("stone")}, []uint8{0, 0b000011, 0b110011, 0b011111, wet, 0b111111})
	})
}

// Rules did not change between the versions, so every pack must agree with the newest one.
func TestRulesAgreeAcrossVersions(t *testing.T) {
	type rules struct {
		fuel, compost map[key.Key][3]float32
	}
	all := map[string]rules{}
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		r := rules{map[key.Key][3]float32{}, map[key.Key][3]float32{}}
		for _, f := range d.Fuels {
			r.fuel[d.Items[f.Item].Key] = [3]float32{float32(f.Ticks), float32(f.FastTicks), f.Speed}
		}
		for _, c := range d.Composts {
			r.compost[d.Items[c.Item].Key] = [3]float32{c.Chance}
		}
		all[version] = r
	})
	newest := all["26.4.1"]
	for version, r := range all {
		for k, want := range r.fuel {
			if newest.fuel[k] != want {
				t.Errorf("%s: fuel %s is %v, in 26.4.1 %v", version, k, want, newest.fuel[k])
			}
		}
		for k, want := range r.compost {
			if newest.compost[k] != want {
				t.Errorf("%s: compost %s is %v, in 26.4.1 %v", version, k, want, newest.compost[k])
			}
		}
	}
}

func TestTradesExistInEveryVersion(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		trades, sets := d.Reg["minecraft:villager_trade"], d.Reg["minecraft:trade_set"]
		if len(trades.Keys) < 380 || len(sets.Keys) != 68 {
			t.Errorf("%d trades in %d sets", len(trades.Keys), len(sets.Keys))
		}
		for _, set := range sets.Keys {
			doc, _ := d.Files("data/minecraft/trade_set/" + strings.TrimPrefix(string(set), "minecraft:") + ".json")
			var v struct{ Trades string }
			if err := json.Unmarshal(doc, &v); err != nil || len(d.Tags["minecraft:villager_trade"][key.Key(strings.TrimPrefix(v.Trades, "#"))]) == 0 {
				t.Errorf("%s has no trades: %s (%v)", set, doc, err)
			}
		}
	})
}

// The oldest version has its trades in code, so the extractor writes them as documents.
func TestDocumentsAreMerged(t *testing.T) {
	eachPack(t, func(t *testing.T, version string, d *registry.Data) {
		documents := rawPack(t, version).tables["document"]
		if documents == nil {
			equal(t, "trades in code", d.Version.Protocol < 775, false)
			return
		}
		texts, trades := documents.strings("json"), 0
		for i, path := range documents.strings("path") {
			if doc, _ := d.Files(path); string(doc) != texts[i] {
				t.Errorf("%s is %.80q, want %.80q", path, doc, texts[i])
			}
			_, rest := splitPath(path)
			owner, entry := ownerOf(d.Reg, strings.TrimPrefix(rest, "tags/"))
			if owner == nil {
				t.Errorf("%s belongs to no registry", path)
				continue
			}
			name := key.MC(strings.TrimSuffix(entry, ".json"))
			if _, ok := d.Tags[owner.Name][name]; !ok && isTag(path) {
				t.Errorf("%s has no tag %s", owner.Name, name)
			}
			if owner.ID(name) == registry.None && !isTag(path) {
				t.Errorf("%s has no entry %s", owner.Name, name)
			}
			if owner.Name == "minecraft:villager_trade" && !isTag(path) {
				trades++
			}
		}
		equal(t, "trades", len(d.Reg["minecraft:villager_trade"].Keys), trades)
	})
}

func TestBundlesOfOtherVersionsAreRefused(t *testing.T) {
	dir := envDir(t, "GOPHER_PACK_DIR")
	bundles, _ := filepath.Glob(filepath.Join(dir, "*.gvpd"))
	eachPack(t, func(t *testing.T, version string, _ *registry.Data) {
		for _, bundle := range bundles {
			o := Options{Pack: filepath.Join(dir, version+".gvp"), Bundle: bundle, Datapacks: []Datapack{datapack(nil)}}
			if _, err := Load(o); (err == nil) != (filepath.Base(bundle) == version+".gvpd") {
				t.Errorf("bundle %s: %v", filepath.Base(bundle), err)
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
		sent := map[key.Key]bool{}
		for range c.varint() {
			name := key.Key(c.text())
			sent[name] = true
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
		// Clients refuse tags of registries that only the server has.
		for name := range d.Tags {
			if known := d.Reg[name].Values == nil || d.Reg[name].Synced; known && !sent[name] && name != "minecraft:potion" {
				t.Errorf("tags of %s look like something for clients", name)
			}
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
			if _, err := NBT(doc); err != nil {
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
				got, err := NBT(doc)
				want, _, _ := nbt.DecodeNetwork(r.Wire[id])
				if err != nil || !sameMeaning(want, got) {
					t.Errorf("%s: %v\n%s\n%s", path, err, nbt.Format(got), nbt.Format(want))
				}
			}
		}
	})
}

func TestLoadWithinBudget(t *testing.T) {
	dir, best := envDir(t, "GOPHER_PACK_DIR"), time.Hour
	for range 5 {
		start := time.Now()
		if _, err := Load(Options{Pack: filepath.Join(dir, "26.4.1.gvp"), Bundle: filepath.Join(dir, "26.4.1.gvpd")}); err != nil {
			t.Fatal(err)
		}
		best = min(best, time.Since(start))
	}
	if best > 150*time.Millisecond {
		t.Errorf("loading takes %v", best)
	}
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

// TestClimates compares the climates of the pack with those that the game told the oracle of world generation.
func TestClimates(t *testing.T) {
	dir := envDir(t, "GOPHER_WORLDGEN_ORACLE")
	d, err := Load(Options{Pack: filepath.Join(dir, "gvp", "26.4.1.gvp"), Bundle: filepath.Join(dir, "gvp", "26.4.1.gvpd")})
	if err != nil {
		t.Fatal(err)
	}
	for _, preset := range []string{"overworld", "nether"} {
		raw, err := os.ReadFile(filepath.Join(dir, "out", "26.4.1", "parameters-"+preset+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Fields(string(raw))
		if len(lines) != 14*len(d.Climates[preset]) || len(lines) == 0 {
			t.Fatalf("%s has %d climates, the game %d", preset, len(d.Climates[preset]), len(lines)/14)
		}
		for i, c := range d.Climates[preset] {
			var want []string
			for k := range c.Min {
				want = append(want, fmt.Sprint(c.Min[k]), fmt.Sprint(c.Max[k]))
			}
			want = append(want, fmt.Sprint(c.Offset), string(d.Reg["minecraft:worldgen/biome"].Key(c.Biome)))
			if got := lines[14*i : 14*i+14]; !slices.Equal(got, want) {
				t.Fatalf("%s %d: the game has %v, the pack %v", preset, i, got, want)
			}
		}
	}
}
