package main

import (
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
		r.says("[minecart_improvements (feature)], [redstone_experiments (feature)]")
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
