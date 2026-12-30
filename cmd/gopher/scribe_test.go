package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestScribe clicks on signs with commands and asks a plugin what players have done.
func TestScribe(t *testing.T) { eachVersion(t, testScribe) }

func testScribe(t *testing.T, k *kit) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "scribe.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	own := *k
	own.args = hostOptions
	k = &own
	r := k.start(t, k.pluginFolder(t, "difficulty=peaceful\n", jar))
	alice := r.join(client.Options{Name: "Alice"})
	r.command("fill 0 199 0 15 199 15 minecraft:stone")
	r.command("minecraft:tp Alice 8.5 200 8.5")
	r.command("gamemode adventure Alice")
	alice.until("the ground", func() bool { return alice.feet() == geom.BlockPos{X: 8, Y: 200, Z: 8} })
	at := geom.BlockPos{X: 8, Y: 200, Z: 10}
	click := func(line string) {
		t.Helper()
		r.command(fmt.Sprintf(`setblock 8 200 10 minecraft:oak_sign[rotation=8]{allow_op_features:1b,is_waxed:1b,front_text:{messages:[{text:"x",click_event:{action:"run_command",command:"%s"}},"","",""]}} replace`, line))
		alice.seesBlock(at, "minecraft:oak_sign")
		alice.must("click", alice.Press(soon(t), at, geom.North))
		r.command("setblock 8 200 10 minecraft:air")
		alice.seesBlock(at, "minecraft:air")
	}
	click("give @s minecraft:emerald 3")
	r.says("CHECK sign=/give @s minecraft:emerald 3 FRONT true")
	alice.until("emeralds", func() bool { return alice.carries("minecraft:emerald") == 3 })
	click("shop old")
	r.says("CHECK sign=/shop old FRONT true")
	r.says("CHECK shop=Alice new")
	r.says("CHECK rights=false ADVENTURE")
	click("op Alice")
	r.says("CHECK sign=/op Alice FRONT true")
	r.command("clear Alice")
	r.command("give Alice minecraft:carrot_on_a_stick")
	alice.until("a carrot", func() bool { return alice.carries("minecraft:carrot_on_a_stick") == 1 })
	alice.must("use", alice.Use())
	alice.must("wait", alice.Press(soon(t), geom.BlockPos{X: 8, Y: 199, Z: 9}, geom.Up))
	alice.runs("counted")
	r.says("CHECK counted=1 0")
	r.command("stop")
	r.wantEnd(exitOK)
}
