package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestSeedsByChanceAreKept(t *testing.T) {
	t.Chdir(t.TempDir())
	c, err := config.Load(config.Options{Version: "26.3", Log: silent{}})
	if err != nil {
		t.Fatal(err)
	}
	logger, _ := collect(t)
	s := &site{settings: c, log: logger, terminal: &terminal{version: "26.3"}, data: &registry.Data{Dir: func(string) []string {
		return []string{"data/minecraft/worldgen/feature/ore_iron.json", "data/minecraft/worldgen/feature/ore_gold.json", "data/minecraft/worldgen/structure_set/strongholds.json",
			"data/mine/worldgen/structure_set/tower.json", "data/minecraft/worldgen/structure/igloo.json"}
	}}}
	file := filepath.Join("world", "paper-world.yml")
	first := config.Seeds{AllStructures: true, AllFeatures: true, Features: map[string]int64{"minecraft:ore_iron": 7}}
	s.drawSeeds(&first, "world", []string{file, "elsewhere"})
	if len(first.Structures) != 2 || len(first.Features) != 2 || first.Features["minecraft:ore_iron"] != 7 || first.Structures["mine:tower"] != int64(int32(first.Structures["mine:tower"])) {
		t.Errorf("got %+v", first)
	}
	w, err := c.World("world", file)
	if err != nil {
		t.Fatal(err)
	}
	again := w.Seeds
	again.AllStructures, again.AllFeatures = true, true
	again.Features["minecraft:ore_iron"] = 7
	s.drawSeeds(&again, "world", []string{file, "elsewhere"})
	if !maps.Equal(again.Structures, first.Structures) || !maps.Equal(again.Features, first.Features) {
		t.Errorf("got %+v the second time instead of %+v", again, first)
	}
	kept, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(kept), "ore_iron") {
		t.Error("a seed of the shared file went into that of the world")
	}
}

// TestSeedsOfTheOwner looks for places that Paper 1.21.11 and 26.3 name with the same settings.
func TestSeedsOfTheOwner(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testSeedsOfTheOwner(t, endToEnd(t, version)) })
	}
}

func testSeedsOfTheOwner(t *testing.T, k *kit) {
	dir := k.landFolder(t, "difficulty=peaceful\ngenerate-structures=true\n")
	for name, content := range map[string]string{
		"spigot.yml": "world-settings:\n  default:\n    seed-village: 17\n    seed-mineshaft: 15\n    seed-stronghold: 1\n    seed-nether: 5\n" +
			"  world:\n    seed-stronghold: 16\n  world_nether:\n    seed-nether: 28\n",
		"config/paper-world-defaults.yml": "feature-seeds:\n  generate-random-seeds-for-all: true\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	properties := filepath.Join(dir, "server.properties")
	text, err := os.ReadFile(properties)
	if err == nil {
		err = os.WriteFile(properties, []byte(strings.Replace(string(text), "level-seed=1234", "level-seed=42", 1)), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	r := k.startLand(t, dir)
	if n := strings.Count(r.output(), "Drew 2"); n != 3 {
		t.Errorf("seeds are drawn for %d worlds", n)
	}
	for _, x := range [][2]string{
		{"minecraft:overworld positioned 0 64 0 run locate structure minecraft:village_plains", "is at [-736, ~, 16]"},
		{"minecraft:overworld positioned 4000 64 -4000 run locate structure minecraft:mineshaft", "is at [4048, ~, -3936]"},
		{"minecraft:overworld positioned 4000 64 -4000 run locate structure minecraft:stronghold", "is at [4736, ~, -1872]"},
		{"minecraft:the_nether positioned 2000 64 -2000 run locate structure minecraft:fortress", "is at [2080, ~, -1952]"},
	} {
		r.command("execute in " + x[0])
		r.expect(regexp.MustCompile(regexp.QuoteMeta(x[1])), landLimit)
	}
	r.stop()
	kept, err := filepath.Glob(filepath.Join(dir, "world*", "paper-world.yml"))
	if k.version != "1.21.11" {
		kept, err = filepath.Glob(filepath.Join(dir, "world", "dimensions", "minecraft", "*", "paper-world.yml"))
	}
	if err != nil || len(kept) != 3 {
		t.Fatalf("the seeds are kept in %v, %v", kept, err)
	}
	if text, err = os.ReadFile(kept[0]); err != nil || strings.Count(string(text), "minecraft:") < 200 {
		t.Errorf("only %d seeds are kept, %v", strings.Count(string(text), "minecraft:"), err)
	}
	r = k.startLand(t, dir)
	r.stop()
	if strings.Contains(r.output(), "Drew ") {
		t.Error("the second run draws seeds again")
	}
	if again, err := os.ReadFile(kept[0]); err != nil || string(again) != string(text) {
		t.Errorf("the second run changed the seeds, %v", err)
	}
}
