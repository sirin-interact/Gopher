package versionpack

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func datapack(files map[string]string) Datapack {
	m := fstest.MapFS{"pack.mcmeta": {Data: []byte(`{"pack":{"min_format":129,"max_format":129}}`)}}
	for name, doc := range files {
		m[name] = &fstest.MapFile{Data: []byte(doc)}
	}
	return Datapack{Name: "test", FS: m}
}

func loadWith(t *testing.T, packs ...Datapack) (*registry.Data, string, error) {
	t.Helper()
	var warnings strings.Builder
	d, err := loadSmall(t, nil, func(o *Options) {
		o.Datapacks = packs
		o.Warn = func(err error) { warnings.WriteString(err.Error() + "\n") }
	})
	return d, warnings.String(), err
}

func TestDatapackEntriesFollowVanillaOnes(t *testing.T) {
	d, warnings, err := loadWith(t, datapack(map[string]string{
		"data/minecraft/worldgen/biome/plains.json":     `{"temperature":1.5,"has_precipitation":true}`,
		"data/aaa/worldgen/biome/deep/sky.json":         `{"temperature":-1}`,
		"data/zzz/worldgen/biome/sea.json":              `{"temperature":0.5}`,
		"data/aaa/worldgen/noise/bumps.json":            `{"firstOctave":-3}`,
		"data/aaa/worldgen/biome/notes.txt":             `not json`,
		"data/aaa/worldgen/unknown/thing.json":          `{}`,
		"data/minecraft/tags/worldgen/biome/hills.json": `{"values":["aaa:deep/sky","minecraft:plains"]}`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "warnings", warnings, "")
	biomes := d.Reg["minecraft:worldgen/biome"]
	equal(t, "biomes", biomes.Keys, []key.Key{"minecraft:desert", "minecraft:plains", "minecraft:swamp", "aaa:deep/sky", "zzz:sea"})
	equal(t, "custom", biomes.Custom, []bool{false, true, false, true, true})
	equal(t, "id", biomes.ID("zzz:sea"), registry.ID(4))
	equal(t, "biome bits", d.BiomeBits, uint8(3))
	equal(t, "tag", d.TagsOf("minecraft:worldgen/biome")["minecraft:hills"], []registry.ID{1, 3})
	equal(t, "damage types", d.Reg["minecraft:damage_type"].Custom, []bool(nil))
	noises := d.Reg["minecraft:worldgen/noise"]
	equal(t, "noises", noises.Keys, []key.Key{"minecraft:cave", "aaa:bumps"})
	equal(t, "values of noises", len(noises.Values), 2)

	wire, _, err := nbt.DecodeNetwork(biomes.Wire[1])
	want := nbt.NewCompound().Put("temperature", 1.5).PutBool("has_precipitation", true)
	if err != nil || !nbt.Equal(wire, want) || !nbt.Equal(biomes.Values[1], want) {
		t.Errorf("changed biome is %v and %v, want %v (%v)", wire, biomes.Values[1], want, err)
	}
}

func TestDatapackPriority(t *testing.T) {
	low := datapack(map[string]string{
		"data/minecraft/recipe/stick.json":            `"low"`,
		"data/minecraft/recipe/chest.json":            `"low"`,
		"data/minecraft/tags/block/logs.json":         `{"values":["minecraft:creaking_heart"]}`,
		"data/minecraft/tags/block/mineable/axe.json": `{"values":["minecraft:nowhere"]}`,
	})
	high := datapack(map[string]string{
		"data/minecraft/recipe/chest.json":            `"high"`,
		"data/minecraft/tags/block/mineable/axe.json": `{"replace":true,"values":["minecraft:air"]}`,
	})
	d, warnings, err := loadWith(t, low, high)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "warnings", warnings, "")
	stick, _ := d.Files("data/minecraft/recipe/stick.json")
	chest, _ := d.Files("data/minecraft/recipe/chest.json")
	equal(t, "recipes", []string{string(stick), string(chest)}, []string{`"low"`, `"high"`})
	equal(t, "merged tag", d.TagsOf("minecraft:block")["minecraft:logs"], []registry.ID{1, 2, 3})
	equal(t, "replaced tag", d.TagsOf("minecraft:block")["minecraft:mineable/axe"], []registry.ID{0})
}

// The rules ask for the tags that the version itself has, and a pack does not teach an old version new ones.
func TestDatapacksTeachNoRules(t *testing.T) {
	d, warnings, err := loadWith(t, datapack(map[string]string{
		"data/minecraft/tags/block/brand_new.json": `{"values":["minecraft:air"]}`,
		"data/minecraft/tags/block/logs.json":      `{"replace":true,"values":[]}`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "warnings", warnings, "")
	blocks := d.TagsOf("minecraft:block")
	equal(t, "tags", [2]int{len(blocks["minecraft:brand_new"]), len(blocks["minecraft:logs"])}, [2]int{1, 0})
	equal(t, "known", [2]bool{d.Knows("minecraft:block", "minecraft:brand_new"), d.Knows("minecraft:block", "minecraft:logs")}, [2]bool{false, true})
}

func TestDatapackProblemsAreReported(t *testing.T) {
	d, warnings, err := loadWith(t,
		Datapack{Name: "bare", FS: fstest.MapFS{"data/a/recipe/x.json": {Data: []byte(`{}`)}}},
		datapack(map[string]string{
			"data/minecraft/tags/block/logs.json": `{"values":["a:missing"]}`,
			"data/a/tags/block/broken.json":       `{"values":`,
			"data/a/recipe/Upper.json":            `{}`,
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"datapack bare: skipped, pack.mcmeta", "missing entry a:missing", "missing entry #minecraft:logs", "data/a/tags/block/broken.json", "data/a/recipe/Upper.json"} {
		if !strings.Contains(warnings, part) {
			t.Errorf("warnings do not name %q:\n%s", part, warnings)
		}
	}
	equal(t, "files", len(d.Dir("data/a/")), 0)
	if _, ok := d.TagsOf("minecraft:block")["minecraft:logs"]; ok {
		t.Error("a tag with a missing entry must be left out")
	}

	_, _, err = loadWith(t, datapack(map[string]string{"data/a/worldgen/biome/x.json": `{"a":`}))
	wantError(t, err, "datapack test", "data/a/worldgen/biome/x.json")
}

func TestDatapackOverlaysAndFilters(t *testing.T) {
	p := datapack(map[string]string{
		"pack.mcmeta": `{
			"filter": {"block": [{"namespace": "^minecraft$", "path": "^recipe/st"}, {"path": "^worldgen/biome/"}, {"path": "(?!x)"}]},
			"overlays": {"entries": [
				{"directory": "old", "formats": [48, 57]},
				{"directory": "new", "min_format": [129, 1], "max_format": 130},
				{"directory": "later", "min_format": [129, 2], "max_format": 130},
				{"directory": "span", "formats": {"min_inclusive": 100, "max_inclusive": 129}},
				{"directory": "../up", "formats": 129}
			]}}`,
		"data/a/recipe/x.json":       `"base"`,
		"data/a/recipe/y.json":       `"base"`,
		"old/data/a/recipe/x.json":   `"old"`,
		"new/data/a/recipe/x.json":   `"new"`,
		"later/data/a/recipe/x.json": `"later"`,
		"span/data/a/recipe/z.json":  `"span"`,
	})
	d, warnings, err := loadWith(t, p)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, name := range d.Dir("data/a/") {
		doc, _ := d.Files(name)
		got = append(got, strings.TrimPrefix(name, "data/a/recipe/")+string(doc))
	}
	equal(t, "files", got, []string{`x.json"new"`, `y.json"base"`, `z.json"span"`})
	equal(t, "recipes", d.Dir("data/minecraft/recipe/"), []string{"data/minecraft/recipe/chest.json"})
	equal(t, "biomes", len(d.Reg["minecraft:worldgen/biome"].Keys), 3)
	for _, part := range []string{"filter ignored", "cannot remove 3 registry entries", `"../up"`} {
		if !strings.Contains(warnings, part) {
			t.Errorf("warnings do not name %q:\n%s", part, warnings)
		}
	}
}

// TestFiltersOverEntriesOfDatapacks has what the official 1.21.11 and 26.4.1 do.
func TestFiltersOverEntriesOfDatapacks(t *testing.T) {
	lower := datapack(map[string]string{
		"data/mine/worldgen/biome/a.json": `{"temperature":1}`, "data/mine/worldgen/biome/b.json": `{"temperature":2}`, "data/mine/worldgen/biome/c.json": `{"temperature":3}`,
		"data/minecraft/worldgen/biome/plains.json": `{"temperature":4}`,
	})
	filter := func(rule string, files map[string]string) Datapack {
		files["pack.mcmeta"] = `{"filter":{"block":[` + rule + `]}}`
		p := datapack(files)
		p.Name = "filter"
		return p
	}
	game := []key.Key{"minecraft:desert", "minecraft:plains", "minecraft:swamp"}
	for name, c := range map[string]struct {
		upper    Datapack
		biomes   []key.Key
		warnings string
	}{
		"some":      {filter(`{"namespace":"^mine$","path":"worldgen/biome/[ab].json"}`, map[string]string{}), append(slices.Clone(game), "mine:c"), ""},
		"all":       {filter(`{"namespace":"^mine$"}`, map[string]string{}), game, ""},
		"new again": {filter(`{"namespace":"^mine$"}`, map[string]string{"data/mine/worldgen/biome/b.json": `{"temperature":5}`}), append(slices.Clone(game), "mine:b"), ""},
		"the game's": {filter(`{"path":"worldgen/biome/[abdp].*"}`, map[string]string{"data/minecraft/worldgen/biome/desert.json": `{"temperature":6}`}), append(slices.Clone(game), "mine:c"),
			"cannot remove 1 registry entries"},
	} {
		d, warnings, err := loadWith(t, lower, c.upper)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		biomes := d.Reg["minecraft:worldgen/biome"]
		equal(t, name, biomes.Keys, c.biomes)
		equal(t, name+": to send", len(biomes.Wire), len(c.biomes))
		if (c.warnings == "") != (warnings == "") || !strings.Contains(warnings, c.warnings) {
			t.Errorf("%s: warnings %q, want %q", name, warnings, c.warnings)
		}
		for _, k := range []string{"a", "b", "c"} {
			_, file := d.Files("data/mine/worldgen/biome/" + k + ".json")
			equal(t, name+": file of "+k, file, biomes.ID(key.Key("mine:"+k)) != registry.None)
		}
	}
}

func TestReloadWithFilter(t *testing.T) {
	var warnings strings.Builder
	o := writeOptions(t, smallPack().encode(), encodeBundle(smallBundle()))
	o.Warn = func(err error) { warnings.WriteString(err.Error() + "\n") }
	o.Datapacks = []Datapack{datapack(map[string]string{"data/mine/worldgen/biome/a.json": `{"temperature":1}`, "data/mine/worldgen/biome/b.json": `{"temperature":1}`})}
	d, err := Load(o)
	if err != nil {
		t.Fatal(err)
	}
	o.Datapacks = append(o.Datapacks, datapack(map[string]string{"pack.mcmeta": `{"filter":{"block":[{"path":"biome/a"}]}}`}))
	fresh, err := Reload(o, d)
	if err != nil {
		t.Fatal(err)
	}
	_, a := fresh.File("data/mine/worldgen/biome/a.json")
	_, b := fresh.File("data/mine/worldgen/biome/b.json")
	equal(t, "files", [2]bool{a, b}, [2]bool{false, true})
	equal(t, "warnings", warnings.String(), "datapack test: 1 entries of registries are new or different and count only after a restart\n")
}

type brokenFS struct{ fs.FS }

func (b brokenFS) Open(name string) (fs.File, error) {
	if strings.HasSuffix(name, "x.json") {
		return nil, fs.ErrPermission
	}
	return b.FS.Open(name)
}

func TestUnreadableDatapackIsAnError(t *testing.T) {
	p := datapack(map[string]string{"data/a/recipe/x.json": `{}`})
	p.FS = brokenFS{p.FS}
	_, _, err := loadWith(t, p)
	wantError(t, err, "datapack test", "x.json")
}

func TestFormatVersions(t *testing.T) {
	cases := []struct {
		overlay string
		version formatVersion
		want    bool
	}{
		{`{"formats": 129}`, formatVersion{129, 1}, true},
		{`{"formats": 128}`, formatVersion{129, 1}, false},
		{`{"min_format": 129, "max_format": 129}`, formatVersion{129, 7}, true},
		{`{"min_format": [129], "max_format": [129, 0]}`, formatVersion{129, 1}, false},
		{`{"min_format": 128, "max_format": [129, 1]}`, formatVersion{129, 1}, true},
		{`{"formats": [101.1, 900], "min_format": 101.1, "max_format": 900}`, formatVersion{101, 0}, true},
		{`{"formats": {"min_inclusive": 107.1, "max_inclusive": 900}}`, formatVersion{106, 9}, false},
		{`{"directory": "x"}`, formatVersion{129, 1}, false},
	}
	for _, c := range cases {
		var o overlay
		if err := json.Unmarshal([]byte(c.overlay), &o); err != nil {
			t.Fatal(err)
		}
		equal(t, c.overlay, o.applies(c.version), c.want)
	}
	for _, bad := range []string{`{"min_format": [1, 2, 3]}`, `{"min_format": []}`, `{"min_format": "x"}`, `{"formats": "x"}`, `{"formats": ["x"]}`, `{"formats": {"min_inclusive": "x"}}`} {
		if json.Unmarshal([]byte(bad), &overlay{}) == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	for _, bad := range []string{"", "a", "1.b"} {
		if _, err := parseFormat(bad); err == nil {
			t.Errorf("format %q was accepted", bad)
		}
	}
}

func TestNBTFromJSON(t *testing.T) {
	got, err := NBT([]byte(`{"b": true, "a": [1, 2], "long": 3000000000, "d": 1.0, "n": null, "huge": 1e3, "mixed": [1, "x", {"k": 2}, {"": 3}], "none": []}`))
	if err != nil {
		t.Fatal(err)
	}
	wrap := func(v any) any { return nbt.NewCompound().Put("", v) }
	want := nbt.NewCompound().Put("b", int8(1)).Put("a", nbt.NewList(nbt.Int, int32(1), int32(2))).Put("long", int64(3000000000)).Put("d", 1.0).Put("huge", 1000.0).
		Put("mixed", nbt.NewList(nbt.CompoundKind, wrap(int32(1)), wrap("x"), nbt.NewCompound().Put("k", int32(2)), wrap(wrap(int32(3))))).Put("none", nbt.NewList(nbt.End))
	if !nbt.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	first, _ := got.(*nbt.Compound).At(0)
	equal(t, "first key", first, "b")

	deep := strings.Repeat("[", 600) + strings.Repeat("]", 600)
	for _, bad := range []string{"", "{", "[1", `{"a":1} 2`, `{"a"}`, "[null]", "1e999", deep, `{"a":[}`, "[,]"} {
		if _, err := NBT([]byte(bad)); err == nil {
			t.Errorf("%.20q was accepted", bad)
		}
	}
}

func FuzzNBTFromJSON(f *testing.F) {
	f.Add([]byte(`{"a":[1,{"":2}],"b":null}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		v, err := NBT(doc)
		if err != nil || v == nil {
			return
		}
		if back, n, err := nbt.DecodeNetwork(nbt.EncodeNetwork(nil, v)); err != nil || n == 0 || back == nil {
			t.Errorf("%q does not survive: %v", doc, err)
		}
	})
}

// Tags of functions belong to no registry, so readers only have the file.
func TestTagFilesAreMerged(t *testing.T) {
	name := "data/minecraft/tags/function/tick.json"
	first := datapack(map[string]string{name: `{"values":["a:one",{"id":"#a:more","required":false}]}`})
	second := datapack(map[string]string{name: `{"values":["b:two","a:one"]}`})
	third := datapack(map[string]string{name: `{"replace":true,"values":["c:three"]}`})

	merged := func(packs ...Datapack) string {
		d, _, err := loadWith(t, packs...)
		if err != nil {
			t.Fatal(err)
		}
		doc, _ := d.Files(name)
		return string(doc)
	}
	equal(t, "two packs", merged(first, second), `{"values":["minecraft:nothing","a:one",{"id":"#a:more","required":false},"b:two","a:one"]}`)
	equal(t, "replaced", merged(first, third), `{"values":["c:three"]}`)
	equal(t, "replaced and extended", merged(first, third, second), `{"values":["c:three","b:two","a:one"]}`)
}

func TestDatapacksDoNotExcuseBrokenVanillaTags(t *testing.T) {
	bundle := smallBundle()
	bundle["data/minecraft/tags/block/x.json"] = `{"values":["minecraft:nope"]}`
	o := writeOptions(t, smallPack().encode(), encodeBundle(bundle))
	o.Datapacks = []Datapack{datapack(nil)}
	_, err := Load(o)
	wantError(t, err, "v.gvpd", "minecraft:nope")
}

func TestDatapacksMayChangeRules(t *testing.T) {
	d, warnings, err := loadWith(t, datapack(map[string]string{
		"data/minecraft/block_transformer/axe.json":              `["other"]`,
		"data/a/block_transformer/saw.json":                      `["other"]`,
		"data/minecraft/dispense_behavior/arrow.json":            `[]`,
		"data/minecraft/context_int_provider/cooking/coal.json":  `1`,
		"data/minecraft/context_float_provider/cooking/one.json": `1`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "warnings", warnings, "")
	equal(t, "transformers", len(d.Reg["minecraft:block_transformer"].Keys), 2)
	equal(t, "transforms", len(d.Transforms), 2)
}

func TestDatapacksChangeTheSoundsOfBlocks(t *testing.T) {
	path := filepath.Join(envDir(t, "GOPHER_PACK_DIR"), "26.4.1")
	set := func(name, volume string) string {
		return `{"break_sound":"block.` + name + `.break","fall_sound":"block.` + name + `.fall","hit_sound":"block.` + name + `.hit","place_sound":"block.` + name + `.place","step_sound":"block.` + name + `.step"` + volume + `}`
	}
	load := func(files map[string]string) (*registry.Data, string) {
		var warnings strings.Builder
		d, err := Load(Options{Pack: path + ".gvp", Bundle: path + ".gvpd", Datapacks: []Datapack{datapack(files)}, Warn: func(err error) { warnings.WriteString(err.Error() + "\n") }})
		if err != nil {
			t.Fatal(err)
		}
		return d, warnings.String()
	}
	of := func(d *registry.Data, block key.Key) registry.BlockSound {
		return d.Sounds[d.States[d.Blocks[d.ID("minecraft:block", block)].Default].Sound]
	}
	old, _ := load(nil)
	d, warnings := load(map[string]string{
		"data/minecraft/block_sound_set/stone.json":  set("wool", ""),
		"data/minecraft/block_sound_set/wool.json":   set("stone", `,"volume":0.5,"pitch":2`),
		"data/minecraft/block_sound_set/gravel.json": `{"step_sound":{"sound_id":"my:own"},"break_sound":"minecraft:block.glass.break"}`,
		"data/my/block_sound_set/new.json":           set("glass", ""),
	})
	equal(t, "warnings", warnings, "datapack test: data/minecraft/block_sound_set/gravel.json: the server cannot play my:own\n")
	equal(t, "stone", of(d, "minecraft:stone"), of(old, "minecraft:white_wool"))
	wool := of(old, "minecraft:stone")
	wool.Volume, wool.Pitch = 0.5, 2
	equal(t, "wool", of(d, "minecraft:white_wool"), wool)
	equal(t, "gravel", of(d, "minecraft:gravel"), registry.BlockSound{
		Volume: 1, Pitch: 1, Break: of(old, "minecraft:glass").Break, Step: registry.None, Place: registry.None, Hit: registry.None, Fall: registry.None,
	})
	equal(t, "glass", of(d, "minecraft:glass"), of(old, "minecraft:glass"))
}

func TestExperiments(t *testing.T) {
	files := smallBundle()
	files["data/minecraft/datapacks/fewer/pack.mcmeta"] = `{"features":{"enabled":["trade_rebalance","flying_cows"]},"pack":{"description":"x"}}`
	files["data/minecraft/datapacks/fewer/data/minecraft/tags/worldgen/biome/hills.json"] = `{"replace":true,"values":["desert"]}`
	o := writeOptions(t, smallPack().encode(), encodeBundle(files))
	var warnings strings.Builder
	o.Datapacks, o.Warn = []Datapack{Experiment("fewer"), Experiment("gone")}, func(err error) { warnings.WriteString(err.Error() + "\n") }
	d, err := Load(o)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "features", d.Features, []key.Key{"minecraft:vanilla", "minecraft:trade_rebalance"})
	equal(t, "tag", d.TagsOf("minecraft:worldgen/biome")["minecraft:hills"], []registry.ID{0})
	equal(t, "warnings", warnings.String(), "datapack fewer: Gopher does not have the feature minecraft:flying_cows yet, so it changes nothing\n"+
		"datapack gone: skipped, there is no such datapack\n")
	names, metas := Experiments(d)
	equal(t, "names", names, []string{"fewer"})
	equal(t, "its features", FeaturesOf(metas[0]), []key.Key{"minecraft:trade_rebalance", "minecraft:flying_cows"})
	equal(t, "rule of another feature", d.GameRules[1].Hidden, true)
}

func TestExperimentsBringTheirRules(t *testing.T) {
	files := smallBundle()
	files["data/minecraft/datapacks/carts/pack.mcmeta"] = `{"features":{"enabled":["minecart_improvements"]},"pack":{"description":"x"}}`
	files["data/minecraft/datapacks/wires/pack.mcmeta"] = `{"features":{"enabled":["redstone_experiments"]},"pack":{"description":"x"}}`
	o := writeOptions(t, smallPack().encode(), encodeBundle(files))
	o.Datapacks, o.Warn = []Datapack{Experiment("carts"), Experiment("wires")}, func(err error) { t.Error(err) }
	d, err := Load(o)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "features", d.Features, []key.Key{"minecraft:vanilla", "minecraft:minecart_improvements", "minecraft:redstone_experiments"})
	equal(t, "rule", d.GameRules[1], registry.GameRule{Default: 8, Min: 1, Max: 1000})
}

// A datapack turns on what it needs in a new world, and stays out of one that was made without it.
func TestFeaturesOfDatapacks(t *testing.T) {
	needing := func(features string) Datapack {
		return datapack(map[string]string{"pack.mcmeta": `{"features":{"enabled":[` + features + `]}}`, "data/mine/recipe/a.json": "{}"})
	}
	const usual, trades, carts = key.Key("minecraft:vanilla"), key.Key("minecraft:trade_rebalance"), key.Key("minecraft:minecart_improvements")
	for _, c := range []struct {
		name     string
		needs    string
		world    []key.Key // nil for a new one
		old      bool      // version
		there    bool
		features []key.Key
		warnings string
	}{
		{name: "new world", needs: `"minecraft:vanilla","minecart_improvements","trade_rebalance"`, there: true, features: []key.Key{usual, carts, trades}},
		{name: "world without it", needs: `"minecart_improvements","trade_rebalance"`, world: []key.Key{usual, trades}, features: []key.Key{usual, trades},
			warnings: "datapack test: skipped, it needs features that this world does not have: [minecraft:minecart_improvements]\n"},
		{name: "world that has it", needs: `"minecart_improvements"`, world: []key.Key{usual, carts}, there: true, features: []key.Key{usual, carts}},
		{name: "needs nothing", needs: `"vanilla"`, world: []key.Key{usual}, there: true, features: []key.Key{usual}},
		{name: "unknown", needs: `"trade_rebalance","foo:bar"`, features: []key.Key{usual},
			warnings: "datapack test: skipped, it needs features that this world does not have: [minecraft:trade_rebalance foo:bar]\n"},
		{name: "unknown before 26.1", needs: `"trade_rebalance","foo:bar"`, old: true, there: true, features: []key.Key{usual}},
	} {
		t.Run(c.name, func(t *testing.T) {
			small := smallPack()
			if c.old {
				small["meta"]["value"] = []string{"1.21.11", "774", "4671", "94.1"}
			}
			o := writeOptions(t, small.encode(), encodeBundle(smallBundle()))
			var warnings strings.Builder
			o.Datapacks, o.Features, o.Warn = []Datapack{needing(c.needs)}, c.world, func(err error) { warnings.WriteString(err.Error() + "\n") }
			d, err := Load(o)
			if err != nil {
				t.Fatal(err)
			}
			_, there := d.File("data/mine/recipe/a.json")
			equal(t, "the datapack counts", there, c.there)
			equal(t, "features", d.Features, c.features)
			equal(t, "warnings", warnings.String(), c.warnings)
			fresh, err := Reload(o, d)
			if err != nil {
				t.Fatal(err)
			}
			_, there = fresh.File("data/mine/recipe/a.json")
			equal(t, "it counts after a reload", there, c.there)
		})
	}
}

// FuzzDatapack loads a datapack with an overlay and any file in it. One that cannot be used is left out or named, and what is used can be sent.
func FuzzDatapack(f *testing.F) {
	const meta = `{"pack":{"min_format":129,"max_format":129},"features":{"enabled":["minecraft:trade_rebalance"]},"filter":{"block":[{"namespace":"mine.*","path":"recipe/.*"}]},
		"overlays":{"entries":[{"directory":"over","formats":[100,200],"min_format":[129,1],"max_format":130}]}}`
	for name, doc := range map[string]string{
		"data/minecraft/worldgen/biome/plains.json": `{"temperature":1.5}`, "over/data/a/worldgen/biome/b/c.json": `{"temperature":-1}`, "data/a/damage_type/b.json": `[1,"a"]`,
		"data/minecraft/tags/worldgen/biome/is_warm.json": `{"replace":true,"values":["#minecraft:is_warm",{"id":"a:b","required":false}]}`, "data/a/recipe/b.json": "null",
		"data/minecraft/block_sound_set/a.json": `{"break":"a:b","volume":1}`,
	} {
		f.Add(meta, name, doc)
	}
	f.Add(`{"overlays":{"entries":[{"directory":"../x","formats":{"min_inclusive":-1,"max_inclusive":1e99}}]}}`, "data/a/b.json", "")
	f.Fuzz(func(t *testing.T, meta, name, doc string) {
		if !fs.ValidPath(name) || name == "." || name == metaFile || strings.ContainsRune(name, 0) {
			return
		}
		d, _, err := loadWith(t, Datapack{Name: "test", FS: fstest.MapFS{metaFile: {Data: []byte(meta)}, name: {Data: []byte(doc)}}})
		if err != nil {
			return
		}
		for _, r := range d.Reg {
			if r.Synced && len(r.Wire) != len(r.Keys) || r.Values != nil && len(r.Values) != len(r.Keys) {
				t.Errorf("%s has %d keys, %d values and %d to send", r.Name, len(r.Keys), len(r.Values), len(r.Wire))
			}
		}
		again, err := Unbundle("test", Bundle(d))
		if err != nil {
			t.Fatalf("the files cannot be handed on: %v", err)
		}
		if _, _, err := loadWith(t, again); err != nil {
			t.Errorf("not loaded from there: %v", err)
		}
	})
}
