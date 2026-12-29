package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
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
