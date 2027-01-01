package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The kind of a name is the name of the file without its last - and number:
// overworld-ore-0.bin is of the kind overworld-ore.
func TestKindOfName(t *testing.T) {
	for _, c := range []struct{ file, kind string }{
		{"overworld-ore-0.bin", "overworld-ore"},
		{"nether-delta_feature-2.bin", "nether-delta_feature"},
		{"overworld-large_speleothem-3.bin", "overworld-large_speleothem"},
		{"overworld-ore-12.bin", "overworld-ore"},
		{filepath.Join("f", "overworld-ore-0.bin"), "overworld-ore"},
	} {
		got, ok := kindOfName(c.file)
		if !ok || got != c.kind {
			t.Errorf("kindOfName(%q) = %q, %v; wanted %q", c.file, got, ok, c.kind)
		}
	}
	for _, file := range []string{"overworld-.bin", "overworld-ore-x.bin", "overworld-ore-0.txt", "ore.bin", ""} {
		if got, ok := kindOfName(file); ok {
			t.Errorf("kindOfName(%q) = %q, true; wanted no kind", file, got)
		}
	}
}

// The ground of a file of f is the file of the same name in g, and the file of
// a kind names the ground by that name.
func TestGroundByName(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "out", "26.4.1", "g"), 0o777); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "out", "26.4.1", "g", "nether-ore-1.bin")
	if err := os.WriteFile(name, []byte("ground"), 0o666); err != nil {
		t.Fatal(err)
	}
	got, err := groundFile(dir, "26.4.1", "nether-ore", 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "out", "26.4.1", "g", "nether-ore-1.bin"); got != want {
		t.Errorf("groundFile = %q, wanted %q", got, want)
	}
	if _, err := groundFile(dir, "26.4.1", "nether-ore", 2); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("groundFile of a missing ground: %v, wanted a not exist error", err)
	}
	if _, err := groundFile(dir, "26.4.1", "nether-delta_feature", 0); err == nil || !strings.Contains(err.Error(), "nether-delta_feature-0.bin") {
		t.Errorf("groundFile of a missing ground: %v, wanted an error that names the file", err)
	}
}

// The features of a kind come from the biomes of its pack: the field features
// holds steps, every step a list of names of placed features, a placed feature
// names its feature and the feature has a type. A feature that is written into
// the placed feature itself has that type.
func TestPackFeatures(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := name
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	biome := filepath.Join(dir, "data", "minecraft", "worldgen", "biome") + string(filepath.Separator)
	data := filepath.Join(dir, "data", "minecraft", "worldgen")
	write(biome+"zz_plains.json", `{"features":[["minecraft:ore","minecraft:ore","minecraft:glow"],["minecraft:spring","minecraft:ore"],[]]}`)
	write(biome+"aa_forest.json", `{"features":[["minecraft:spring"]]}`)
	write(filepath.Join(data, "placed_feature", "ore.json"), `{"feature":"minecraft:oak"}`)
	write(filepath.Join(data, "placed_feature", "glow.json"), `{"feature":{"type":"minecraft:random_patch","x":3}}`)
	write(filepath.Join(data, "placed_feature", "spring.json"), `{"feature":"minecraft:spring_feature"}`)
	write(filepath.Join(data, "feature", "oak.json"), `{"type":"minecraft:block_column"}`)
	write(filepath.Join(data, "feature", "spring_feature.json"), `{"type":"minecraft:lake"}`)
	write(filepath.Join(dir, "notes.txt"), "no json here")

	features, err := packFeatures(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []packFeature{
		{Name: "minecraft:glow", Type: "minecraft:random_patch (written into the placed feature)"},
		{Name: "minecraft:ore", Type: "minecraft:block_column"},
		{Name: "minecraft:spring", Type: "minecraft:lake"},
	}
	if len(features) != len(want) {
		t.Fatalf("packFeatures = %v, wanted %v", features, want)
	}
	for i := range want {
		if features[i] != want[i] {
			t.Errorf("packFeatures[%d] = %v, wanted %v", i, features[i], want[i])
		}
	}
}
