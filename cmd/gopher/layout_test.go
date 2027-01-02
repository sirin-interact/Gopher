package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestLandOfPluginsIsLaidOut(t *testing.T) {
	dir := t.TempDir()
	write := func(files ...string) {
		t.Helper()
		for _, name := range files {
			name = filepath.Join(dir, filepath.FromSlash(name))
			if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte("{}"), 0o644)); err != nil {
				t.Fatal(err)
			}
		}
	}
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, "out", filepath.FromSlash(name)))
		return err == nil
	}
	write("world/datapacks/own/pack.mcmeta", "world/datapacks/own/data/a/function/x.mcfunction", "plain/pack.mcmeta", "plain/data/b/function/y.mcfunction",
		"land/pack.mcmeta", "land/newer/data/c/worldgen/biome/z.json", "out/0001/left/over")
	d := &datapacks{dir: filepath.Join(dir, "world"), plugins: []plugapi.FoundPack{{Name: "Mine/plain", File: filepath.Join(dir, "plain"), Always: true}}}
	out := filepath.Join(dir, "out")
	if land, err := d.layOut(out); land || err != nil || has("") {
		t.Errorf("without land: %v %v", land, err)
	}
	d.plugins = append(d.plugins, plugapi.FoundPack{Name: "Mine/land", File: filepath.Join(dir, "land"), Always: true})
	if land, err := d.layOut(out); !land || err != nil {
		t.Fatalf("with land: %v %v", land, err)
	}
	for _, name := range []string{"0001/data/a/function/x.mcfunction", "0002/data/b/function/y.mcfunction", "0003/newer/data/c/worldgen/biome/z.json", "0003/pack.mcmeta"} {
		if !has(name) {
			t.Errorf("%s is missing", name)
		}
	}
	d.safe = true
	if land, err := d.layOut(out); land || err != nil || has("") {
		t.Errorf("in safe mode: %v %v", land, err)
	}
}

func TestDatapacksOfTheWorldNameTheirExperiments(t *testing.T) {
	dir := t.TempDir()
	for name, meta := range map[string]string{"carts": `{"pack":{"description":"fast"},"features":{"enabled":["minecart_improvements","my:own"]}}`, "plain": `{"pack":{"description":"slow"}}`} {
		folder := filepath.Join(dir, "datapacks", name)
		if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(filepath.Join(folder, "pack.mcmeta"), []byte(meta), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	list, err := (&datapacks{dir: dir}).list()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]key.Key{}
	for _, p := range list {
		got[p.Name] = p.Features
	}
	if len(got) != 3 || len(got["file/plain"]) != 0 || !slices.Equal(got["file/carts"], []key.Key{"minecraft:minecart_improvements", "my:own"}) {
		t.Errorf("the datapacks need %v", got)
	}
}

// Every world of Paper names a datapack that only Paper has.
func TestTheDatapackOfPaperIsNotMissed(t *testing.T) {
	dir := t.TempDir()
	packs := nbt.NewCompound().Put("Enabled", nbt.NewList(nbt.String, "vanilla", "paper", "trade_rebalance"))
	level := nbt.Encode(nil, "", nbt.NewCompound().Put("Data", nbt.NewCompound().Put("DataPacks", packs)))
	if err := os.WriteFile(filepath.Join(dir, "level.dat"), level, 0o644); err != nil {
		t.Fatal(err)
	}
	names, err := (&datapacks{dir: dir}).chosen(func(err error) { t.Error(err) })
	if err != nil || !slices.Equal(names, []string{"vanilla", "trade_rebalance"}) {
		t.Errorf("got %v, %v", names, err)
	}
}

func TestFeaturesOfAWorld(t *testing.T) {
	level := func(features ...any) string {
		data := nbt.NewCompound()
		if len(features) > 0 {
			data.Put("enabled_features", nbt.NewList(nbt.String, features...))
		}
		return string(nbt.Encode(nil, "", nbt.NewCompound().Put("Data", data)))
	}
	const usual, carts = "minecraft:vanilla", "minecraft:minecart_improvements"
	for name, c := range map[string]struct {
		files map[string]string
		want  []key.Key
	}{
		"new world":             {nil, nil},
		"usual world":           {map[string]string{"level.dat": level()}, []key.Key{usual}},
		"world with experiment": {map[string]string{"level.dat": level(usual, carts)}, []key.Key{usual, usual, carts}},
		"save before the last":  {map[string]string{"level.dat": "torn", "level.dat_old": level(usual, carts)}, []key.Key{usual, usual, carts}},
		"damaged world":         {map[string]string{"level.dat": "torn"}, []key.Key{usual}}, // it is not new, and nothing may be decided for it
	} {
		dir := t.TempDir()
		for file, content := range c.files {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got := (&datapacks{dir: dir}).features(); !slices.Equal(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
