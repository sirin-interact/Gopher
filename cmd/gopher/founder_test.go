package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestFounder runs a plugin whose bootstrapper changes registries and tags and brings datapacks along.
func TestFounder(t *testing.T) { eachVersion(t, testFounder) }

func testFounder(t *testing.T, k *kit) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "founder.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin with the bootstrapper is not built")
	}
	own := *k
	own.args = hostOptions
	k = &own
	dir := k.pluginFolder(t, "function-permission-level=4\n", jar)
	writeSky(t, k, filepath.Join(dir, "plugins", "Founder", "sky"))
	r := k.start(t, dir)
	for _, line := range []string{
		"known=true", "found=", "added=founder:x 1", "added=founder:swift 1 [mainhand]", "soft=17", "tags of blocks first=true", "swift=3 7 11 true true", "sharpness=20", "sword=true",
		"ids=[4, 5]", "boredom=0.5", "art=4 null", "tag=true true false",
	} {
		if !strings.Contains(r.output(), "CHECK "+line) {
			t.Errorf("the plugin did not say %s", line)
		}
	}
	r.says("CHECK pack=Founder/extra true")
	r.says("CHECK pack=Founder/late true")
	seen := func(b bot) {
		t.Helper()
		enchantments := b.Entries("minecraft:enchantment")
		if n := len(enchantments); !slices.Equal(enchantments[n-3:], []key.Key{"founder:swift", "founder:x-1", "founder:x"}) {
			t.Errorf("the client has the enchantments %v", enchantments)
		}
		swift, _ := b.Given("minecraft:enchantment", "founder:swift").(*nbt.Compound)
		if items, _ := swift.String("supported_items"); items != "#minecraft:swords" {
			t.Errorf("the client was told %v", swift)
		}
		sharpness, _ := b.Given("minecraft:enchantment", "minecraft:sharpness").(*nbt.Compound)
		if most, _ := sharpness.Int32("max_level"); most != 20 {
			t.Errorf("the client was told %v", sharpness)
		}
		if !slices.Contains(b.Entries("minecraft:damage_type"), "founder:boredom") || !slices.Contains(b.Entries("minecraft:painting_variant"), "founder:wide") {
			t.Error("the client misses a damage type or a painting")
		}
	}
	alice := r.join(client.Options{Name: "Alice"})
	seen(alice)
	r.command("give Alice iron_sword")
	r.command("enchant Alice founder:swift 3")
	r.says("Applied enchantment")
	r.command("hold Alice")
	r.says("CHECK held={SWIFT=3}")
	r.command("function founder:hello")
	r.says("the function of the pack runs")
	r.command("setblock 0 100 0 coal_ore")
	r.command("execute if block 0 100 0 #founder:ores run say the tag of the pack counts")
	r.says("the tag of the pack counts")

	r.command("gamemode creative Alice")
	r.command("execute in mine:sky/high run tp Alice 8.5 2022 8.5")
	alice.until("the sky", func() bool { return alice.World() == "mine:sky/high" })
	alice.must("arrive", alice.Ready(soon(t)))
	alice.seesBlock(geom.BlockPos{X: 9, Y: -2030, Z: 8}, "minecraft:glass")
	r.command("minecraft:tp Alice 0 100 0")

	r.command(`datapack disable "Founder/late"`)
	r.says("Disabling data pack [Founder/late (plugin)]")
	r.command("reload")
	r.says("datapacks were read again")
	r.command("execute if block 0 100 0 #founder:ores run say it still counts")
	r.says("it still counts")
	r.command("stop")
	r.wantEnd(exitOK)

	r = k.start(t, dir)
	r.says("CHECK pack=Founder/late false")
	alice = r.join(client.Options{Name: "Alice"})
	seen(alice)
	r.command("hold Alice")
	r.says("CHECK held={SWIFT=3}")
	if p, err := os.FindProcess(javaBelow(r.cmd.Process.Pid)); err != nil || p.Kill() != nil {
		t.Fatal("there is no process for the plugins")
	}
	r.says("The plugins are back after")
	seen(r.join(client.Options{Name: "Bob"}))
	r.command("stop")
	r.wantEnd(exitOK)
}
