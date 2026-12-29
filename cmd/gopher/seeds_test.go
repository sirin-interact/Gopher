package main

import (
	"maps"
	"os"
	"path/filepath"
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
