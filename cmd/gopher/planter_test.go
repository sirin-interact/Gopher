package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// planterJar returns the plugin that adds something to the land of the game.
func planterJar(t *testing.T) string {
	t.Helper()
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "planter.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	return jar
}

// plants runs a command of the plugin, which loads chunks for it, and wants all to be well.
func (r *running) plants(what string) {
	r.Helper()
	r.command("planter " + what)
	r.expect(regexp.MustCompile(regexp.QuoteMeta(what)+` is (well|wrong)`), landLimit)
	if at := strings.Index(r.output(), what+" is wrong"); at >= 0 {
		line, _, _ := strings.Cut(r.output()[at:], "\n")
		r.Error(line)
	}
}

// TestPlanter lets a plugin add ores, buildings and animals to the land of the game.
func TestPlanter(t *testing.T) {
	jar := planterJar(t)
	oneByOne(t, func(t *testing.T, kit *kit) {
		k := *kit
		k.args = hostOptions
		dir := k.landFolder(t, "view-distance=4\nsimulation-distance=4\nspawn-monsters=false\n", jar)
		r := k.startLand(t, dir)
		for _, at := range []string{"30 30", "31 30", "30 31", "29 29"} {
			r.plants("look " + at)
		}
		if !strings.Contains(r.output(), "The populator planter.PlanterPlugin$Broken of Planter failed at the chunk ") {
			t.Error("nobody says which plugin has failed")
		}
		alice := r.join(client.Options{Name: "Alice"})
		alice.must("arrive", alice.Ready(soon(t)))
		r.plants(fmt.Sprintf("look %d %d", int(alice.Position().X)>>4, int(alice.Position().Z)>>4))
		r.plants("late")
		r.plants("signs 60 60")
		alice.Close()
		r.command("stop")
		r.wantEnd(exitOK)

		r = k.startLand(t, dir)
		for _, at := range []string{"30 30", "32 30", "28 29"} { // the first is saved, and the others are beside saved ones
			r.plants("look " + at)
		}
		r.command("stop")
		r.wantEnd(exitOK)
	})
}

// TestBiomeProviders names plugins in the settings that choose the biomes of the first world, of one with a generator, and of none.
func TestBiomeProviders(t *testing.T) {
	jar := planterJar(t)
	stage := filepath.Join(filepath.Dir(jar), "stage.jar")
	oneByOne(t, func(t *testing.T, kit *kit) {
		k := *kit
		k.args = hostOptions
		for _, generator := range []string{"", "    generator: StagePlugin:main\n"} {
			dir := k.landFolder(t, "view-distance=3\nsimulation-distance=3\n", jar, stage)
			settings := "worlds:\n  world:\n    biome-provider: Planter:stripes\n" + generator +
				"  world_nether:\n    biome-provider: Nobody\n  world_the_end:\n    biome-provider: Planter\n  both:\n    generator: StagePlugin:main\n"
			if err := os.WriteFile(filepath.Join(dir, "bukkit.yml"), []byte(settings), 0o644); err != nil {
				t.Fatal(err)
			}
			r := k.startLand(t, dir)
			for _, line := range []string{
				"The biome provider Nobody of the world world_nether cannot be used: the plugin is not there",
				"The biome provider Planter of the world world_the_end cannot be used: the plugin has no biome provider for it",
			} {
				if !strings.Contains(r.output(), line) {
					t.Errorf("nobody says %q", line)
				}
			}
			r.plants("stripes 40 40")
			r.plants("both")
			r.command("stop")
			r.wantEnd(exitOK)
		}
	})
}
