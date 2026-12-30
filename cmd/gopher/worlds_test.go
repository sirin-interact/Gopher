package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestWorldsOfPluginsOfAnOlderServer opens a world that a plugin had on a server of an older version.
func TestWorldsOfPluginsOfAnOlderServer(t *testing.T) {
	stage, oldest := testPlugin(t, "stage"), provision.Versions()[0]
	for _, version := range []string{oldest, newest()} {
		t.Run(version, func(t *testing.T) {
			older, k := endToEnd(t, oldest), *endToEnd(t, version)
			k.args = hostOptions
			dir, blocks := older.existing(t, true)
			content, err := os.ReadFile(stage)
			lobby := filepath.Join(dir, "Lobby")
			if err = errors.Join(err, os.CopyFS(lobby, os.DirFS(filepath.Join(dir, "world"))), os.MkdirAll(filepath.Join(dir, "plugins"), 0o755),
				os.WriteFile(filepath.Join(dir, "plugins", "stage.jar"), content, 0o644)); err != nil {
				t.Fatal(err)
			}
			if version == oldest { // that server was even older
				root, err := store.ReadNBT(filepath.Join(lobby, "level.dat"))
				if err != nil {
					t.Fatal(err)
				}
				data, _ := root.Compound("Data")
				data.Put("DataVersion", int32(4440)).Put("Version", nbt.NewCompound().Put("Id", int32(4440)).Put("Name", "1.21.8"))
				var packed bytes.Buffer
				w := gzip.NewWriter(&packed)
				_, err = w.Write(nbt.Encode(nil, "", root))
				if err := errors.Join(err, w.Close(), os.WriteFile(filepath.Join(lobby, "level.dat"), packed.Bytes(), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
			before := without(files(t, lobby))
			k.copyPack(t, dir)
			k.linkServer(t, dir)
			visit := func(r *running) {
				t.Helper()
				alice := r.join(client.Options{Name: "Alice"})
				r.command("stage open Lobby")
				r.says("opened Lobby with seed")
				r.command("execute in minecraft:lobby run tp Alice 8.5 121 8.5")
				alice.until("the lobby", func() bool { return alice.World() == "minecraft:lobby" })
				alice.must("arrive", alice.Ready(soon(t)))
				if saw := changedBlocks(&k, older, alice, blocks); saw > len(blocks)/100 {
					t.Errorf("Alice sees other blocks in %d of %d places", saw, len(blocks))
				}
				if strings.Contains(r.output(), "seed 7") {
					t.Error("it is a new world")
				}
			}
			r := k.start(t, dir)
			visit(r)
			r.command("stop")
			r.wantEnd(exitOK)
			kept, err := filepath.Glob(filepath.Join(dir, ".gopher", "backups", "Lobby_*"))
			if err != nil || len(kept) != 1 || !maps.Equal(without(files(t, filepath.Join(kept[0], "Lobby"))), before) {
				t.Errorf("the backups of the lobby are %v, %v", kept, err)
			}
			r = k.start(t, dir)
			visit(r)
			r.command("stop")
			r.wantEnd(exitOK)
		})
	}
}

// TestFolderOfAllWorlds: the settings may put the worlds into a folder of their own, where plugins look for more of them.
func TestFolderOfAllWorlds(t *testing.T) {
	k := *endToEnd(t, newest())
	k.args = hostOptions
	dir := k.folder(t, "")
	content, err := os.ReadFile(testPlugin(t, "stage"))
	if err = errors.Join(err, os.MkdirAll(filepath.Join(dir, "plugins"), 0o755), os.WriteFile(filepath.Join(dir, "plugins", "stage.jar"), content, 0o644),
		os.WriteFile(filepath.Join(dir, "bukkit.yml"), []byte("settings:\n  world-container: maps\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, dir)
	r.command("stage where")
	r.says("worlds are in maps true true true")
	r.command("stop")
	r.wantEnd(exitOK)
}

// writeSky makes a datapack with a dimension that is higher than all of the game, and with one that cannot be opened.
func writeSky(t *testing.T, k *kit, pack string) {
	t.Helper()
	var kind map[string]any
	content, _ := k.data.File("data/minecraft/dimension_type/overworld.json")
	if err := json.Unmarshal(content, &kind); err != nil {
		t.Fatal(err)
	}
	kind["min_y"], kind["height"], kind["logical_height"] = -2032, 4064, 4064
	const layers = `{"type":"minecraft:flat","settings":{"biome":"minecraft:plains","layers":[{"block":"minecraft:bedrock","height":1},{"block":"minecraft:glass","height":3}],"structure_overrides":[]}}`
	content, err := json.Marshal(kind)
	if err != nil {
		t.Fatal(err)
	}
	format := strings.ReplaceAll(k.data.Version.Packs, ".", ",")
	for name, content := range map[string]string{
		"pack.mcmeta":                        `{"pack":{"description":"a sky","min_format":[` + format + `],"max_format":[` + format + `]}}`,
		"data/mine/dimension_type/tall.json": string(content),
		"data/mine/dimension/sky/high.json":  `{"type":"mine:tall","generator":` + layers + `}`,
		"data/mine/dimension/nothing.json":   `{"type":"mine:nothing","generator":` + layers + `}`,
	} {
		name = filepath.Join(pack, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDimensionsOfADatapack(t *testing.T) {
	eachVersion(t, func(t *testing.T, k *kit) {
		dir := k.folder(t, "gamemode=creative\n")
		writeSky(t, k, filepath.Join(dir, "world", "datapacks", "sky"))
		stop := func(r *running) { // which has something to complain about
			r.command("stop")
			r.wantEnd(exitOK)
		}
		r := k.start(t, dir)
		if !strings.Contains(r.output(), `dimension mine:nothing has the unknown type "mine:nothing"`) {
			t.Error("nobody says that a dimension stays closed")
		}
		alice := r.join(client.Options{Name: "Alice"})
		r.command("execute in mine:sky/high run tp Alice 8.5 2022 8.5")
		alice.until("the sky", func() bool { return alice.World() == "mine:sky/high" })
		alice.must("arrive", alice.Ready(soon(t)))
		top := geom.BlockPos{X: 9, Y: 2031, Z: 8}
		r.command("execute in mine:sky/high run setblock 9 2031 8 minecraft:glowstone")
		alice.seesBlock(top, "minecraft:glowstone")
		alice.seesBlock(geom.BlockPos{X: 9, Y: -2030, Z: 8}, "minecraft:glass")
		stop(r)

		r = k.start(t, dir)
		alice = r.join(client.Options{Name: "Alice"})
		if alice.World() != "mine:sky/high" {
			t.Errorf("Alice comes back to %s", alice.World())
		}
		alice.seesBlock(top, "minecraft:glowstone")
		stop(r)

		plain := *k
		plain.args = append(slices.Clone(k.args), "--safeMode")
		r = plain.start(t, dir)
		if alice = r.join(client.Options{Name: "Alice"}); alice.World() != "minecraft:overworld" {
			t.Errorf("without datapacks Alice is in %s", alice.World())
		}
		stop(r)
	})
}

// The code of the game makes land with the datapacks that plugins bring, or it makes none at all.
func TestLandOfAPluginsDatapack(t *testing.T) {
	eachVersion(t, func(t *testing.T, k *kit) {
		if hostProgram() == "" {
			t.Skip("the plugin host is not built")
		}
		jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "founder.jar")
		if _, err := os.Stat(jar); err != nil {
			t.Skip("the plugin with the bootstrapper is not built")
		}
		own := *k
		own.args = hostOptions
		dir := own.pluginFolder(t, landRules+"difficulty=peaceful\n", jar)
		pack := filepath.Join(dir, "plugins", "Founder", "sky")
		writeSky(t, k, pack)
		var noise map[string]any
		content, _ := k.data.File("data/minecraft/worldgen/noise_settings/overworld.json")
		if err := json.Unmarshal(content, &noise); err != nil {
			t.Fatal(err)
		}
		noise["sea_level"] = 40
		shape := noise["noise"].(map[string]any)
		shape["min_y"], shape["height"] = -2032, 4064
		content, err := json.Marshal(noise)
		if err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{
			"data/mine/worldgen/noise_settings/clear.json": string(content),
			"data/mine/dimension/clear.json":               `{"type":"mine:tall","generator":{"type":"minecraft:noise","settings":"mine:clear","biome_source":{"type":"minecraft:fixed","biome":"minecraft:plains"}}}`,
		} {
			name = filepath.Join(pack, filepath.FromSlash(name))
			if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(content), 0o644)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Remove(filepath.Join(pack, "data", "mine", "dimension", "nothing.json")); err != nil { // with which the game does not start
			t.Fatal(err)
		}
		r := own.start(t, dir)
		alice := r.join(client.Options{Name: "Alice"})
		alice.must("arrive", alice.Ready(soon(t)))
		r.command("execute in mine:clear run tp Alice 8.5 20 8.5")
		alice.until("the clear land", func() bool { return alice.World() == "mine:clear" })
		ctx, cancel := context.WithTimeout(t.Context(), landLimit)
		defer cancel()
		alice.must("arrive there", alice.Ready(ctx)) // a chunk is ten times as high as usual there
		alice.until("land", func() bool {
			deep, there := alice.Block(geom.BlockPos{X: 8, Y: -2000, Z: 8})
			return there && deep != 0
		})
		r.command("stop")
		r.wantEnd(exitOK)
	})
}
