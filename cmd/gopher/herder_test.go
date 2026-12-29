package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestHerder lets a plugin make beings, change them and look at them again after a restart.
func TestHerder(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testHerder(t, version) })
	}
}

func testHerder(t *testing.T, version string) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "herder.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "level-type=flat\ngenerate-structures=true\n", jar)
	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	bob := r.join(client.Options{Name: "Bob"})
	bob.must("arrive", bob.Ready(soon(t)))
	r.command("herder items")
	r.says("the items lay there: all is well")
	for _, part := range []string{"doors", "beings", "blocks", "worlds", "variety", "bags", "rare", "orchard", "land", "paint", "examine"} {
		if part == "examine" {
			alice.Close()
			bob.Close()
			r.command("stop")
			r.wantEnd(exitOK)
			herderIsWell(t, r.output())
			r = k.start(t, dir)
			alice = r.join(client.Options{Name: "Alice"})
			alice.must("arrive again", alice.Ready(soon(t)))
		}
		r.command("herder " + part)
		// The first look at the land starts the generator of the game, which takes its time.
		for start := time.Now(); part == "land" && !strings.Contains(r.output(), "] the land: ") && time.Since(start) < 4*time.Minute; {
			time.Sleep(time.Second)
		}
		r.says("the " + part + ": all is well")
	}
	r.command("stop")
	r.wantEnd(exitOK)
	herderIsWell(t, r.output())
}

func herderIsWell(t *testing.T, log string) {
	t.Helper()
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "Could not pass event") || strings.Contains(line, "[missing]") || strings.Contains(line, "Exception") {
			t.Error(line)
		}
	}
}
