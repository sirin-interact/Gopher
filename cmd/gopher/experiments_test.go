package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestExperiments makes a world with a datapack that the game leaves out unless somebody asks for it.
func TestExperiments(t *testing.T) { eachVersion(t, testExperiments) }

func testExperiments(t *testing.T, k *kit) {
	dir := k.folder(t, "initial-enabled-packs=vanilla,trade_rebalance\n")
	for range 2 {
		r := k.start(t, dir)
		r.join(client.Options{Name: "Alice"})
		r.command("datapack list enabled")
		r.says("[trade_rebalance (feature)]")
		r.command("datapack list available")
		r.says("There are no more data packs available")
		r.command("datapack enable redstone_experiments")
		r.says("Pack 'redstone_experiments' cannot be enabled, since required flags are not enabled in this world: minecraft:redstone_experiments!")
		r.command("datapack disable trade_rebalance")
		r.says("Pack 'trade_rebalance' cannot be disabled, since it is part of an enabled flag!")
		r.command("stop")
		r.wantEnd(exitOK)
		// The settings only count for new worlds.
		file := filepath.Join(dir, "server.properties")
		content, err := os.ReadFile(file)
		if err == nil {
			err = os.WriteFile(file, []byte(strings.Replace(string(content), "trade_rebalance", "", 1)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestDatapackWithExperiment puts a datapack that needs an experiment into a new world and into one that was made without it.
func TestDatapackWithExperiment(t *testing.T) { eachVersion(t, testDatapackWithExperiment) }

func testDatapackWithExperiment(t *testing.T, k *kit) {
	put := func(dir string) {
		pack := filepath.Join(dir, "world", "datapacks", "carts")
		if err := errors.Join(os.MkdirAll(pack, 0o755), os.WriteFile(filepath.Join(pack, packFile), []byte(`{"features":{"enabled":["minecart_improvements"]}}`), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	visit := func(dir string, commands ...string) {
		r := k.start(t, dir)
		r.join(client.Options{Name: "Alice"})
		for i := 0; i < len(commands); i += 2 {
			r.command(commands[i])
			r.says(commands[i+1])
		}
		r.command("stop")
		r.wantEnd(exitOK)
	}
	const refused = "Pack 'file/carts' cannot be enabled, since required flags are not enabled in this world: minecraft:minecart_improvements!"
	dir := k.folder(t, "")
	put(dir)
	visit(dir, "datapack list enabled", "[file/carts (world)]", "datapack list available", "[minecart_improvements (feature)]", `datapack disable "file/carts"`, "were read again")
	// The world keeps what it was made with.
	visit(dir, "datapack list available", "[file/carts (world)]", `datapack enable "file/carts"`, "Enabling")

	dir = k.folder(t, "")
	visit(dir)
	put(dir)
	visit(dir, "datapack list available", "There are no more data packs available", `datapack enable "file/carts"`, refused)
}
