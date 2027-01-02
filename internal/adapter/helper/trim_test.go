package helper

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestTrimmedLand has datapacks say what the game leaves out of new land.
func TestTrimmedLand(t *testing.T) {
	files := map[string]string{
		"data/a/worldgen/biome/b/c.json":                  `{"carvers":"x","features":[["y"]],"temperature":0.123456789012345678}`,
		"data/minecraft/worldgen/noise_settings/old.json": `{"surface_rule":{"type":"sequence","sequence":[{"type":"minecraft:condition"}]},"disable_mob_generation":false}`,
		"data/minecraft/worldgen/noise_settings/new.json": `{"material_rule":"a:all"}`,
		"data/a/worldgen/material_rule/all.json":          `{"type":"minecraft:sequence","sequence":[{"type":"minecraft:condition"},"a:vein",{"type":"block","result_state":"z"}]}`,
		"data/a/worldgen/material_rule/vein.json":         `{"type":"minecraft:ore_vein"}`,
		"data/a/worldgen/structure/hut.json":              `{}`,
		"data/a/worldgen/biome/readme.txt":                "no biome",
	}
	h, _ := pretended(t, func(o *Options) {
		o.Data = smallData()
		o.Data.Version.Packs = "94.1"
		o.Data.Files = func(path string) ([]byte, bool) { b, ok := files[path]; return []byte(b), ok }
		o.Data.Dir = func(prefix string) (list []string) {
			for name := range files {
				if strings.HasPrefix(name, prefix) {
					list = append(list, name)
				}
			}
			slices.Sort(list)
			return list
		}
	})
	const overworld, nether = key.Key("minecraft:overworld"), key.Key("minecraft:the_nether")
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "datapacks", "mine"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "datapacks", "mine", "pack.mcmeta"), []byte("{}"), 0o644))
	dimensions := nbt.NewCompound().Put(string(overworld), nbt.NewCompound()).Put(string(nether), nbt.NewCompound())
	must(t, h.Open(World{Dir: dir, Folder: func(d key.Key) string { return filepath.Join(dir, string(d)[len("minecraft:"):]) },
		Settings: nbt.NewCompound().Put("seed", int64(1)).Put("generate_structures", int8(1)).Put("dimensions", dimensions), Level: nbt.NewCompound()}))
	if err := h.Trim("a:b", port.Mobs); !errors.Is(err, ErrNoWorld) {
		t.Errorf("a world that is not there: %v", err)
	}
	trim := func(without port.Parts) *opened {
		t.Helper()
		must(t, h.Trim(nether, without))
		must(t, h.await(t.Context(), nether))
		return h.places[nether]
	}
	level := h.places[nether]
	if trim(0) != level {
		t.Error("the world is opened again although nothing changes")
	}
	all := trim(port.AllParts)
	if all == level || h.places[overworld] != level || trim(port.AllParts) != all {
		t.Error("other worlds are opened than those that change")
	}
	packs := filepath.Join(all.begun, trimFolder)
	if !bytes.Contains(all.request, []byte(packs)) {
		t.Error("the game gets other datapacks")
	}
	if _, err := os.Stat(filepath.Join(packs, "mine", "pack.mcmeta")); err != nil {
		t.Error(err)
	}
	read := func(name string) (v any) {
		b, err := os.ReadFile(filepath.Join(packs, trimPack, filepath.FromSlash(name)))
		must(t, err)
		must(t, json.Unmarshal(b, &v))
		return v
	}
	for name, want := range map[string]string{
		"pack.mcmeta":                                     `{"pack":{"description":"","min_format":[94,1],"max_format":[94,1]}}`,
		"data/a/worldgen/biome/b/c.json":                  `{"carvers":[],"features":[],"temperature":0.123456789012345678}`,
		"data/minecraft/worldgen/noise_settings/old.json": `{"surface_rule":{"type":"minecraft:sequence","sequence":[]},"disable_mob_generation":true}`,
		"data/minecraft/worldgen/noise_settings/new.json": `{"material_rule":{"type":"minecraft:sequence","sequence":["a:vein",{"type":"block","result_state":"z"}]},"disable_mob_generation":true}`,
	} {
		var wanted any
		must(t, json.Unmarshal([]byte(want), &wanted))
		if got := read(name); !reflect.DeepEqual(got, wanted) {
			t.Errorf("%s is %v", name, got)
		}
	}
	trim(port.Decorations)
	if got := read("data/a/worldgen/biome/b/c.json").(map[string]any); got["carvers"] != "x" || len(got["features"].([]any)) != 0 {
		t.Errorf("without decorations a biome is %v", got)
	}
	if bare := trim(port.Structures); bytes.Contains(bare.request, []byte(packs)) || !bytes.Contains(bare.request, []byte("generate_structures\x00")) {
		t.Error("structures need no datapacks, but a setting of the world")
	}
	last := h.places[nether]
	h.Drop(nether)
	if err := h.open(last.world, last); !errors.Is(err, ErrNoWorld) || h.places[nether] != nil {
		t.Errorf("a world that was closed meanwhile comes back: %v", err)
	}
}
