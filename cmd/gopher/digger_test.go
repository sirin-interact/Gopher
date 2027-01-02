package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

func diggerJar(t *testing.T) string {
	t.Helper()
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "digger.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	return jar
}

// digs opens a world of which the game makes some parts, and counts what 36 chunks of it hold.
func (r *running) digs(world, parts string, x, z int) map[string]int {
	r.Helper()
	r.command("digger open " + world + " " + parts)
	r.expect(regexp.MustCompile("opened "+world), landLimit)
	return r.counts(world, x, z)
}

func (r *running) counts(world string, x, z int) map[string]int {
	r.Helper()
	r.command(fmt.Sprintf("digger look %s %d %d", world, x, z))
	said := regexp.MustCompile("in " + world + ` are \{(.*)\} done`)
	r.expect(said, landLimit)
	all := said.FindAllStringSubmatch(r.output(), -1)
	found := map[string]int{}
	for _, one := range regexp.MustCompile(`(\w+)=(\d+)`).FindAllStringSubmatch(all[len(all)-1][1], -1) {
		found[one[1]], _ = strconv.Atoi(one[2])
	}
	r.Logf("%s: %v", world, found)
	return found
}

// TestPartsOfTheGame has generators of plugins take the ground of the game without some of what belongs on it.
func TestPartsOfTheGame(t *testing.T) {
	jar := diggerJar(t)
	oneByOne(t, func(t *testing.T, kit *kit) {
		k := *kit
		k.args = hostOptions
		dir := k.landFolder(t, "view-distance=3\nsimulation-distance=3\n", jar)
		bare := []string{"bedrock", "grass_block", "leaves", "coal", "animals", "rails", "structures"}
		if err := os.WriteFile(filepath.Join(dir, "bukkit.yml"), []byte("worlds:\n  world:\n    generator: Digger:noise\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		r := k.startLand(t, dir)
		const x, z = 4, 4
		r.misses("the level", r.counts("world", x, z), bare[:5]...) // its seed is another one
		all := r.digs("all", "noise,surface,caves,decorations,mobs,structures", x, z)
		for _, kind := range bare {
			if all[kind] == 0 {
				t.Errorf("there is no %s at all", kind)
			}
		}
		for i, c := range []struct {
			parts   string
			missing []string
		}{
			{"noise,caves,decorations,mobs,structures", []string{"bedrock", "grass_block"}},
			{"noise,surface,caves,mobs,structures", []string{"leaves", "coal"}},
			{"noise,surface,caves,decorations,structures", []string{"animals"}},
			{"noise,surface,caves,decorations,mobs", []string{"structures", "rails"}},
			{"chunkwise,noise,surface", []string{"leaves", "coal", "animals", "structures", "rails"}},
			{"noise", bare},
		} {
			found := r.digs(fmt.Sprint("part", i), c.parts, x, z)
			r.misses(c.parts, found, c.missing...)
			for _, kind := range bare {
				if !slices.Contains(c.missing, kind) && found[kind] == 0 && !(kind == "animals" && found["grass_block"] == 0) { // they want grass
					t.Errorf("with %s there is no %s", c.parts, kind)
				}
			}
		}
		solid := r.digs("solid", "noise,surface,decorations,mobs,structures", x, z)
		if solid["rest"] <= all["rest"] {
			t.Errorf("without caves there are %d blocks, and %d with them", solid["rest"], all["rest"])
		}
		r.command("stop")
		r.wantEnd(exitOK)
	})
}

// TestTheGameGoesOnWithGround that the generator of a plugin has shaped: hills of stone with a chest in each chunk.
func TestTheGameGoesOnWithGround(t *testing.T) {
	jar := diggerJar(t)
	oneByOne(t, func(t *testing.T, kit *kit) {
		k := *kit
		k.args = hostOptions
		dir := k.landFolder(t, "view-distance=3\nsimulation-distance=3\n", jar)
		r := k.startLand(t, dir)
		const x, z = 4, 4
		r.misses("the ground alone", r.digs("bare", "nothing", x, z), "strange", "coal", "structures")
		meadow := r.digs("meadow", "meadow,decorations,mobs,structures", x, z)
		for _, kind := range []string{"grass_block", "leaves", "coal", "animals", "rails", "structures"} {
			if meadow[kind] == 0 {
				t.Errorf("the game adds no %s", kind)
			}
		}
		r.misses("without its surface the game", meadow, "bedrock")
		rough := r.digs("rough", "surface,caves,decorations", x, z)
		if all := k.data.Version.Data < oneStep; all != (rough["bedrock"] > 0) || all != (rough["grass_block"] > 0) {
			t.Errorf("the surface of the game has %d of bedrock and %d of grass", rough["bedrock"], rough["grass_block"])
		}
		const most = 5000 // blocks that ores, geodes and trees change in 36 chunks, where the caves of the game would change more in one
		if n := r.digs("ores", "decorations", x, z)["strange"]; n == 0 || n > most {
			t.Errorf("%d blocks are not as the plugin wants them", n)
		}
		for _, chests := range []map[string]int{meadow, rough} {
			if chests["chest"] < 30 {
				t.Errorf("%d of 36 chests are left", chests["chest"])
			}
		}
		r.command("stop")
		r.wantEnd(exitOK)

		r = k.startLand(t, dir) // beside chunks that are finished or begun
		if n := r.digs("ores", "decorations", x+6, z)["strange"]; n > most {
			t.Errorf("after a new start %d blocks are not as the plugin wants them", n)
		}
		r.command("stop")
		r.wantEnd(exitOK)
	})
}

// oneStep is the data version from which on the game makes the surface and the caves together with the ground.
const oneStep = 5023

func (r *running) misses(what string, found map[string]int, kinds ...string) {
	r.Helper()
	for _, kind := range kinds {
		if found[kind] > 0 {
			r.Errorf("%s has %d of %s", what, found[kind], kind)
		}
	}
}
