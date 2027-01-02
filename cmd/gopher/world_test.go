package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// presets is a version with two types of worlds.
func presets() *registry.Data {
	d := &registry.Data{Reg: map[key.Key]*registry.Registry{}}
	for i, name := range []key.Key{"minecraft:air", "minecraft:sand"} {
		d.Blocks = append(d.Blocks, registry.Block{Key: name, First: registry.State(i), Default: registry.State(i)})
	}
	for name, keys := range map[key.Key][]key.Key{"minecraft:block": {"minecraft:air", "minecraft:sand"}, "minecraft:worldgen/biome": {"minecraft:plains", "minecraft:desert"}} {
		r := &registry.Registry{Name: name, Keys: keys, ByKey: map[key.Key]registry.ID{}}
		for i, k := range keys {
			r.ByKey[k] = registry.ID(i)
		}
		d.Reg[name] = r
	}
	files := map[string]string{
		"normal": `{"dimensions":{"minecraft:overworld":{"type":"minecraft:overworld","generator":{"type":"minecraft:noise","settings":"minecraft:overworld"}}}}`,
		"flat": `{"dimensions":{"minecraft:overworld":{"type":"minecraft:overworld","generator":{"type":"minecraft:flat","settings":{"biome":"minecraft:plains",
			"lakes":false,"layers":[{"block":"minecraft:sand","height":1}],"structure_overrides":["minecraft:villages"]}}},"minecraft:the_end":{}}}`,
		"broken": `{"dimensions":`,
	}
	d.Files = func(name string) ([]byte, bool) {
		file, ok := files[strings.TrimSuffix(strings.TrimPrefix(name, "data/minecraft/worldgen/world_preset/"), ".json")]
		return []byte(file), ok
	}
	return d
}

// TestDimensionsOfDebugWorlds: up to 26.3 all of them show the blocks, whatever the file says.
func TestDimensionsOfDebugWorlds(t *testing.T) {
	d := presets()
	d.Files = func(string) ([]byte, bool) {
		return []byte(`{"dimensions":{"minecraft:overworld":{"type":"minecraft:overworld","generator":{"type":"minecraft:debug"}},"minecraft:the_nether":{"type":"minecraft:the_nether","generator":{"type":"minecraft:noise","settings":"minecraft:nether"}}}}`), true
	}
	for protocol, want := range map[int32]string{debugOverworld - 1: `{type:"minecraft:the_nether",generator:{type:"minecraft:debug"}}`, debugOverworld: `{type:"minecraft:the_nether",generator:{type:"minecraft:noise",settings:"minecraft:nether"}}`} {
		d.Version.Protocol = protocol
		dim, _ := dimensionsOf(d, debugWorld, "", t.Errorf).Compound(string(nether))
		if got := nbt.Format(dim); got != want {
			t.Errorf("%d: the nether is %s", protocol, got)
		}
	}
}

func TestTypesOfWorlds(t *testing.T) {
	d := presets()
	const usual = `{biome:"minecraft:plains",lakes:0b,layers:[{block:"minecraft:sand",height:1}],structure_overrides:["minecraft:villages"]}`
	for _, c := range []struct {
		kind     key.Key
		settings string
		want     string // settings of the overworld, nothing for the usual world of the game
		warning  string
	}{
		{"minecraft:normal", "{}", `"minecraft:overworld"`, ""},
		{"minecraft:normal", `{"layers":[]}`, `"minecraft:overworld"`, "only count for worlds of the type flat"},
		{"minecraft:flat", "", usual, ""},
		{"minecraft:flat", " {} ", usual, ""},
		{"minecraft:flat", `{"biome":"desert","layers":[{"block":"sand","height":3}],"features":true}`, `{biome:"desert",layers:[{block:"sand",height:3}],features:1b}`, ""},
		{"minecraft:flat", `{"biome":"desert"}`, usual, "no layers"},
		{"minecraft:flat", `{"layers":[{"block":"cheese","height":1}]}`, usual, "unknown block"},
		{"minecraft:flat", `["sand"]`, usual, "no JSON object"},
		{"minecraft:flat", `2*sand;desert`, usual, "unexpected data after the document"},
		{"minecraft:strange", "{}", "", "level-type minecraft:strange is unknown"},
		{"pack:normal", "{}", "", "no file data/pack/worldgen/world_preset/normal.json"},
		{"minecraft:broken", "{}", "", "broken.json: EOF"},
	} {
		var warnings []string
		got := dimensionsOf(d, c.kind, c.settings, func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) })
		text := ""
		if got != nil {
			main, _ := got.Compound(string(overworld))
			generator, _ := main.Compound("generator")
			settings, _ := generator.Get("settings")
			text = nbt.Format(settings)
		}
		if text != c.want {
			t.Errorf("%s with %s: got %s, want %s", c.kind, c.settings, text, c.want)
		}
		if c.warning == "" && len(warnings) != 0 || c.warning != "" && (len(warnings) != 1 || !strings.Contains(warnings[0], c.warning)) {
			t.Errorf("%s with %s: warnings %q, want %q", c.kind, c.settings, warnings, c.warning)
		}
	}
}
