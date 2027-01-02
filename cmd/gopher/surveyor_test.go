package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestSurveyor lets a plugin ask blocks for what only they know.
func TestSurveyor(t *testing.T) { eachVersion(t, testSurveyor) }

func testSurveyor(t *testing.T, k *kit) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "surveyor.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin that looks into blocks is not built")
	}
	own := *k
	own.args = hostOptions
	k = &own
	r := k.start(t, k.pluginFolder(t, "difficulty=easy\nspawn-protection=0\ngamemode=creative\n", jar))
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.command("gamerule spawn_mobs false")
	r.command("minecraft:tp Alice 8 -60 8")
	alice.until("the ground", func() bool { return alice.feet() == geom.BlockPos{X: 8, Y: -60, Z: 8} })
	surveys := func(part string, x, y, z int32, want ...string) {
		t.Helper()
		alice.runs(fmt.Sprintf("survey %s %d %d %d", part, x, y, z))
		for _, line := range want {
			r.says("CHECK " + line + " done")
		}
	}

	chest := geom.BlockPos{X: 8, Y: -60, Z: 10}
	r.command("setblock 8 -60 10 chest")
	alice.seesBlock(chest, "minecraft:chest")
	alice.must("open the chest", alice.Open(soon(t), chest, geom.Up))
	surveys("Lids", 8, -60, 10, "lid=false false 1", "lid again=true false")
	alice.must("close the chest", alice.CloseWindow())

	surveys("Commands", 10, -60, 8, "command block= 0  0 well 7", "another command=say hi 0", "command minecart= 0 fine 3", "no output= 0 say hi Ann")
	surveys("Spawners", 12, -60, 8, "spawner=true false true true false true", "spawner gone=STONE null", "spawner minecart=true false true true")
	r.command("data get block 10 -60 8 SuccessCount")
	r.says("has the following block data: 7")
	surveys("Sculk", 8, -60, -6, "shrieker=false true", "catalyst=true", "sculk of a block=true", "sculk of a place=true", "range=8 16 refused 12",
		"from 11 blocks=true", "from 6 blocks=false")
	r.command("data get block 10 -60 8 LastOutput")
	r.says(`has the following block data: "well"`)

	surveys("Conduits", 14, -57, 14, "conduit asleep=false false 0 0 0 true", "conduit=true true 42 42 96 true -8.0,-8.0,-8.0 9.0,9.0,9.0",
		"target=false null true false true true true", "no target=true false false", "just a hole=true true 42 42 96 false", "conduit with a hole=true false 41 41 80 true",
		"conduit gone=false false 0 0 0 true false false 0 0 0 true")

	surveys("Pistons", 4, -60, 2, "pushed=STONE EAST out pushed PISTON_HEAD EAST out head", "pulled=STONE EAST back pushed STICKY_PISTON EAST back head")

	if k.version == "1.21.11" || k.version == "26.1.2" {
		surveys("Hearts", 2, -60, 12, "heart=missing")
	} else {
		surveys("Hearts", 2, -60, 12, "heart=null CREAKING true true true", "resin=RESIN_CLUMP true", "nowhere=IllegalStateException",
			"the first one=false true true", "a given one=true null", "the second one=false true true", "without a creaking=null true")
	}
	r.command("stop")
	r.wantEnd(exitOK)
}
