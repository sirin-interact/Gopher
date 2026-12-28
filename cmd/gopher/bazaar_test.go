package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestBazaar lets a plugin trade, roll loot, grow a tree and build, and shows a player what only that one can see.
func TestBazaar(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) { testBazaar(t, version) })
	}
}

func testBazaar(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	bazaar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "bazaar.jar")
	if _, err := os.Stat(bazaar); err != nil {
		t.Skip("the plugin with the bazaar is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	r := k.start(t, k.pluginFolder(t, "gamemode=creative\n", bazaar))
	if s := r.status(); string(s.Description) != `"Bazaar"` {
		t.Errorf("the server is listed as %s", s.Description)
	}
	bob := r.join(client.Options{Name: "Bob"})
	bob.Close()
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.says("Made Alice a server operator")
	works := func(part string) {
		t.Helper()
		alice.runs("bazaar " + part)
		alice.hears(part + " works")
	}
	for _, part := range []string{"villager", "loot", "tree", "power", "lid", "hut", "away", "shown", "title"} {
		works(part)
	}

	const first, result, held = 0, 2, 30 // slots of the window: the hotbar follows the 27 slots of the player
	works("shop")
	alice.shows(held, "minecraft:emerald")
	alice.must("take the emeralds", alice.Click(held, 0, client.Pickup))
	alice.must("pay", alice.Click(first, 0, client.Pickup))
	alice.shows(result, "minecraft:diamond")
	alice.must("buy", alice.Click(result, 0, client.QuickMove))
	alice.until("the diamond", func() bool { return alice.carries("minecraft:diamond") > 0 })
	works("sold")

	works("sign")
	at := alice.feet()
	at.X++
	alice.seesBlock(at, "minecraft:oak_sign")
	alice.seesText(at, "only for you")
	alice.must("write", alice.Write(at, [4]string{"written"}))
	alice.seesText(at, "written")
	alice.must("stay", alice.WalkTo(soon(t), float64(at.X)-0.5, float64(at.Z)+0.5))
	r.stop()
	if regexp.MustCompile(`\[missing\]`).MatchString(r.output()) {
		t.Error("the plugin called something that is missing")
	}
}
