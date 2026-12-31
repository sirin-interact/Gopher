package main

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestStage plays on worlds that a plugin makes, and with the board it shows.
func TestStage(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) { testStage(t, version) })
	}
}

// stageFallsDown ends the process of the plugins. The world stays and gets its generator back when the new plugins ask for it.
func (r *running) stageFallsDown(alice bot) bot {
	r.Helper()
	p, err := os.FindProcess(javaBelow(r.cmd.Process.Pid))
	if err == nil {
		err = p.Kill()
	}
	if err != nil {
		r.Fatal(err)
	}
	r.expect(regexp.MustCompile(`The plugins are back after \d+\.\d+ seconds`), startLimit)
	<-alice.Done()
	alice = r.join(client.Options{Name: "Alice"})
	if alice.World() != "minecraft:arena" {
		r.Errorf("Alice comes back to %s", alice.World())
	}
	alice.runs("stage open arena")
	alice.hears("opened arena with seed 7")
	alice.runs("minecraft:tp Alice 400 21 400")
	alice.seesBlock(geom.BlockPos{X: 400, Y: 20, Z: 400}, "minecraft:quartz_block")
	return alice
}

func testStage(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	stage := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "stage.jar")
	if _, err := os.Stat(stage); err != nil {
		t.Skip("the plugin with the stage is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "gamemode=creative\n", stage)
	if err := os.WriteFile(filepath.Join(dir, "bukkit.yml"), []byte("worlds:\n  world:\n    generator: StagePlugin:main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chest, dug := geom.BlockPos{X: 15, Y: 21, Z: 8}, geom.BlockPos{X: 10, Y: 20, Z: 8}

	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.says("Made Alice a server operator")
	alice.seesBlock(beneath(alice.feet()), "minecraft:quartz_block")
	alice.runs("stage open arena")
	alice.hears("opened arena with seed 7")
	alice.until("the arena", func() bool { return alice.World() == "minecraft:arena" })
	alice.must("arrive", alice.Ready(soon(t)))
	alice.seesBlock(dug, "minecraft:quartz_block")
	alice.seesBlock(chest, "minecraft:chest")
	alice.walk(12.5, 8.5)
	alice.must("open the chest", alice.Open(soon(t), chest, geom.Up))
	alice.must("close it", alice.CloseWindow())
	alice.must("dig", alice.Dig(soon(t), dug, geom.Up))

	r.command(`minecraft:bossbar add crew:lights "Lights"`)
	r.command("minecraft:bossbar set crew:lights color red")
	r.command("minecraft:bossbar set crew:lights value 50")
	r.says("Custom bossbar [Lights] has changed value to 50")
	alice.runs("stage bars")
	alice.hears("lights Lights RED SOLID 0.5 false true")
	alice.hears("bars [crew:lights, stage:sound] true null")
	r.command("minecraft:bossbar get crew:lights players")
	r.says("Custom bossbar [Dimmed] has 1 player(s) currently online: Alice")
	r.command("minecraft:bossbar set stage:sound value 30")
	r.says("Custom bossbar [Sound] has changed value to 30")
	alice.runs("stage board")
	alice.until("the board", func() bool { return maps.Equal(alice.Sidebar(), map[string]int32{"Songs": 3, "Guests": 1}) })
	if team := alice.Team("Alice"); team != "band" {
		t.Errorf("Alice is in the team %q", team)
	}
	alice.runs("stage count")
	alice.until("the new board", func() bool { return maps.Equal(alice.Sidebar(), map[string]int32{"Songs": 4}) })

	alice.runs("stage swamp")
	for range 5 {
		if took, err := alice.Ping(soon(t)); err != nil || took > time.Second {
			t.Errorf("while a generator hangs a ping takes %v, %v", took, err)
		}
	}
	alice.runs("stage close arena")
	alice.hears("closed true true")
	alice.until("the first world", func() bool { return alice.World() == "minecraft:overworld" })
	alice.must("arrive", alice.Ready(soon(t)))
	again := func() {
		t.Helper()
		alice.runs("stage open arena")
		alice.hears("opened arena with seed 7")
		alice.seesBlock(chest, "minecraft:chest")
		alice.seesBlock(dug, "minecraft:air")
	}
	again()
	if version == newest() {
		r.command("stage reset world_nether")
		r.expect(regexp.MustCompile(`reset minecraft:the_nether true true HARD true`), startLimit) // the land around its spawn is made meanwhile
		if strings.Contains(r.output(), "cannot make land") {
			t.Error("the new nether has no land")
		}
		alice = r.stageFallsDown(alice)
	}
	r.command("stop")
	r.wantEnd(exitOK)

	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	if alice.World() != "minecraft:overworld" {
		t.Errorf("Alice is in %s, which is not open", alice.World())
	}
	again()
	r.stop()
	if regexp.MustCompile(`\[missing\]`).MatchString(r.output()) {
		t.Error("the plugin called something that is missing")
	}
}
