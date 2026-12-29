package config

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSeedsOfAllFiles(t *testing.T) {
	c, log := files{
		"server.properties": "white-list=true\n",
		globalPath:          "_version: 31\n",
		"spigot.yml": "world-settings:\n  default:\n    seed-village: 17\n    seed-nether: 28\n    seed-mineshaft: default\n    seed-stronghold: 9007199254740993\n" +
			"  world_nether:\n    seed-nether: 29\n",
		worldPath:    "_version: 31\nfeature-seeds:\n  features:\n    minecraft:ore_iron: 102\n    ore_coal: -1\n",
		"nether.yml": "feature-seeds:\n  generate-random-seeds-for-all: true\n  features:\n    minecraft:ore_iron: -8585005412882693964\nstructure-seeds:\n  structure-sets:\n    villages: 5\n    some:thing: x\n",
	}.load(t)
	first := world(t, c, "world").Seeds
	if want := (Seeds{
		Structures: map[string]int64{"minecraft:villages": 17, "minecraft:nether_complexes": 28, "minecraft:strongholds": 1<<53 + 1},
		Features:   map[string]int64{"minecraft:ore_iron": 102, "minecraft:ore_coal": -1},
	}); !reflect.DeepEqual(first, want) {
		t.Errorf("got %+v, want %+v", first, want)
	}
	if len(log.warn) != 0 {
		t.Errorf("got %q", log.warn)
	}
	second := world(t, c, "world_nether", "nether.yml").Seeds
	if want := (Seeds{
		Structures: map[string]int64{"minecraft:villages": 5, "minecraft:nether_complexes": 29, "minecraft:strongholds": 1<<53 + 1},
		Features:   map[string]int64{"minecraft:ore_iron": -8585005412882693964, "minecraft:ore_coal": -1}, AllFeatures: true,
	}); !reflect.DeepEqual(second, want) {
		t.Errorf("got %+v, want %+v", second, want)
	}
	if len(log.warn) != 1 {
		t.Errorf("got %q", log.warn)
	}
}

func TestKeptSeedsLeaveTheRestOfTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "world", "paper-world.yml")
	c, err := Load(Options{Dir: dir, Version: newest, Log: &messages{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.KeepSeeds(path, map[string]int64{"minecraft:villages": -4}, nil); err != nil {
		t.Fatal(err)
	}
	if got := content(t, path); got != "_version: 33\nstructure-seeds:\n  structure-sets:\n    minecraft:villages: -4\n" {
		t.Errorf("got %q", got)
	}
	const own = "# mine\n_version: 33\n\n# far\nchunks:\n  view-distance: 5 # enough\nfeature-seeds:\n  features: {}\n"
	if err := os.WriteFile(path, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.KeepSeeds(path, nil, map[string]int64{"minecraft:b": math.MinInt64, "minecraft:a": 1}); err != nil {
		t.Fatal(err)
	}
	if got := content(t, path); got != "# mine\n_version: 33\n# far\nchunks:\n  view-distance: 5 # enough\nfeature-seeds:\n  features:\n    minecraft:a: 1\n    minecraft:b: -9223372036854775808\n" {
		t.Errorf("got %q", got)
	}
	if w := world(t, c, "world", path); w.Seeds.Features["minecraft:b"] != math.MinInt64 || w.ViewDistance != 5 {
		t.Errorf("got %+v", w.Seeds)
	}
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
