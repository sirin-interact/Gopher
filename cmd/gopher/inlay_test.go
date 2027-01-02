package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

func inlayJar(t *testing.T) string {
	t.Helper()
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "inlay.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the host and the registry test plugin must be built")
	}
	return jar
}

// TestInlayTerrain uses the separate terrain JVM, which never loads the bootstrapper.
func TestInlayTerrain(t *testing.T) {
	jar := inlayJar(t)
	oneByOne(t, func(t *testing.T, k *kit) {
		_, r := newInlayTerrain(t, k, jar)
		r.stop()
	})
}

func newInlayTerrain(t *testing.T, k *kit, jar string) (string, *running) {
	t.Helper()
	own := *k
	own.args = hostOptions
	dir := own.landFolder(t, "view-distance=3\nsimulation-distance=3\n", jar)
	r := own.startLand(t, dir)
	// Inlay expects the origin to be loaded and clear before the first join.
	r.command("forceload add 0 0")
	r.loads(0, 0, landLimit)
	r.command("setblock 0 100 0 minecraft:air")
	r.command("setworldspawn 0 102 0")
	alice := r.join(client.Options{Name: "Alice", View: 3})
	r.says("CHECK block=inlay:pillar[axis=z] wand=true")
	alice.seesBlock(geom.BlockPos{Y: 100}, "minecraft:stone")
	alice.seesBlock(geom.BlockPos{Y: -64}, "minecraft:bedrock")
	if !strings.Contains(r.output(), helperWord) {
		t.Fatal("the world did not use the terrain helper")
	}
	return dir, r
}

// 26.4 generates finer biomes for finished chunks. Its terrain JVM does not
// know the pillar, so re-encoding the blocks there would turn it into air.
func TestInlayUpgrade(t *testing.T) {
	jar := inlayJar(t)
	dir, r := newInlayTerrain(t, endToEnd(t, "26.3"), jar)
	r.command("setblock 0 100 0 inlay:pillar[axis=x]")
	r.says("Changed the block at 0, 100, 0")
	r.command("setblock 0 -32 0 inlay:pillar[axis=y]")
	r.says("Changed the block at 0, -32, 0")
	r.stop()

	next := *endToEnd(t, "26.4.1")
	next.args = hostOptions
	next.copyPack(t, dir)
	r = next.startLand(t, dir)
	r.loads(0, 0, landLimit)
	// Check before the first join, when the plugin would replace a missing block.
	r.command("execute if block 0 100 0 inlay:pillar[axis=x] if block 0 -32 0 inlay:pillar[axis=y] run say upgraded pillars")
	r.says("upgraded pillars")
	alice := r.join(client.Options{Name: "Alice", View: 3})
	r.says("CHECK block=inlay:pillar[axis=x] wand=true")
	alice.seesBlock(geom.BlockPos{Y: 100}, "minecraft:stone")
	alice.until("original inventory", func() bool {
		return alice.carries("minecraft:paper") == 2 && alice.carries("minecraft:stone") == 1
	})
	r.stop()
}

// TestInlay runs a bootstrapper that appends real block states and items to the official
// registries. Only the server and the plugin know these ids. The client uses the original pack.
func TestInlay(t *testing.T) { eachVersion(t, testInlay) }

func testInlay(t *testing.T, k *kit) {
	jar := inlayJar(t)
	own := *k
	own.args = hostOptions
	k = &own
	dir := k.pluginFolder(t, "spawn-protection=0\n", jar)
	for pass, axis := range []string{"z", "x"} {
		r := k.start(t, dir)
		if !strings.Contains(r.output(), "CHECK types=inlay:pillar inlay:wand limit=7") {
			t.Fatal("Bukkit did not resolve the injected types")
		}
		alice := r.join(client.Options{Name: "Alice"})
		r.says("CHECK block=inlay:pillar[axis=" + axis + "] wand=true")
		alice.seesBlock(geom.BlockPos{Y: 100}, "minecraft:stone")
		alice.until("custom items", func() bool {
			return alice.carries("minecraft:paper") == 2 && alice.carries("minecraft:stone") == 1
		})
		if pass == 0 {
			r.command("setblock 0 100 0 inlay:pillar[axis=x]")
			r.says("Changed the block at 0, 100, 0")
			r.command("minecraft:reload")
			r.says("datapacks were read again")
		}
		r.command("execute if block 0 100 0 inlay:pillar[axis=x] run say pillar kept")
		r.says("pillar kept")
		if pass == 0 {
			r.stop()
			continue
		}
		placeInlay(t, r, alice)
		replaceInlayHost(t, r)
		alice = r.join(client.Options{Name: "Alice"})
		r.says("CHECK block=inlay:pillar[axis=x] wand=true")
		alice.seesBlock(geom.BlockPos{Y: 101}, "minecraft:stone")
		alice.until("saved wands after JVM restart", func() bool { return alice.carries("minecraft:paper") == 10 })
		stopAfterReplacement(r)
	}
}

func placeInlay(t *testing.T, r *running, alice bot) {
	t.Helper()
	// Use the saved block item as a player. Sending the display item in
	// a packet must not replace the original in the server inventory.
	r.command("setblock 0 100 2 minecraft:stone")
	r.command("tp Alice 0.5 101 2.5")
	alice.until("next to the pillar", func() bool { return alice.feet() == (geom.BlockPos{Y: 101, Z: 2}) })
	alice.must("hold the pillar", alice.Hold(1))
	_, err := alice.Place(soon(t), geom.BlockPos{Y: 100}, geom.Up)
	alice.must("place the pillar", err)
	alice.seesBlock(geom.BlockPos{Y: 101}, "minecraft:stone")
	r.command("execute if block 0 101 0 inlay:pillar run say pillar placed")
	r.says("pillar placed")
	alice.must("hold the wand", alice.Hold(0))
	r.command("give Alice inlay:wand 8")
	alice.until("stacks of seven and three", func() bool {
		return alice.Held().Count == 7 && alice.carries("minecraft:paper") == 10
	})
}

func replaceInlayHost(t *testing.T, r *running) {
	t.Helper()
	r.clean()
	// Only this test server's plugin process goes away. The game keeps
	// its original tables and the new host must register the same ids.
	pid := javaBelow(r.cmd.Process.Pid)
	if pid == 0 {
		t.Fatal("missing plugin host")
	}
	host, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Kill(); err != nil {
		t.Fatal(err)
	}
	r.says("The plugins are back after")
}

func stopAfterReplacement(r *running) {
	r.Helper()
	r.command("stop")
	r.wantEnd(exitOK)
	for line := range strings.Lines(r.output()) {
		switch {
		case strings.Contains(line, "The plugin host is gone"), strings.Contains(line, "plugin host lost:"):
		case strings.Contains(line, " ERROR]: "), strings.Contains(line, "Exception"), strings.Contains(line, "moved wrongly"):
			r.Errorf("the server said %s", line)
		}
	}
}
