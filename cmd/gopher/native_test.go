package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	nativeLand  = "GOPHER_NATIVE_WORLDGEN=1"
	plainLayers = `generator-settings={"biome":"minecraft:plains","layers":[{"block":"minecraft:bedrock","height":1},{"block":"minecraft:stone","height":3}],"structure_overrides":[]}` + "\n"
	otherMaker  = "the other generator makes the land"
)

// withoutJava looks for Java processes of a server again and again until the function that it returns is called, which tells how often it has looked
// and how many it has seen at most.
func withoutJava(pid int) (most func() (looks, javas int)) {
	over, result := make(chan struct{}), make(chan [2]int, 1)
	go func() {
		var n [2]int
		for {
			n[0]++
			n[1] = max(n[1], len(javasBelow(pid)))
			select {
			case <-time.After(50 * time.Millisecond):
			case <-over:
				result <- n
				return
			}
		}
	}()
	return func() (int, int) {
		close(over)
		n := <-result
		return n[0], n[1]
	}
}

// asks runs a command in a dimension and waits for its answer.
func (r *running) asks(dimension, command, answer string) {
	r.Helper()
	r.command("execute in " + dimension + " positioned 0 64 0 run " + command)
	r.expect(regexp.MustCompile(regexp.QuoteMeta(answer)), patience)
}

var tested = regexp.MustCompile(`Test (passed|failed)`)

// becomes asks again and again until something is true, as chunks take a while to come.
func (r *running) becomes(command string) {
	r.Helper()
	for end := time.Now().Add(landLimit); ; time.Sleep(50 * time.Millisecond) {
		if r.command(command); r.expect(tested, patience) == "Test passed" {
			return
		}
		if time.Now().After(end) {
			r.Fatalf("this does not become true: %s", command)
		}
	}
}

// forces has a square of chunks made and waits for all of them.
func (r *running) forces(dimension string, x, z, side int) {
	r.Helper()
	r.command(fmt.Sprintf("execute in %s run forceload add %d %d %d %d", dimension, x<<4, z<<4, (x+side)<<4-1, (z+side)<<4-1))
	for i := range side * side {
		r.becomes(fmt.Sprintf("execute in %s if loaded %d 64 %d", dimension, (x+i%side)<<4, (z+i/side)<<4))
	}
	r.command(fmt.Sprintf("execute in %s run forceload remove all", dimension))
}

// TestLandWithoutJava plays in the nether and in the end, makes some hundred chunks of them, asks for what players ask for and starts again. No
// process of Java may run for that. What is found is what Minecraft's own code finds in a world with this seed.
func TestLandWithoutJava(t *testing.T) {
	k := *endToEnd(t, "26.4.1")
	k.args = []string{"--no-plugins"}
	dir := k.landFolder(t, "level-type=flat\ngenerate-structures=true\nsimulation-distance=3\n"+plainLayers)
	for run := range 2 {
		r := k.launch(t, dir, nativeLand)
		javas := withoutJava(r.cmd.Process.Pid)
		r.expect(ready, startLimit)
		r.addr = place.FindStringSubmatch(r.output())[1]
		var made time.Duration
		for _, d := range []string{"minecraft:the_nether", "minecraft:the_end"} {
			begin := time.Now()
			r.forces(d, 40*run-8, -8, 12)
			made += time.Since(begin)
		}
		t.Logf("288 chunks in %v", made.Round(time.Millisecond))

		const fortressHall = "positioned 235 55 140 "
		r.asks("minecraft:the_nether", "locate structure minecraft:fortress", "is at [224, ~, 128]")
		r.asks("minecraft:the_nether", "locate structure #minecraft:ruined_portal", "is at [128, ~, 320]")
		r.asks("minecraft:the_nether", "locate biome minecraft:warped_forest", "is at [")
		r.asks("minecraft:the_end", "locate structure minecraft:end_city", "is at [-912, ~, -880]")
		r.asks("minecraft:the_end", "locate biome minecraft:end_highlands", "is at [")
		r.forces("minecraft:the_nether", 12, 6, 6)
		r.command("gamerule spawn_mobs false")

		alice := r.join(client.Options{Name: "Alice", View: 6})
		r.command("execute in minecraft:the_nether run tp Alice 235 57 140")
		alice.settles()
		in := "execute in minecraft:the_nether %sif predicate {condition:\"minecraft:location_check\",predicate:{structures:\"minecraft:fortress\"}}"
		r.command(fmt.Sprintf(in, fortressHall))
		r.says("Test passed") // here blazes appear, and it counts for the advancement
		r.command(fmt.Sprintf(in, "positioned 235 120 140 "))
		r.says("Test failed")
		r.command("execute in minecraft:the_end run tp Alice 0 90 0")
		alice.seesBlock(geom.BlockPos{X: 20, Y: 50, Z: 20}, "minecraft:end_stone")
		alice.settles()
		alice.fly(alice.above(300, 0), landLimit)
		alice.settles()
		r.stop()
		looks, seen := javas()
		if seen > 0 || looks < 20 || strings.Contains(r.output(), helperWord) {
			t.Errorf("%d processes of Java were there, in %d looks", seen, looks)
		}
		for _, d := range []string{"minecraft:the_nether", "minecraft:the_end"} {
			if strings.Contains(r.output(), d+": "+otherMaker) {
				t.Errorf("the land of %s is not made in Go", d)
			}
		}
	}
}

// TestOverworldWithoutJava does the same for a usual new world, from the choice of its spawn on. It keeps away from structures that are not the same as
// in the game yet, because the chunks around them come from Minecraft's own code.
func TestOverworldWithoutJava(t *testing.T) {
	k := *endToEnd(t, "26.4.1")
	k.args = []string{"--no-plugins"}
	r := k.launch(t, k.landFolder(t, "generate-structures=true\nsimulation-distance=3\ndifficulty=peaceful\n"), nativeLand)
	javas := withoutJava(r.cmd.Process.Pid)
	if line := r.expect(regexp.MustCompile(`(?m)^.*(`+otherMaker+`|Preparing spawn area|Done \().*$`), startLimit); strings.Contains(line, otherMaker) {
		_ = r.cmd.Process.Kill() // it would start Java now
		javas()
		t.Fatal(line)
	}
	if !ready.MatchString(r.output()) {
		r.expect(ready, startLimit)
	}
	r.addr = place.FindStringSubmatch(r.output())[1]
	begin := time.Now()
	r.forces("minecraft:overworld", 100, 100, 16)
	t.Logf("256 chunks in %v", time.Since(begin).Round(time.Millisecond))
	r.asks("minecraft:overworld", "locate structure minecraft:stronghold", "is at [-544, ~, 1552]")
	r.asks("minecraft:overworld", "locate structure #minecraft:on_ocean_monument_maps", "is at [208, ~, 208]")
	r.asks("minecraft:overworld", "locate biome minecraft:warm_ocean", "is at [-5280, 64, 5024]")

	// Here the game has a desert pyramid with something to dig up. How high it stands, and with that where this lies, depends on which of its chunks is made first.
	r.forces("minecraft:overworld", -155, 401, 4)
	r.command("forceload add -2460 6430 -2435 6460")
	filled := regexp.MustCompile(`Successfully filled \d+ block|No blocks were filled|not loaded`)
	for end := time.Now().Add(landLimit); ; time.Sleep(50 * time.Millisecond) {
		r.command("fill -2460 55 6430 -2435 75 6460 minecraft:sand replace minecraft:suspicious_sand")
		if strings.HasPrefix(r.expect(filled, patience), "Successfully") {
			break
		}
		if time.Now().After(end) {
			r.Fatal("there is nothing to dig up in the pyramid")
		}
	}

	alice := r.join(client.Options{Name: "Alice", View: 6})
	alice.settles()
	origin := geom.ChunkPos{X: -33, Z: 4} // which the game has for this seed
	if at := alice.feet().Chunk(); max(at.X-origin.X, origin.X-at.X, at.Z-origin.Z, origin.Z-at.Z) > 6 {
		t.Errorf("Alice begins in chunk %v, far from %v", at, origin)
	}
	home := alice.Position()
	alice.fly(alice.above(home.X+300, home.Z), landLimit)
	alice.settles()
	alice.findsTreasure(r)
	r.stop()
	if looks, seen := javas(); seen > 0 || looks < 20 || strings.Contains(r.output(), helperWord) {
		t.Errorf("%d processes of Java were there, in %d looks", seen, looks)
	}
}

// TestUnfinishedFromJava has chunks around a structure made that is not the same as in the game yet. It comes from Minecraft's own code, and the rest of
// the world does not. That Java is seen here also says that the tests above would see it. When nothing is left on the list of building, no Java may start.
func TestUnfinishedFromJava(t *testing.T) {
	k := *endToEnd(t, "26.4.1")
	k.args = []string{"--no-plugins"}
	r := k.launch(t, k.landFolder(t, "generate-structures=true\nsimulation-distance=3\ndifficulty=peaceful\n"), nativeLand)
	javas := withoutJava(r.cmd.Process.Pid)
	r.expect(ready, startLimit)
	r.forces("minecraft:overworld", 100, 100, 4)
	if _, seen := javas(); seen > 0 {
		t.Errorf("%d processes of Java were there before anybody came near the ruin", seen)
	}
	javas = withoutJava(r.cmd.Process.Pid)
	begin := time.Now()
	r.forces("minecraft:overworld", 262, -163, 16) // a warm ruin begins in chunk 269 -156
	t.Logf("256 chunks in %v", time.Since(begin).Round(time.Millisecond))
	r.stop()
	_, left := building.Unfinished()["minecraft:ocean_ruin_warm"]
	if _, seen := javas(); (seen > 0) != left {
		t.Errorf("%d processes of Java were there, and the ruin is left to it: %v", seen, left)
	}
}

// TestSpeedOfLand measures how fast land is there and what it takes, made in Go and by Minecraft's own code in turns. Every chunk is asked for on the
// console, so the same chunks are asked for again when they are made: what that takes is no part of making them, and nothing can look faster than that.
func TestSpeedOfLand(t *testing.T) {
	if os.Getenv("GOPHER_PERF") == "" {
		t.Skip("GOPHER_PERF is not set")
	}
	k := *endToEnd(t, "26.4.1")
	k.args = []string{"--no-plugins"}
	for round := range 3 {
		for _, how := range []string{nativeLand, "GOPHER_NATIVE_WORLDGEN=0"} {
			name := map[bool]string{true: "Go", false: "Java"}[how == nativeLand]
			for _, d := range []string{"minecraft:the_nether", "minecraft:the_end", "minecraft:overworld"} {
				rules := "generate-structures=true\nsimulation-distance=3\ndifficulty=peaceful\n"
				if d != "minecraft:overworld" {
					rules += "level-type=flat\n" + plainLayers
				}
				dir := k.landFolder(t, rules)
				begin := time.Now()
				r := k.launch(t, dir, how)
				over := make(chan struct{})
				memory := watchMemory(r.cmd.Process.Pid, over)
				r.expect(ready, startLimit)
				started := time.Since(begin)
				r.command("gamerule spawn_mobs false")
				begin = time.Now()
				r.forces(d, 1000, 1000, 1)
				first := time.Since(begin)
				begin = time.Now()
				const turns, side = 4, 16
				for i := range turns {
					r.forces(d, 100+i*side, 100, side)
				}
				took := time.Since(begin)
				begin = time.Now()
				for i := range turns {
					r.forces(d, 100+i*side, 100, side)
				}
				again := time.Since(begin)
				idle := memoryOf(r.cmd.Process.Pid)
				close(over)
				most := <-memory
				r.stop()
				t.Logf("round %d %-22s %-4s: ready after %5.1f s, the first chunk %5.2f s later, then %4.0f chunks/s (%4.0f when they are made already). Memory at most: server %4d MiB, Java %4d MiB; server at the end %d MiB",
					round, d, name, started.Seconds(), first.Seconds(), turns*side*side/took.Seconds(), turns*side*side/again.Seconds(), most[0], most[1], idle)
			}
		}
	}
}
